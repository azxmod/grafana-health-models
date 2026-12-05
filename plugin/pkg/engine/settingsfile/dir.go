package settingsfile

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Loaded is what a folder of settings files declares now.
type Loaded struct {
	// Stamp changes when a file is added, changed or removed
	Stamp   string
	Entries Entries
	// Errors are the problems of the files that did not read or validate (those files declare nothing), and of
	// entries declared twice
	Errors []Error
}

// ReadDir reads every *.yaml and *.yml file of dir (not its subfolders; hidden files are skipped), in name order. A file
// that doesn't parse or validate contributes nothing and has its errors in Errors. An error is returned when the folder
// can't be read.
func ReadDir(dir string) (Loaded, error) {
	list, err := os.ReadDir(dir)
	if err != nil {
		return Loaded{}, err
	}
	var out Loaded
	var stamp strings.Builder
	var all Entries
	for _, e := range list {
		name := e.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if e.IsDir() || strings.HasPrefix(name, ".") || (ext != ".yaml" && ext != ".yml") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			out.Errors = append(out.Errors, Error{File: name, Msg: err.Error()})
			continue
		}
		fmt.Fprintf(&stamp, "%s:%d:%d;", name, info.Size(), info.ModTime().UnixNano())
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			out.Errors = append(out.Errors, Error{File: name, Msg: err.Error()})
			continue
		}
		entries, errs := Parse(name, data)
		out.Errors = append(out.Errors, errs...)
		all.Teams = append(all.Teams, entries.Teams...)
		all.Models = append(all.Models, entries.Models...)
	}
	out.Stamp = stamp.String()
	out.Entries, out.Errors = withoutDuplicates(all, out.Errors)
	return out, nil
}

// withoutDuplicates leaves out the entries that name what another entry names, every one of them: a team declared
// twice, a model declared twice with the same name and the same narrowing, a pattern twice.
func withoutDuplicates(in Entries, errs []Error) (Entries, []Error) {
	var out Entries
	teams := map[string][]Where{}
	for _, t := range in.Teams {
		k := strings.ToLower(strings.TrimSpace(t.Entry.Name))
		teams[k] = append(teams[k], t.At)
	}
	models := map[string][]Where{}
	for _, m := range in.Models {
		k := modelKey(m.Entry)
		models[k] = append(models[k], m.At)
	}
	dup := func(at Where, what string, where []Where) {
		var others []string
		for _, w := range where {
			if w != at {
				others = append(others, w.String())
			}
		}
		errs = append(errs, Error{at.File, at.Line, fmt.Sprintf("%s is declared more than once (also at %s); none of them is applied", what, strings.Join(others, ", "))})
	}
	for _, t := range in.Teams {
		k := strings.ToLower(strings.TrimSpace(t.Entry.Name))
		if len(teams[k]) > 1 {
			dup(t.At, fmt.Sprintf("team %q", t.Entry.Name), teams[k])
			continue
		}
		out.Teams = append(out.Teams, t)
	}
	for _, m := range in.Models {
		if k := modelKey(m.Entry); len(models[k]) > 1 {
			dup(m.At, fmt.Sprintf("model %q", m.Entry.Label()), models[k])
			continue
		}
		out.Models = append(out.Models, m)
	}
	slices.SortStableFunc(errs, func(a, b Error) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	return out, errs
}

// modelKey tells entries apart: the name or pattern with the narrowing, ignoring case.
func modelKey(m ModelEntry) string {
	kind := "name"
	if m.Match != "" {
		kind = "match"
	}
	return strings.ToLower(strings.Join([]string{kind, m.Label(), m.Tenant, m.Subscription, m.ResourceGroup, m.Source}, "\x00"))
}
