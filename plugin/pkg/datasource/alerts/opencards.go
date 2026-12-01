package alerts

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

// openCard is one open card as the app serves it (resource GET /open-cards, pkg/engine/notify enriched.go): the
// enriched alert's labels.
type openCard struct {
	Labels map[string]string `json:"labels"`
}

// openCards returns the app's open cards, one labeled frame each (value 1), for the enriched alerts' rule
// (pkg/features/install): the card's text and links are labels of the series, because that is what an alert rule's
// annotations can template. Source-neutral: the cards are the app's, whichever source raised them. They are the query's
// team's (its routed cards and its Following copies). A failed read fails the query: the rule keeps its last state on
// errors (KeepLast), so an unreachable app resolves nothing and posts nothing new.
func (d *Views) openCards(ctx context.Context, q core.Query, _ backend.DataQuery) (data.Frames, error) {
	if q.Team == "" {
		return data.Frames{}, nil // a rule without a team has no cards
	}
	base, token, err := d.Grafana.GrafanaAccess(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/plugins/"+appdata.AppID+"/resources/open-cards?team="+url.QueryEscape(q.Team), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := d.AppHTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("reading the plugin's open cards: %w", err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the plugin answered %s: %s", res.Status, strings.TrimSpace(string(b)))
	}
	var cards []openCard
	if err := json.Unmarshal(b, &cards); err != nil {
		return nil, fmt.Errorf("reading the plugin's open cards: %w", err)
	}
	return openCardFrames(cards), nil
}

// openCardFrames is a frame per card: its labels. Every one is stable for as long as the card's state is, because a
// changed label value is another alert.
func openCardFrames(cards []openCard) data.Frames {
	frames := data.Frames{}
	for _, c := range cards {
		f := data.NewFrame("", data.NewField("Card", data.Labels(c.Labels), []float64{1}))
		f.Meta = &data.FrameMeta{Type: data.FrameTypeNumericMulti, TypeVersion: data.FrameTypeVersion{0, 1}}
		frames = append(frames, f)
	}
	return frames
}
