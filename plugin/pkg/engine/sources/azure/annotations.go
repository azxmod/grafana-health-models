package azurehm

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/cloudhealth/armcloudhealth"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

const (
	// annotationsPageSize is the top of a getDataAnnotations page: the API's maximum, and its default.
	annotationsPageSize = 100
	// annotationsTTL is how long a whole read is reused in memory (the live edge; a day that has settled is in the settled store). Notes are added manually or by a pipeline, a few an hour at most,
	// while every open dashboard asks on each refresh (every minute) and a model-wide read is one call per entity:
	// 2 minutes keeps a new note from waiting long and makes viewers share the calls.
	annotationsTTL = 2 * time.Minute
	// annotationsMaxPages stops an entity's paging if the server keeps returning markers: past 50 pages (5000
	// notes) the rest of that entity's range is left out.
	annotationsMaxPages = 50
)

var _ healthmodels.Annotator = (*Service)(nil)

// annotationCache holds the notes read for a model (or one entity) and a range for annotationsTTL, and makes
// concurrent reads of the same key share one set of calls.
type annotationCache struct {
	ttlCache[[]healthmodels.Annotation]
	flight singleflight.Group
}

// Annotations reads the entities' data annotations (getDataAnnotations) in [from, to], oldest first: one entity's,
// or with entityName "" every entity's, 6 at a time. The range is within the last 30 days (the API refuses an older
// startAt) and its ends are rounded down to the minute, so dashboards refreshing every minute share one read; the
// result is reused for 2 minutes, and viewers asking at once share one set of calls. An annotation's time is when it
// was created; its details are the tags. An entity that is gone (404) while the model's entities are read is left
// out; for a named entity it's the error.
func (s *Service) Annotations(ctx context.Context, modelID, entityName string, from, to time.Time) ([]healthmodels.Annotation, error) {
	if err := ValidateModelID(modelID); err != nil {
		return nil, err
	}
	if entityName != "" {
		if err := ValidateName("entity", entityName); err != nil {
			return nil, err
		}
	}
	now := s.now()
	from, to = clampRange(from, to, now)
	from, to = from.Truncate(time.Minute), to.Truncate(time.Minute)
	if !from.Before(to) {
		return nil, nil
	}
	key := modelID + "|" + entityName + "|" + strconv.FormatInt(from.Unix(), 10) + "|" + strconv.FormatInt(to.Unix(), 10)
	if list, ok := s.annotations.get(key, now); ok {
		return list, nil
	}
	// The shared read outlives the first caller's request, which may be canceled while others wait for it
	v, err, _ := s.annotations.flight.Do(key, func() (any, error) {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		list, err := s.readAnnotations(rctx, modelID, entityName, from, to)
		if err == nil {
			s.annotations.put(key, list, now, annotationsTTL)
		}
		return list, err
	})
	if err != nil {
		return nil, err
	}
	return v.([]healthmodels.Annotation), nil
}

