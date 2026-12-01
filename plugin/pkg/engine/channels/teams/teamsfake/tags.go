package teamsfake

import (
	"encoding/json"
	"net/http"
	"strings"
)

// The tags of the fake's Teams team: what Microsoft Graph's list answers (GET .../graph/teams/{id}/tags) and what a
// message may mention. Without a list set, a mention is not checked.

// SetTags sets the team's tags; nil: none known, so no mention is checked.
func (s *Server) SetTags(tags []Tag) {
	s.mu.Lock()
	s.tags = tags
	s.mu.Unlock()
}

// Tags are the team's tags.
func (s *Server) Tags() []Tag {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Tag(nil), s.tags...)
}

// serveTags is GET and POST /_fake/tags.
func (s *Server) serveTags(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		tags := s.Tags()
		if tags == nil {
			tags = []Tag{}
		}
		respond(w, tags)
	case http.MethodPost:
		body := strings.TrimSpace(readAll(r))
		var list []Tag
		if body != "" && body != "null" {
			if err := json.Unmarshal([]byte(body), &list); err != nil {
				http.Error(w, `a JSON array of {"id": "...", "name": "..."}, or nothing`, http.StatusBadRequest)
				return
			}
			if list == nil {
				list = []Tag{}
			}
		}
		s.SetTags(list)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// graphTags answers Graph's List teamworkTags.
func (s *Server) graphTags(w http.ResponseWriter) {
	type item struct {
		ID          string `json:"id"`
		DisplayName string `json:"displayName"`
	}
	value := []item{}
	for _, t := range s.Tags() {
		value = append(value, item{t.ID, t.Name})
	}
	respond(w, map[string]any{"value": value})
}

// unknownTag is the message Teams answers (400) when an activity mentions a tag the team doesn't have, "" when
// every tag it mentions exists or no tags are set. The mentions are the card's msteams entities.
func (s *Server) unknownTag(activity []byte) string {
	if s.tags == nil {
		return ""
	}
	var a struct {
		Attachments []struct {
			Content struct {
				Msteams struct {
					Entities []struct {
						Mentioned struct {
							ID   string `json:"id"`
							Type string `json:"type"`
						} `json:"mentioned"`
					} `json:"entities"`
				} `json:"msteams"`
			} `json:"content"`
		} `json:"attachments"`
	}
	if json.Unmarshal(activity, &a) != nil {
		return ""
	}
	for _, at := range a.Attachments {
		for _, e := range at.Content.Msteams.Entities {
			if e.Mentioned.Type != "tag" {
				continue
			}
			found := false
			for _, t := range s.tags {
				found = found || t.ID == e.Mentioned.ID
			}
			if !found {
				return "Mentioned tag with ID " + e.Mentioned.ID + " doesn't exist in current team"
			}
		}
	}
	return ""
}
