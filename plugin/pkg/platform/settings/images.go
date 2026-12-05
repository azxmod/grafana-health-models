package settings

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ImagesLinked reads jsonData.teamsImages and jsonData.emailImages: whether the Teams cards and the emails show
// the graph image as a link into the images storage ("linked") rather than carry it ("embedded", the default, also
// when empty or "-"). A value that is neither is embedded too, and the error names it.
func ImagesLinked(jsonData []byte) (teams, email bool, err error) {
	var s struct {
		Teams string `json:"teamsImages"`
		Email string `json:"emailImages"`
	}
	_ = json.Unmarshal(jsonData, &s)
	var bad []string
	read := func(key, v string) bool {
		switch v = strings.ToLower(Unset(strings.TrimSpace(v))); v {
		case "", "embedded":
			return false
		case "linked":
			return true
		}
		bad = append(bad, fmt.Sprintf("%s %q", key, v))
		return false
	}
	teams, email = read("teamsImages", s.Teams), read("emailImages", s.Email)
	if len(bad) > 0 {
		err = fmt.Errorf("%s: use embedded or linked; the images are embedded", strings.Join(bad, ", "))
	}
	return teams, email, err
}

// SlackImagesLinked reads jsonData.slackImages: whether the Slack cards show the graph image as a link into the images
// storage ("linked") rather than upload it to Slack ("embedded", the default, also for anything else).
func SlackImagesLinked(jsonData []byte) bool {
	var s struct {
		Slack string `json:"slackImages"`
	}
	_ = json.Unmarshal(jsonData, &s)
	return strings.EqualFold(Unset(strings.TrimSpace(s.Slack)), "linked")
}
