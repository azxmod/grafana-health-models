package graphdraw

import (
	"bytes"
	"context"
	"flag"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
)

var update = flag.Bool("update", false, "write the golden images")

func ptr(v float64) *float64 { return &v }

// A stretch several links share looks like a single link: the stem under a parent, shared by its two links, has the
// color of the part of one link that only it has.
func TestSharedStretchLooksLikeOneLink(t *testing.T) {
	nodes := []graph.GraphNode{
		{ID: "r", Title: "Root", State: "Healthy"}, {ID: "a", Title: "A", State: "Healthy"}, {ID: "b", Title: "B", State: "Healthy"},
	}
	edges := []graph.GraphEdge{{Source: "r", Target: "a"}, {Source: "r", Target: "b"}}
	for _, theme := range []string{"dark", "light"} {
		data, err := Draw(context.Background(), nodes, edges, Options{Theme: theme})
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		lay := graphlayout.Graph([]graphlayout.Node{{ID: "r", Title: "Root", State: "Healthy"}, {ID: "a", Title: "A", State: "Healthy"},
			{ID: "b", Title: "B", State: "Healthy"}}, []graphlayout.Edge{{Source: "r", Target: "a"}, {Source: "r", Target: "b"}}, graphlayout.PanelOptions())
		fr := graphlayout.Fit(lay)
		cut := cropRect(fr, graphlayout.Box(lay, nil), lay, graphlayout.ImageOptions(), "")
		at := func(x, y float64) color.Color {
			return img.At(int(fr.OriginX+x*fr.Scale)-cut.Min.X, int(fr.OriginY+y*fr.Scale)-cut.Min.Y)
		}
		pts := lay.Edges[0].Points
		last := len(pts) - 1
		stem := at(pts[0][0], (pts[0][1]+pts[1][1])/2)
		own := at(pts[last][0], (pts[last][1]+pts[last-1][1])/2)
		if stem != own {
			t.Errorf("%s: the shared stem is %v, one link's own end %v", theme, stem, own)
		}
	}
}

// shop is a graph with everything a card shows: states, alert badges (active and resolved), failing signals, the
// objective met and missed, impact, maintenance, a left-out mark, a nested model's entity and a long root title.
func shop() ([]graph.GraphNode, []graph.GraphEdge) {
	nodes := []graph.GraphNode{
		{ID: "n0", Title: "Online shop with a long name", State: "Unhealthy", Alerts: 1, ActiveAlerts: 1},
		{ID: "n1", Title: "Checkout", State: "Unhealthy", Icon: "UserFlow", Objective: ptr(99.5), Achieved: ptr(8.027), Alerts: 2, ActiveAlerts: 1},
		{ID: "n2", Title: "Product search", State: "Degraded", Icon: "UserFlow", Objective: ptr(99), Achieved: ptr(100)},
		{ID: "n3", Title: "Sales reporting", State: "Healthy", Icon: "UserFlow", Subtitle: "Limited", Objective: ptr(95), Achieved: ptr(100), LeftOut: 600},
		{ID: "n4", Title: "Web frontend", State: "Healthy", ResourceType: "App Service", TypeIcon: "cloud", Maintenance: 1},
		{ID: "n5", Title: "Orders API", State: "Healthy", ResourceType: "App Service", TypeIcon: "cloud", Alerts: 3},
		{ID: "n6", Title: "Catalog API", State: "Unknown", ResourceType: "App Service", TypeIcon: "cloud", SignalError: "query failed"},
		{ID: "n7", Title: "Payments", State: "Unhealthy", Icon: "SystemComponent", NestedModel: "payments"},
		{ID: "n8", Title: "Payment gateway with a long name", State: "Unhealthy", Icon: "SystemComponent", Issues: "Error rate: 7 (> 5)\nLatency: 900 (> 500)", IssueState: "Unhealthy", Alerts: 1, ActiveAlerts: 1, Model: "payments"},
		{ID: "n9", Title: "Fraud check", State: "Healthy", Icon: "SystemComponent", Model: "payments"},
		{ID: "n10", Title: "Order queue", State: "Healthy", ResourceType: "Service Bus", TypeIcon: "envelope"},
		{ID: "n11", Title: "Storage account", State: "Healthy", ResourceType: "Storage account", TypeIcon: "database"},
		{ID: "n12", Title: "Cache", State: "Degraded", ResourceType: "Redis cache", TypeIcon: "bolt", Subtitle: "Suppressed", Issues: "Evictions: 3 (> 1)", IssueState: "Degraded"},
	}
	pairs := [][2]string{
		{"n0", "n1"}, {"n0", "n2"}, {"n0", "n3"}, {"n3", "n2"}, {"n1", "n4"}, {"n1", "n5"}, {"n1", "n7"}, {"n2", "n4"}, {"n2", "n6"},
		{"n3", "n11"}, {"n5", "n11"}, {"n5", "n10"}, {"n6", "n11"}, {"n6", "n12"}, {"n7", "n8"}, {"n7", "n9"},
	}
	var edges []graph.GraphEdge
	for _, p := range pairs {
		edges = append(edges, graph.GraphEdge{Source: p[0], Target: p[1]})
	}
	return nodes, edges
}

