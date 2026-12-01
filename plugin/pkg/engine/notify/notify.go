package notify

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/images"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/rendering"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// defaultImagesContainer is the images storage account's container when the setting names none.
const defaultImagesContainer = "grafana-alert-images"

// ImagesStorage is the Azure Blob Storage account the cards' images are uploaded to (the app plugin's settings:
// imagesAccount, imagesContainer, and the key in secureJsonData); no account or key: cards have no images.
type ImagesStorage struct{ Account, Key, Container string }

// Notifier posts Grafana's alert notifications as our card, with the health graph focused on the alerted entity:
// Grafana's webhook contact point calls the app's resource POST /notify.
type Notifier struct {
	// channels is where the cards go (card.Poster), by kind: each gets every card. Teams is the bot, or the
	// Workflow link, which can't update cards; none: off
	channels map[string]card.Poster
	messages *records.Records // the plugin's records in the state: cards, intents, mutes, windows, held
	// pics draws the cards' images: the service account (nil Grafana: no images), the storage account (nil Images:
	// none), the Image theme and the Image rendering setting
	pics images.Renderer
	// teamsLinked and emailLinked are the Teams images and Email images settings (Options)
	teamsLinked, emailLinked, slackLinked bool
	// mu keeps a notification and the watcher (watch.go) from changing the same card at once
	mu sync.Mutex
	// ops are the operations the notifier follows, read on each use (the state's, pkg/app); nil: the defaults
	ops func() Operations
	// every is the datasource's intervals for the watcher (install.Loop)
	every atomic.Pointer[time.Duration]
	// baseURL is the address the cards link to when they know no other (Options.BaseURL)
	baseURL string
	// jobs are the notifications waiting for their images (delivery.go)
	jobs renderJobs
	// windows is the maintenance windows' scope (features/maintenance), asked by holdOf; nil: no windows
	windows WindowScope
	// channelsChecked is when the watcher last asked the channels whether they take cards (channelcheck.go)
	channelsChecked time.Time
	// rounds are the watcher steps of the mute and maintenance packages, run first in each round (watch.go)
	rounds []func(context.Context)
	// datasourceGone says whether a datasource is no longer there (Hooks.DatasourceGone)
	datasourceGone func(ctx context.Context, uid string) bool
	// firingNow reads the alerts with the labels that fire now (held.go); nil: none
	firingNow func(ctx context.Context, labels map[string]string) ([]card.Alert, error)
	// activeNow is firingNow with the silenced alerts too (the watcher's check that a card's alert is still there); nil: firingNow
	activeNow func(ctx context.Context, labels map[string]string) ([]card.Alert, error)
	// snap is the Alertmanager's alerts read for the watcher round in progress (ending.go); nil outside a round
	snap *activeSnapshot
	// releasing are the held groups being posted now (ReleaseHeld), by group
	releasing sync.Map
	// signer signs the cards' Resolve links (links.go); nil: cards have no Resolve
	signer *card.Signer
	// commitments remembers whether the entities of notifications are commitments, for the Following filter (follow.go)
	commitments commitmentCache
	// graphs reads a model's graph for it; nil: the datasource through grafana
	graphs graph.GraphReader
	// events is where the alerts' events go (events.go); nil: none. recordsKeep is how long they are kept, eventsPruned
	// when the lock holder last forgot the old ones
	events alertevents.Recorder
	// once stores the images of the notification being sent once (sendTo, under mu); nil between notifications
	once       *onceBlobs
	eventsKeep time.Duration
	// cooldown is how long after its card recovered an alert that fires again continues it (reopen.go); 0: never
	cooldown     time.Duration
	eventsPruned time.Time
}

