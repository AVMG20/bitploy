package traffic

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AVMG20/bitploy/internal/proxy"
	"github.com/AVMG20/bitploy/internal/store"
	"github.com/AVMG20/bitploy/internal/store/db"
)

const (
	pollEvery  = 5 * time.Second
	flushEvery = time.Minute
	// While someone has an app's traffic open the log is read and saved
	// every watchedEvery, for watchFor after their last request.
	watchedEvery  = 2 * time.Second
	watchFor      = 20 * time.Second
	pruneEvery    = time.Hour
	routesEvery   = time.Minute // reload the router-to-app table
	routesMissMin = 10 * time.Second
	// Retention is how long stats are kept. Day totals stay twice as long
	// plus a day, so 30 days can be compared with the 30 before.
	Retention      = 30 * 24 * time.Hour
	DailyRetention = 61 * 24 * time.Hour
	// SketchRetention is how long the visitor sketches of each hour stay:
	// the last 24 hours and the 24 before, with an hour to spare.
	SketchRetention = 50 * time.Hour

	// JobFlush is the id Manager.OnJob reports flushes with.
	JobFlush = "traffic"
)

// Manager reads Traefik's access log, counts requests per app and writes the
// counts to SQLite about once a minute.
type Manager struct {
	Store *store.Store
	Log   *slog.Logger
	Now   func() time.Time
	Geo   *Geo // nil: country comes from Cf-Ipcountry only
	// OnJob records one flush (id JobFlush) for the admin's Jobs page. May be nil.
	OnJob func(id string, started time.Time, err error, summary string)

	tail *Tailer
	agg  *Aggregator

	routes      map[string]string // router name -> app id
	routesAt    time.Time
	routesTried time.Time
	lastWarn    time.Time

	cursorLoaded bool
	savedPos     Position // the position stored with the last flush

	watchedUntil atomic.Int64 // unix nanos; see Watch
	wake         chan struct{}

	useMu      sync.Mutex
	unsavedUse map[string]time.Time // app id -> newest use not in apps.last_used_at yet (project sleep)
}

// New returns a Manager reading logPath.
func New(st *store.Store, log *slog.Logger, logPath string, geo *Geo) *Manager {
	m := &Manager{Store: st, Log: log, Geo: geo, Now: func() time.Time { return time.Now().UTC() }, wake: make(chan struct{}, 1)}
	m.tail = NewTailer(logPath)
	m.agg = NewAggregator(func() time.Time { return m.Now() })
	return m
}

// Watch says someone is looking at traffic numbers: for the next 20 seconds
// the log is read and saved every 2 seconds instead of every minute, so the
// numbers on screen are seconds old. The first call after a quiet spell saves
// right away.
func (m *Manager) Watch() {
	until := time.Now().Add(watchFor).UnixNano()
	if m.watchedUntil.Swap(until) < time.Now().UnixNano() {
		select {
		case m.wake <- struct{}{}:
		default:
		}
	}
}

func (m *Manager) watched() bool { return time.Now().UnixNano() < m.watchedUntil.Load() }

// Run polls the log, flushes and prunes until ctx ends.
func (m *Manager) Run(ctx context.Context) {
	if m.Geo != nil {
		go m.Geo.Run(ctx)
	}
	lastFlush, lastPoll, lastPrune := m.Now(), time.Time{}, time.Time{}
	t := time.NewTicker(watchedEvery)
	defer t.Stop()
	for {
		woken := false
		select {
		case <-ctx.Done():
			bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			m.Poll(bg)
			m.Flush(bg)
			cancel()
			return
		case <-t.C:
		case <-m.wake:
			woken = true
		}
		watched := woken || m.watched()
		if !watched && m.Now().Sub(lastPoll) < pollEvery {
			continue
		}
		m.Poll(ctx)
		lastPoll = m.Now()
		if now := m.Now(); watched || now.Sub(lastFlush) >= flushEvery {
			apps, err := m.flush(ctx)
			lastFlush = now
			if now.Sub(lastPrune) >= pruneEvery {
				m.Prune(ctx)
				lastPrune = now
			}
			if m.OnJob != nil {
				m.OnJob(JobFlush, now, err, flushText(apps))
			}
		}
	}
}

// Poll reads the new log lines into memory.
func (m *Manager) Poll(ctx context.Context) {
	if !m.cursorLoaded {
		m.cursorLoaded = true
		c, err := m.Store.Q.TrafficGetCursor(ctx)
		switch {
		case err == nil:
			m.savedPos = Position{Offset: c.Pos, HeadLen: int(c.HeadLen), Head: c.HeadHash}
			m.tail.Resume(m.savedPos)
		case !errors.Is(err, sql.ErrNoRows):
			m.Log.Warn("traffic: reading the saved position failed", "err", err)
		}
	}
	err := m.tail.Poll(func(line []byte) { m.handle(ctx, line) })
	if err != nil && m.Now().Sub(m.lastWarn) > time.Hour {
		m.lastWarn = m.Now()
		m.Log.Warn("traffic: access log", "path", m.tail.Path, "err", err)
	}
}

