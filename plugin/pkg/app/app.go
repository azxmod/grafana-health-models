package app

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"sync/atomic"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/instancemgmt"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
	"github.com/grafana/grafana-plugin-sdk-go/backend/resource/httpadapter"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/email"
	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/rendering"
	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/features/catalogs"
	"github.com/azxmod/grafana-health-models/pkg/features/customeval"
	"github.com/azxmod/grafana-health-models/pkg/features/custommodels"
	"github.com/azxmod/grafana-health-models/pkg/features/devseed"
	"github.com/azxmod/grafana-health-models/pkg/features/diagnostics"
	"github.com/azxmod/grafana-health-models/pkg/features/install"
	"github.com/azxmod/grafana-health-models/pkg/features/maintenance"
	"github.com/azxmod/grafana-health-models/pkg/features/models"
	"github.com/azxmod/grafana-health-models/pkg/features/mute"
	"github.com/azxmod/grafana-health-models/pkg/features/promsources"
	"github.com/azxmod/grafana-health-models/pkg/features/recorder"
	"github.com/azxmod/grafana-health-models/pkg/features/resolve"
	"github.com/azxmod/grafana-health-models/pkg/features/settingsapi"
	"github.com/azxmod/grafana-health-models/pkg/features/settled"
	"github.com/azxmod/grafana-health-models/pkg/features/teammembers"
	"github.com/azxmod/grafana-health-models/pkg/features/teamsettings"
	"github.com/azxmod/grafana-health-models/pkg/features/tenants"
	"github.com/azxmod/grafana-health-models/pkg/features/timeline"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/dbsetup"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
	"github.com/azxmod/grafana-health-models/pkg/platform/routes"
	"github.com/azxmod/grafana-health-models/pkg/platform/settings"
	"github.com/azxmod/grafana-health-models/pkg/platform/tagread"
)

// App is one instance of the app; Grafana makes a new one when the app's settings change.
type App struct {
	backend.CallResourceHandler
	cancel context.CancelFunc
	// state is the state (pkg/engine/state): the instance works (posts, watches, evaluates) only while it holds it
	state *state.Store
	ops   *operations.Store
	// access answers who is in which Grafana team (pkg/platform/access)
	access *access.Access
	// grafana is the app's service account (nil: none)
	grafana  *grafana.Client
	notifier *notify.Notifier
	// conn and posters are the connections as this instance runs them
	conn    settings.Connections
	posters map[string]card.Poster
	// tagReader reads the tags the teams mention (pkg/platform/tagread)
	tagReader *tagread.Reader
	// database is the app's own database (database.go); it may be unopened or failed, the app runs without it
	database *dbsetup.Database
	// kick wakes the sync loop when the operations change (Notifications pauses or resumes the rules)
	kick chan struct{}

	// notifyLogin is the login of the app's own service account (a string), which the alert webhook signs in as, once
	// Grafana has said it (appLogin); whoami replaces the question in tests
	notifyLogin atomic.Value
	whoami      func(context.Context) (grafana.Identity, error)

	// models, catalogs and teams serve the models', the resource types' and the teams' resources
	models   *models.API
	catalogs *catalogs.API
	tenants  *tenants.API
	// tenantText is the tenant fact of a model's cards (tenants.Resolver)
	tenantText func(modelID string) string
	teams      *teamsettings.API

	// names are the teams' names as last read (teamName)
	names audit.Names

	// loop installs the dashboards, library panels and alert rules and keeps them on the datasources' intervals
	loop *install.Loop
}

var _ instancemgmt.InstanceDisposer = (*App)(nil)

// NotHolderCode is the code in the 503 a writing request gets on a replica that sees another one holding the state:
// the pages send such a save again (src/backend.ts), as the load balancer may bring it to the holder.
const NotHolderCode = "not-holder"

// holdWait is how long a request that may write waits for the instance to hold the state (the previous instance
// of this process lets it go once its work in progress ends), under Grafana's 30 s for a webhook.
const holdWait = 20 * time.Second

