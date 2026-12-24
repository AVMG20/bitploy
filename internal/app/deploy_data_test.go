package app

import (
	"context"
	"testing"
	"time"

	"github.com/AVMG20/bitploy/internal/deploy"
	"github.com/AVMG20/bitploy/internal/dockerx"
	"github.com/AVMG20/bitploy/internal/store/db"
)

// A /data app stops its old container before the new one starts. Cancelling
// the deployment while that stop is under way must bring the old version
// back: Docker finishes the stop even when bitploy hangs up.
func TestCancelWhileTheOldContainerStops(t *testing.T) {
	e := depTestSvc(t)
	f := e.withDocker(t)
	a := e.mustApp(t, CreateAppInput{Volume: true, Type: "worker"})
	old := f.live(t, e, a)
	f.stopTakes, f.stopping = 300*time.Millisecond, make(chan string, 1)

	p := e.pipelineFor(t, a, deploy.BuildKindDockerfile)
	p.image = dockerx.ImageName(a.Slug, 2)
	ctx, cancel := context.WithCancel(context.Background())
	e.s.tryBusy(a.ID, p.dep.ID, cancel)
	go func() {
		<-f.stopping
		e.s.requestCancel(p.dep.ID, e.user)
	}()
	ae := p.start(ctx)
	p.finish(ctx, ae)
	time.Sleep(2 * f.stopTakes) // a stop that went on in the daemon

	if !f.running(old) {
		t.Error("the old version was left stopped after the cancel")
	}
	d, err := e.s.Q.GetDeployment(context.Background(), p.dep.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.State != "cancelled" {
		t.Errorf("deployment is %s (%s: %s), want cancelled", d.State, d.ErrorCode.String, d.ErrorMessage.String)
	}
}

// A backup or restore works on /data under the app lock. A deployment that
// was started meanwhile waits for it: before that its before-deploy command
// and its new container used the volume while it was emptied and unpacked.
func TestDeployWaitsForARestoreOfItsData(t *testing.T) {
	e := depTestSvc(t)
	a := e.mustApp(t, CreateAppInput{Volume: true})
	e.setCommands(t, a, "migrate", "")
	fake := &fakeHooks{}
	e.s.hookRunner = fake
	used := func() int {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return len(fake.calls)
	}

	l := e.s.appLock(a.ID) // the restore
	l.Lock()
	p := e.pipelineFor(t, a, deploy.BuildKindDockerfile)
	done := make(chan struct{})
	go func() { defer close(done); p.start(context.Background()) }()
	time.Sleep(400 * time.Millisecond)
	if used() != 0 {
		t.Fatal("the deployment used /data while a restore held the app")
	}
	// bitploy restarted in the middle of a restore: it is undone first.
	marker := func(id string) {
		if err := e.s.Q.SetRestoreMarker(context.Background(), db.SetRestoreMarkerParams{RestoreBackupID: id, ID: a.ID}); err != nil {
			t.Fatal(err)
		}
	}
	marker("bak_1")
	l.Unlock()
	time.Sleep(400 * time.Millisecond)
	if used() != 0 {
		t.Fatal("the deployment used /data before an interrupted restore was undone")
	}
	marker("")
	<-done
	if used() != 1 {
		t.Errorf("before-deploy ran %d times after the restore, want 1", used())
	}

	// A cancel ends the wait.
	l.Lock()
	defer l.Unlock()
	p = e.pipelineFor(t, a, deploy.BuildKindDockerfile)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if ae := p.start(ctx); ae != errCancelled {
		t.Errorf("cancelled while waiting: %v", ae)
	}
}
