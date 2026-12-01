package azurehm

import (
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The history and annotation pages as the API writes them, in healthmodels' types: the fake servers answer with
// them, and the unparsed goldens compare a recorded page with what these types keep.

type signalHistoryResponse struct {
	History    []healthmodels.SignalPoint `json:"history"`
	NextMarker string                     `json:"nextMarker"`
}

type entityHistoryResponse struct {
	History    []healthmodels.Transition `json:"history"`
	NextMarker string                    `json:"nextMarker"`
}

type annotationsResponse struct {
	Annotations []struct {
		CreatedAt         time.Time         `json:"createdAt"`
		AnnotationDetails map[string]string `json:"annotationDetails"`
		Description       string            `json:"description"`
	} `json:"annotations"`
	NextMarker string `json:"nextMarker"`
}
