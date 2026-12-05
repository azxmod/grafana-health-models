package custom

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
)

func (s *Source) load() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
}

// loadLocked looks at the directory (and merges the stored models last read, stored.go) when Rescan has passed and reads every file again when any changed.
func (s *Source) loadLocked() {
	now := s.now()
	if !s.checked.IsZero() && now.Sub(s.checked) < s.Rescan {
		return
	}
	s.checked = now
	var files []string
	var stamp string
	var err error
	if s.dir != "" {
		files, stamp, err = s.list()
	}
	stored := s.storedList
	for _, st := range stored {
		stamp += fmt.Sprintf("\napi|%s|%d", st.Name, st.Rev)
	}
	if err != nil {
		if s.dirErr == nil || s.dirErr.Error() != err.Error() {
			slog.Error("Reading the custom health models failed", "error", err)
		}
		s.dirErr, s.stamp, s.byName, s.names, s.invalid = err, "", nil, nil, nil
		return
	}
	s.dirErr = nil
	if stamp == s.stamp && s.byName != nil {
		return
	}
	s.stamp = stamp
	s.byName, s.names, s.invalid = map[string]*format.Model{}, nil, nil
	defined := map[string]string{} // model name → file
	errs := map[string]string{}
	for _, rel := range files {
		var problems []string
		data, err := os.ReadFile(filepath.Join(s.dir, rel))
		if err != nil {
			problems = []string{rel + ": " + err.Error()}
		} else if m, perrs := format.Parse(rel, data); len(perrs) > 0 {
			for _, e := range perrs {
				problems = append(problems, e.Error())
			}
		} else if other, dup := defined[m.Model.Name]; dup {
			problems = []string{fmt.Sprintf("%s: name: the model %q is already defined in %s", rel, m.Model.Name, other)}
		} else {
			defined[m.Model.Name] = rel
			s.byName[m.Model.Name] = m
			s.names = append(s.names, m.Model.Name)
		}
		if len(problems) > 0 {
			s.invalid = append(s.invalid, healthmodels.InvalidDefinition{Name: rel, Errors: problems})
			errs[rel] = strings.Join(problems, "\n")
		}
	}
	s.folder = maps.Clone(defined)
	s.loadStored(stored, defined, errs)
	// Models that nest each other are refused, every one of the ring
	var loaded []*format.Model
	for _, m := range s.byName {
		loaded = append(loaded, m)
	}
	rings := format.NestingCycles(loaded)
	for _, name := range slices.Sorted(maps.Keys(rings)) {
		ring := rings[name]
		rel := s.byName[name].File
		problems := []string{fmt.Sprintf("%s: entities: the models nest each other in a ring (%s)", rel, ring)}
		s.invalid = append(s.invalid, healthmodels.InvalidDefinition{Name: rel, Errors: problems})
		errs[rel] = strings.Join(problems, "\n")
		delete(s.byName, name)
		s.names = slices.DeleteFunc(s.names, func(n string) bool { return n == name })
	}
	sort.Strings(s.names)
	// Log what changed: new errors once, and fixed files
	for rel, text := range errs {
		if s.logged[rel] != text {
			slog.Warn("Custom health model file is invalid and left out", "file", rel, "errors", text)
		}
	}
	for rel := range s.logged {
		if _, still := errs[rel]; !still {
			slog.Info("Custom health model file is valid again or gone", "file", rel)
		}
	}
	s.logged = errs
	slog.Info("Custom health models loaded", "dir", s.dir, "models", len(s.names), "invalid", len(s.invalid))
}

// list is the model files (paths relative to the directory, sorted) and a stamp that changes with any of them.
// Symbolic links are followed for the directory itself and for files (a Kubernetes ConfigMap mounts each file as a
// link into a hidden, atomically swapped directory, so the stamp is the target's), not for subdirectories. A link
// to nothing is listed, so reading it reports the error.
func (s *Source) list() ([]string, string, error) {
	root, err := filepath.EvalSymlinks(s.dir)
	if err != nil {
		return nil, "", fmt.Errorf("custom health models directory: %w", err)
	}
	var files, stamp []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(d.Name(), ".") && path != root {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if d.IsDir() || (ext != ".yaml" && ext != ".yml") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		files = append(files, filepath.ToSlash(rel))
		if info, err := os.Stat(path); err == nil {
			stamp = append(stamp, fmt.Sprintf("%s|%d|%d", rel, info.Size(), info.ModTime().UnixNano()))
		} else {
			stamp = append(stamp, rel+"|"+err.Error())
		}
		return nil
	})
	if err != nil {
		return nil, "", fmt.Errorf("custom health models directory: %w", err)
	}
	return files, strings.Join(stamp, "\n"), nil
}

// Loaded is every model that loaded, by name (the evaluator's list). The models are shared: don't change them.
func (s *Source) Loaded(ctx context.Context) []*format.Model {
	s.lock(ctx)
	defer s.mu.Unlock()
	out := make([]*format.Model, 0, len(s.names))
	for _, n := range s.names {
		out = append(out, s.byName[n])
	}
	return out
}
