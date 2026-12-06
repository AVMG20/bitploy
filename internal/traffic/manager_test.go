package traffic

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AVMG20/bitploy/internal/proxy"
	"github.com/AVMG20/bitploy/internal/store"
)

type mgrEnv struct {
	t   *testing.T
	m   *Manager
	st  *store.Store
	log string
	now time.Time
}

func newMgrEnv(t *testing.T) *mgrEnv {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	e := &mgrEnv{t: t, st: st, log: filepath.Join(dir, "access.log"), now: time.Date(2026, 10, 30, 14, 5, 0, 0, time.UTC)}
	e.m = New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), e.log, nil)
	e.m.Now = func() time.Time { return e.now }
	e.exec(`INSERT INTO users (id, email, name, password_hash, created_at, updated_at) VALUES ('usr_1', 'a@example.nl', 'a', 'x', 1, 1)`)
	e.addApp("app_1", "quiet-otter-3f9a")
	e.addApp("app_2", "other-app-1234")
	e.exec(`INSERT INTO domains (id, app_id, hostname, status, txt_token, check_until, created_at) VALUES ('dom_1', 'app_1', 'www.example.com', 'active', 't', 1, 1)`)
	return e
}

func (e *mgrEnv) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.DB.Exec(q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

func (e *mgrEnv) addApp(id, slug string) {
	e.exec(`INSERT INTO apps (id, user_id, slug, name, created_at, updated_at) VALUES (?, 'usr_1', ?, ?, 1, 1)`, id, slug, slug)
}

func (e *mgrEnv) count(q string, args ...any) int64 {
	e.t.Helper()
	var n int64
	if err := e.st.DB.QueryRow(q, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
	return n
}

// logLine builds a Traefik access log line.
func logLine(router, entry, path, ip string, status int) string {
	return fmt.Sprintf(`{"ClientHost":%q,"DownstreamStatus":%d,"Duration":1000,"EntryPointName":%q,"RequestHost":"h","RequestMethod":"GET","RequestPath":%q,"RouterName":%q,"StartUTC":"2026-10-30T14:04:00Z","request_Cf-Ipcountry":"NL","request_Sec-Fetch-Site":"same-origin","request_User-Agent":"Mozilla/5.0 Firefox/130 UNIQUE-UA"}`,
		ip, status, entry, path, router) + "\n"
}

func (e *mgrEnv) write(lines ...string) {
	e.t.Helper()
	if err := os.WriteFile(e.log, []byte(strings.Join(lines, "")), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *mgrEnv) run() {
	ctx := context.Background()
	e.m.Poll(ctx)
	e.m.Flush(ctx)
}

func TestRoutersMapToApps(t *testing.T) {
	e := newMgrEnv(t)
	e.write(
		logLine("app-quiet-otter-3f9a@file", "websecure", "/", "203.0.113.1", 200),
		logLine("app-quiet-otter-3f9a_www_example_com@file", "websecure", "/custom", "203.0.113.2", 200), // custom domain
		logLine("app-other-app-1234@file", "websecure", "/", "203.0.113.1", 200),
		logLine("bitploy-dashboard@file", "websecure", "/api/v1/session", "203.0.113.1", 200), // bitploy's own routers
		logLine("bitploy-catchall@file", "websecure", "/", "203.0.113.1", 404),
		logLine("acme-http@internal", "web", "/.well-known/acme-challenge/x", "203.0.113.1", 200),
		logLine("web-to-websecure@internal", "web", "/", "203.0.113.1", 301),
		logLine("app-quiet-otter-3f9a_live@file", "internal", "/", "10.201.0.2", 200), // bitploy's own probe
		logLine("app-quiet-otter-3f9a@docker", "websecure", "/", "203.0.113.1", 200),  // other provider
		logLine("app-deleted-app@file", "websecure", "/", "203.0.113.1", 200),         // no such app
		"this is not json\n",
	)
	e.run()
	if got := e.count(`SELECT COALESCE(SUM(requests), 0) FROM traffic_hourly WHERE app_id = 'app_1'`); got != 2 {
		t.Errorf("app_1 requests = %d, want 2 (own host and custom domain)", got)
	}
	if got := e.count(`SELECT COALESCE(SUM(requests), 0) FROM traffic_hourly WHERE app_id = 'app_2'`); got != 1 {
		t.Errorf("app_2 requests = %d, want 1", got)
	}
	if got := e.count(`SELECT COUNT(*) FROM traffic_hourly`); got != 2 {
		t.Errorf("%d hourly rows, want 2", got)
	}
	if got := e.count(`SELECT views FROM traffic_paths WHERE app_id = 'app_1' AND path = '/custom'`); got != 1 {
		t.Errorf("custom domain page views = %d", got)
	}
}

// A custom domain of one app must never pull in another app's visitors: not
// through a router name that looks like the other app's, and not while the
// domain has no route yet.
func TestCustomDomainNeverTakesAnotherAppsTraffic(t *testing.T) {
	e := newMgrEnv(t)
	e.addApp("app_3", "my")
	e.addApp("app_4", "my-blog-app")
	e.exec(`INSERT INTO domains (id, app_id, hostname, status, txt_token, check_until, created_at) VALUES ('dom_2', 'app_3', 'blog.app', 'pending_dns', 't', 1, 1)`)
	e.exec(`INSERT INTO domains (id, app_id, hostname, status, txt_token, check_until, created_at) VALUES ('dom_3', 'app_3', 'shop.example.com', 'failed', 't', 1, 1)`)
	e.write(
		logLine(proxy.RouterName("my-blog-app")+"@file", "websecure", "/", "203.0.113.1", 200),
		logLine(proxy.HostRouterName("my", "shop.example.com")+"@file", "websecure", "/", "203.0.113.1", 200),
	)
	e.run()
	if got := e.count(`SELECT COALESCE(SUM(requests), 0) FROM traffic_hourly WHERE app_id = 'app_4'`); got != 1 {
		t.Errorf("my-blog-app requests = %d, want 1", got)
	}
	if got := e.count(`SELECT COALESCE(SUM(requests), 0) FROM traffic_hourly WHERE app_id = 'app_3'`); got != 0 {
		t.Errorf("my requests = %d, want 0: its domains have no route", got)
	}
}

func TestNewAppIsFoundWithoutWaiting(t *testing.T) {
	e := newMgrEnv(t)
	e.write(logLine("app-fresh-1@file", "websecure", "/", "203.0.113.1", 200))
	e.run() // not an app yet
	e.addApp("app_3", "fresh-1")
	e.now = e.now.Add(15 * time.Second) // past the 10 second retry guard, inside the minute
	e.write(logLine("app-fresh-1@file", "websecure", "/", "203.0.113.1", 200))
	e.m.tail.reset()
	e.run()
	if got := e.count(`SELECT COALESCE(SUM(requests), 0) FROM traffic_hourly WHERE app_id = 'app_3'`); got != 1 {
		t.Errorf("new app requests = %d", got)
	}
}

// The database must hold counts only: no IP address, no user agent, no query string.
func TestDatabaseHoldsNoIPOrUserAgent(t *testing.T) {
	e := newMgrEnv(t)
	e.write(
		logLine("app-quiet-otter-3f9a@file", "websecure", "/page?email=me@example.com", "203.0.113.99", 200),
		logLine("app-quiet-otter-3f9a@file", "websecure", "/page", "2001:db8::1234", 200),
	)
	e.run()
	var dump strings.Builder
	for _, table := range []string{"traffic_hourly", "traffic_daily", "traffic_paths", "traffic_countries", "traffic_referrers"} {
		rows, err := e.st.DB.Query("SELECT * FROM " + table)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(&dump, "%s %v\n", table, vals)
		}
		rows.Close()
	}
	if !strings.Contains(dump.String(), "/page") {
		t.Fatalf("nothing stored: %s", dump.String())
	}
	for _, secret := range []string{"203.0.113.99", "2001:db8", "UNIQUE-UA", "Firefox", "email=", "example.com"} {
		if strings.Contains(dump.String(), secret) {
			t.Errorf("database contains %q:\n%s", secret, dump.String())
		}
	}
}

func TestFlushAddsUpAndSurvivesDeletedApp(t *testing.T) {
	e := newMgrEnv(t)
	ctx := context.Background()
	e.write(logLine("app-quiet-otter-3f9a@file", "websecure", "/", "203.0.113.1", 200))
	e.m.Poll(ctx)
	e.m.Flush(ctx)
	// More traffic from the same visitor in the same hour: requests add up, the visitor stays one.
	e.write(logLine("app-quiet-otter-3f9a@file", "websecure", "/", "203.0.113.1", 500))
	e.m.tail.reset()
	e.m.Poll(ctx)
	e.m.Flush(ctx)
	var req, e5, vis int64
	if err := e.st.DB.QueryRow(`SELECT requests, errors_5xx, visitors FROM traffic_daily WHERE app_id = 'app_1'`).Scan(&req, &e5, &vis); err != nil {
		t.Fatal(err)
	}
	if req != 2 || e5 != 1 || vis != 1 {
		t.Errorf("daily = %d requests, %d errors, %d visitors", req, e5, vis)
	}
	// One page view (the 500 is not one); both answers took 1 µs, the fastest bucket.
	for _, table := range []string{"traffic_hourly", "traffic_daily"} {
		var views, fast, slower int64
		q := `SELECT views, speed_0, speed_1 + speed_2 + speed_3 + speed_4 + speed_5 + speed_6 + speed_7 FROM ` + table + ` WHERE app_id = 'app_1'`
		if err := e.st.DB.QueryRow(q).Scan(&views, &fast, &slower); err != nil {
			t.Fatal(err)
		}
		if views != 1 || fast != 2 || slower != 0 {
			t.Errorf("%s: %d views, speed %d fast and %d slower", table, views, fast, slower)
		}
	}

	// An app deleted between reading and saving: its counts go, the others are saved.
	e.write(
		logLine("app-quiet-otter-3f9a@file", "websecure", "/", "203.0.113.1", 200),
		logLine("app-other-app-1234@file", "websecure", "/", "203.0.113.1", 200),
	)
	e.m.tail.reset()
	e.m.Poll(ctx)
	e.exec(`DELETE FROM apps WHERE id = 'app_1'`)
	e.m.Flush(ctx)
	if got := e.count(`SELECT COUNT(*) FROM traffic_daily WHERE app_id = 'app_1'`); got != 0 {
		t.Errorf("stats of the deleted app remain: %d rows", got)
	}
	if got := e.count(`SELECT COUNT(*) FROM traffic_paths WHERE app_id = 'app_1'`); got != 0 {
		t.Errorf("paths of the deleted app remain: %d rows", got)
	}
	if got := e.count(`SELECT COALESCE(SUM(requests), 0) FROM traffic_daily WHERE app_id = 'app_2'`); got != 1 {
		t.Errorf("other app requests = %d", got)
	}
}

func TestPrune(t *testing.T) {
	e := newMgrEnv(t)
	old := e.now.Add(-Retention - 48*time.Hour)          // past Retention, within DailyRetention
	ancient := e.now.Add(-DailyRetention - 48*time.Hour) // past both
	recent := e.now.Add(-24 * time.Hour)
	for _, ts := range []time.Time{ancient, old, recent} {
		day := ts.Format("2006-01-02")
		e.exec(`INSERT INTO traffic_hourly (app_id, hour, requests) VALUES ('app_1', ?, 1)`, ts.Truncate(time.Hour).Unix())
		e.exec(`INSERT INTO traffic_daily (app_id, day, requests) VALUES ('app_1', ?, 1)`, day)
		e.exec(`INSERT INTO traffic_paths (app_id, day, path, views) VALUES ('app_1', ?, '/', 1)`, day)
		e.exec(`INSERT INTO traffic_not_found (app_id, day, path, hits) VALUES ('app_1', ?, '/x', 1)`, day)
		e.exec(`INSERT INTO traffic_countries (app_id, day, country, requests) VALUES ('app_1', ?, 'NL', 1)`, day)
		e.exec(`INSERT INTO traffic_referrers (app_id, day, host, visits) VALUES ('app_1', ?, 'x.com', 1)`, day)
	}
	e.m.Prune(context.Background())
	for _, table := range []string{"traffic_hourly", "traffic_paths", "traffic_not_found", "traffic_countries", "traffic_referrers"} {
		if got := e.count("SELECT COUNT(*) FROM " + table); got != 1 {
			t.Errorf("%s: %d rows left, want 1", table, got)
		}
	}
	// Day totals stay longer, for comparing 30 days with the 30 before.
	if got := e.count("SELECT COUNT(*) FROM traffic_daily"); got != 2 {
		t.Errorf("traffic_daily: %d rows left, want 2", got)
	}
}

// Bots, 404 paths and direct visits reach the database.
func TestBotsNotFoundAndDirectAreSaved(t *testing.T) {
	e := newMgrEnv(t)
	bot := strings.Replace(logLine("app-quiet-otter-3f9a@file", "websecure", "/", "198.51.100.9", 200), "Mozilla/5.0 Firefox/130 UNIQUE-UA", "curl/8.0", 1)
	e.write(
		logLine("app-quiet-otter-3f9a@file", "websecure", "/", "203.0.113.1", 200),
		logLine("app-quiet-otter-3f9a@file", "websecure", "/missing.png", "203.0.113.1", 404),
		bot,
	)
	e.run()
	if got := e.count(`SELECT bots FROM traffic_hourly WHERE app_id = 'app_1'`); got != 1 {
		t.Errorf("hourly bots = %d", got)
	}
	if got := e.count(`SELECT bots FROM traffic_daily WHERE app_id = 'app_1'`); got != 1 {
		t.Errorf("daily bots = %d", got)
	}
	if got := e.count(`SELECT hits FROM traffic_not_found WHERE app_id = 'app_1' AND path = '/missing.png'`); got != 1 {
		t.Errorf("404 hits = %d", got)
	}
	if got := e.count(`SELECT visits FROM traffic_referrers WHERE app_id = 'app_1' AND host = ?`, DirectName); got != 1 {
		t.Errorf("direct visits = %d", got)
	}
}

func TestCountryFromHeaderOrGeo(t *testing.T) {
	e := newMgrEnv(t)
	line := func(country string) string {
		return strings.Replace(logLine("app-quiet-otter-3f9a@file", "websecure", "/", "203.0.113.1", 200), `"request_Cf-Ipcountry":"NL"`, `"request_Cf-Ipcountry":"`+country+`"`, 1)
	}
	e.write(line("DE"), line("XX"))
	e.run()
	for code, want := range map[string]int64{"DE": 1, UnknownCountry: 1} {
		if got := e.count(`SELECT requests FROM traffic_countries WHERE app_id = 'app_1' AND country = ?`, code); got != want {
			t.Errorf("%s = %d requests, want %d", code, got, want)
		}
	}
}

func TestWatchWakesTheLoopOnceAndKeepsItFast(t *testing.T) {
	e := newMgrEnv(t)
	if e.m.watched() {
		t.Fatal("watched before anyone asked")
	}
	e.m.Watch()
	e.m.Watch() // already watched: no second wake-up queued (the channel holds one)
	if !e.m.watched() {
		t.Error("not watched after Watch")
	}
	select {
	case <-e.m.wake:
	default:
		t.Error("Watch after a quiet spell did not wake the loop")
	}
	select {
	case <-e.m.wake:
		t.Error("a second wake-up while already watched")
	default:
	}
}

func TestRunSavesWithinSecondsWhileWatched(t *testing.T) {
	e := newMgrEnv(t)
	// A clock that runs from the time of the log line: with the real date the
	// line would be past Retention and pruned right away.
	start, base := time.Now(), time.Date(2026, 10, 30, 14, 5, 0, 0, time.UTC)
	e.m.Now = func() time.Time { return base.Add(time.Since(start)) }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { e.m.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	e.write(logLine("app-quiet-otter-3f9a@file", "websecure", "/", "203.0.113.1", 200))
	e.m.Watch()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var n int64
		_ = e.st.DB.QueryRow(`SELECT COALESCE(SUM(requests), 0) FROM traffic_hourly WHERE app_id='app_1'`).Scan(&n)
		if n == 1 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("the request was not saved within 5 seconds of Watch")
}

func TestLastUseIsSaved(t *testing.T) {
	e := newMgrEnv(t)
	ua := func(line, ua string) string { return strings.Replace(line, "Mozilla/5.0 Firefox/130 UNIQUE-UA", ua, 1) }
	// An API call uses the app; a crawler, a scanner with a browser's user
	// agent but without its Sec-Fetch-Site, or a request answered 404 does not.
	scanner := strings.Replace(logLine("app-other-app-1234@file", "websecure", "/wp-login.php", "198.51.100.9", 200), `"request_Sec-Fetch-Site":"same-origin",`, "", 1)
	e.write(
		ua(logLine("app-quiet-otter-3f9a@file", "websecure", "/api/hook", "198.51.100.9", 200), "curl/8.0"),
		ua(logLine("app-other-app-1234@file", "websecure", "/", "198.51.100.9", 200), "Googlebot/2.1"),
		scanner,
		ua(logLine("app-other-app-1234@file", "websecure", "/.env", "198.51.100.9", 404), "python-requests/2.31"),
	)
	e.run()
	at := time.Date(2026, 10, 30, 14, 4, 0, 0, time.UTC)
	if got := e.count(`SELECT last_used_at FROM apps WHERE id = 'app_1'`); got != at.Unix() {
		t.Errorf("saved use: %d", got)
	}
	if got := e.count(`SELECT last_used_at FROM apps WHERE id = 'app_2'`); got != 0 {
		t.Errorf("a crawler or scanner used app_2: %d", got)
	}
}
