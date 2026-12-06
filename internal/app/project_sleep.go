package app

// Project sleep: a project with sleep_after_hours set goes to sleep when none
// of its apps had a visitor (a request that is not a bot's, in Traefik's
// access log), deploy or start for that long. bitploy stops all its apps,
// apps before services, and marks them asleep. A sleeping web app keeps its
// addresses, which lead to bitploy's "Waking up" page (proxy.Route.Asleep);
// a visit there, a start by hand or a deploy wakes the whole project,
// services first. Sleeping apps keep their share of the owner's quota.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/AVMG20/bitploy/internal/apperr"
	"github.com/AVMG20/bitploy/internal/store/db"
)

const (
	MaxSleepAfterHours = 30 * 24 // 30 days
	sleepCheckEvery    = 5 * time.Minute
	// wakeRetryAfter is how long visitors see that an app did not wake up
	// before a visit tries again.
	wakeRetryAfter = time.Minute
)

// projectLock is held while a project goes to sleep or wakes up, so the two
// never mix. Take it before any app lock.
func (s *Service) projectLock(projectID string) *sync.Mutex {
	v, _ := s.sleepLocks.LoadOrStore(projectID, &sync.Mutex{})
	return v.(*sync.Mutex)
}

// projectAwake restarts the idle time of a project. A project going to sleep
// stops at its next app when this changes (sleepApp).
func (s *Service) projectAwake(ctx context.Context, projectID string) {
	if err := s.Q.SetProjectAwake(context.WithoutCancel(ctx), db.SetProjectAwakeParams{AwakeSince: s.now(), ID: projectID}); err != nil {
		s.Log.Warn("project sleep: saving the wake-up time failed", "project", projectID, "err", err)
	}
}

// splitServices splits apps into the databases and services others use, and the rest.
func splitServices(rows []db.App) (services, apps []db.App) {
	for _, r := range rows {
		if isDataService(r) {
			services = append(services, r)
		} else {
			apps = append(apps, r)
		}
	}
	return services, apps
}

func (s *Service) hasAsleep(ctx context.Context, projectID string) bool {
	rows, err := s.Q.ListAppsByProject(ctx, projectID)
	if err != nil {
		return false
	}
	for _, r := range rows {
		if r.Asleep != 0 {
			return true
		}
	}
	return false
}

// ---- going to sleep ----

// runProjectSleeper checks every sleepCheckEvery: it puts idle projects to
// sleep, and wakes the rest of projects where some apps run and others still
// sleep (bitploy restarted during a wake-up, or a start failed).
func (s *Service) runProjectSleeper(ctx context.Context) {
	t := time.NewTicker(sleepCheckEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			start := s.Now()
			if ids, err := s.Q.ListHalfAsleepProjects(ctx); err == nil {
				for _, id := range ids {
					s.wakeInBackground(ctx, id)
				}
			}
			n, err := s.sleepIdleProjects(ctx)
			summary := ""
			if n > 0 {
				summary = fmt.Sprintf("put %d project(s) to sleep", n)
			}
			s.jobRan("project_sleep", start, err, summary)
		}
	}
}

// sleepIdleProjects puts every project with sleep on to sleep when it is
// idle, and returns how many it put to sleep.
func (s *Service) sleepIdleProjects(ctx context.Context) (int, error) {
	ps, err := s.Q.ListSleepyProjects(ctx)
	if err != nil {
		return 0, err
	}
	slept := 0
	for _, p := range ps {
		if ctx.Err() != nil {
			break
		}
		if s.sleepIfIdle(ctx, p.ID) {
			slept++
		}
	}
	return slept, nil
}

func (s *Service) sleepIfIdle(ctx context.Context, projectID string) bool {
	l := s.projectLock(projectID)
	l.Lock()
	defer l.Unlock()
	p, err := s.Q.GetProject(ctx, projectID)
	if err != nil || p.SleepAfterHours <= 0 {
		return false
	}
	rows, err := s.Q.ListAppsByProject(ctx, p.ID)
	if err != nil || !s.maySleep(ctx, rows) {
		return false
	}
	last, ok := s.projectLastActive(ctx, p, rows)
	if !ok || s.now()-last < p.SleepAfterHours*3600 {
		return false
	}
	return s.sleepProject(ctx, p, rows) > 0
}

// appIdle reports whether nothing is happening to the app: no deploy, start
// or backup.
func (s *Service) appIdle(ctx context.Context, appID string) bool {
	if s.appBusy(appID) || s.bringingStatus(appID) != "" || s.backupBusy(appID) {
		return false
	}
	n, err := s.Q.CountPendingDeploymentsByApp(ctx, appID)
	return err == nil && n == 0
}

// maySleep reports whether a project can go to sleep: a web app runs (a
// visit to it is what wakes the project), all its apps are idle, and none
// has a public port (TCP connections are not in the access log).
func (s *Service) maySleep(ctx context.Context, rows []db.App) bool {
	web := false
	for _, r := range rows {
		if !s.appIdle(ctx, r.ID) {
			return false
		}
		if _, err := s.Q.GetPublicPort(ctx, r.ID); !errors.Is(err, sql.ErrNoRows) {
			return false
		}
		web = web || (r.Type == "web" && r.DesiredState == "running" && r.CurrentDeploymentID.Valid)
	}
	return web
}

