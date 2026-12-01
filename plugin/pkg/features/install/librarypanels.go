package install

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"sort"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/features/install/dashboards"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// LibraryPanel is one library panel the app installs, with what the last sync did.
type LibraryPanel struct {
	UID    string `json:"uid"`
	Name   string `json:"name"`
	Action string `json:"action"` // created, updated, moved (back into the folder), unchanged
}

// LibraryPanelsURL is the app folder's Panels tab (the folder's slug before the tab).
const LibraryPanelsURL = "/dashboards/f/" + ids.FolderUID + "/azx-health-models/library-panels"

// libraryHashPrefix, followed by a library panel's UID, is the folder annotation with the hash of the panel as
// the app last installed it. Grafana keeps no custom fields in a library panel: saving one in a dashboard
// rewrites its model from the panel. Like a dashboard, a library panel is only written when the app's version
// differs, so edits made in Grafana survive until an app update changes the panel.
const libraryHashPrefix = "azxmod.github.io/library-panel-"

// bundledPanel is an embedded library panel: Grafana's library element (uid, name) with its panel model.
type bundledPanel struct {
	UID   string          `json:"uid"`
	Name  string          `json:"name"`
	Model json.RawMessage `json:"model"`
	hash  string
}

func bundledLibraryPanels() ([]bundledPanel, error) {
	entries, err := dashboards.Files.ReadDir("library")
	if err != nil {
		return nil, err
	}
	var out []bundledPanel
	for _, e := range entries {
		b, err := dashboards.Files.ReadFile(path.Join("library", e.Name()))
		if err != nil {
			return nil, err
		}
		var p bundledPanel
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		if p.UID == "" || p.Name == "" || len(p.Model) == 0 {
			return nil, fmt.Errorf("%s: not a library panel", e.Name())
		}
		p.hash = hashOf(b)
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UID < out[j].UID })
	return out, nil
}

// LibraryPanels creates or updates the bundled library panels in the app's folder (the folder must exist:
// installDashboards makes it), through Grafana's library elements API, and records their hashes on the folder. A
// panel moved out of the folder comes back with its own model. A failed hash write is an error: the next start
// would otherwise rewrite the panels again, losing edits made in between.
func LibraryPanels(ctx context.Context, c *grafana.Client) (done []LibraryPanel, err error) {
	list, err := bundledLibraryPanels()
	if err != nil {
		return nil, err
	}
	folderPath := "/apis/folder.grafana.app/v1/namespaces/" + namespace + "/folders/" + ids.FolderUID
	var folder struct {
		Metadata struct {
			Annotations map[string]string `json:"annotations"`
		} `json:"metadata"`
	}
	if err := c.Do(ctx, http.MethodGet, folderPath, nil, &folder); err != nil {
		return nil, fmt.Errorf("folder: %w", err)
	}
	removeRetiredPanels(ctx, c, folderPath, folder.Metadata.Annotations)
	written := map[string]string{}
	// The hashes of what was written, also when a later panel fails
	defer func() {
		if len(written) == 0 {
			return
		}
		patch := map[string]any{"metadata": map[string]any{"annotations": written}}
		if perr := c.Send(ctx, http.MethodPatch, folderPath, "application/merge-patch+json", patch, nil); perr != nil {
			err = errors.Join(err, fmt.Errorf("recording the library panels' hashes on the folder: %w", perr))
		}
	}()
	for _, p := range list {
		res := LibraryPanel{UID: p.UID, Name: p.Name}
		key := libraryHashPrefix + p.UID
		var existing struct {
			Result struct {
				FolderUID string          `json:"folderUid"`
				Name      string          `json:"name"`
				Model     json.RawMessage `json:"model"`
				Version   int64           `json:"version"`
			} `json:"result"`
		}
		err := c.Do(ctx, http.MethodGet, "/api/library-elements/"+p.UID, nil, &existing)
		current := folder.Metadata.Annotations[key] == p.hash
		switch {
		case errors.Is(err, grafana.ErrNotFound):
			body := map[string]any{"uid": p.UID, "folderUid": ids.FolderUID, "name": p.Name, "model": p.Model, "kind": 1}
			if err := c.Do(ctx, http.MethodPost, "/api/library-elements", body, nil); err != nil {
				return done, fmt.Errorf("%s: %w", p.Name, err)
			}
			res.Action = "created"
		case err != nil:
			return done, fmt.Errorf("%s: %w", p.Name, err)
		case current && existing.Result.FolderUID == ids.FolderUID:
			res.Action = "unchanged"
		case current:
			// Moved elsewhere: back into the folder, edits kept
			body := map[string]any{"folderUid": ids.FolderUID, "name": existing.Result.Name, "model": existing.Result.Model,
				"kind": 1, "version": existing.Result.Version}
			if err := c.Do(ctx, http.MethodPatch, "/api/library-elements/"+p.UID, body, nil); err != nil {
				return done, fmt.Errorf("%s: %w", p.Name, err)
			}
			res.Action = "moved"
		default:
			body := map[string]any{"folderUid": ids.FolderUID, "name": p.Name, "model": p.Model, "kind": 1,
				"version": existing.Result.Version}
			if err := c.Do(ctx, http.MethodPatch, "/api/library-elements/"+p.UID, body, nil); err != nil {
				return done, fmt.Errorf("%s: %w", p.Name, err)
			}
			res.Action = "updated"
		}
		if res.Action == "created" || res.Action == "updated" {
			written[key] = p.hash
		}
		done = append(done, res)
	}
	return done, nil
}

// retiredPanels are the UIDs library panels had before the neutral ones: the app deletes a copy it installed (one
// whose hash is on the folder), so a dashboard of someone else's with the same UID stays. A panel a dashboard still
// uses can't be deleted; it stays, and the next sync tries again.
var retiredPanels = []string{"azxmod-hm-tree", "azxmod-hm-graph", "azxmod-hm-timeline", "azxmod-hm-daily-status", "azure-health-tree", "azure-health-timeline", "azure-health-commitments", "azure-health-daily-status", "azxmod-hm-commitments", "azxmod-hm-models"}

// removeRetiredPanels deletes the retired library panels this app installed and forgets their hashes.
func removeRetiredPanels(ctx context.Context, c *grafana.Client, folderPath string, annotations map[string]string) {
	gone := map[string]any{}
	for _, uid := range retiredPanels {
		key := libraryHashPrefix + uid
		if annotations[key] == "" {
			continue
		}
		if err := c.Do(ctx, http.MethodDelete, "/api/library-elements/"+uid, nil, nil); err != nil && !errors.Is(err, grafana.ErrNotFound) {
			continue
		}
		gone[key] = nil
	}
	if len(gone) > 0 {
		patch := map[string]any{"metadata": map[string]any{"annotations": gone}}
		_ = c.Send(ctx, http.MethodPatch, folderPath, "application/merge-patch+json", patch, nil)
	}
}

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
