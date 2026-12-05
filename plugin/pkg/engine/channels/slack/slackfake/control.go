package slackfake

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// The fake's controls: what it recorded, the roster of channels, the user groups, and the faults a test asks for.

// Throttle makes the next n calls answer 429 (Retry-After: 0).
func (s *Server) Throttle(n int) { s.ThrottleFor(n, "0") }

// ThrottleFor makes the next n calls answer 429 with that Retry-After (seconds).
func (s *Server) ThrottleFor(n int, retryAfter string) {
	s.mu.Lock()
	s.throttled, s.retryAfter = n, retryAfter
	s.mu.Unlock()
}

// SetChannels sets the channels the bot is in (nil: every one); a post to any other answers not_in_channel.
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

// SetGroups sets the user groups usergroups.list answers.
func (s *Server) SetGroups(g []Group) {
	s.mu.Lock()
	s.groups = append([]Group{}, g...)
	s.mu.Unlock()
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
	s.records = nil
	s.mu.Unlock()
}

func (s *Server) serveRecords(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		recs := s.Records()
		if recs == nil {
			recs = []Record{}
		}
		reply(w, recs)
	case http.MethodDelete:
		s.Reset()
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) serveGroups(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.mu.Lock()
		defer s.mu.Unlock()
		reply(w, s.groups)
	case http.MethodPost:
		var g []Group
		if err := json.NewDecoder(r.Body).Decode(&g); err != nil {
			http.Error(w, `a JSON array of {"id", "handle", "name"}`, http.StatusBadRequest)
			return
		}
		s.SetGroups(g)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) serveChannels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	var list []string
	if t := strings.TrimSpace(string(b)); t != "" && t != "null" {
		if err := json.Unmarshal(b, &list); err != nil {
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

// RefuseFiles makes a message with a slack_file image block answer invalid_blocks, as Slack does for a file it can't show.
func (s *Server) RefuseFiles(refuse bool) {
	s.mu.Lock()
	s.refuseFiles = refuse
	s.mu.Unlock()
}
