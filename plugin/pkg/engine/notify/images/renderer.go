package images

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graphdraw"
	"github.com/azxmod/grafana-health-models/pkg/engine/rendering"
)

// Renderer draws a card's images: the model's graph focused on the alerted entity, in the Image theme setting's
// theme or in both, and the graphs of the nested models, drawn by the app itself (graphdraw) from the graph it reads
// through the datasource. It uploads them (Images) or hands the PNG to the channel that attaches it. The zero Renderer
// draws nothing.
type Renderer struct {
	// Graphs reads the models' graphs (in the plugin: the datasource through the app's service account); nil: no images
	Graphs graph.Querier
	// Images is where the images are uploaded; nil: no storage account (an email-only card attaches the PNG)
	Images Uploader
	// Theme is the Image theme setting (rendering.Themes); "" is dark
	Theme string
	// NoImages is the Image rendering setting off: no images
	NoImages bool
	// Draw draws a graph; nil: graphdraw.Draw (a test's fake sets it)
	Draw DrawFunc
	// Attaches says whether a channel attaches the image from memory, so a storage account isn't needed to draw it
	// (a team has an email address); nil: no
	Attaches func() bool
	// Embeds says whether a Teams card embeds the image (the Teams images setting isn't Linked): the drawn PNGs are kept as
	// card.GraphImage.DarkPNG and LightPNG, with or without a storage account; nil: no
	Embeds func() bool
	// Blobs keeps the drawn PNGs a card's record refers to by id (Store, Restore); nil: none are kept
	Blobs Blobs
	// Uploads says whether a destination shows the storage link (a Linked setting, a Workflow link) so the images are
	// uploaded; nil: they are. The enriched alert's stable image is uploaded either way.
	Uploads func() bool
	// Tenant is the text the caption says of a model's tenant, looked up at each drawing; nil or "": none
	Tenant func(modelID string) string
}

// caption is the text at the image's top left: the model's name and, when the models have two or more tenants, its tenant.
func (r *Renderer) caption(model, modelID string) string {
	tenant := ""
	if r.Tenant != nil {
		tenant = r.Tenant(modelID)
	}
	return graphdraw.Caption(model, tenant)
}

// Stable is where the graph image's second copy goes (GraphImage): the enriched alert's, under a name that stays
// the same however often the card is drawn again (card.StableImageName); zero: none.
type Stable struct {
	Name    string
	Expires time.Time
}

// Reuse gives the images an open card already shows, drawn from the same graph (key); false: there are none.
type Reuse func(key string) (card.GraphImage, bool)

// DrawFunc draws a graph as PNG bytes; it gives up when ctx ends.
type DrawFunc func(ctx context.Context, nodes []graph.GraphNode, edges []graph.GraphEdge, o graphdraw.Options) ([]byte, error)

