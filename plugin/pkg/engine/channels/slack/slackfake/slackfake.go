// Package slackfake is a fake Slack Web API: the calls the Slack channel makes (chat.postMessage, chat.update,
// chat.getPermalink, the files upload v2 calls, usergroups.list, conversations.info, auth.test), answered as Slack
// answers (HTTP 200 with {"ok": false, "error": "..."} for a refusal) and recorded, so the notifier is tested end to end
// without Slack. Go tests use it through httptest; cmd/fakechat serves it under /slack/ beside the fake Teams channel
// (the app's slack_fake_api_url, GF_PLUGIN_SLACK_FAKE_API_URL; local testing only).
//
//	POST /api/<method>          the Web API (any bearer token is accepted)
//	POST /upload/<id>           the bytes of a file upload
//	GET  /_fake/messages        the recorded calls, oldest first ([]Record); DELETE forgets them (the messages stay)
//	GET  /_fake/groups          the user groups; POST sets them (a JSON array of {id, handle, name})
//	POST /_fake/channels        the channels the bot is in, a JSON array of IDs (an empty body: every channel)
//
// Via fakechat the same records are at GET /_fake/slack/messages (DELETE resets).
//
// Must not import: pkg/engine/channels/slack (its tests import this package).
package slackfake

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// The kinds of a Record.
const (
	KindPost   = "post"
	KindUpdate = "update"
	KindReply  = "reply"
	KindUpload = "upload"
	// KindDelete is a file deleted (files.delete)
	KindDelete = "delete"
)

// Record is one message call the fake answered.
type Record struct {
	Seq  int       `json:"seq"`
	At   time.Time `json:"at"`
	Kind string    `json:"kind"`
	// Channel and TS say which message it is; for a reply ThreadTS is the card's
	Channel  string `json:"channel"`
	TS       string `json:"ts"`
	ThreadTS string `json:"threadTs,omitempty"`
	Text     string `json:"text,omitempty"`
	// Blocks are the message's blocks as sent
	Blocks json.RawMessage `json:"blocks,omitempty"`
	// File is the uploaded file's ID for an upload, with its size in Bytes
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
}

// Group is a user group.
type Group struct {
	ID     string `json:"id"`
	Handle string `json:"handle"`
	Name   string `json:"name"`
}

// Server is the fake. The zero value is not usable: New.
type Server struct {
	mu          sync.Mutex
	records     []Record
	messages    map[string]bool // channel + "\x00" + ts
	files       map[string]int  // file ID to its size once uploaded, -1 before
	seq         int
	next        int
	throttled   int
	retryAfter  string
	refuseFiles bool
	channels    map[string]bool // nil: every channel
	groups      []Group
	// Prefix is the path the fake is served under ("/slack" in fakechat), for the upload URLs it hands out
	Prefix string
}