// Operations are what people decide while running the plugin that the notifier follows (pkg/app keeps them in the
// state): Notifications on or off (off: nothing is posted or updated, the rules are paused), the teams that can
// receive cards with where they go (Teams), who gets a model's and an entity's card (Route; nil: every team, as the
// tests have it), who gets the card of no model (Owners), and ModelOff, whether a model's notifications are off (its
// model setting, which is the default; nil: none is): its firing notifications are dropped, its resolves still close
// its open cards.
type Operations struct {
	Notifications bool
	Teams         []Team
	// Route are the IDs of the teams that get the card of the model's entity (routes.go)
	Route func(modelID, entity string) []string
	// Targets are where each routed team's card of the model's entity goes when it isn't the team's own destination:
	// the channel its subscription names for the model (route.go); nil: every team's own
	Targets func(modelID, entity string) map[string]map[string]string
	// Channels are the channels the team's subscriptions name, for the Resolve page (a card in one is in a channel the
	// team owns); FollowChannels are those only Following copies go to; nil: none
	Channels       func(team string) []string
	FollowChannels func() []string
	// Owners are the IDs of the teams that own a model: the "can't read Azure" card goes to them
	Owners   func() []string
	ModelOff func(modelID string) bool
	// Copies are the Following teams that get a copy of the model's and entity's card, with where it goes and the filter
	// that lets a copy start (follow.go); nil: none
	Copies func(modelID, entity string) []ownership.Copy
	// OwnerCard is the ID of the team whose card of the model's entity is the owner's (the owner that doesn't also
	// act on the entity); "" when the owner's card is an acting team's; nil: none
	OwnerCard func(modelID, entity string) string
	// TeamName is the name of a Grafana team by its ID, kept with the alert's events; nil: none
	TeamName func(id string) string
	// OwnerTeam is the ID of the team that owns the model, "" for none: it gets no Following copy of its own model's cards; nil: none
	OwnerTeam func(modelID string) string
	// Owner is the name of the team that owns the model, for the enriched alert and the email; nil or "": no owner
	Owner func(modelID string) string
	// Tenant is the text the cards say of the model's tenant (its name, else its shortened key), looked up each time a
	// card is drawn, never kept in the alert's labels (a rename must not resolve and refire alerts); "" says nothing:
	// the models share one tenant, or it isn't known. nil: none
	Tenant func(modelID string) string
}

// operations are the operations now: Notifications on and no teams without any.
func (n *Notifier) operations() Operations {
	if n.ops == nil {
		return Operations{Notifications: true}
	}
	return n.ops()
}

// Reload reads the records again from the state while another instance holds it (the app before a read).
func (n *Notifier) Reload() { n.messages.Reload() }

// WindowScope is what the maintenance windows hold back (features/maintenance): holdOf asks it after the mute.
type WindowScope interface {
	// Hold is the window holding the notification back at now, mute-shaped as the card shows it (card.Muted with
	// Maintenance); nil when none does. It may read the model's graph: never called under n.mu.
	Hold(ctx context.Context, p card.Payload, now time.Time) *records.Mute
}

// Hooks are what the mute and maintenance packages add to the notifier: the windows' scope, and their watcher steps,
// run in this order at the start of each round, before the open cards are checked (an ended mute and a window that
// came due are applied first). pkg/app sets them once, before Start and before the resources serve.
type Hooks struct {
	Windows WindowScope
	Rounds  []func(context.Context)
	// DatasourceGone says whether a datasource (by UID) is no longer there: the resolve of its "can't read" alert is then
	// the end of its rule, not a recovery (nil: never)
	DatasourceGone func(ctx context.Context, uid string) bool
}

// Use sets the hooks.
func (n *Notifier) Use(h Hooks) {
	n.windows, n.rounds, n.datasourceGone = h.Windows, h.Rounds, h.DatasourceGone
}

// Records are the notifier's records, for the mute and maintenance packages.
func (n *Notifier) Records() *records.Records { return n.messages }

// Off is the Notifications operation switched off.
func (n *Notifier) Off() bool { return !n.operations().Notifications }