// drawNow is graphdraw.Draw as a DrawFunc: the drawing runs on its own goroutine; one that waits for its turn when the
// context ends doesn't start.
func drawNow(ctx context.Context, nodes []graph.GraphNode, edges []graph.GraphEdge, o graphdraw.Options) ([]byte, error) {
	type result struct {
		png []byte
		err error
	}
	done := make(chan result, 1)
	go func() {
		png, err := graphdraw.Draw(ctx, nodes, edges, o)
		done <- result{png, err}
	}()
	select {
	case res := <-done:
		return res.png, res.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (r *Renderer) attaches() bool { return r.Attaches != nil && r.Attaches() }

func (r *Renderer) embeds() bool { return r.Embeds != nil && r.Embeds() }

// Embeding is whether the images carry the copy a Teams card embeds (Embeds says so now).
func (r *Renderer) Embeding() bool { return r.embeds() }

func (r *Renderer) uploads() bool { return r.Uploads == nil || r.Uploads() }

// keeps is whether a image is worth drawing without a storage account: a channel attaches or embeds it.
func (r *Renderer) keeps() bool { return r.attaches() || r.embeds() }

// Renders is whether a notification gets graph images: the Image rendering setting on, the service account and the
// storage account there, and a model to draw.
func (r *Renderer) Renders(p card.Payload) bool {
	a, _ := p.Lead()
	return !r.NoImages && r.Graphs != nil && (r.Images != nil || r.keeps()) && a.Labels["model_id"] != "" &&
		a.Labels["alertname"] != "DatasourceError"
}

// Of draws the card's image: the model's graph focused on the lead alert's entity, with the nested models opened
// along its failing path (graph.Failing), and reads the cause line from the same graph; with draw false only the
// cause. path is the failing ends below the entity and the states of everything below it, for the card's thread;
// nil when it couldn't be read. stable is the card's stable copy (the enriched alert's); reuse gives the images of
// an open card drawn from the same graph (key), when there is one.
func (r *Renderer) Of(ctx context.Context, p card.Payload, draw bool, stable Stable, reuse Reuse) (card.GraphImage, *card.Path) {
	a, _ := p.Lead()
	modelID, entity := a.Labels["model_id"], a.Labels["entity"]
	if modelID == "" || a.Labels["alertname"] == "DatasourceError" || r.Graphs == nil {
		return card.GraphImage{}, nil
	}
	_, firing := p.Lead()
	var nodes []graph.GraphNode
	var edges []graph.GraphEdge
	var ferr error
	if draw {
		// Over the range the image shows; a firing alert's image reads the states from the source now
		nodes, edges, ferr = graph.ReadImage(ctx, r.Graphs, modelID, entity, firing)
		if firing {
			// The image shows the entity as the alert says, whatever the read says about it by now
			nodes = graph.AlignEntity(nodes, entity, a.Labels["state"])
		}
	} else {
		nodes, edges, ferr = graph.ReadFailing(ctx, r.Graphs, modelID, entity)
	}
	var path *card.Path
	if ferr != nil {
		slog.Warn("Reading the failing path failed", "error", ferr)
	}
	failing := graph.Failing(nodes, edges, entity)
	view := false
	if draw && ferr == nil {
		nodes, edges, view = graph.EntityView(nodes, edges, entity)
	}
	if ferr == nil {
		path = &failing.Path
	}
	if !draw {
		return card.GraphImage{Cause: failing.Cause}, path
	}
	key := ""
	if ferr == nil {
		own, ownEdges, _ := graph.ModelGraph(r.Graphs)(ctx, modelID)
		key = graphKey(rendering.NormalizeTheme(r.Theme), modelID, entity, r.caption(a.Labels["model"], modelID), own, ownEdges, rows{nodes: nodes, edges: edges})
		if img, ok := reuse(key); ok {
			rendering.CountReused()
			slog.Info("Images reused: the graph hasn't changed", "model", modelID, "entity", entity)
			img.Cause = failing.Cause
			return img, path
		}
	}
	g := rows{nodes: nodes, edges: edges, view: view}
	if ferr != nil { // the model's own graph, without the nested ones
		g = r.ownGraph(ctx, modelID, firing)
	}
	img := r.graphImage(ctx, a.Labels["model"], modelID, entity, stable, g)
	img.Cause = failing.Cause
	if img.Problem == "" {
		img.Key = key // a failed drawing is done again by the next notification
	}
	return img, path
}

// Image is the card's image drawn again (Of's, without reusing), with the cause line. state is the state the alert
// says for entity when the card is still firing ("": it is not): the read is then fresh and the entity is drawn in it.
func (r *Renderer) Image(ctx context.Context, model, modelID, entity, state string, stable Stable) card.GraphImage {
	if r.NoImages || r.Graphs == nil || (r.Images == nil && !r.attaches()) {
		return card.GraphImage{}
	}
	var failing graph.FailingPath
	var g rows
	if nodes, edges, err := graph.ReadImage(ctx, r.Graphs, modelID, entity, state != ""); err == nil {
		nodes = graph.AlignEntity(nodes, entity, state)
		failing = graph.Failing(nodes, edges, entity)
		nodes, edges, view := graph.EntityView(nodes, edges, entity)
		g = rows{nodes: nodes, edges: edges, view: view}
	} else {
		g = r.ownGraph(ctx, modelID, state != "")
	}
	img := r.graphImage(ctx, model, modelID, entity, stable, g)
	img.Cause = failing.Cause
	return img
}

// rows is a graph's nodes and edges.
type rows struct {
	nodes []graph.GraphNode
	edges []graph.GraphEdge
	// view: the graph is an entity's view (graph.EntityView), every card of it lit
	view bool
}

// ownGraph is the model's own graph, without the nested models, over the range the image shows; empty when it can't be read.
func (r *Renderer) ownGraph(ctx context.Context, modelID string, fresh bool) rows {
	nodes, edges, err := graph.ReadOwnImage(ctx, r.Graphs, modelID, fresh)
	if err != nil {
		slog.Warn("Reading the graph failed", "model", modelID, "error", err)
	}
	return rows{nodes: nodes, edges: edges}
}

// graphKey is what the card's image shows: the model's entities with their titles, states, alert badges, failing
// signals and objective figures, its edges and the expanded
// graph along the failing path (with the cause it gives), focused on entity, the caption (a renamed tenant draws again) and the image theme setting (a change
// draws again). Two notifications with the same key get the same image.
func graphKey(theme, modelID, entity, caption string, nodes []graph.GraphNode, edges []graph.GraphEdge, expanded rows) string {
	var lines []string
	for _, n := range nodes {
		lines = append(lines, "n|"+n.ID+"|"+n.Title+"|"+n.State+"|"+n.IssueState+"|"+n.NestedModel+"|"+n.Drawn)
	}
	for _, e := range edges {
		lines = append(lines, "e|"+e.Source+"|"+e.Target)
	}
	for _, n := range expanded.nodes { // the nested models' entities as the image draws them
		lines = append(lines, "x|"+n.ID+"|"+n.Title+"|"+n.State+"|"+n.IssueState+"|"+n.Model+"|"+n.Description+"|"+n.Drawn)
	}
	for _, e := range expanded.edges {
		lines = append(lines, "y|"+e.Source+"|"+e.Target)
	}
	slices.Sort(lines)
	sum := sha256.Sum256([]byte("v" + strconv.Itoa(graphdraw.Version) + "|" + theme + "|" + modelID + "|" + entity + "|" + caption + "\n" + strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:12])
}

// graphBudget is how long one graph's images may take, the uploads included.
const graphBudget = 2 * time.Minute

// graphImage draws g in each theme and uploads the images.
func (r *Renderer) graphImage(ctx context.Context, model, modelID, entity string, stable Stable, g rows) card.GraphImage {
	if r.NoImages || r.Graphs == nil || (r.Images == nil && !r.keeps()) {
		return card.GraphImage{}
	}
	if len(g.nodes) == 0 {
		return card.GraphImage{Problem: "the graph couldn't be read"}
	}
	ctx, cancel := context.WithTimeout(ctx, graphBudget)
	defer cancel()
	now := time.Now()
	themes := rendering.Themes(r.Theme)
	stableTheme := themes[len(themes)-1] // light with both
	draw := r.Draw
	if draw == nil {
		draw = drawNow
	}
	var stableURL string // written by the stable theme's goroutine only
	var pngsMu sync.Mutex
	pngs := map[string][]byte{} // the images by theme, for the channels that attach them
	// one draws and uploads one theme; problem says why it couldn't, in words for the card
	one := func(theme string) (u, problem string) {
		started := time.Now()
		png, err := draw(ctx, g.nodes, g.edges, graphdraw.Options{Theme: theme, Focus: entity, View: g.view, Caption: r.caption(model, modelID)})
		took := time.Since(started)
		if err != nil {
			slog.Warn("Drawing the alert image failed", "theme", theme, "error", err)
			rendering.RecordImage(ctx, modelID, entity, theme, took, 0, fmt.Errorf("drawing: %w", err))
			return "", "drawing the graph failed" + timedOut(ctx)
		}
		pngsMu.Lock()
		pngs[theme] = png
		pngsMu.Unlock()
		wantLink := r.Images != nil && r.uploads()
		wantStable := r.Images != nil && theme == stableTheme && stable.Name != ""
		if wantLink {
			u, err = r.Images.Upload(ctx, blobName(model, entity, theme, now), png, time.Time{})
			if err != nil {
				slog.Warn("Uploading the alert image failed", "theme", theme, "error", err)
				rendering.RecordImage(ctx, modelID, entity, theme, took, len(png), fmt.Errorf("uploading: %w", err))
				return "", "the upload to storage failed" + timedOut(ctx)
			}
		}
		if wantStable {
			// Overwritten on every redraw, with an expiry from the alert's start: the same link each time
			var serr error
			if stableURL, serr = r.Images.Upload(ctx, stable.Name, png, stable.Expires); serr != nil {
				slog.Warn("Uploading the enriched alert's image failed", "error", serr)
			}
		}
		rendering.RecordImage(ctx, modelID, entity, theme, took, len(png), nil)
		return u, ""
	}
	var img card.GraphImage
	problems := make([]string, len(themes))
	var wg sync.WaitGroup
	for i, theme := range themes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var u string
			u, problems[i] = one(theme)
			if theme == rendering.ThemeDark {
				img.Dark = u
			} else {
				img.Light = u
			}
		}()
	}
	wg.Wait()
	img.Stable = stableURL
	if r.embeds() {
		img.DarkPNG, img.LightPNG = string(pngs[rendering.ThemeDark]), string(pngs[rendering.ThemeLight])
	}
	// The timeline's image of this moment: the first theme's
	if img.MomentPNG = string(pngs[themes[0]]); img.MomentPNG == "" {
		img.MomentPNG = string(pngs[themes[len(themes)-1]])
	}
	if img.PNG = string(pngs[rendering.ThemeLight]); img.PNG == "" {
		img.PNG = string(pngs[rendering.ThemeDark])
	}
	// Without a link a card that shows links has no graph: it says why (LinkProblem, and Problem when nothing is kept for
	// a card to show). An email attaches the PNG and a Teams card that embeds it shows it, so they ignore both.
	if img.Dark == "" && img.Light == "" {
		problem := cmp.Or(problems...)
		if len(pngs) > 0 {
			img.LinkProblem = problem
			if problem == "" && r.Images == nil {
				img.LinkProblem = card.NoStorage
			}
		}
		if problem != "" && (len(pngs) == 0 || !r.embeds()) {
			img.Problem = problem
		}
	}
	return img
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// blobName is <date>/<model>-<entity>-<time>-<theme>.png, with anything but letters, digits, '.', '_' and '-'
// replaced.
func blobName(model, entity, theme string, at time.Time) string {
	at = at.UTC()
	clean := func(s string) string { return strings.Trim(unsafeName.ReplaceAllString(s, "-"), "-") }
	return fmt.Sprintf("%s/%s-%s-%s-%s.png", at.Format("2006-01-02"), clean(model), clean(entity), at.Format("150405.000"), theme)
}

// timedOut adds " (timeout)" when the context's deadline passed.
func timedOut(ctx context.Context) string {
	if ctx.Err() == context.DeadlineExceeded {
		return " (timeout)"
	}
	return ""
}
