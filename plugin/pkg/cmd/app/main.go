// Command app is the backend of the AzX Health Models app (azxmod-healthmodels-app).
package main

import (
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/app"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	healthapp "github.com/azxmod/grafana-health-models/pkg/app"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/sdklog"
)

// releaseOnExit is how long a stopping process gives its work in progress before it lets the state go.
const releaseOnExit = 5 * time.Second

func main() {
	sdklog.Use()
	// A clean stop lets the state's lock go at once, so the next process doesn't wait for it to expire
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, os.Interrupt)
	go func() {
		<-stop
		state.ReleaseAll(releaseOnExit)
		os.Exit(0)
	}()
	err := app.Manage("azxmod-healthmodels-app", healthapp.NewApp, app.ManageOpts{})
	state.ReleaseAll(releaseOnExit)
	if err != nil {
		log.DefaultLogger.Error(err.Error())
		os.Exit(1)
	}
}