// Options are what the notifier posts with and the app plugin's settings it follows (a saved change makes a new app
// instance, so a new notifier); the operations it reads as they are.
type Options struct {
	// Graphs reads the models' graphs for the images and the watcher (in the plugin: the datasource through the app's
	// service account); nil: no images, no watcher
	Graphs graph.Querier
	// BaseURL is the address the cards link to when they know no other (in the plugin: the address the app calls Grafana
	// at); "": none
	BaseURL string
	// Channels are where the cards go, by kind; none: posting is off
	Channels map[string]card.Poster
	// State is the state the records are kept in (pkg/engine/state); required
	State *state.Store
	// Operations reads the operations now; nil: the defaults
	Operations func() Operations
	// NoImages is the Image rendering setting switched off
	NoImages bool
	// ImageTheme is the Image theme setting: dark (the default), light or both (rendering.Themes)
	ImageTheme string
	// Images is where the images are uploaded
	Images ImagesStorage
	// TeamsImagesLinked and EmailImagesLinked are the Teams images and Email images settings: Linked shows the
	// image as the storage link, else it is carried (a data URI in a Teams card, an attachment in an email)
	TeamsImagesLinked, EmailImagesLinked, SlackImagesLinked bool
	// ResolveSecret is the secret the Resolve links are signed with (derived key, card.NewSigner); "": no Resolve
	ResolveSecret string
	// RecordsRetention is how long closed cards, ended mutes and old deliveries are kept, HistoryRetention how long ended
	// maintenance windows; 0: the defaults, negative: forever
	RecordsRetention, HistoryRetention time.Duration
	// TimelineRetention is how long the alert events are kept; 0: the default, negative: forever
	TimelineRetention time.Duration
	// ReopenWithin is how long after its card recovered an alert that fires again is the same incident and card, marked
	// flapping (the reopenWithin setting, whose default the app passes); 0 or less: never
	ReopenWithin time.Duration
	// FiringNow reads the alerts with the labels that fire now (held.go); nil: none (a held notification can't be posted).
	// The plugin gives Grafana's Alertmanager, tests their own
	FiringNow func(ctx context.Context, labels map[string]string) ([]card.Alert, error)
	// ActiveNow is FiringNow with the alerts a silence holds back; nil: FiringNow's (checkGone). A silenced alert is
	// still active, so its card never closes as gone
	ActiveNow func(ctx context.Context, labels map[string]string) ([]card.Alert, error)
	// Events records what happens to each alert for its timeline (pkg/features/timeline); nil: nothing is recorded
	Events alertevents.Recorder
}

// New is the notifier of the options, with its records in the state and the images in the images account.
func New(o Options) *Notifier {
	st := o.State
	n := &Notifier{channels: o.Channels, ops: o.Operations,
		pics:    images.Renderer{Graphs: o.Graphs, NoImages: o.NoImages, Theme: rendering.NormalizeTheme(o.ImageTheme)},
		baseURL: o.BaseURL, messages: records.New(st), firingNow: o.FiringNow, activeNow: o.ActiveNow, events: o.Events, signer: card.NewSigner(o.ResolveSecret)}

	n.teamsLinked, n.emailLinked, n.slackLinked = o.TeamsImagesLinked, o.EmailImagesLinked, o.SlackImagesLinked
	n.pics.Attaches = n.attachesImages
	n.pics.Embeds = n.embedsImages
	n.pics.Uploads = n.needsLinks
	n.pics.Tenant = n.tenantOfModel
	n.cooldown = max(o.ReopenWithin, 0)
	n.eventsKeep = retentionOf(o.TimelineRetention, records.DefaultTimelineRetention)
	if o.Events != nil {
		n.pics.Blobs = o.Events
	}
	n.messages.SetRetention(retentionOf(o.RecordsRetention, records.DefaultRecordsRetention), retentionOf(o.HistoryRetention, records.DefaultHistoryRetention))
	if n.channels == nil {
		n.channels = map[string]card.Poster{}
	}
	// A team's contact point is a target in this channel (routes.go): without one, nothing is posted to it
	n.channels[card.KindEnriched] = enrichedChannel{}
	if account, key := o.Images.Account, o.Images.Key; account != "" && key != "" {
		container := o.Images.Container
		if container == "" {
			container = defaultImagesContainer
		}
		store, err := images.NewImageStore(account, key, container)
		if err != nil {
			slog.Error("Alert images are off: the storage account settings are invalid", "error", err)
		} else {
			n.pics.Images = store
		}
	}
	return n
}

