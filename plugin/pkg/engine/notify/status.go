package notify

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// notificationStatus is what the Configuration page shows about posting (resource GET /notifications): whether
// it's on, the channels, the images' state and the active mutes.
type notificationStatus struct {
	Notifications  bool     `json:"notifications"`
	Channels       []string `json:"channels"`
	RenderingOn    bool     `json:"renderingOn"`
	ImageStorage   bool     `json:"imageStorage"`
	ServiceAccount bool     `json:"serviceAccount"` // renders need the app's service account
	// LinkedImages is how many destinations need the images storage: the Teams bot with Teams images Linked, the email
	// with Email images Linked (each when set up), the Workflow links
	LinkedImages int          `json:"linkedImages"`
	Renderer     renderStatus `json:"rendering"`
	Mutes        []muteRow    `json:"mutes"`
}

// renderStatus is the rendering as the app runs it: how many notifications wait for their images.
type renderStatus struct {
	Waiting int `json:"waiting"`
}

type muteRow struct {
	Card string `json:"card"`
	// Team is the Grafana team whose card is muted
	Team string `json:"team,omitempty"`
	records.Mute
}

// HandleNotifications is the resource GET /notifications: the posting status for the Configuration page
// (notificationStatus).
func (n *Notifier) HandleNotifications(w http.ResponseWriter, r *http.Request) {
	// Who muted what and why: Editors and Admins, like the mute resource; the caller checks (pkg/app)
	s := notificationStatus{Notifications: !n.Off(), RenderingOn: !n.pics.NoImages, ImageStorage: n.pics.Images != nil,
		ServiceAccount: n.pics.Graphs != nil, Channels: []string{}, Mutes: []muteRow{}}
	for _, kind := range slices.Sorted(maps.Keys(n.channels)) {
		s.Channels = append(s.Channels, n.channels[kind].Name())
	}
	s.LinkedImages = n.linkedSettings()
	s.Renderer = renderStatus{Waiting: n.jobs.waiting()}
	now := time.Now()
	for group, m := range n.messages.AllMutes() {
		if m.Active(now) {
			team, _ := card.SplitTeamGroup(group)
			if id, ok := card.FollowOf(team); ok {
				team = id
			}
			s.Mutes = append(s.Mutes, muteRow{card.MuteKey(group), team, *m.Shown()})
		}
	}
	slices.SortFunc(s.Mutes, func(a, b muteRow) int { return b.At.Compare(a.At) })
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s)
}
