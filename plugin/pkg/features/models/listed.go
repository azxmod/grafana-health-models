package models

import (
	"context"
	"errors"

	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
)

// ErrUnlisted is a model ID that no source lists.
var ErrUnlisted = errors.New("no source lists this model")

// listed is the model's ID as the datasource's model list has it (the casing the sources use), or an error when
// it isn't listed. Taking a model creates its entry in the operations, so an ID that only the caller made up must not
// get that far. A list that can't be read is an error too: nothing is taken on a guess.
func (a *API) listed(ctx context.Context, id string) (string, error) {
	if a.Listed != nil {
		return a.Listed(ctx, id)
	}
	if a.Lists == nil {
		return "", errors.New("the plugin has no Grafana access (service account) to read the model list")
	}
	frames, err := a.Lists.ModelLists(ctx, map[string]any{"queryType": "modelList"})
	if err != nil {
		return "", errors.New("can't read the model list: " + err.Error())
	}
	list := dsroute.ReadModelList(frames)
	if row, ok := list.Find(id); ok {
		return row.ID, nil
	}
	// policy: a partial list that lacks the model is an error, not "unlisted"
	if list.Partial {
		// A datasource that can't be read may be the one that lists it
		return "", errors.New("can't read the model list of every datasource")
	}
	return "", ErrUnlisted
}
