package install

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/features/install/dashboards"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// The Health model dashboard and the library panels (pkg/features/install/dashboards). Grafana doesn't import v2
// dashboards listed in an app's plugin.json ("dashboard appears to be in v2 format"), so the app installs them itself
// through the v2 dashboard API.
const (
	// namespace is organization 1's API namespace: the app's managed service account only works in a
	// single-organization Grafana.
	namespace = "default"
	// hashAnnotation is the hash of the dashboard as the app last installed it. A dashboard is only written when
	// the app's version differs.
	hashAnnotation   = "azxmod.github.io/dashboard-hash"
	folderAnnotation = "grafana.app/folder"
	// The manager annotations mark the dashboards as managed by this plugin, so Grafana shows them read-only (no
	// Make editable, no Save): users save a copy or use the library panels.
	managerKindAnnotation = "grafana.app/managedBy"
	managerIDAnnotation   = "grafana.app/managerId"
	managerKind           = "plugin"
)

// Dashboard is one dashboard the app installs, with what the last sync did.
type Dashboard struct {
	UID    string `json:"uid"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	Action string `json:"action"` // created, updated, unchanged
}

// bundled is an embedded dashboard: a v2 resource (apiVersion, kind, metadata.name, spec).
type bundled struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Metadata   struct {
		Name string `json:"name"`
	} `json:"metadata"`
	Spec json.RawMessage `json:"spec"`
	hash string
}

func bundledDashboards() ([]bundled, error) {
	entries, err := dashboards.Files.ReadDir(".")
	if err != nil {
		return nil, err
	}
	var out []bundled
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := dashboards.Files.ReadFile(e.Name())
		if err != nil {
			return nil, err
		}
		d, err := parseBundled(e.Name(), b)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Metadata.Name < out[j].Metadata.Name })
	return out, nil
}

// parseBundled reads an embedded v2 dashboard resource and hashes its file.
func parseBundled(file string, b []byte) (bundled, error) {
	var d bundled
	if err := json.Unmarshal(b, &d); err != nil {
		return d, fmt.Errorf("%s: %w", file, err)
	}
	if d.Metadata.Name == "" || len(d.Spec) == 0 {
		return d, fmt.Errorf("%s: not a v2 dashboard resource", file)
	}
	d.hash = hashOf(b)
	return d, nil
}

// ensureFolder creates the app's folder unless it exists, and gives an existing one the current title (it was
// "Azure Health Models" before).
func ensureFolder(ctx context.Context, c *grafana.Client) error {
	var folder struct {
		Title string `json:"title"`
	}
	err := c.Do(ctx, http.MethodGet, "/api/folders/"+ids.FolderUID, nil, &folder)
	switch {
	case errors.Is(err, grafana.ErrNotFound):
		return c.Do(ctx, http.MethodPost, "/api/folders", map[string]string{"uid": ids.FolderUID, "title": ids.FolderTitle}, nil)
	case err != nil:
		return err
	case folder.Title != ids.FolderTitle:
		return c.Do(ctx, http.MethodPut, "/api/folders/"+ids.FolderUID, map[string]any{"title": ids.FolderTitle, "overwrite": true}, nil)
	}
	return nil
}

// retired are the UIDs of dashboards the app no longer ships: the app deletes a copy it installed (one its manager
// annotations name, so never a dashboard of someone else's with the same UID).
var retired = []string{"health-models-overview", "azxmod-health-model", "azxmod-health-entity", "azxmod-healthmodels-entity"}

// retiredFolderUID is the folder the app had before the one prefix. Its title is the same as the current folder's, so an
// upgraded Grafana would list two. RemoveRetiredFolder deletes it once nothing is in it: the dashboards, the library
// panels and the rules are moved or deleted by their own installs, so it is called after all of them. Grafana refuses to
// delete a folder that still has library panels or rules, and a search that lists anything keeps it (someone put their
// own there).
const retiredFolderUID = "azxmod-health-models"

// RemoveRetiredFolder says whether there is nothing left to try: the folder is gone, or has someone's content and stays.
// False (a failed search, Grafana refusing the delete) means call it again on the next sync.
func RemoveRetiredFolder(ctx context.Context, c *grafana.Client) bool {
	// A missing folder can't be deleted (Grafana answers 403 for it), so ask for it first
	switch err := c.Do(ctx, http.MethodGet, "/api/folders/"+retiredFolderUID, nil, nil); {
	case errors.Is(err, grafana.ErrNotFound):
		return true
	case err != nil:
		return false
	}
	var found []json.RawMessage
	switch err := c.Do(ctx, http.MethodGet, "/api/search?folderUIDs="+retiredFolderUID, nil, &found); {
	case errors.Is(err, grafana.ErrNotFound):
		return true
	case err != nil:
		return false
	case len(found) > 0:
		return true
	}
	err := c.Do(ctx, http.MethodDelete, "/api/folders/"+retiredFolderUID, nil, nil)
	return err == nil || errors.Is(err, grafana.ErrNotFound)
}

// removeRetired deletes the retired dashboards that this app installed.
func removeRetired(ctx context.Context, c *grafana.Client, collection string) error {
	for _, uid := range retired {
		var existing struct {
			Metadata struct {
				Annotations map[string]string `json:"annotations"`
			} `json:"metadata"`
		}
		err := c.Do(ctx, http.MethodGet, collection+"/"+uid, nil, &existing)
		switch {
		case errors.Is(err, grafana.ErrNotFound):
			continue
		case err != nil:
			return fmt.Errorf("%s: %w", uid, err)
		}
		a := existing.Metadata.Annotations
		if a[managerKindAnnotation] != managerKind || a[managerIDAnnotation] != ids.AppID {
			continue
		}
		if err := c.Do(ctx, http.MethodDelete, collection+"/"+uid, nil, nil); err != nil && !errors.Is(err, grafana.ErrNotFound) {
			return fmt.Errorf("%s: %w", uid, err)
		}
	}
	return nil
}

// Dashboards creates or updates the bundled dashboards in the app's folder, and deletes the retired ones.
func Dashboards(ctx context.Context, c *grafana.Client) ([]Dashboard, error) {
	list, err := bundledDashboards()
	if err != nil {
		return nil, err
	}
	if err := ensureFolder(ctx, c); err != nil {
		return nil, fmt.Errorf("folder: %w", err)
	}
	collection := "/apis/dashboard.grafana.app/v2/namespaces/" + namespace + "/dashboards"
	if err := removeRetired(ctx, c, collection); err != nil {
		return nil, fmt.Errorf("removing a retired dashboard: %w", err)
	}
	var done []Dashboard
	for _, d := range list {
		var spec struct {
			Title string `json:"title"`
		}
		_ = json.Unmarshal(d.Spec, &spec)
		res := Dashboard{UID: d.Metadata.Name, Title: spec.Title, URL: "/d/" + d.Metadata.Name}

		var existing map[string]any
		err := c.Do(ctx, http.MethodGet, collection+"/"+d.Metadata.Name, nil, &existing)
		switch {
		case errors.Is(err, grafana.ErrNotFound):
			body := map[string]any{"apiVersion": d.APIVersion, "kind": d.Kind, "spec": d.Spec,
				"metadata": map[string]any{"name": d.Metadata.Name,
					"annotations": map[string]string{folderAnnotation: ids.FolderUID, hashAnnotation: d.hash,
						managerKindAnnotation: managerKind, managerIDAnnotation: ids.AppID}}}
			if err := c.Do(ctx, http.MethodPost, collection, body, nil); err != nil {
				return done, fmt.Errorf("%s: %w", res.Title, err)
			}
			res.Action = "created"
		case err != nil:
			return done, fmt.Errorf("%s: %w", res.Title, err)
		default:
			meta, _ := existing["metadata"].(map[string]any)
			annotations, _ := meta["annotations"].(map[string]any)
			if annotations == nil {
				annotations = map[string]any{}
			}
			if annotations[hashAnnotation] == d.hash && annotations[folderAnnotation] == ids.FolderUID &&
				annotations[managerKindAnnotation] == managerKind && annotations[managerIDAnnotation] == ids.AppID {
				res.Action = "unchanged"
				break
			}
			annotations[hashAnnotation], annotations[folderAnnotation] = d.hash, ids.FolderUID
			annotations[managerKindAnnotation], annotations[managerIDAnnotation] = managerKind, ids.AppID
			meta["annotations"] = annotations
			body := map[string]any{"apiVersion": d.APIVersion, "kind": d.Kind, "metadata": meta, "spec": d.Spec}
			if err := c.Do(ctx, http.MethodPut, collection+"/"+d.Metadata.Name, body, nil); err != nil {
				return done, fmt.Errorf("%s: %w", res.Title, err)
			}
			res.Action = "updated"
		}
		done = append(done, res)
	}
	return done, nil
}
