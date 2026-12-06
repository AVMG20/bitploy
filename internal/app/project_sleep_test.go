package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/AVMG20/bitploy/internal/proxy"
	"github.com/AVMG20/bitploy/internal/store/db"
)

// sleepEnv is alice's project Shop with a running web app and a running
// database, sleeping after 2 hours, unused for 3.
func sleepEnv(t *testing.T) (*membersEnv, App) {
	t.Helper()
	m := newMembersEnv(t)
	dbApp := m.mustApp(t, CreateAppInput{Name: "db", Slug: "shop-db", Project: m.shop.ID})
	m.exec(t, `UPDATE apps SET template = 'postgres', type = 'worker' WHERE id = ?`, dbApp.ID)
	m.seedRunning(t, m.app, 1)
	m.seedRunning(t, dbApp, 1)
	m.exec(t, `UPDATE apps SET desired_state = 'running' WHERE id IN (?, ?)`, m.app.ID, dbApp.ID)
	hours := int64(2)
	if _, err := m.s.UpdateProject(context.Background(), m.alice, m.shop.ID, UpdateProjectInput{SleepAfterHours: &hours}); err != nil {
		t.Fatal(err)
	}
	m.idleFor(t, 3*time.Hour)
	return m, dbApp
}

// idleFor makes the project look unused for d.
func (m *membersEnv) idleFor(t *testing.T, d time.Duration) {
	t.Helper()
	then := time.Now().Add(-d).Unix()
	m.exec(t, `UPDATE projects SET awake_since = ? WHERE id = ?`, then, m.shop.ID)
	m.exec(t, `UPDATE deployments SET queued_at = ?, finished_at = ? WHERE app_id IN (SELECT id FROM apps WHERE project_id = ?)`, then, then, m.shop.ID)
}

func (m *membersEnv) appRow(t *testing.T, id string) (desired, status string, asleep int64) {
	t.Helper()
	if err := m.s.Store.DB.QueryRow(`SELECT desired_state, status, asleep FROM apps WHERE id = ?`, id).Scan(&desired, &status, &asleep); err != nil {
		t.Fatal(err)
	}
	return
}

func (m *membersEnv) mustSleep(t *testing.T) {
	t.Helper()
	if n, err := m.s.sleepIdleProjects(context.Background()); err != nil || n != 1 {
		t.Fatalf("slept %d projects, %v", n, err)
	}
}

// waitWake waits until the background wake-up of the project ended.
func (m *membersEnv) waitWake(t *testing.T) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, running := m.s.waking.Load(m.shop.ID); !running {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("wake-up did not end")
		}
	}
}

func TestProjectSleepSetting(t *testing.T) {
	m := newMembersEnv(t)
	ctx := context.Background()
	s := m.s
	set := func(a Actor, h int64) (Project, error) {
		return s.UpdateProject(ctx, a, m.shop.ID, UpdateProjectInput{SleepAfterHours: &h})
	}
	if p, err := set(m.alice, 6); err != nil || p.SleepAfterHours != 6 || p.Asleep {
		t.Fatalf("set 6: %+v, %v", p, err)
	}
	var since int64
	_ = s.Store.DB.QueryRow(`SELECT awake_since FROM projects WHERE id = ?`, m.shop.ID).Scan(&since)
	if d := time.Now().Unix() - since; d < 0 || d > 5 {
		t.Errorf("awake_since is %ds ago, want now: the idle time starts when sleep is turned on", d)
	}
	for _, h := range []int64{-1, MaxSleepAfterHours + 1} {
		if _, err := set(m.alice, h); depCode(err) != "sleep_after_hours_invalid" {
			t.Errorf("%d hours: %v", h, err)
		}
	}
	// A bad value changes nothing else in the same call.
	bad, name := int64(-1), "Renamed"
	if _, err := s.UpdateProject(ctx, m.alice, m.shop.ID, UpdateProjectInput{Name: &name, SleepAfterHours: &bad}); err == nil {
		t.Fatal("bad hours with a name: no error")
	}
	if p, _ := s.GetProject(ctx, m.alice, m.shop.ID); p.Name != "Shop" || p.SleepAfterHours != 6 {
		t.Errorf("after a refused update: %q, %d", p.Name, p.SleepAfterHours)
	}
	m.join(t, m.bob)
	if _, err := set(m.bob, 1); depCode(err) != "project_owner_only" {
		t.Errorf("member: %v", err)
	}
	if p, err := set(m.alice, 0); err != nil || p.SleepAfterHours != 0 {
		t.Errorf("turn off: %+v, %v", p, err)
	}
	if n := auditCount(t, s, "project.sleep_settings", ""); n != 2 {
		t.Errorf("project.sleep_settings audited %d times, want 2", n)
	}
}

