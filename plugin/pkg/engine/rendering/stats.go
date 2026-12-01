package rendering

import (
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"time"
)

// Outcomes of an image.
const (
	OutcomeOK       = "ok"
	OutcomeError    = "error"    // the drawing or the upload failed
	OutcomeCanceled = "canceled" // the caller's time ran out
)

// RingSize is how many renders Stats remembers.
const RingSize = 100

// Record is one finished render, as the Diagnostics page's Rendering tab lists it.
type Record struct {
	At       time.Time     `json:"at"`
	Model    string        `json:"model"`
	Entity   string        `json:"entity"` // "": the whole graph
	Theme    string        `json:"theme"`
	Outcome  string        `json:"outcome"`
	Duration time.Duration `json:"-"`
	Bytes    int           `json:"bytes"`
	Error    string        `json:"error,omitempty"`
}

// MarshalJSON gives the times in seconds.
func (r Record) MarshalJSON() ([]byte, error) {
	type plain Record
	return json.Marshal(struct {
		plain
		DurationSeconds float64 `json:"durationSeconds"`
	}{plain(r), r.Duration.Seconds()})
}

// Summary is the answer of the stats resource: the percentiles of the last hour's renders that gave an image, and
// the last failures.
type Summary struct {
	Renders  int      `json:"renders"` // in the ring
	LastHour int      `json:"lastHour"`
	Median   float64  `json:"medianSeconds"`
	P95      float64  `json:"p95Seconds"`
	Failures []Record `json:"failures"` // newest first, at most MaxFailures
	Recent   []Record `json:"recent"`   // newest first, at most MaxRecent
}

// MaxFailures and MaxRecent bound the lists of a Summary.
const (
	MaxFailures = 5
	MaxRecent   = RingSize
)

// ring keeps the last RingSize records.
type ring struct {
	mu   sync.Mutex
	recs []Record // oldest first
}

var recent = &ring{}

func (g *ring) add(r Record) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.recs = append(g.recs, r)
	if len(g.recs) > RingSize {
		g.recs = g.recs[len(g.recs)-RingSize:]
	}
}

func (g *ring) summary(now time.Time) Summary {
	g.mu.Lock()
	recs := slices.Clone(g.recs)
	g.mu.Unlock()
	s := Summary{Renders: len(recs), Failures: []Record{}, Recent: []Record{}}
	var took []float64
	for i := len(recs) - 1; i >= 0; i-- {
		r := recs[i]
		if len(s.Recent) < MaxRecent {
			s.Recent = append(s.Recent, r)
		}
		if r.Outcome != OutcomeOK && len(s.Failures) < MaxFailures {
			s.Failures = append(s.Failures, r)
		}
		if r.Outcome == OutcomeOK && now.Sub(r.At) <= time.Hour {
			took = append(took, r.Duration.Seconds())
		}
	}
	s.LastHour = len(took)
	s.Median, s.P95 = Percentile(took, 0.5), Percentile(took, 0.95)
	return s
}

// Percentile is the q-quantile (0..1) of v by the nearest-rank method; 0 for none.
func Percentile(v []float64, q float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := slices.Sorted(slices.Values(v))
	rank := int(q*float64(len(s)) + 0.999999999)
	return s[min(max(rank, 1), len(s))-1]
}

// Stats is the last renders of this process.
func Stats() Summary { return recent.summary(time.Now()) }

// HandleStats is the resource GET /rendering/stats (Summary). The caller checks who may read.
func HandleStats(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(Stats())
}