// NewApp opens the state and waits for its lock in the background; once the instance holds it, it installs the
// dashboards and rules, starts the watcher and the custom models' evaluator. Grafana creates the instance on the app's
// first request (the frontend makes one on page load, see src/module.tsx), and passes its URL and the service
// account's token with each request.
func NewApp(ctx context.Context, inst backend.AppInstanceSettings) (instancemgmt.Instance, error) {
	a := &App{loop: install.NewLoop(), kick: make(chan struct{}, 1)}
	client, err := grafana.New(ctx, inst.JSONData)
	a.grafana = client
	// The previous instance of this process (a settings save) hands the state over now, not when it's disposed
	dbCfg, dbErr := settings.Database(inst.JSONData, inst.DecryptedSecureJSONData)
	a.database = dbsetup.Open(context.Background(), dbCfg, dbErr, db.Open)
	src := a.database.Source()
	state.HandOver()
	a.state = state.Open(src)
	// The app's settings (jsonData); a saved change makes a new instance
	conn := settings.Parse(inst.JSONData, inst.DecryptedSecureJSONData)
	switch {
	case conn.GrafanaURLErr != nil:
		log.DefaultLogger.Error("The Grafana address of the app's settings is refused; the app can't call Grafana until it is fixed", "error", conn.GrafanaURLErr)
	case conn.GrafanaURL != "":
		if u, err := url.Parse(conn.GrafanaURL); err == nil {
			log.DefaultLogger.Info("The app calls Grafana at the address of its settings", "host", u.Host)
		}
	}
	if conn.StateKeyErr != nil {
		log.DefaultLogger.Error("The state encryption key is invalid; the teams' Workflow links can't be opened or saved", "error", conn.StateKeyErr)
	}
	a.ops = operations.New(a.state, conn.StateKey)
	a.ops.EmailChannel = conn.SMTP.Configured() && conn.SMTPErr == nil
	a.access = access.New(client)
	// The datasources of the type: every model is read through one of them (pkg/platform/dsroute)
	var router *dsroute.Router
	var lists dsroute.Lister
	if client != nil {
		router = dsroute.New(client)
		router.Seed, lists = recorder.StoredModels(a.database.Handle), router
	}
	a.tenantText = (&tenants.Resolver{Lists: lists, Ops: a.ops}).Text
	rs := rendering.ParseSettings(inst.JSONData)
	// Alert notifications work without the service account too, only without images
	a.conn, a.posters = conn, channels(conn)
	a.tagReader = a.newTagReader()
	retention := settings.ReadRetentions(inst.JSONData)
	teamsLinked, emailLinked, imagesErr := settings.ImagesLinked(inst.JSONData)
	if imagesErr != nil {
		log.DefaultLogger.Warn("An images setting is refused", "error", imagesErr)
	}
	var graphs graph.Querier
	var baseURL string
	var firingNow, activeNow func(context.Context, map[string]string) ([]card.Alert, error)
	if client != nil {
		graphs, baseURL, firingNow, activeNow = client, client.BaseURL(), client.FiringNow, client.ActiveNow
	}
	events := timeline.Store{H: a.database.Handle}
	n := notify.New(notify.Options{TeamsImagesLinked: teamsLinked, EmailImagesLinked: emailLinked, SlackImagesLinked: settings.SlackImagesLinked(inst.JSONData), RecordsRetention: foreverIfZero(retention.Records), HistoryRetention: foreverIfZero(retention.History), TimelineRetention: foreverIfZero(retention.Timeline), ReopenWithin: settings.ReopenWithin(inst.JSONData),
		Graphs: graphs, BaseURL: baseURL, FiringNow: firingNow, ActiveNow: activeNow, Channels: a.posters, State: a.state,
		Operations: a.notifierOperations, NoImages: !rs.Enabled, ImageTheme: rs.ImageTheme,
		Images: conn.Images, ResolveSecret: resolveSecret(conn), Events: events})
	a.teams = &teamsettings.API{Lists: lists, Ops: a.ops, Access: a.access, Names: &a.names, Notifier: n, Grafana: client,
		HasBot:      func() bool { _, ok := a.posters[card.KindTeams]; return ok },
		HasEmail:    func() bool { _, ok := a.posters[card.KindEmail]; return ok },
		HasSlack:    func() bool { _, ok := a.posters[card.KindSlack]; return ok },
		StateKeyErr: func() error { return a.conn.StateKeyErr }, SaveFailed: a.saveFailed, Kick: a.kickSync}
	a.ops.MembersReach = a.teams.MembersReachable
	if ch, ok := a.posters[card.KindEmail].(*email.Channel); ok {
		ch.Addresses, ch.Members, ch.LinkedImages = a.teams.TeamEmails, a.teams.MemberEmails, emailLinked
	}
	// Mute and the maintenance windows: their resources here, their watcher steps and the windows' scope in the notifier
	mutes := mute.New(n, a.access.MayMute)
	a.models = &models.API{Ops: a.ops, Access: a.access, Names: &a.names, Lists: lists,
		ValidChannel: a.teams.ValidChannel, SaveFailed: a.saveFailed, Kick: a.kickSync}
	a.catalogs = &catalogs.API{Ops: a.ops, SaveFailed: a.saveFailed}
	a.tenants = &tenants.API{Ops: a.ops, SaveFailed: a.saveFailed}
	windows := maintenance.New(n, maintenance.Options{Grafana: client, Lists: lists, May: a.models.MayMaintain})
	a.models.Forget = windows.ForgetModel
	n.Use(notify.Hooks{Windows: windows, Rounds: []func(context.Context){mutes.Round, windows.Round}, DatasourceGone: router.Gone})
	a.notifier = n
	rec := recorder.NewForApp(client, router, a.database.Handle, retention.History)
	names := nameReader(client, router, lists)
	names.Tags = func(ctx context.Context, team, chat, channel string) ([]settingsfile.TagRef, string) {
		return a.tagReader.Lookup(ctx, a.ops.Get().Teams[team], chat == "slack", channel)
	}
	sf := a.settingsFile(client, names, lists, n)
	dir, dirProblem := directoryClient(conn)
	gs := a.groupSync(client, dir, dirProblem)
	diag := diagnostics.New(diagnostics.Deps{State: a.state, Router: router, Ops: a.ops, Database: a.database,
		SettingsNotes: func(ctx context.Context) []settingsfile.Note { return append(sf.Notes(ctx), gs.Notes(ctx)...) },
		Deliveries:    n.Records().AllDeliveries, OpenCards: n.Records().Open, TeamName: a.teamName, TeamGone: a.teamGone,
		Conn: conn, Rendering: rs.Enabled, Posters: a.posters,
		Retention: retention.History, FlapChanges: settings.FlapChanges(inst.JSONData)})
	if rec != nil {
		diag.Failing = rec.Failing
	}
	if dir != nil {
		diag.DirectoryCheck = dir.Check
	} else if dirProblem != "" {
		diag.DirectoryCheck = func(context.Context) error { return errors.New(dirProblem) }
	}
	mux := http.NewServeMux()
	wrap := routes.Wrap{Reads: a.reads, Writes: a.writes}
	if os.Getenv(devseed.EnvKey) == "true" {
		(&devseed.API{Seeder: &devseed.Seeder{H: a.database.Handle, Events: events, Records: n.Records()}}).Routes(mux, wrap)
	}
	// The custom models: the folder's and the ones made through the API (read by the evaluator here, by the datasource
	// through GET custom/definitions)
	customSrc := custom.New(custom.Dir())
	cmodels := &custommodels.API{Ops: a.ops, Folder: customSrc.FolderFiles, FolderFile: customSrc.FolderFile, Loaded: customSrc.Loaded, Unavailable: a.stateUnreadable, SaveFailed: a.saveFailed}
	customSrc.SetStored(cmodels)
	sapi := &settingsapi.API{Ops: a.ops, Names: names, ValidChannel: a.teams.ValidChannel, StateKeyErr: func() error { return a.conn.StateKeyErr },
		DropDelivery: func(team, kind string) { _ = n.Records().DropDelivery(team, kind) }, SaveFailed: a.saveFailed, Kick: a.kickSync, ForgetTeams: a.forgetTeam}
	if client != nil {
		sapi.ContactPoints = client.ContactPointNames
	}
	sapi.Routes(mux, wrap)
	cmodels.Routes(mux, wrap)
	mux.HandleFunc("GET /dashboards", a.handleDashboards)
	mux.HandleFunc("GET /operations", a.handleGetOperations)
	inbox := a.notifyInbox(n)
	mux.HandleFunc("POST /notify", a.notifyCaller(a.notifyOrStore(inbox, a.writes(n.HandleNotify))))
	mux.HandleFunc("GET /notifications", a.reads(editors(n.HandleNotifications, false)))
	mux.HandleFunc("GET /open-cards", a.reads(editors(n.HandleOpenCards, true)))
	diag.Routes(mux, wrap)
	resolver := resolve.New(n, a.access.MayMute, a.access.MayEditTeam, resolve.DatasourceFired(client, router))
	resolver.Readable = resolve.DatasourceReadable(client, router)
	resolver.Routes(mux, wrap)
	(&timeline.Timeline{Store: events, N: n, TeamName: a.teamName}).Routes(mux, wrap)
	mutes.Routes(mux, wrap)
	a.catalogs.Routes(mux, wrap)
	a.tenants.Routes(mux, wrap)
	a.teams.Routes(mux, wrap)
	(&teammembers.API{Ops: a.ops, Access: a.access, H: a.database.Handle}).Routes(mux, wrap)
	a.mentions().Routes(mux, wrap)
	a.models.Routes(mux, wrap)
	windows.Routes(mux, wrap)
	// The custom models' evaluator (custom.go) runs as long as this instance holds the state
	bg, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	ev := customeval.New(customSrc, client, inst.JSONData, a.database.Handle)
	if ev != nil {
		if router != nil {
			ev.SetRemote(customeval.Remote{Frames: router.QueryFramesAll})
		}
		diag.NestingProblems = ev.NestingProblems
	}
	customeval.Register(mux, ev)
	customeval.RegisterAnnotations(mux, client)
	recorder.RegisterHistory(mux, a.database.Handle)
	recorder.RegisterSnapshots(mux, a.database.Handle)
	settled.Register(mux, a.database.Handle, time.Now)
	if client != nil {
		promsources.Register(mux, client)
		dsroute.Register(mux, router)
		diag.Frames = func(ctx context.Context, queryType string) ([]frames.Frame, error) {
			return router.QueryFramesAll(ctx, map[string]any{"queryType": queryType})
		}
	}
	a.CallResourceHandler = httpadapter.New(externalURL(jsonOnly(mux)))
	if err != nil {
		a.loop.SetStatus(install.Status{State: "error", Folder: ids.FolderTitle, Error: err.Error()})
	}

	// One active writer: the evaluator, the sync loop and the watcher run while this instance holds the state
	var work []func(context.Context)
	if ev != nil {
		work = append(work, func(ctx context.Context) {
			ev.Reset() // another instance evaluated meanwhile, if this is a retake
			ev.Run(ctx)
		})
	}
	// What the replicas without the state stored for it (notifyOrStore)
	work = append(work, inbox.Run, sf.Run, gs.Run)
	if rec != nil {
		work = append(work, func(ctx context.Context) {
			rec.Reset() // another instance recorded meanwhile, if this is a retake
			rec.Run(ctx)
		})
	}
	if err == nil {
		a.loop.Client, a.loop.Notifier, a.loop.Kick, a.loop.Teams = client, n, a.kick, a.enrichedTeams
		if router != nil {
			a.loop.Datasources = router.Datasources
		}
		a.loop.Round = func(ctx context.Context) {
			a.teams.Prune(ctx)
			a.models.Prune(ctx)
		}
		work = append(work, a.loop.Run, n.Start)
	}
	go whileHolding(bg, a.state, work...)
	return a, nil
}