func TestSleepIdleProject(t *testing.T) {
	m, dbApp := sleepEnv(t)
	ctx := context.Background()
	s := m.s
	hour := time.Now().Truncate(time.Hour).Add(-time.Hour).Unix()

	// A visitor an hour ago keeps it awake; bots and scanners alone do not.
	m.exec(t, `INSERT INTO traffic_hourly (app_id, hour, requests, bots, visitors) VALUES (?, ?, 9, 5, 1)`, m.app.ID, hour)
	if n, _ := s.sleepIdleProjects(ctx); n != 0 {
		t.Fatal("slept with a recent visitor")
	}
	m.exec(t, `UPDATE traffic_hourly SET visitors = 0 WHERE app_id = ?`, m.app.ID)
	m.mustSleep(t)
	for _, id := range []string{m.app.ID, dbApp.ID} {
		if d, st, asleep := m.appRow(t, id); d != "stopped" || st != "stopped" || asleep != 1 {
			t.Errorf("%s: %s/%s asleep=%d", id, d, st, asleep)
		}
	}
	p, err := s.GetProject(ctx, m.alice, m.shop.ID)
	if err != nil || !p.Asleep || p.Apps[0].Status != "sleeping" {
		t.Fatalf("project: %+v, %v", p, err)
	}
	if auditCount(t, s, "project.sleep", "") != 1 || auditCount(t, s, "app.stop", "") != 0 {
		t.Error("a sleep is in the log once, for the project")
	}
	// The web app keeps its address, which now leads to bitploy's page.
	b, _ := s.Routes.Read("shop")
	if y := string(b); !strings.Contains(y, "asleep-shop") || !strings.Contains(y, proxy.AsleepPagePrefix+"shop") || strings.Contains(y, "app-shop:") {
		t.Errorf("route of a sleeping app:\n%s", y)
	}
	if n, _ := s.sleepIdleProjects(ctx); n != 0 {
		t.Errorf("slept again: %d", n)
	}
	// Sleeping apps keep their share of the quota.
	if use, _ := s.Q.SumAppResourcesByUser(ctx, db.SumAppResourcesByUserParams{UserID: m.alice.UserID}); use.MemoryMb == 0 {
		t.Error("sleeping apps left the quota")
	}

	// Stop all stops sleeping apps for good: no visit starts them again.
	if res, err := s.StopProject(ctx, m.alice, m.shop.ID); err != nil || len(res.Changed) != 2 {
		t.Fatalf("stop all: %+v, %v", res, err)
	}
	if _, st, asleep := m.appRow(t, m.app.ID); st != "stopped" || asleep != 0 {
		t.Errorf("after stop all: %s asleep=%d", st, asleep)
	}
	if b, _ := s.Routes.Read("shop"); b != nil {
		t.Error("a stopped app keeps its wake-up route")
	}
}

func TestSleepOnlyWhenIdle(t *testing.T) {
	ctx := context.Background()
	for name, change := range map[string]func(m *membersEnv){
		"too soon": func(m *membersEnv) { m.idleFor(t, 90*time.Minute) },
		"just deployed": func(m *membersEnv) {
			m.exec(t, `UPDATE deployments SET finished_at = ? WHERE app_id = ?`, time.Now().Unix(), m.app.ID)
		},
		"public port": func(m *membersEnv) {
			m.exec(t, `INSERT INTO public_ports (app_id, port, created_at, updated_at) VALUES (?, 20001, 1, 1)`, m.app.ID)
		},
		"deploy queued": func(m *membersEnv) {
			m.exec(t, `INSERT INTO deployments (id, app_id, seq, state, source_kind, channel, queued_at) VALUES ('dep_q', ?, 2, 'queued', 'files', 'api', 1)`, m.app.ID)
		},
		"sleep off": func(m *membersEnv) { m.exec(t, `UPDATE projects SET sleep_after_hours = 0`) },
	} {
		m, _ := sleepEnv(t)
		change(m)
		if n, _ := m.s.sleepIdleProjects(ctx); n != 0 {
			t.Errorf("%s: went to sleep", name)
		}
	}
}