// New is an empty fake.
func New() *Server {
	return &Server{messages: map[string]bool{}, files: map[string]int{}, groups: []Group{}}
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code string) {
	reply(w, map[string]any{"ok": false, "error": code})
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case path == "/_fake/messages":
		s.serveRecords(w, r)
		return
	case path == "/_fake/groups":
		s.serveGroups(w, r)
		return
	case path == "/_fake/channels":
		s.serveChannels(w, r)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.throttled > 0 {
		s.throttled--
		w.Header().Set("Retry-After", s.retryAfter)
		http.Error(w, "slow down", http.StatusTooManyRequests)
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	switch {
	case strings.HasPrefix(path, "/upload/"):
		id := strings.TrimPrefix(path, "/upload/")
		if _, ok := s.files[id]; !ok {
			http.Error(w, "unknown upload", http.StatusNotFound)
			return
		}
		s.files[id] = len(body)
		s.record(Record{Kind: KindUpload, File: id, Bytes: len(body)})
		_, _ = fmt.Fprintf(w, "OK - %d", len(body))
		return
	case !strings.HasPrefix(path, "/api/"):
		http.Error(w, "not found", http.StatusNotFound)
		return
	case !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer xoxb-"):
		fail(w, "invalid_auth")
		return
	}
	method := strings.TrimPrefix(path, "/api/")
	switch method {
	case "auth.test":
		reply(w, map[string]any{"ok": true, "user": "azx_health_models", "team": "fake"})
	case "chat.postMessage", "chat.update":
		s.message(w, method, body)
	case "chat.getPermalink":
		q := r.URL.Query()
		if !s.messages[q.Get("channel")+"\x00"+q.Get("message_ts")] {
			fail(w, "message_not_found")
			return
		}
		reply(w, map[string]any{"ok": true, "permalink": "https://fake.slack.test/archives/" + q.Get("channel") + "/p" + strings.ReplaceAll(q.Get("message_ts"), ".", "")})
	case "files.getUploadURLExternal":
		s.next++
		id := fmt.Sprintf("F%08d", s.next)
		s.files[id] = -1
		reply(w, map[string]any{"ok": true, "file_id": id, "upload_url": "http://" + r.Host + s.Prefix + "/upload/" + id})
	case "files.delete":
		var in struct {
			File string `json:"file"`
		}
		_ = json.Unmarshal(body, &in)
		if _, ok := s.files[in.File]; !ok {
			fail(w, "file_not_found")
			return
		}
		delete(s.files, in.File)
		s.record(Record{Kind: KindDelete, File: in.File})
		reply(w, map[string]any{"ok": true})
	case "files.completeUploadExternal":
		var in struct {
			Files []struct {
				ID string `json:"id"`
			} `json:"files"`
		}
		_ = json.Unmarshal(body, &in)
		for _, f := range in.Files {
			if s.files[f.ID] < 0 {
				fail(w, "invalid_arguments")
				return
			}
		}
		reply(w, map[string]any{"ok": true, "files": in.Files})
	case "usergroups.list":
		reply(w, map[string]any{"ok": true, "usergroups": s.groups})
	case "conversations.info":
		c := r.URL.Query().Get("channel")
		if !strings.HasPrefix(c, "C") && !strings.HasPrefix(c, "G") {
			fail(w, "channel_not_found")
			return
		}
		reply(w, map[string]any{"ok": true, "channel": map[string]any{"id": c, "is_member": s.inChannel(c)}})
	default:
		fail(w, "unknown_method")
	}
}

func (s *Server) inChannel(c string) bool { return s.channels == nil || s.channels[c] }

// message answers chat.postMessage and chat.update, checking what Slack checks: the channel, the blocks' limits and the
// files an image block names.
func (s *Server) message(w http.ResponseWriter, method string, body []byte) {
	var m struct {
		Channel  string `json:"channel"`
		TS       string `json:"ts"`
		ThreadTS string `json:"thread_ts"`
		Text     string `json:"text"`
		Blocks   []struct {
			Type      string `json:"type"`
			SlackFile *struct {
				ID string `json:"id"`
			} `json:"slack_file"`
		} `json:"blocks"`
		RawBlocks json.RawMessage `json:"-"`
	}
	if err := json.Unmarshal(body, &m); err != nil || m.Channel == "" {
		fail(w, "invalid_arguments")
		return
	}
	var raw struct {
		Blocks json.RawMessage `json:"blocks"`
	}
	_ = json.Unmarshal(body, &raw)
	if !strings.HasPrefix(m.Channel, "C") && !strings.HasPrefix(m.Channel, "G") {
		fail(w, "channel_not_found")
		return
	}
	if !s.inChannel(m.Channel) {
		fail(w, "not_in_channel")
		return
	}
	if len(m.Blocks) > 50 {
		fail(w, "invalid_blocks")
		return
	}
	for _, b := range m.Blocks {
		if b.SlackFile != nil && (s.refuseFiles || s.files[b.SlackFile.ID] <= 0) {
			fail(w, "invalid_blocks")
			return
		}
	}
	rec := Record{Channel: m.Channel, Text: m.Text, Blocks: raw.Blocks}
	if method == "chat.update" {
		if !s.messages[m.Channel+"\x00"+m.TS] {
			fail(w, "message_not_found")
			return
		}
		rec.Kind, rec.TS = KindUpdate, m.TS
		s.record(rec)
		reply(w, map[string]any{"ok": true, "channel": m.Channel, "ts": m.TS})
		return
	}
	if m.ThreadTS != "" && !s.messages[m.Channel+"\x00"+m.ThreadTS] {
		fail(w, "thread_not_found")
		return
	}
	s.next++
	ts := fmt.Sprintf("%d.%06d", 1700000000+s.next, s.next)
	s.messages[m.Channel+"\x00"+ts] = true
	rec.Kind, rec.TS, rec.ThreadTS = KindPost, ts, m.ThreadTS
	if m.ThreadTS != "" {
		rec.Kind = KindReply
	}
	s.record(rec)
	reply(w, map[string]any{"ok": true, "channel": m.Channel, "ts": ts})
}

// record adds a call (the lock is held).
func (s *Server) record(r Record) {
	s.seq++
	r.Seq, r.At = s.seq, time.Now().UTC()
	s.records = append(s.records, r)
}
