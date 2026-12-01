package custom

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
)

// Stored is a model that is not in the folder: made through the API (docs/reference/custom-models-api.md) and kept in the
// plugin's database. Definition is the model as the YAML file's structure in JSON.
type Stored struct {
	Name string `json:"name"`
	// Rev is the revision of the stored document: a changed model has another one
	Rev        int64           `json:"rev"`
	Definition json.RawMessage `json:"definition"`
}

// StoredModels reads the stored models: the app from its state, the datasource from the app.
type StoredModels interface {
	StoredModels(ctx context.Context) ([]Stored, error)
}

// storedTimeout bounds one read of the stored models, which the source makes while its lock is held.
const storedTimeout = 5 * time.Second

// storedGrace is how long after the first try a source whose stored models are still unknown holds back the fired alerts
// (the alert rules keep their state on an error) before it serves the folder's alone, with the note on Diagnostics.
const storedGrace = 5 * time.Minute

// ErrStoredUnknown is the answer for a model that is not in the folder while the models made through the API have not been
// read yet: they are not known, which is not the same as there being none (an empty list would resolve their alerts). The
// folder's models are served meanwhile.
var ErrStoredUnknown = errors.New("the models made through the API are not known yet: the plugin has not answered")

// SetStored makes the source serve the stored models next to the folder's, read again with the folder (Rescan).
func (s *Source) SetStored(p StoredModels) {
	s.mu.Lock()
	s.stored, s.storedAt, s.storedKnown, s.storedList, s.checked = p, time.Time{}, false, nil, time.Time{}
	s.storedSince, s.storedWhy = time.Time{}, ""
	s.mu.Unlock()
}

// storedUnknown is whether there is a reader and it has not answered yet (s.mu held).
func (s *Source) storedUnknown() bool { return s.stored != nil && !s.storedKnown }

// Known is nil when the stored models are known (or there are none to read), else ErrStoredUnknown after trying to read.
func (s *Source) Known(ctx context.Context) error {
	s.lock(ctx)
	defer s.mu.Unlock()
	if s.storedUnknown() {
		return ErrStoredUnknown
	}
	return nil
}

// holdFired is the error that holds back the fired alerts: the stored models are unknown and the first try was less than
// storedGrace ago. One FiredAlerts call covers every model and answers a list or an error, so the folder's alerts can't
// be answered alone without making the unknown ones look resolved; the alert rules keep their state on an error. After the
// grace the folder's alerts are served, and Diagnostics says the others are not read yet.
func (s *Source) holdFired(ctx context.Context) error {
	s.lock(ctx)
	defer s.mu.Unlock()
	if s.storedUnknown() && s.now().Sub(s.storedSince) < storedGrace {
		return fmt.Errorf("%w (%s)", ErrStoredUnknown, s.storedWhy)
	}
	return nil
}

// HasFolder is whether a models folder is set.
func (s *Source) HasFolder() bool { return s.dir != "" }

// FolderFiles are the models the folder's files define, by name, each with its file (a copy). A file that did not load
// is not there.
func (s *Source) FolderFiles(ctx context.Context) map[string]string {
	s.lock(ctx)
	defer s.mu.Unlock()
	return maps.Clone(s.folder)
}

// FolderFile is the text of the file that defines the folder's model name; ok is false when no loaded file defines it.
func (s *Source) FolderFile(ctx context.Context, name string) (text []byte, ok bool, err error) {
	s.lock(ctx)
	rel, ok := s.folder[name]
	dir := s.dir
	s.mu.Unlock()
	if !ok {
		return nil, false, nil
	}
	text, err = os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	return text, err == nil, err
}

// lock brings the models up to date and returns with s.mu held: the stored models are read first, outside the lock (the
// datasource's read is an HTTP call), then the folder is looked at and everything merged.
func (s *Source) lock(ctx context.Context) {
	s.syncStored(ctx)
	s.mu.Lock()
	s.loadLocked()
}

// syncStored reads the stored models when Rescan has passed since the last try; one read at a time, the callers that wait
// for it use its result. A failed read keeps the last list and is logged once until a read works.
func (s *Source) syncStored(ctx context.Context) {
	if s.stored == nil || !s.storedDue() {
		return
	}
	s.fetchMu.Lock()
	defer s.fetchMu.Unlock()
	if !s.storedDue() {
		return
	}
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storedTimeout)
	defer cancel()
	list, err := s.stored.StoredModels(rctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.storedAt = s.now()
	if s.storedSince.IsZero() {
		s.storedSince = s.storedAt
	}
	if err != nil {
		s.storedWhy = err.Error()
		if !s.storedFailing {
			slog.Warn("Reading the custom health models made through the API failed; the last read is served", "error", err)
		}
		s.storedFailing = true
		return
	}
	if s.storedFailing {
		slog.Info("Reading the custom health models made through the API works again")
	}
	s.storedFailing, s.storedKnown = false, true
	list = slices.Clone(list)
	slices.SortFunc(list, func(a, b Stored) int { return strings.Compare(a.Name, b.Name) })
	s.storedList = list
}

func (s *Source) storedDue() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.storedAt.IsZero() || s.now().Sub(s.storedAt) >= s.Rescan
}

// StoredFile is the name a stored model's errors and its Model.File go by.
func StoredFile(name string) string { return "api/" + name }

// ParseStored validates a stored definition with the format's parser, as a file of its own: the JSON is indented
// first, so an error has a line.
func ParseStored(name string, definition []byte) (*format.Model, []format.Error) {
	var b bytes.Buffer
	if err := json.Indent(&b, definition, "", "  "); err != nil {
		return nil, []format.Error{{File: StoredFile(name), Msg: "invalid JSON: " + err.Error()}}
	}
	m, errs := format.Parse(StoredFile(name), b.Bytes())
	if len(errs) > 0 {
		return nil, errs
	}
	if m.Model.Name != name {
		return nil, []format.Error{{File: StoredFile(name), Path: "name", Msg: fmt.Sprintf("is %q, but the model is stored as %q", m.Model.Name, name)}}
	}
	m.API = true
	return m, nil
}

// loadStored adds the stored models to the loaded ones. A model whose name the folder defines is left out and is an
// invalid definition: the folder is provisioned and wins (errs: each definition's errors, for the log).
func (s *Source) loadStored(stored []Stored, defined map[string]string, errs map[string]string) {
	for _, st := range stored {
		rel := StoredFile(st.Name)
		var problems []string
		if file, dup := defined[st.Name]; dup {
			problems = []string{fmt.Sprintf("%s: name: the model %q is defined by the file %s, which wins; delete the model from the API or the file", rel, st.Name, file)}
		} else if m, perrs := ParseStored(st.Name, st.Definition); len(perrs) > 0 {
			for _, e := range perrs {
				problems = append(problems, e.Error())
			}
		} else {
			defined[st.Name] = rel
			s.byName[st.Name] = m
			s.names = append(s.names, st.Name)
		}
		if len(problems) > 0 {
			s.invalid = append(s.invalid, healthmodels.InvalidDefinition{Name: rel, Errors: problems})
			errs[rel] = strings.Join(problems, "\n")
		}
	}
	sort.Strings(s.names)
}