// readAnnotations makes the calls: for every entity of the model, or the named one.
func (s *Service) readAnnotations(ctx context.Context, modelID, entityName string, from, to time.Time) ([]healthmodels.Annotation, error) {
	type target struct{ name, title string }
	targets := []target{{name: entityName}}
	if entityName == "" {
		entities, err := s.Entities(ctx, modelID)
		if err != nil {
			return nil, err
		}
		targets = targets[:0]
		for _, e := range entities {
			targets = append(targets, target{e.Name, cmp.Or(e.Properties.DisplayName, e.Name)})
		}
	}
	results := make([][]healthmodels.Annotation, len(targets))
	// The first error (a 403, a 429 that ran out of retries) stops the rest
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(s.Concurrency)
	for i, t := range targets {
		g.Go(func() error {
			list, err := s.settledAnnotations(gctx, modelID, t.name, from, to)
			var armErr *azure.Error
			if err != nil && entityName == "" && errors.As(err, &armErr) && armErr.Status == http.StatusNotFound {
				return nil
			}
			for j := range list {
				list[j].Title = t.title
			}
			results[i] = list
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	var all []healthmodels.Annotation
	for _, list := range results {
		all = append(all, list...)
	}
	sort.SliceStable(all, func(a, b int) bool { return all[a].Time.Before(all[b].Time) })
	return all, nil
}

// annotationMaxRun is how many days one read of Azure covers at most (the API keeps 30).
const annotationMaxRun = 40

// annotationWindow is how long a stored window of an entity's annotations is: a day, aligned to the epoch.
const annotationWindow = 24 * time.Hour

// settledAnnotations is the entity's annotations in [from, to], oldest first: the days that have settled come from the
// plugin's settled store when it has them (a note's time is when it was created, so a settled day doesn't gain notes),
// the rest and the days it doesn't have from Azure.
func (s *Service) settledAnnotations(ctx context.Context, modelID, name string, from, to time.Time) ([]healthmodels.Annotation, error) {
	now := s.now()
	key := healthmodels.SettledKey{Source: sourceName, Model: modelID, Entity: name, Kind: healthmodels.SettledAnnotations}
	// The days the store doesn't have are read in one call (with the live edge), as the whole range was before the store;
	// the days are read whole, up to now, whatever `to` is, so a day stored is never one `to` cut
	read, _, err := healthmodels.ReadSettledRuns(ctx, s.settled, key, healthmodels.AlignedSlots(from, to, annotationWindow), now.Add(-s.Settle), 1, annotationMaxRun,
		func(ctx context.Context, run []healthmodels.Slot) ([][]healthmodels.Annotation, bool, error) {
			start, end := clampRange(run[0].Start, run[len(run)-1].End, now)
			out := make([][]healthmodels.Annotation, len(run))
			if !start.Before(end) {
				return out, false, nil
			}
			list, err := s.entityAnnotations(ctx, modelID, name, start, end)
			if err != nil {
				return nil, false, err
			}
			// A note belongs to the day it was created on (one on the boundary to the day it starts)
			for _, a := range list {
				for i, sl := range run {
					if !a.Time.Before(sl.Start) && a.Time.Before(sl.End) {
						out[i] = append(out[i], a)
						break
					}
				}
			}
			return out, true, nil
		})
	if err != nil {
		return nil, err
	}
	var out []healthmodels.Annotation
	for _, list := range read {
		for _, a := range list {
			if !a.Time.Before(from) && !a.Time.After(to) {
				out = append(out, a)
			}
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Time.Before(out[b].Time) })
	return out, nil
}

// entityAnnotations pages through one entity's annotations in [from, to], up to annotationsMaxPages pages.
func (s *Service) entityAnnotations(ctx context.Context, modelID, name string, from, to time.Time) ([]healthmodels.Annotation, error) {
	m, err := parseModelID(modelID)
	if err != nil {
		return nil, err
	}
	client, err := s.entityClient(m)
	if err != nil {
		return nil, err
	}
	top := int32(annotationsPageSize)
	// Like the history reads, the API rejects a marker together with startAt/endAt.
	req := armcloudhealth.GetDataAnnotationsRequest{StartAt: &from, EndAt: &to, Top: &top}
	var out []healthmodels.Annotation
	for page := 1; page <= annotationsMaxPages; page++ {
		resp, err := client.GetDataAnnotations(ctx, m.group, m.name, name, req, nil)
		if err != nil {
			return nil, azure.SDKError(err)
		}
		for _, a := range resp.Annotations {
			out = append(out, healthmodels.Annotation{Time: when(a.CreatedAt), Entity: name, Text: plain(a.Description), Tags: tags(a.AnnotationDetails)})
		}
		marker := plain(resp.NextMarker)
		if marker == "" {
			break
		}
		req = armcloudhealth.GetDataAnnotationsRequest{NextMarker: &marker}
	}
	return out, nil
}
