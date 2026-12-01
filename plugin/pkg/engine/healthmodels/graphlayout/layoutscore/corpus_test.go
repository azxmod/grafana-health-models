package layoutscore

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const corpusDir = "../testdata/corpus"

func round3(f float64) float64 { return math.Round(f*1000) / 1000 }

// rounded is a score as the baseline file keeps it: numbers to three places, no problem spots.
func rounded(s Score) Score {
	s.Problems = nil
	for _, f := range []*float64{&s.MinClearance, &s.BendsAvg, &s.JogMax, &s.LinkLength, &s.Scale, &s.Total} {
		*f = round3(*f)
	}
	for _, z := range []*Size{&s.With, &s.Without} {
		sc := map[string]float64{}
		for k, v := range z.Scales {
			sc[k] = round3(v)
		}
		*z = Size{Width: round3(z.Width), Height: round3(z.Height), Scales: sc}
	}
	return s
}

// hard are the metrics a change must not make worse, on any drawing.
var hard = []struct {
	name string
	of   func(Score) int
}{
	{"throughCard", func(s Score) int { return s.ThroughCard }},
	{"outlineBroken", func(s Score) int { return s.OutlineBroken }},
	{"siblingOverlaps", func(s Score) int { return s.SiblingOverlap }},
	{"notNested", func(s Score) int { return s.NotNested }},
	{"cardsOffGroup", func(s Score) int { return s.CardsOffGroup }},
	{"crossings", func(s Score) int { return s.Crossings }},
}

// TestCorpus lays out every shape of the corpus, scores it, prints the table (worst first, go test -run Corpus -v) and fails
// when a hard metric is worse than the baseline's. UPDATE_LAYOUT_BASELINE=1 writes the baseline again, for a change that
// moves the layout on purpose (the diff of baseline.json shows what each shape gained or lost).
func TestCorpus(t *testing.T) {
	fixtures, err := Load(corpusDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(fixtures) == 0 {
		t.Fatal("no fixtures in " + corpusDir)
	}
	scores := map[string]Score{}
	type drawing struct {
		s Score
		l Laid
	}
	drawings := map[string]drawing{}
	var names []string
	for _, f := range fixtures {
		for _, p := range Profiles(f) {
			s, l, err := Measure(p)
			if err != nil {
				t.Fatal(err)
			}
			scores[p.Name] = rounded(s)
			drawings[p.Name] = drawing{s, l}
			names = append(names, p.Name)
		}
	}
	slices.SortStableFunc(names, func(a, b string) int {
		switch {
		case scores[a].Total > scores[b].Total:
			return -1
		case scores[a].Total < scores[b].Total:
			return 1
		}
		return strings.Compare(a, b)
	})
	t.Log("\n" + table(names, scores))

	if dir := os.Getenv("LAYOUT_GALLERY_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for n, d := range drawings {
			if err := os.WriteFile(filepath.Join(dir, n+".svg"), []byte(SVG(d.s, d.l)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}

	path := filepath.Join(corpusDir, BaselineFile)
	if os.Getenv("UPDATE_LAYOUT_BASELINE") != "" {
		out, err := json.MarshalIndent(scores, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(out, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no baseline (UPDATE_LAYOUT_BASELINE=1 go test writes it): %v", err)
	}
	var base map[string]Score
	if err := json.Unmarshal(raw, &base); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		b, ok := base[n]
		if !ok {
			t.Errorf("%s has no baseline (UPDATE_LAYOUT_BASELINE=1 go test writes it)", n)
			continue
		}
		for _, h := range hard {
			if now, was := h.of(scores[n]), h.of(b); now > was {
				t.Errorf("%s: %s is %d, the baseline has %d", n, h.name, now, was)
			} else if now < was {
				t.Logf("%s: %s is %d, better than the baseline's %d (update the baseline)", n, h.name, now, was)
			}
		}
	}
	for n := range base {
		if _, ok := scores[n]; !ok {
			t.Errorf("the baseline has %s, the corpus doesn't (UPDATE_LAYOUT_BASELINE=1 go test writes it)", n)
		}
	}
}

// table is the readable table of the scores, in the order given.
func table(names []string, scores map[string]Score) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-10s %5s %5s %6s %5s %5s | %5s %5s %5s %5s | %5s %5s %5s %5s %5s %5s %7s %6s\n", "drawing", "cards", "links", "total",
		"cross", "thruC", "broke", "sibl", "nest", "off", "near", "paral", "colin", "bends", "jog", "misp", "scale", "length")
	for _, n := range names {
		s := scores[n]
		fmt.Fprintf(&b, "%-10s %5d %5d %6.1f %5d %5d | %5d %5d %5d %5d | %5d %5d %5d %5.1f %5.0f %5d %7.2f %6.0f\n", n, s.Cards, s.Links, s.Total,
			s.Crossings, s.ThroughCard, s.OutlineBroken, s.SiblingOverlap, s.NotNested, s.CardsOffGroup, s.NearCard, s.ParallelRuns, s.Collinear,
			s.BendsAvg, s.JogMax, s.Misplaced, s.Scale, s.LinkLength)
	}
	return b.String()
}
