// Package teamsfake is a fake Bot Connector: the three calls the Teams bot makes (create a conversation, update an
// activity, reply to one), answered like Teams would and recorded, so the notifier can be tested end to end without
// Teams. Go tests use it through httptest; cmd/fakechat serves it for a local Grafana (docker-compose's fakechat
// service, GF_PLUGIN_TEAMS_FAKE_SERVICE_URL), and the end-to-end scenarios (plugin/e2e) read what it received.
//
//	GET    /_fake/activities   the recorded calls, oldest first, as JSON ([]Record)
//	DELETE /_fake/activities   forgets the records (the messages stay, so a card posted before can still be updated)
//	POST   <any path>/workflow a team's Workflow link post (the plugin sends them here instead of to the link): recorded
//	POST   /_fake/channels     the channels the bot is in, a JSON array of channel IDs; an empty body (or null) puts every channel back in
//	GET    /graph/teams/{id}/tags  the tags of a Teams team as Microsoft Graph lists them ({"value": [{id, displayName}]})
//	GET    /_fake/tags         the tags; POST sets them (a JSON array of {id, name}; an empty body: none, so any mention is accepted)
//	POST   /_fake/removed      {"channel": "...", "removed": true|false}: takes one channel out of the roster, or puts it back
//	                           (without "channel": every channel, as SetRemoved)
//
// The roster is what Teams checks: a post or a members check to a channel the bot isn't in answers 403
// BotNotInConversationRoster (a team without the app, a stale channel ID). Until a list is set every channel is in, so
// tests that know nothing of it are not affected; SetChannels, SetChannelRemoved and SetRemoved are the Go side of the
// endpoints. The roster survives DELETE /_fake/activities: a test that changes it puts it back.
//
// Not played yet: the invoke activity Teams sends to the bot's messaging endpoint when a user presses an Action.Execute
// button (adaptiveCard/action), with the card update the bot answers. The card has Action.OpenUrl buttons only; the
// invoke comes with the bot's own buttons (Acknowledge, Mute, Unmute in the card).
//
// The request and response bodies are the types of pkg/engine/channels/teams/connector, which the bot uses too.
//
// Must not import: pkg/engine/channels/teams (the bot's tests import this package).
package teamsfake

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams/connector"
)

// The kinds of a Record.
const (
	KindPost   = "post"
	KindUpdate = "update"
	KindReply  = "reply"
	// KindWorkflow is a post through a team's Workflow link; it has no message to update
	KindWorkflow = "workflow"
)

// Record is one call the fake answered.
type Record struct {
	Seq  int       `json:"seq"`
	At   time.Time `json:"at"`
	Kind string    `json:"kind"`
	// Method and Path are the request's (the path escaped, as the bot sent it)
	Method string `json:"method"`
	Path   string `json:"path"`
	// Conversation and ActivityID say which message it is about; for a reply ActivityID is the new message and
	// ReplyTo the one it answers
	Conversation string `json:"conversation"`
	ActivityID   string `json:"activityId"`
	ReplyTo      string `json:"replyTo,omitempty"`
	// Channel is the channel a post went to
	Channel string `json:"channel,omitempty"`
	// Activity is the message as sent, with its Adaptive Card
	Activity json.RawMessage `json:"activity"`
	// Summary is the activity's summary, the text Teams' Activity feed and toasts show
	Summary string `json:"summary,omitempty"`
}

// Server is the fake. The zero value is not usable: New.
type Server struct {
	// Token: when set, calls without "Authorization: Bearer <Token>" are refused with 401
	Token string

	mu        sync.Mutex
	records   []Record
	messages  map[string]bool // conversation + "\x00" + activity: messages that exist
	posts     int
	requests  int
	throttled int
	gone      bool
	removed   bool
	shared    bool
	// channels are the channels the bot is in (nil: every one); out are the ones taken out of it one by one
	channels map[string]bool
	out      map[string]bool
	// tags are the Teams team's tags (nil: none known, a mention is not checked)
	tags []Tag
}

// Tag is a tag of the fake's Teams team.
type Tag struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// New is an empty fake.
func New() *Server { return &Server{messages: map[string]bool{}} }

// Throttle makes the next n calls answer 429 (Retry-After: 0).
func (s *Server) Throttle(n int) {
	s.mu.Lock()
	s.throttled = n
	s.mu.Unlock()
}

