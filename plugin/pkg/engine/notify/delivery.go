package notify

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// Delivering a card while its images are drawn and uploaded (docs/contributing/design/rendering.md): Grafana gives the app's notify call 30 s and doesn't
// retry a failed webhook within a flush; the next flush, a group interval later (the check interval), sends it again.
// notify starts the notification's renders in the background and waits for them up to callWait: a card whose
// images are ready by then is posted in the same call. Otherwise it answers 503 (notReady, which the Container Apps example's
// heartbeat alert leaves out), and the next flush posts the card once the renders are done, or without the graph once
// imageLimit has passed.
var (
	// answerWait is the longest a call waits for the images before answering 503, under Grafana's 30 s with room
	// for the post; a shorter check interval shortens it (callWait)
	answerWait = 20 * time.Second
	// imageLimit is how long a notification's images may take
	imageLimit = 2 * time.Minute
	// hungAfter is how long past imageLimit a call waits for renders that haven't ended before posting without them
	hungAfter = 10 * time.Second
)

// notReady is the 503's text; Grafana logs it in "Notify for alerts failed", where the Container Apps example's heartbeat alert skips it.
const notReady = "the card's images are still rendering"

// renderKeep is how long a notification's render state is kept when Grafana stops sending it (a newer notification of
// its group came, or the alert resolved before the card went out).
const renderKeep = 15 * time.Minute

// postRoom is what a call keeps for posting the card after the wait.
const postRoom = 5 * time.Second

// callWait is how long a call waits for the images when the rules check every check: Grafana cuts the call at the
// group interval (the check interval), so the call answers before that, with room for the post, and never waits
// longer than answerWait.
func callWait(check time.Duration) time.Duration {
	return min(answerWait, max(check-postRoom, time.Second))
}

// renderJob is one notification's images, rendered in the background.
type renderJob struct {
	group   string
	started time.Time
	done    chan struct{} // closed when the images are there
	posting bool          // a call is posting the card
	img     card.GraphImage
	path    *card.Path
}

// renderJobs are the notifications whose cards wait for their images, by notification (renderKey), in memory: a
// card posted drops its job. latest is each group's newest notification: an older one's call is answered without
// posting (stale), so a slow render never brings back an older state.
type renderJobs struct {
	mu     sync.Mutex
	jobs   map[string]*renderJob
	latest map[string]string
	stale  map[string]time.Time
}

// renderKey is a notification's key: its group and what its card shows (the status, and each alert's status,
// labels and times), whatever else Grafana's body carries.
func renderKey(p card.Payload) string {
	type alert struct {
		Status   string            `json:"status"`
		Labels   map[string]string `json:"labels"`
		StartsAt time.Time         `json:"startsAt"`
		EndsAt   time.Time         `json:"endsAt"`
	}
	c := struct {
		Status string  `json:"status"`
		Alerts []alert `json:"alerts"`
	}{Status: p.Status}
	for _, a := range p.Alerts {
		c.Alerts = append(c.Alerts, alert{a.Status, a.Labels, a.StartsAt, a.EndsAt})
	}
	b, _ := json.Marshal(c) // map keys sorted
	sum := sha256.Sum256(b)
	return card.GroupKey(p) + "|" + hex.EncodeToString(sum[:12])
}

// prune drops what Grafana stopped sending (j.mu held).
func (j *renderJobs) prune(now time.Time) {
	if j.jobs == nil {
		j.jobs, j.latest, j.stale = map[string]*renderJob{}, map[string]string{}, map[string]time.Time{}
	}
	for k, job := range j.jobs {
		if now.Sub(job.started) > renderKeep {
			j.drop(k)
		}
	}
	for k, at := range j.stale {
		if now.Sub(at) > renderKeep {
			delete(j.stale, k)
		}
	}
}

// drop forgets a job (j.mu held).
func (j *renderJobs) drop(key string) {
	if job, ok := j.jobs[key]; ok {
		if j.latest[job.group] == key {
			delete(j.latest, job.group)
		}
		delete(j.jobs, key)
	}
}

// supersede marks a group's job stale: a newer notification of the group went out (j.mu held).
func (j *renderJobs) supersede(group string, now time.Time) {
	if old := j.latest[group]; old != "" {
		j.drop(old)
		j.stale[old] = now
	}
}

// waiting is how many notifications' images are still rendering.
func (j *renderJobs) waiting() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.prune(time.Now())
	n := 0
	for _, job := range j.jobs {
		select {
		case <-job.done:
		default:
			n++
		}
	}
	return n
}

// sentWithoutImages is a notification of the group sent without images (held back, or no graph images): an older
// one still rendering mustn't be posted after it.
func (n *Notifier) sentWithoutImages(group string) {
	j := &n.jobs
	j.mu.Lock()
	defer j.mu.Unlock()
	j.prune(time.Now())
	j.supersede(group, time.Now())
}

// deliverRendered answers one call of a notification that gets images: the first starts its renders; each call
// waits for them up to callWait and posts the card (204) once they're done, else answers 503; past imageLimit
// (and hungAfter) it posts the card without them.
func (n *Notifier) deliverRendered(w http.ResponseWriter, r *http.Request, p card.Payload) {
	key, group := renderKey(p), card.GroupKey(p)
	j := &n.jobs
	j.mu.Lock()
	now := time.Now()
	j.prune(now)
	if _, ok := j.stale[key]; ok {
		j.mu.Unlock()
		slog.Info("A newer notification of the group replaced this one; not posting it", "group", group)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	job := j.jobs[key]
	if job == nil {
		if j.latest[group] != key {
			j.supersede(group, now)
		}
		job = &renderJob{group: group, started: now, done: make(chan struct{})}
		j.jobs[key], j.latest[group] = job, key
		go n.renderInBackground(p, job)
	}
	j.mu.Unlock()

	wait := time.NewTimer(callWait(n.checkEvery()))
	defer wait.Stop()
	hung := false
	select {
	case <-job.done:
	case <-r.Context().Done():
		return
	case <-wait.C:
		hung = time.Since(job.started) > imageLimit+hungAfter
		if !hung {
			http.Error(w, notReady, http.StatusServiceUnavailable)
			return
		}
	}

	j.mu.Lock()
	if j.jobs[key] != job || job.posting {
		// Superseded meanwhile, or another call is posting it
		j.mu.Unlock()
		if _, ok := j.stale[key]; ok {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.Error(w, notReady, http.StatusServiceUnavailable)
		return
	}
	job.posting = true
	var img card.GraphImage
	var path *card.Path
	if hung { // the renders never ended (their goroutine still writes the job)
		img = card.GraphImage{Problem: "the images took longer than " + imageLimit.String()}
	} else {
		img, path = job.img, job.path
	}
	j.mu.Unlock()

	err := n.send(r.Context(), p, img, path)
	j.mu.Lock()
	job.posting = false
	if err == nil && j.jobs[key] == job {
		j.drop(key)
	}
	j.mu.Unlock()
	if err != nil {
		// The images stay for the next flush
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// renderInBackground makes a notification's images. The drawing is quick; the upload to the images storage may not be:
// The notify calls wait for it, within imageLimit.
func (n *Notifier) renderInBackground(p card.Payload, job *renderJob) {
	defer close(job.done)
	ctx, cancel := context.WithTimeout(context.Background(), imageLimit)
	defer cancel()
	img, path := n.imagesOf(ctx, p, true)
	job.img, job.path = img, path
}
