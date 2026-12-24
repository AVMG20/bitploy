package app

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/AVMG20/bitploy/internal/dockerx"
)

// once runs fn at the first Docker call that starts with prefix: in the middle
// of a reconcile pass, after it listed the apps.
func (f *fakeDocker) once(prefix string, fn func()) {
	done := false
	f.onCall = func(call string) {
		if !done && strings.HasPrefix(call, prefix) {
			done = true
			fn()
		}
	}
}

// An app that is created and deployed while a pass runs is not in the list the
// pass started with. Its network, image and volume are not those of a deleted
// app.
func TestReconcileLeavesAnAppMadeDuringThePass(t *testing.T) {
	e := depTestSvc(t)
	f := e.withDocker(t)
	var a App
	var name string
	f.once("container get json", func() {
		a = e.mustApp(t, CreateAppInput{Volume: true})
		name = f.live(t, e, a)
	})
	e.s.reconcileDocker(context.Background())
	if !f.running(name) {
		t.Error("its container was removed")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.networks[dockerx.NetworkName(a.Slug)] == nil {
		t.Error("its network was removed")
	}
	if f.images[dockerx.ImageName(a.Slug, 1)] == nil {
		t.Error("its image was removed")
	}
	if f.volumes[dockerx.VolumeName(a.Slug)] == nil {
		t.Error("its volume was removed")
	}
}

// What a deleted app left behind goes, except its data: a volume without an
// app also is what a restored, older copy of the database looks like. The
// admin deletes those by name on the disk page.
func TestReconcileKeepsVolumesWithoutAnApp(t *testing.T) {
	e := depTestSvc(t)
	f := e.withDocker(t)
	l := e.s.Docker.ManagedLabels("app_unknown", "gone")
	f.containers["bp-gone-1"] = &fakeContainer{running: true, labels: l}
	f.networks["bp-gone"], f.images["bitploy/gone:1"], f.volumes["bp-gone-data"] = l, l, l
	e.s.reconcileDocker(context.Background())
	if len(f.containers) != 0 || len(f.networks) != 0 || len(f.images) != 0 {
		t.Errorf("left: %v %v %v", f.containers, f.networks, f.images)
	}
	if f.volumes["bp-gone-data"] == nil {
		t.Error("the volume, with its data, was deleted")
	}
}

// A deployment that goes live while a pass runs replaces the container the
// pass saw as current. The new one must not be recreated.
func TestReconcileDoesNotRestartAFreshDeployment(t *testing.T) {
	e := depTestSvc(t)
	f := e.withDocker(t)
	a := e.mustApp(t, CreateAppInput{Volume: true, Type: "worker"})
	old := f.live(t, e, a)
	next := dockerx.ContainerName(a.Slug, 2)
	f.once("container get json", func() {
		e.exec(t, `INSERT INTO deployments (id, app_id, seq, state, source_kind, channel, image, container_name, queued_at)
			VALUES ('dep_2', ?, 2, 'running', 'files', 'api', ?, ?, 2)`, a.ID, dockerx.ImageName(a.Slug, 2), next)
		e.exec(t, `UPDATE apps SET current_deployment_id = 'dep_2' WHERE id = ?`, a.ID)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.containers[next] = &fakeContainer{running: true, labels: f.containers[old].labels}
		f.images[dockerx.ImageName(a.Slug, 2)] = f.containers[old].labels
		delete(f.containers, old)
	})
	e.s.reconcileDocker(context.Background())
	if f.called("container stop "+next) || f.called("container delete "+next) {
		t.Errorf("the new container was replaced: %v", f.calls)
	}

	// A container that really is gone comes back.
	f.mu.Lock()
	delete(f.containers, next)
	f.mu.Unlock()
	e.s.reconcileDocker(context.Background())
	if !f.running(next) {
		t.Error("a missing container was not restored")
	}
}

// One image list per pass, however many apps there are, and an image no
// deployment knows still goes.
func TestReconcileListsImagesOnce(t *testing.T) {
	e := depTestSvc(t)
	f := e.withDocker(t)
	e.exec(t, `UPDATE users SET quota_apps = 50, quota_memory_mb = 100000, quota_cpu_millis = 100000 WHERE id = ?`, e.user.UserID)
	var last App
	for i := range 10 {
		last = e.mustApp(t, CreateAppInput{Name: fmt.Sprint("app ", i), Type: "worker"})
		f.live(t, e, last)
	}
	e.s.reconcileDocker(context.Background())
	if n := f.count("image inspect"); n != 1 {
		t.Errorf("%d image calls for 10 healthy apps, want 1", n)
	}
	stray := dockerx.ImageName(last.Slug, 9)
	f.mu.Lock()
	f.images[stray] = e.s.Docker.ManagedLabels(last.ID, last.Slug)
	f.mu.Unlock()
	e.s.reconcileDocker(context.Background())
	if f.images[stray] != nil {
		t.Error("an image no deployment knows was kept")
	}
	if f.images[dockerx.ImageName(last.Slug, 1)] == nil {
		t.Error("the current image was removed")
	}
}