// SetGone makes updates and replies answer 404, as for messages Teams no longer has.
func (s *Server) SetGone(gone bool) {
	s.mu.Lock()
	s.gone = gone
	s.mu.Unlock()
}

// Requests is how many calls arrived, answered or not.
func (s *Server) Requests() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests
}

// Records is a copy of the recorded calls.
func (s *Server) Records() []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Record(nil), s.records...)
}

// Reset forgets the records; the messages stay.
func (s *Server) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records = nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/_fake/activities":
		s.serveRecords(w, r)
		return
	case "/_fake/channels":
		s.serveChannels(w, r)
		return
	case "/_fake/removed":
		s.serveRemoved(w, r)
		return
	case "/_fake/tags":
		s.serveTags(w, r)
		return
	}
	if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/graph/teams/") && strings.HasSuffix(r.URL.Path, "/tags") {
		s.graphTags(w)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests++
	if s.Token != "" && r.Header.Get("Authorization") != "Bearer "+s.Token {
		http.Error(w, "no token", http.StatusUnauthorized)
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if s.throttled > 0 {
		s.throttled--
		w.Header().Set("Retry-After", "0")
		http.Error(w, "slow down", http.StatusTooManyRequests)
		return
	}
	if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/workflow") {
		if !json.Valid(body) {
			http.Error(w, "bad message", http.StatusBadRequest)
			return
		}
		s.record(r, Record{Kind: KindWorkflow, Activity: body})
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if r.Method == http.MethodGet && (strings.HasSuffix(r.URL.Path, "/members") || strings.HasSuffix(r.URL.Path, "/pagedmembers")) {
		s.members(w, r)
		return
	}
	conv, act, isActivity, isConversations := connector.ParsePath(r.URL.EscapedPath())
	switch {
	case isConversations && r.Method == http.MethodPost:
		s.post(w, r, body)
	case isActivity && !s.gone && s.messages[conv+"\x00"+act] && (r.Method == http.MethodPut || r.Method == http.MethodPost):
		s.change(w, r, body, conv, act)
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}

// members answers the bot's check of a channel (connector.MembersPath, PagedMembersPath) as Teams does: 403 when
// the app isn't in the team (SetRemoved), 502 for the paged call of a shared channel (SetShared), else an empty list.
// The checks aren't recorded: they post nothing.
func (s *Server) members(w http.ResponseWriter, r *http.Request) {
	switch {
	case !s.inRoster(channelOfPath(r.URL.EscapedPath())):
		notInRoster(w)
	case s.shared && strings.HasSuffix(r.URL.Path, "/pagedmembers"):
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":{"code":"ServiceError","message":"Internal server error occurred."}}`))
	case strings.HasSuffix(r.URL.Path, "/pagedmembers"):
		_, _ = w.Write([]byte(`{"members":[]}`))
	default:
		_, _ = w.Write([]byte(`[]`))
	}
}

// SetRemoved makes posts and checks answer 403 BotNotInConversationRoster, as when the app was removed from the team.
func (s *Server) SetRemoved(removed bool) {
	s.mu.Lock()
	s.removed = removed
	s.mu.Unlock()
}

// SetChannels sets the channels the bot is in; a post or a check to any other answers 403. nil puts every channel back in.
func (s *Server) SetChannels(channels []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if channels == nil {
		s.channels = nil
		return
	}
	s.channels = map[string]bool{}
	for _, c := range channels {
		s.channels[c] = true
	}
}

// SetChannelRemoved takes a channel out of the roster (the app was removed from its team), or puts it back.
func (s *Server) SetChannelRemoved(channel string, removed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !removed {
		delete(s.out, channel)
		return
	}
	if s.out == nil {
		s.out = map[string]bool{}
	}
	s.out[channel] = true
}

// inRoster is whether the bot is in the channel.
func (s *Server) inRoster(channel string) bool {
	switch {
	case s.removed, s.out[channel]:
		return false
	case s.channels != nil:
		return s.channels[channel]
	}
	return true
}

func notInRoster(w http.ResponseWriter) {
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write([]byte(`{"error":{"code":"BotNotInConversationRoster","message":"The bot is not part of the conversation roster."}}`))
}

// channelOfPath is the channel of a conversation path (a members check): the conversation's ID up to its message.
func channelOfPath(escapedPath string) string {
	i := strings.Index(escapedPath, "/"+connector.Conversations+"/")
	if i < 0 {
		return ""
	}
	conv, _, _ := strings.Cut(escapedPath[i+len("/"+connector.Conversations+"/"):], "/")
	if u, err := url.PathUnescape(conv); err == nil {
		conv = u
	}
	channel, _, _ := strings.Cut(conv, ";")
	return channel
}

// serveChannels is POST /_fake/channels.
func (s *Server) serveChannels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	body := strings.TrimSpace(readAll(r))
	var list []string
	if body != "" && body != "null" {
		if err := json.Unmarshal([]byte(body), &list); err != nil {
			http.Error(w, "a JSON array of channel IDs, or nothing", http.StatusBadRequest)
			return
		}
		if list == nil {
			list = []string{}
		}
	}
	s.SetChannels(list)
	w.WriteHeader(http.StatusNoContent)
}