func (m *Manager) handle(ctx context.Context, line []byte) {
	e, ok := ParseLine(line)
	// App routers are "app-<slug>"; the dashboard, catch-all and ACME routers are not ours.
	// The internal entrypoint only serves bitploy's own health probes.
	if !ok || !strings.HasPrefix(e.Router, "app-") || e.EntryPoint == "internal" {
		return
	}
	// The login prompt of a password-protected app answers every first request
	// with 401 before the app sees it: not a visit, not an error of the app.
	if e.Blocked {
		return
	}
	id, ok := m.appFor(ctx, e.Router)
	if !ok {
		return
	}
	if e.Country == "" {
		e.Country = m.Geo.Country(e.IP)
	}
	// A 404 is not a use: scanners probing for /wp-login.php and the like.
	if IsUse(e.UserAgent, e.SecFetchSite) && e.Status != http.StatusNotFound {
		m.sawUse(id, e.Time)
	}
	m.agg.Add(id, e)
}

func (m *Manager) sawUse(appID string, t time.Time) {
	if t.IsZero() {
		t = m.Now()
	}
	m.useMu.Lock()
	defer m.useMu.Unlock()
	if m.unsavedUse == nil {
		m.unsavedUse = map[string]time.Time{}
	}
	if t.After(m.unsavedUse[appID]) {
		m.unsavedUse[appID] = t
	}
}

// appFor maps a router name to an app id. The table is reloaded every minute,
// and when a router is not in it (a new app), at most every 10 seconds.
func (m *Manager) appFor(ctx context.Context, router string) (string, bool) {
	now := m.Now()
	if m.routes == nil || now.Sub(m.routesAt) > routesEvery {
		m.loadRoutes(ctx)
	}
	id, ok := m.routes[router]
	if !ok && now.Sub(m.routesTried) > routesMissMin {
		m.loadRoutes(ctx)
		id, ok = m.routes[router]
	}
	return id, ok
}

func (m *Manager) loadRoutes(ctx context.Context) {
	m.routesTried = m.Now()
	apps, err := m.Store.Q.TrafficListApps(ctx)
	if err != nil {
		return
	}
	doms, err := m.Store.Q.TrafficListDomains(ctx)
	if err != nil {
		return
	}
	routes := make(map[string]string, len(apps))
	slugs := make(map[string]string, len(apps))
	for _, a := range apps {
		routes[proxy.RouterName(a.Slug)] = a.ID
		routes[proxy.RootRouterName(a.Slug)] = a.ID // the domain itself, for an app that holds its root
		slugs[a.ID] = a.Slug
	}
	for _, d := range doms {
		if slug, ok := slugs[d.AppID]; ok {
			routes[proxy.HostRouterName(slug, d.Hostname)] = d.AppID
		}
	}
	m.routes, m.routesAt = routes, m.Now()
}

// Forget drops the unsaved counts of a deleted app.
func (m *Manager) Forget(appID string) {
	m.agg.Forget(appID)
	m.useMu.Lock()
	delete(m.unsavedUse, appID)
	m.useMu.Unlock()
}

// Flush saves the counts gathered since the last flush, and how far the log has
// been read, in one transaction. If that fails the counts go back into memory
// and are saved with the next flush; the saved position then stays behind, so
// a restart in between reads those lines again instead of losing them.
func (m *Manager) Flush(ctx context.Context) { _, _ = m.flush(ctx) }

// flush is Flush; it says how many apps had counts to save, and the error
// that put them back.
func (m *Manager) flush(ctx context.Context) (int, error) {
	snap := m.agg.Flush()
	m.dropDeleted(ctx, snap)
	pos, havePos := m.tail.Position()
	save := havePos && pos != m.savedPos
	m.useMu.Lock()
	used := maps.Clone(m.unsavedUse)
	m.useMu.Unlock()
	if len(snap) == 0 && !save && len(used) == 0 {
		return 0, nil
	}
	err := m.Store.Tx(ctx, func(q *db.Queries) error {
		for appID, d := range snap {
			if err := write(ctx, q, appID, d); err != nil {
				return err
			}
		}
		for appID, t := range used {
			if err := q.SetAppLastUsed(ctx, db.SetAppLastUsedParams{LastUsedAt: t.Unix(), ID: appID}); err != nil {
				return err
			}
		}
		if save {
			return q.TrafficSetCursor(ctx, db.TrafficSetCursorParams{Pos: pos.Offset, HeadLen: int64(pos.HeadLen), HeadHash: pos.Head})
		}
		return nil
	})
	if err != nil {
		m.Log.Warn("traffic: saving counts failed, will try again", "err", err)
		m.agg.Restore(snap)
		return 0, err
	}
	if save {
		m.savedPos = pos
	}
	m.useMu.Lock()
	for appID, t := range used {
		if m.unsavedUse[appID].Equal(t) { // else used again meanwhile
			delete(m.unsavedUse, appID)
		}
	}
	m.useMu.Unlock()
	return len(snap), nil
}