func TestGoldenImages(t *testing.T) {
	nodes, edges := shop()
	for _, tc := range []struct {
		file string
		o    Options
	}{
		{"shop-dark.png", Options{Theme: "dark"}},
		{"shop-light.png", Options{Theme: "light"}},
		{"shop-focus.png", Options{Theme: "dark", Focus: "n8"}},
	} {
		t.Run(tc.file, func(t *testing.T) {
			got, err := Draw(context.Background(), nodes, edges, tc.o)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join("testdata", tc.file)
			if *update {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (go test ./pkg/engine/notify/graphdraw -update writes the golden images)", err)
			}
			want, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			have, err := png.Decode(bytes.NewReader(got))
			if err != nil {
				t.Fatal(err)
			}
			if share := differing(want, have); share > 0.003 {
				t.Errorf("%.2f%% of the pixels differ from %s; if the drawing changed on purpose, run with -update and look at the image", share*100, path)
			}
		})
	}
}

// differing is the share of pixels that differ by more than a rounding of anti-aliasing (a channel by over 40); 1 for images of another size.
func differing(a, b image.Image) float64 {
	if a.Bounds() != b.Bounds() {
		return 1
	}
	r := a.Bounds()
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			ar, ag, ab, _ := a.At(x, y).RGBA()
			br, bg, bb, _ := b.At(x, y).RGBA()
			if absDiff(ar, br) > 40<<8 || absDiff(ag, bg) > 40<<8 || absDiff(ab, bb) > 40<<8 {
				n++
			}
		}
	}
	return float64(n) / float64(r.Dx()*r.Dy())
}

func absDiff(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}

func TestImageSizeFollowsTheGraphShape(t *testing.T) {
	nodes, edges := shop()
	b, err := Draw(context.Background(), nodes, edges, Options{})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width < minImageWidth || cfg.Width > 2000 || cfg.Height < minImageHeight || cfg.Height >= 1000 {
		t.Errorf("image %dx%d (%v); want %d to 2000 wide, cut to the graph (under 1000 high for this one)", cfg.Width, cfg.Height, err, minImageWidth)
	}
	if _, err := Draw(context.Background(), nil, nil, Options{}); err == nil {
		t.Error("an empty graph drew an image")
	}
}

func TestCardIcon(t *testing.T) {
	for _, tc := range []struct {
		typeIcon, kind string
		root           bool
		want           string
	}{
		{"database", "Resource", false, "database"},
		{"no-such-icon", "UserFlow", false, "user"},
		{"", "SystemComponent", false, "apps"},
		{"", "", false, "cube"},
		{"database", "Resource", true, "heart-rate"},
	} {
		if got := cardIcon(tc.typeIcon, tc.kind, tc.root); got != tc.want {
			t.Errorf("cardIcon(%q, %q, %v) = %s, want %s", tc.typeIcon, tc.kind, tc.root, got, tc.want)
		}
	}
}

// Every icon a catalog may name is one path we can draw; a Grafana upgrade that adds an icon of several shapes
// needs the drawing extended.
func TestEveryCatalogIconHasAPath(t *testing.T) {
	for _, name := range resourcetypes.Icons {
		if resourcetypes.IconPaths[name] == "" {
			t.Errorf("icon %s has no path: the images can't draw it", name)
		}
	}
}

// BenchmarkDraw is the time and memory of one image once the fonts are loaded (go test -bench Draw -benchmem).
func BenchmarkDraw(b *testing.B) {
	nodes, edges := shop()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := Draw(context.Background(), nodes, edges, Options{Theme: "dark"}); err != nil {
			b.Fatal(err)
		}
	}
}

func TestAnAbandonedDrawingDoesNotRun(t *testing.T) {
	nodes, edges := shop()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if b, err := Draw(ctx, nodes, edges, Options{}); err == nil || b != nil {
		t.Errorf("a drawing whose context ended drew %d bytes, error %v", len(b), err)
	}
}

func TestAchievedHasOneDecimalNeverRoundedUp(t *testing.T) {
	for _, tc := range []struct {
		v, objective float64
		want         string
	}{{97.69, 99.5, "97.6"}, {97.69, 99, "97.6"}, {99.9989, 99.999, "99.998"}, {99.94, 99.95, "99.94"}, {100, 99.5, "100"}, {8.027, 99, "8"}} {
		if got := achievedPct(tc.v, tc.objective); got != tc.want {
			t.Errorf("achievedPct(%v, %v) = %s, want %s", tc.v, tc.objective, got, tc.want)
		}
	}
}

func TestObjectiveShowsAsSet(t *testing.T) {
	for v, want := range map[float64]string{99.999: "99.999", 99.5: "99.5", 99: "99", 99.95: "99.95"} {
		if got := objectivePct(v); got != want {
			t.Errorf("objectivePct(%v) = %s, want %s", v, got, want)
		}
	}
}

// A character the font lacks is drawn as "?", never left out.
func TestCharactersTheFontLacksAreQuestionMarks(t *testing.T) {
	if err := loadFonts(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ in, want string }{
		{"Checkout", "Checkout"},
		{"Платёжный шлюз Σύστημα", "Платёжный шлюз Σύστημα"}, // Cyrillic and Greek are in Inter
		{"支付 gateway", "?? gateway"},
		{"Cart 🛒", "Cart ?"},
	} {
		if got := drawable(tc.in, medium); got != tc.want {
			t.Errorf("drawable(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if a, b := width("支付", 13, medium), width("??", 13, medium); a != b {
		t.Errorf("a Chinese word is %v wide, the question marks that stand for it %v", a, b)
	}
	nodes, edges := shop()
	nodes[1].Title = "שלום 支付"
	if _, err := Draw(context.Background(), nodes, edges, Options{}); err != nil {
		t.Fatal(err)
	}
}