// serveRemoved is POST /_fake/removed.
func (s *Server) serveRemoved(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Channel string `json:"channel"`
		Removed bool   `json:"removed"`
	}
	if err := json.Unmarshal([]byte(readAll(r)), &req); err != nil {
		http.Error(w, `{"channel": "...", "removed": true}`, http.StatusBadRequest)
		return
	}
	if req.Channel == "" {
		s.SetRemoved(req.Removed)
	} else {
		s.SetChannelRemoved(req.Channel, req.Removed)
	}
	w.WriteHeader(http.StatusNoContent)
}

func readAll(r *http.Request) string {
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	return string(b)
}

// SetShared makes the paged members call answer 502, as Teams does for a shared channel.
func (s *Server) SetShared(shared bool) {
	s.mu.Lock()
	s.shared = shared
	s.mu.Unlock()
}

// post is "Create conversation": a new thread, whose first message has the activity ID of the conversation's
// number.
func (s *Server) post(w http.ResponseWriter, r *http.Request, body []byte) {
	var p connector.ConversationParameters
	if err := json.Unmarshal(body, &p); err != nil || !p.IsGroup || p.Channel() == "" || len(p.Activity) == 0 {
		http.Error(w, "bad conversation parameters", http.StatusBadRequest)
		return
	}
	if !s.inRoster(p.Channel()) {
		notInRoster(w)
		return
	}
	if msg := s.unknownTag(p.Activity); msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}
	s.posts++
	n := strconv.Itoa(s.posts)
	conv := p.Channel() + ";messageid=" + n
	s.messages[conv+"\x00"+n] = true
	s.record(r, Record{Kind: KindPost, Conversation: conv, ActivityID: n, Channel: p.Channel(), Activity: p.Activity})
	respond(w, connector.ResourceResponse{ID: conv, ActivityID: n})
}

// change is "Update activity" (PUT) and "Reply to activity" (POST) on a message that exists.
func (s *Server) change(w http.ResponseWriter, r *http.Request, body []byte, conv, act string) {
	if !json.Valid(body) {
		http.Error(w, "bad activity", http.StatusBadRequest)
		return
	}
	if msg := s.unknownTag(body); msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}
	if r.Method == http.MethodPut {
		s.record(r, Record{Kind: KindUpdate, Conversation: conv, ActivityID: act, Activity: body})
		respond(w, connector.ResourceResponse{ID: act})
		return
	}
	id := fmt.Sprintf("%s.r%d", act, len(s.records)+1)
	s.messages[conv+"\x00"+id] = true
	s.record(r, Record{Kind: KindReply, Conversation: conv, ActivityID: id, ReplyTo: act, Activity: body})
	respond(w, connector.ResourceResponse{ID: id})
}

func (s *Server) record(r *http.Request, rec Record) {
	rec.Seq, rec.At = len(s.records)+1, time.Now().UTC()
	rec.Method, rec.Path = r.Method, r.URL.EscapedPath()
	var a struct {
		Summary string `json:"summary"`
	}
	if json.Unmarshal(rec.Activity, &a) == nil {
		rec.Summary = a.Summary
	}
	s.records = append(s.records, rec)
}

func (s *Server) serveRecords(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		recs := s.Records()
		if recs == nil {
			recs = []Record{}
		}
		respond(w, recs)
	case http.MethodDelete:
		s.Reset()
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func respond(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
