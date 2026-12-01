package maintenance

import (
	"context"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
)

// ForgetModel drops what the records keep of a model that is gone (key is its ids.ModelKey): the bands of the
// windows that change go first, then the mutes, held notifications and windows in the records' own write.
func (w *Windows) ForgetModel(key string) {
	same := func(id string) bool { return ids.ModelKey(id) == key }
	trimmed, gone := w.n.Records().WindowsForgetting(same)
	w.Forgotten(context.Background(), trimmed, gone)
	if err := w.n.Records().ForgetModel(same); err != nil {
		log.DefaultLogger.Warn("Forgetting a gone model's mutes and windows failed", "model", key, "error", err)
	}
}
