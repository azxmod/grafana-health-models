package appdata

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Settled reads and writes the plugin's store of settled reads through the app's resource (GET and PUT settled,
// pkg/features/settled), as the datasource's service account. The store only saves the source's calls: while the app
// can't answer, reads go to the source as if nothing were stored, and a failure is remembered for settledFailedTTL so
// queries don't each wait for an app that is down.
type Settled struct {
	HTTP    *http.Client
	Grafana Endpoint

	mu        sync.Mutex
	failUntil time.Time
}

// settledFailedTTL is how long a failed call to the app stops the next ones.
const settledFailedTTL = 30 * time.Second

var _ healthmodels.SettledStore = (*Settled)(nil)

type settledWindow struct {
	Start time.Time       `json:"start"`
	End   time.Time       `json:"end"`
	Body  json.RawMessage `json:"body"`
}

func (s *Settled) down() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Now().Before(s.failUntil)
}

// failed remembers a failure of the app: a transport error or a 5xx. A caller giving up (its context canceled or past
// its deadline) or a refused request (a 4xx) says nothing about the app and doesn't switch the store off.
func (s *Settled) failed(err error) error {
	var st statusError
	switch {
	case err == nil, errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
	case errors.As(err, &st) && st.code < 500:
	default:
		s.mu.Lock()
		s.failUntil = time.Now().Add(settledFailedTTL)
		s.mu.Unlock()
	}
	return err
}

func (s *Settled) Settled(ctx context.Context, key healthmodels.SettledKey, from, to time.Time) ([]healthmodels.SettledWindow, error) {
	if s.down() {
		return nil, fmt.Errorf("the plugin's store of settled reads isn't answering")
	}
	q := url.Values{"source": {key.Source}, "model": {key.Model}, "entity": {key.Entity}, "signal": {key.Signal}, "kind": {key.Kind}, "version": {key.Version},
		"from": {from.UTC().Format(time.RFC3339Nano)}, "to": {to.UTC().Format(time.RFC3339Nano)}}
	var reply struct {
		Windows []settledWindow `json:"windows"`
	}
	if err := (getJSON{HTTP: s.HTTP, Grafana: s.Grafana, Path: Resource("settled"), Query: q, Limit: 64 << 20, Failed: func(err error) { s.failed(err) }}).get(ctx, &reply); err != nil {
		return nil, err
	}
	out := make([]healthmodels.SettledWindow, len(reply.Windows))
	for i, w := range reply.Windows {
		out[i] = healthmodels.SettledWindow{Start: w.Start, End: w.End, Body: w.Body}
	}
	return out, nil
}

func (s *Settled) Settle(ctx context.Context, key healthmodels.SettledKey, ws []healthmodels.SettledWindow) error {
	if s.down() {
		return fmt.Errorf("the plugin's store of settled reads isn't answering")
	}
	base, token, err := s.Grafana.GrafanaAccess(ctx)
	if err != nil {
		return err
	}
	body := struct {
		Key     healthmodels.SettledKey `json:"key"`
		Windows []settledWindow         `json:"windows"`
	}{Key: key}
	for _, w := range ws {
		body.Windows = append(body.Windows, settledWindow{w.Start, w.End, w.Body})
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, base+"/api/plugins/"+AppID+"/resources/settled", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	_, err = s.do(req, 1<<20)
	return s.failed(err)
}

func (s *Settled) do(req *http.Request, limit int64) ([]byte, error) {
	res, err := s.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, limit))
	if res.StatusCode != http.StatusOK {
		return nil, statusError{res.StatusCode, fmt.Sprintf("the plugin answered %s: %s", res.Status, strings.TrimSpace(string(b)))}
	}
	return b, nil
}
