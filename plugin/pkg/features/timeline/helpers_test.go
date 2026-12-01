package timeline

import (
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
)

// dbEvent is a stored event of the entity Checkout.
func dbEvent(model string, fired, at time.Time, kind, key, detail string) db.AlertEvent {
	return db.AlertEvent{Model: model, Entity: "Checkout", Fired: fired, Key: key, At: at, Kind: kind, Detail: detail}
}