// projectLastActive is when the project was last used, in unix seconds: its
// newest visit, deploy or wake-up. ok is false when that cannot be told.
func (s *Service) projectLastActive(ctx context.Context, p db.Project, rows []db.App) (int64, bool) {
	deployed, err := s.Q.ProjectLastDeployment(ctx, p.ID)
	if err != nil {
		return 0, false
	}
	// Saved visits are counted by the hour: one may have come up to its end.
	hour, err := s.Q.ProjectLastVisitHour(ctx, p.ID)
	if err != nil {
		return 0, false
	}
	last := max(p.AwakeSince, deployed)
	if hour > 0 {
		last = max(last, hour+3600)
	}
	for _, r := range rows { // visits not saved yet
		if t := s.trafficMgr().LastVisit(r.ID); !t.IsZero() {
			last = max(last, t.Unix())
		}
	}
	return last, true
}

// sleepProject stops the running apps of a project as asleep, apps before
// services, and returns how many it stopped. The caller holds the project lock.
func (s *Service) sleepProject(ctx context.Context, p db.Project, rows []db.App) int {
	services, apps := splitServices(rows)
	var slept []string
	for _, r := range append(apps, services...) {
		if r.DesiredState != "running" || !r.CurrentDeploymentID.Valid {
			continue
		}
		if !s.sleepApp(ctx, p, r) {
			break // used again meanwhile: the rest stays awake, the sleep check wakes what slept
		}
		slept = append(slept, r.Slug)
		s.publishApp(ctx, r.ID)
	}
	if len(slept) > 0 {
		s.Audit(ctx, System, "project.sleep", "project", p.ID, map[string]any{"name": p.Name, "apps": slept, "sleep_after_hours": p.SleepAfterHours})
	}
	return len(slept)
}

// sleepApp stops one app as asleep, unless under its lock it turns out to be
// in use, stopped, or its project was used since p was read.
func (s *Service) sleepApp(ctx context.Context, p db.Project, row db.App) bool {
	l := s.appLock(row.ID)
	l.Lock()
	defer l.Unlock()
	if !s.appIdle(ctx, row.ID) {
		return false
	}
	if fresh, err := s.Q.GetProject(ctx, p.ID); err != nil || fresh.AwakeSince != p.AwakeSince {
		return false
	}
	n, err := s.Q.SetAppAsleep(ctx, db.SetAppAsleepParams{UpdatedAt: s.now(), ID: row.ID})
	if err != nil || n == 0 {
		return false
	}
	s.takeDownLocked(ctx, row)
	return true
}

// ---- waking up ----

// WakeApp wakes the project of a sleeping app in the background, once at a
// time, and returns at once. It reports true when the app could not be
// started in the last minute: the visitor is told instead of trying again.
func (s *Service) WakeApp(ctx context.Context, row db.App) (failed bool) {
	if v, ok := s.wakeFailed.Load(row.ID); ok && s.Now().Sub(v.(time.Time)) < wakeRetryAfter {
		return true
	}
	s.wakeInBackground(ctx, row.ProjectID)
	return false
}

// wakeInBackground runs wakeProject in the background, unless it already runs.
func (s *Service) wakeInBackground(ctx context.Context, projectID string) {
	if _, running := s.waking.LoadOrStore(projectID, true); running {
		return
	}
	s.projectAwake(ctx, projectID) // now: a project going to sleep stops at once
	go func() {
		defer s.waking.Delete(projectID)
		s.wakeProject(context.WithoutCancel(ctx), projectID)
	}()
}

// wakeProject starts the sleeping apps of a project, services first, and
// waits for them. Apps with a deploy on the way are left to it.
func (s *Service) wakeProject(ctx context.Context, projectID string) {
	l := s.projectLock(projectID)
	l.Lock()
	defer l.Unlock()
	rows, err := s.Q.ListAppsByProject(ctx, projectID)
	if err != nil {
		return
	}
	services, apps := splitServices(rows)
	var woke, failed []string
	for _, r := range append(services, apps...) {
		if r.Asleep == 0 || !s.appIdle(ctx, r.ID) {
			continue
		}
		if _, err := s.bringUp(ctx, System, r.ID, "", false, ""); err != nil {
			msg := apperr.Redact(apperr.As(err).Message)
			s.Log.Warn("project wake: starting an app failed", "app", r.Slug, "err", msg)
			s.wakeFailed.Store(r.ID, s.Now())
			failed = append(failed, r.Slug+": "+msg)
			continue
		}
		s.wakeFailed.Delete(r.ID)
		woke = append(woke, r.Slug)
	}
	if len(woke) > 0 { // failures alone repeat with every retry: in the log only
		s.Audit(ctx, System, "project.wake", "project", projectID, map[string]any{"apps": woke, "failed": failed})
	}
}

// AnswersHost reports whether host (no port) is one of the app's web
// addresses: its own hostname, its domain's root, an extra name or an active
// custom domain.
func (s *Service) AnswersHost(ctx context.Context, row db.App, host string) bool {
	r := s.desiredRoute(ctx, row)
	for _, h := range append([]string{r.Host, r.Root}, append(r.Names, r.Custom...)...) {
		if h != "" && strings.EqualFold(h, host) {
			return true
		}
	}
	return false
}