// An app stopped by hand after the check stays stopped, and the rest awake.
func TestSleepSkipsAppChangedMeanwhile(t *testing.T) {
	m, dbApp := sleepEnv(t)
	ctx := context.Background()
	p, _ := m.s.Q.GetProject(ctx, m.shop.ID)
	rows, _ := m.s.Q.ListAppsByProject(ctx, m.shop.ID)
	m.exec(t, `UPDATE apps SET desired_state = 'stopped', status = 'stopped' WHERE id = ?`, m.app.ID)
	if n := m.s.sleepProject(ctx, p, rows); n != 0 {
		t.Errorf("slept %d apps", n)
	}
	if _, _, asleep := m.appRow(t, m.app.ID); asleep != 0 {
		t.Error("an app stopped by hand went to sleep")
	}
	if d, _, _ := m.appRow(t, dbApp.ID); d != "running" {
		t.Error("its database went to sleep without it")
	}
}

// A visit wakes the whole project once, services first. Without Docker here
// nothing starts: the failure is shown for a minute instead of retried.
func TestWakeApp(t *testing.T) {
	m, dbApp := sleepEnv(t)
	ctx := context.Background()
	s := m.s
	m.mustSleep(t)
	m.idleFor(t, 3*time.Hour)
	row, _ := s.Q.GetApp(ctx, m.app.ID)
	if s.WakeApp(ctx, row) {
		t.Fatal("first visit: failed at once")
	}
	var since int64
	_ = s.Store.DB.QueryRow(`SELECT awake_since FROM projects WHERE id = ?`, m.shop.ID).Scan(&since)
	if time.Now().Unix()-since > 5 {
		t.Error("a visit did not restart the idle time at once")
	}
	m.waitWake(t)
	for _, id := range []string{m.app.ID, dbApp.ID} {
		if _, failed := s.wakeFailed.Load(id); !failed {
			t.Errorf("%s was not tried", id)
		}
	}
	if !s.WakeApp(ctx, row) {
		t.Error("a failed wake-up is tried again at once")
	}
	if n := auditCount(t, s, "project.wake", ""); n != 0 {
		t.Errorf("failed wake-ups audited %d times; they repeat with every retry", n)
	}
	if _, _, asleep := m.appRow(t, m.app.ID); asleep != 1 {
		t.Error("an app that did not start is no longer asleep")
	}
}

// An app stopped by hand while its project wakes up stays stopped; turning
// sleep off wakes the project.
func TestWakeLeavesStoppedApps(t *testing.T) {
	m, dbApp := sleepEnv(t)
	ctx := context.Background()
	m.mustSleep(t)
	if _, err := m.s.StopApp(ctx, m.alice, m.app.ID); err != nil {
		t.Fatal(err)
	}
	// What wakeProject does with the row it read before the stop.
	if _, err := m.s.bringUp(ctx, System, m.app.ID, "", false, ""); err != nil {
		t.Errorf("wake-up of an app stopped meanwhile: %v", err)
	}
	if d, _, _ := m.appRow(t, m.app.ID); d != "stopped" {
		t.Error("a wake-up started an app stopped by hand")
	}
	off := int64(0)
	if _, err := m.s.UpdateProject(ctx, m.alice, m.shop.ID, UpdateProjectInput{SleepAfterHours: &off}); err != nil {
		t.Fatal(err)
	}
	m.waitWake(t)
	if _, tried := m.s.wakeFailed.Load(dbApp.ID); !tried {
		t.Error("turning sleep off left the project asleep")
	}
}

// Some apps running and others asleep (bitploy restarted during a wake-up):
// the sleep check wakes the rest. A deploy in progress is left to finish.
func TestHalfAsleepProjectWakes(t *testing.T) {
	m, dbApp := sleepEnv(t)
	ctx := context.Background()
	m.mustSleep(t)
	m.exec(t, `UPDATE apps SET desired_state = 'running', status = 'running', asleep = 0 WHERE id = ?`, m.app.ID)
	ids, err := m.s.Q.ListHalfAsleepProjects(ctx)
	if err != nil || len(ids) != 1 || ids[0] != m.shop.ID {
		t.Fatalf("half asleep: %v, %v", ids, err)
	}
	m.exec(t, `INSERT INTO deployments (id, app_id, seq, state, source_kind, channel, queued_at) VALUES ('dep_q', ?, 2, 'queued', 'files', 'api', 1)`, dbApp.ID)
	m.s.wakeProject(ctx, m.shop.ID)
	if _, tried := m.s.wakeFailed.Load(dbApp.ID); tried {
		t.Error("woke an app whose deploy is on the way")
	}
	m.exec(t, `DELETE FROM deployments WHERE id = 'dep_q'`)
	m.s.wakeProject(ctx, m.shop.ID)
	if _, tried := m.s.wakeFailed.Load(dbApp.ID); !tried {
		t.Error("the sleeping database was not woken")
	}
}
