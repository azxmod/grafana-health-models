package diagnostics

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
)

// slowReadsLine is how many failed reads (no answer, a throttle, a page's limit) and reads over ten seconds of a source in
// the last hour make a line; a read of one to ten seconds is slow, and not a fact for Diagnostics.
const slowReadsLine = 5

// readLines say when a source's reads were slow or failing in the last hour (the datasource's sourceReads query): "Azure
// reads were slow or failing N times in the last hour: <kind>, …", with the kinds that did, most first. Kinds name an
// operation (an API and its action), never a resource.
func (a *API) readLines(ctx context.Context) []diagLine {
	if a.Frames == nil {
		return nil
	}
	fs, err := a.Frames(ctx, "sourceReads")
	if err != nil {
		return nil
	}
	return readLinesOf(fs)
}

func readLinesOf(fs []frames.Frame) []diagLine {
	out := signInLines(fs)
	type trouble struct {
		kind string
		n    int
	}
	bySource := map[string][]trouble{}
	totals := map[string]int{}
	for _, f := range fs {
		if f.Name != "sourceReads" {
			continue
		}
		for i := range f.Cols["Kind"] {
			n := int(f.Number("Failed", i) + f.Number("Over", i))
			if n == 0 {
				continue
			}
			src := f.Str("Source", i)
			bySource[src] = append(bySource[src], trouble{f.Str("Kind", i), n})
			totals[src] += n
		}
	}
	for src, ts := range bySource {
		if totals[src] < slowReadsLine {
			continue
		}
		sort.Slice(ts, func(i, j int) bool { return ts[i].n > ts[j].n })
		kinds := make([]string, 0, len(ts))
		for _, t := range ts[:min(len(ts), 5)] {
			kinds = append(kinds, fmt.Sprintf("%s (%d)", t.kind, t.n))
		}
		out = append(out, diagLine{ID: "reads-" + strings.ToLower(src), Area: areaPlugin, Severity: sevWarning, Count: totals[src],
			What: fmt.Sprintf("%s reads were slow or failing %d times in the last hour: %s", shortSource(src), totals[src], strings.Join(kinds, ", "))})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// signInLines are the sources whose sign-in fails now (the sourceSignIn frame): "Azure sign-in is not available:
// <reason>", the same words the pages show where the source's data would be.
func signInLines(fs []frames.Frame) []diagLine {
	var out []diagLine
	for _, f := range fs {
		if f.Name != "sourceSignIn" {
			continue
		}
		for i := range f.Cols["Source"] {
			src := f.Str("Source", i)
			out = append(out, diagLine{ID: "signin-" + strings.ToLower(src), Area: areaPlugin, Severity: sevCritical, Count: 1,
				What: fmt.Sprintf("%s sign-in is not available: %s", shortSource(src), f.Str("Problem", i))})
		}
	}
	return out
}

// withoutSignInEchoes drops the lines that only repeat what a sign-in line says (a model list that can't be read, a
// model that can't be looked up: their text holds the line's own sentence, reason included): one cause, one line. A
// line with another reason, from another datasource whose sign-in fails differently, stays.
func withoutSignInEchoes(lines []diagLine) []diagLine {
	var said []string
	for _, l := range lines {
		if strings.HasPrefix(l.ID, "signin-") {
			said = append(said, l.What)
		}
	}
	if len(said) == 0 {
		return lines
	}
	return slices.DeleteFunc(lines, func(l diagLine) bool {
		return !strings.HasPrefix(l.ID, "signin-") && slices.ContainsFunc(said, func(w string) bool { return strings.Contains(l.What, w) })
	})
}

// shortSource is the source's name as the line says it ("Azure Monitor health models" is "Azure").
func shortSource(name string) string {
	if strings.HasPrefix(name, "Azure") {
		return "Azure"
	}
	return name
}