// Dispose stops the instance's work when Grafana replaces it, and lets the state go once the work begun has
// ended, for the next instance to take.
func (a *App) Dispose() {
	if a.cancel != nil {
		a.cancel()
	}
	// The lease is given up in the database before the connection goes. Work in progress holds it back (up to
	// releaseWait); Dispose waits only a moment for it.
	released := make(chan struct{})
	go func() {
		defer close(released)
		a.state.Release()
		if a.database != nil {
			a.database.Close()
		}
	}()
	select {
	case <-released:
	case <-time.After(time.Second):
	}
}

// writes wraps a resource that may write the state: it waits (holdWait) for this instance to hold the file and
// counts as work its release waits for. 503 "No database: <reason>" when the state can't be used (no database,
// still opening); 503 when another instance still holds it (at once when it is a replica that keeps it): Grafana
// sends a notification again on its next flush, and a retry through the load balancer may reach the holder.
func (a *App) writes(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// No database: answer at once, there is nothing to wait for
		if !a.state.Holding() {
			if why := a.state.ReadError(); why != "" {
				reply.Fail(w, http.StatusServiceUnavailable, "No database: "+why)
				return
			}
		}
		// Another replica holds the state and keeps it: this request can't be served here, and waiting would not help.
		// There is no address to forward it to (replicas have none of their own behind the load balancer), so it
		// answers at once and the caller's retry, sent through the load balancer, may reach the holder.
		if a.state.OtherHolds() {
			w.Header().Set("Retry-After", "1")
			reply.SendJSON(w, http.StatusServiceUnavailable, map[string]string{"code": NotHolderCode, "message": "Another replica of the plugin holds the state and does the writing; try again"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), holdWait)
		err := a.state.Wait(ctx)
		cancel()
		var done func()
		if err == nil {
			done, err = a.state.Begin()
		}
		if err != nil {
			http.Error(w, "another instance of the plugin holds its state (a settings save or a second Grafana); try again", http.StatusServiceUnavailable)
			return
		}
		defer done()
		h(w, r)
	}
}