// HandleNotify answers Grafana's webhook. An error status makes Grafana log "Notify for alerts failed" (the Container Apps example's
// heartbeat alert) and send it again on the next flush; a missing image doesn't fail the post. A notification that
// gets images is posted once they're rendered: in this call when they're ready within answerWait, else on a later
// flush (deliverRendered, delivery.go).
func (n *Notifier) HandleNotify(w http.ResponseWriter, r *http.Request) {
	var p card.Payload
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&p); err != nil {
		http.Error(w, "invalid notification: "+err.Error(), http.StatusBadRequest)
		return
	}
	sanitize(r.Context(), &p)
	// The enriched alerts (the rule in pkg/features/install, enriched.go) are not ours to turn into a card again, whichever
	// contact point a notification policy sends them to
	p.Alerts = slices.DeleteFunc(p.Alerts, func(a card.Alert) bool { return a.Labels[card.EnrichedLabel] != "" })
	if len(p.Alerts) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if firing, gone := n.readErrorOfGoneDatasource(r.Context(), p); gone && firing {
		w.WriteHeader(http.StatusNoContent) // the datasource is gone: no card for what its rule said before it went
		return
	}
	if n.otherRuleStillFires(r.Context(), p) {
		w.WriteHeader(http.StatusNoContent) // the model's route moved: the card goes on, with the new rule's alert
		return
	}
	n.numberFiring(p)
	n.endResolved(p)
	if n.Off() || n.modelOff(p) {
		// Notifications are off (for the model): its alerts stop firing in the datasource, and those resolves still
		// close the open cards (updated in place, nothing posted); anything else is dropped
		if err := n.closeWhileOff(r.Context(), p); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway) // Grafana sends it again
			return
		}
		n.sentWithoutImages(card.GroupKey(p))
		w.WriteHeader(http.StatusNoContent)
		return
	}
	why, ok := card.WhyOfPayload(p)
	if _, gone := n.readErrorOfGoneDatasource(r.Context(), p); !ok && gone {
		why, ok = card.WhyRemoved, true
	}
	if ok {
		// Grafana paused or deleted the rule: its alerts resolve, but the commitment may still fail
		if err := n.endGroup(r.Context(), p, why); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		n.sentWithoutImages(card.GroupKey(p))
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if len(n.channels) == 0 {
		http.Error(w, "no channel: set the Teams bot in the app plugin's settings, or a team's Workflow link", http.StatusServiceUnavailable)
		return
	}
	if len(n.destinations(p, nil)) == 0 && len(n.copiesOf(p)) == 0 {
		// No team gets it (routes.go): listed on the Configuration page; Grafana needn't send it again
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if n.holdResolve(r.Context(), p) {
		w.WriteHeader(http.StatusNoContent) // an escalation's resolve (escalation.go)
		return
	}
	if !n.drawn(r.Context(), p) {
		// Held back by a mute: nothing to draw
		if err := n.send(r.Context(), p, card.GraphImage{}, nil); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		n.sentWithoutImages(card.GroupKey(p))
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if n.pics.Renders(p) {
		n.deliverRendered(w, r, p)
		return
	}
	// No graph images: the nested models' states and the dependencies only, then the card
	image, path := n.imagesOf(r.Context(), p, false)
	if err := n.send(r.Context(), p, image, path); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	n.sentWithoutImages(card.GroupKey(p))
	w.WriteHeader(http.StatusNoContent)
}

// modelOff is whether the notification's model has its notifications off (Operations.ModelOff).
func (n *Notifier) modelOff(p card.Payload) bool {
	lead, _ := p.Lead()
	off := n.operations().ModelOff
	return off != nil && lead.Labels["model_id"] != "" && off(lead.Labels["model_id"])
}

// retentionOf is an option's retention: 0 is the default, negative forever (0 for the records).
func retentionOf(d, def time.Duration) time.Duration {
	switch {
	case d == 0:
		return def
	case d < 0:
		return 0
	}
	return d
}
