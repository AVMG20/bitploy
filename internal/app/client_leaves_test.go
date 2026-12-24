package app

import (
	"context"
	"testing"
	"time"

	"github.com/AVMG20/bitploy/internal/dockerx"
)

// A restart that waited for the app lock (behind a backup) must look again
// whether a deployment started meanwhile: both would start a container on
// the same /data.
func TestRestartBehindABackupYieldsToADeploy(t *testing.T) {
	e := depTestSvc(t)
	f := e.withDocker(t)
	a := e.mustApp(t, CreateAppInput{Volume: true, Type: "worker"})
	f.live(t, e, a)
	l := e.s.appLock(a.ID) // the backup
	l.Lock()
	res := make(chan error, 1)
	go func() { _, err := e.s.RestartApp(context.Background(), e.user, a.Slug); res <- err }()
	time.Sleep(200 * time.Millisecond)
	e.s.tryBusy(a.ID, "dep_new", func() {})
	l.Unlock()
	if err := <-res; depCode(err) != "app_busy" {
		t.Errorf("restart: %v, want app_busy", err)
	}
	if n := f.count("container stop"); n != 0 {
		t.Errorf("the restart stopped %d containers of an app that is being deployed", n)
	}
}

// Closing the browser tab (the request's context ends) in the middle of a
// restart or start must not leave the app without a container.
func TestRestartSurvivesAClientThatLeaves(t *testing.T) {
	for _, action := range []string{"restart", "start"} {
		t.Run(action, func(t *testing.T) {
			e := depTestSvc(t)
			f := e.withDocker(t)
			a := e.mustApp(t, CreateAppInput{Type: "worker"})
			name := f.live(t, e, a)
			do := e.s.RestartApp
			if action == "start" {
				e.exec(t, `UPDATE apps SET desired_state = 'stopped', status = 'stopped' WHERE id = ?`, a.ID)
				f.containers[name].running = false
				do = func(ctx context.Context, ac Actor, ref string, _ ...string) (App, error) {
					return e.s.StartApp(ctx, ac, ref)
				}
			}
			f.stopTakes, f.stopping = 100*time.Millisecond, make(chan string, 1)
			ctx, cancel := context.WithCancel(context.Background())
			go func() { <-f.stopping; cancel() }()
			if _, err := do(ctx, e.user, a.Slug); err != nil {
				t.Logf("%s: %v", action, err)
			}
			time.Sleep(2 * f.stopTakes) // a stop that went on in the daemon
			if !f.running(name) {
				t.Error("the app does not run")
			}
			if row, _ := e.s.Q.GetApp(context.Background(), a.ID); row.DesiredState != "running" || row.Status != "running" {
				t.Errorf("app is %s/%s", row.DesiredState, row.Status)
			}
		})
	}
}

// Deleting removes the containers and the volume first, so the rows must go
// too when the client leaves halfway.
func TestDeleteSurvivesAClientThatLeaves(t *testing.T) {
	e := depTestSvc(t)
	f := e.withDocker(t)
	a := e.mustApp(t, CreateAppInput{Volume: true, Type: "worker"})
	f.live(t, e, a)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.onCall = func(call string) {
		if call == "volume delete "+dockerx.VolumeName(a.Slug) {
			cancel()
		}
	}
	if err := e.s.DeleteApp(ctx, e.user, a.Slug, a.Slug); err != nil {
		t.Errorf("delete: %v", err)
	}
	if _, err := e.s.Q.GetApp(context.Background(), a.ID); err == nil {
		t.Error("the data is gone but the app is still there")
	}
}