// reads wraps a resource that reads the records: while another instance holds the state, the kinds that changed are read
// again from it first.
func (a *App) reads(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.notifier.Reload()
		h(w, r)
	}
}

// kickSync wakes the sync loop.
func (a *App) kickSync() {
	select {
	case a.kick <- struct{}{}:
	default:
	}
}

// foreverIfZero is a retention as the notifier's options take it: 0 (forever) is negative there, 0 meaning the default.
func foreverIfZero(d time.Duration) time.Duration {
	if d == 0 {
		return -1
	}
	return d
}

// saveFailed answers a save of the operations that failed (reply.SaveFailed), with the state's problem for a read-only one.
func (a *App) saveFailed(w http.ResponseWriter, err error) { saveFailed(w, a.state, err) }

// teamGone is whether Grafana's teams could be read and the team is not among them (access.TeamGone).
func (a *App) teamGone(ctx context.Context, id string) bool {
	return access.TeamGone(ctx, a.access, id)
}

// teamName is the team's name in Grafana (audit.Names.Team over this instance's access).
func (a *App) teamName(ctx context.Context, id string) string {
	return a.names.Team(ctx, a.access, id)
}

// enrichedTeams are the teams with a contact point that Grafana still has (install.EnrichedTeams).
func (a *App) enrichedTeams(ctx context.Context) []install.EnrichedTeam {
	return install.EnrichedTeams(ctx, a.ops.Get().Teams, a.teams.ContactPointMissing, a.teamName)
}

// handleDashboards reports what the dashboard install did (resource GET /dashboards).
func (a *App) handleDashboards(w http.ResponseWriter, _ *http.Request) {
	reply.SendJSON(w, http.StatusOK, a.loop.Status())
}

// stateUnreadable is why the custom models made through the API can't be answered: the database is opening or failed, or
// the state can't be read. "": it can, also when the app has no database (nothing can be stored, so the list is known to
// be empty).
func (a *App) stateUnreadable() string {
	if a.database.NotSet() {
		return ""
	}
	return a.state.ReadError()
}