// flushText is the Jobs page summary of a flush that saved the counts of apps apps.
func flushText(apps int) string {
	switch apps {
	case 0:
		return "no new requests"
	case 1:
		return "saved requests of 1 app"
	}
	return fmt.Sprintf("saved requests of %d apps", apps)
}

// dropDeleted removes apps that no longer exist from a snapshot: saving their
// counts would fail on the foreign key and take everyone else's down with it.
func (m *Manager) dropDeleted(ctx context.Context, snap Snapshot) {
	if len(snap) == 0 {
		return
	}
	apps, err := m.Store.Q.TrafficListApps(ctx)
	if err != nil {
		return
	}
	exists := make(map[string]bool, len(apps))
	for _, a := range apps {
		exists[a.ID] = true
	}
	for id := range snap {
		if !exists[id] {
			delete(snap, id)
		}
	}
}

func write(ctx context.Context, q *db.Queries, appID string, d *AppDelta) error {
	for hour, sk := range d.Sketches {
		// Merge with what is saved: after a restart the hour starts from an
		// empty sketch in memory.
		merged := *sk
		old, err := q.TrafficGetSketch(ctx, db.TrafficGetSketchParams{AppID: appID, Hour: hour})
		switch {
		case err == nil:
			_ = merged.UnmarshalBinary(old) // a damaged row is replaced
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		b, _ := merged.MarshalBinary()
		if err := q.TrafficSetSketch(ctx, db.TrafficSetSketchParams{AppID: appID, Hour: hour, Sketch: b}); err != nil {
			return err
		}
	}
	for hour, c := range d.Hours {
		sp := c.Speed
		if err := q.TrafficAddHourly(ctx, db.TrafficAddHourlyParams{
			AppID: appID, Hour: hour, Requests: c.Requests, Errors4xx: c.Errors4xx, Errors5xx: c.Errors5xx, Visitors: c.Visitors, Bots: c.Bots, Views: c.Views,
			Speed0: sp[0], Speed1: sp[1], Speed2: sp[2], Speed3: sp[3], Speed4: sp[4], Speed5: sp[5], Speed6: sp[6], Speed7: sp[7],
		}); err != nil {
			return err
		}
	}
	for day, dd := range d.Days {
		sp := dd.Speed
		if err := q.TrafficAddDaily(ctx, db.TrafficAddDailyParams{
			AppID: appID, Day: day, Requests: dd.Requests, Errors4xx: dd.Errors4xx, Errors5xx: dd.Errors5xx, Visitors: dd.Visitors, Bots: dd.Bots, Views: dd.Views,
			Speed0: sp[0], Speed1: sp[1], Speed2: sp[2], Speed3: sp[3], Speed4: sp[4], Speed5: sp[5], Speed6: sp[6], Speed7: sp[7],
		}); err != nil {
			return err
		}
		for p, n := range dd.Paths {
			if err := q.TrafficAddPath(ctx, db.TrafficAddPathParams{AppID: appID, Day: day, Path: p, Views: n}); err != nil {
				return err
			}
		}
		for p, n := range dd.NotFound {
			if err := q.TrafficAddNotFound(ctx, db.TrafficAddNotFoundParams{AppID: appID, Day: day, Path: p, Hits: n}); err != nil {
				return err
			}
		}
		for c, n := range dd.Countries {
			if err := q.TrafficAddCountry(ctx, db.TrafficAddCountryParams{AppID: appID, Day: day, Country: c, Requests: n.Requests, Visitors: n.Visitors}); err != nil {
				return err
			}
		}
		for h, n := range dd.Referrers {
			if err := q.TrafficAddReferrer(ctx, db.TrafficAddReferrerParams{AppID: appID, Day: day, Host: h, Visits: n}); err != nil {
				return err
			}
		}
	}
	return nil
}

// Prune deletes stats older than Retention, day totals older than DailyRetention.
func (m *Manager) Prune(ctx context.Context) {
	now := m.Now()
	cut := now.Add(-Retention)
	day := cut.UTC().Format("2006-01-02")
	q := m.Store.Q
	for _, err := range []error{
		q.TrafficPruneHourly(ctx, cut.Unix()),
		q.TrafficPruneSketches(ctx, now.Add(-SketchRetention).Unix()),
		q.TrafficPruneDaily(ctx, now.Add(-DailyRetention).UTC().Format("2006-01-02")),
		q.TrafficPrunePaths(ctx, day),
		q.TrafficPruneNotFound(ctx, day),
		q.TrafficPruneCountries(ctx, day),
		q.TrafficPruneReferrers(ctx, day),
	} {
		if err != nil {
			m.Log.Warn("traffic: pruning failed", "err", err)
		}
	}
}
