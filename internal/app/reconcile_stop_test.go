package app

import (
	"context"
	"testing"

	"github.com/AVMG20/bitploy/internal/store/db"
)

// The reconciler lists the apps once per pass and stops containers of apps
// that should be stopped. A sleeping project that wakes during the pass was
// stopped in that list; its new containers must not be stopped again. The
// test service has no Docker: a stop would panic.
func TestReconcileStopRechecksTheApp(t *testing.T) {
	e := depTestSvc(t)
	ctx := context.Background()
	app := e.mustApp(t, CreateAppInput{})
	set := func(state string) {
		t.Helper()
		if err := e.s.Q.SetAppDesiredState(ctx, db.SetAppDesiredStateParams{DesiredState: state, Status: state, UpdatedAt: e.s.now(), ID: app.ID}); err != nil {
			t.Fatal(err)
		}
	}

	set("running") // woken up after the pass listed it as stopped
	e.s.stopIfStillStopped(ctx, app.ID, "bp-x-1")

	set("stopped")
	e.s.markBringing(ctx, app.ID, "starting") // being woken up right now
	e.s.stopIfStillStopped(ctx, app.ID, "bp-x-1")
	e.s.unmarkBringing(ctx, app.ID)

	l := e.s.appLock(app.ID) // started under the app lock right now
	l.Lock()
	e.s.stopIfStillStopped(ctx, app.ID, "bp-x-1")
	l.Unlock()
}
