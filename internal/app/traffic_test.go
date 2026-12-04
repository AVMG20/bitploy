package app

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"testing"
	"time"

	"github.com/AVMG20/bitploy/internal/traffic"
)

func TestGetTraffic(t *testing.T) {
	e := newOpsEnv(t)
	ctx := context.Background()
	e.addApp(t, "app_t", "traffic-app", "usr_owner", "web")
	now := e.now // 2026-10-29 12:00 UTC
	hour := func(back int) int64 { return now.Truncate(time.Hour).Add(-time.Duration(back) * time.Hour).Unix() }
	day := func(back int) string { return now.AddDate(0, 0, -back).Format("2006-01-02") }

	e.exec(t, `INSERT INTO traffic_hourly (app_id, hour, requests, errors_5xx, visitors) VALUES ('app_t', ?, 40, 2, 10), ('app_t', ?, 60, 0, 8), ('app_t', ?, 99, 9, 99)`,
		hour(0), hour(5), hour(30)) // the last one is outside 24 hours
	e.exec(t, `INSERT INTO traffic_daily (app_id, day, requests, errors_5xx, visitors) VALUES ('app_t', ?, 100, 2, 12), ('app_t', ?, 500, 5, 70), ('app_t', ?, 900, 0, 90)`,
		day(0), day(1), day(20))
	e.exec(t, `INSERT INTO traffic_paths (app_id, day, path, views) VALUES ('app_t', ?, '/', 30), ('app_t', ?, '/', 20), ('app_t', ?, '/about', 5), ('app_t', ?, '/old', 7), ('app_t', ?, '(other)', 50)`,
		day(0), day(1), day(0), day(20), day(0))
	e.exec(t, `INSERT INTO traffic_countries (app_id, day, country, requests, visitors) VALUES ('app_t', ?, 'NL', 80, 9), ('app_t', ?, 'unknown', 20, 3)`, day(0), day(0))
	e.exec(t, `INSERT INTO traffic_referrers (app_id, day, host, visits) VALUES ('app_t', ?, 'example.com', 4)`, day(0))

	tr, err := e.svc.GetTraffic(ctx, e.owner, "traffic-app", "24h")
	if err != nil {
		t.Fatal(err)
	}
	if tr.Granularity != "hour" || len(tr.Points) != 24 {
		t.Fatalf("24h: %s, %d points", tr.Granularity, len(tr.Points))
	}
	if last := tr.Points[23]; !last.TS.Equal(now.Truncate(time.Hour)) || last.Requests != 40 || last.Visitors != 10 || last.Errors != 2 {
		t.Errorf("last point: %+v", last)
	}
	if tr.Points[0].Requests != 0 {
		t.Errorf("empty hours are zero: %+v", tr.Points[0])
	}
	// 100 requests and 2 errors in the last 24 hours: 2%. Hourly visitors (18) and the two days
	// (82) are both upper bounds, the smaller one is shown.
	if tr.Totals.Requests != 100 || tr.Totals.Errors != 2 || tr.Totals.ErrorRate != 2 || tr.Totals.Visitors != 18 {
		t.Errorf("24h totals: %+v", tr.Totals)
	}
	if tr.VisitorsToday != 12 {
		t.Errorf("visitors today = %d", tr.VisitorsToday)
	}
	// Lists cover today and yesterday; "(other)" is not a page.
	if len(tr.Pages) != 2 || tr.Pages[0] != (TrafficItem{Name: "/", Count: 50}) || tr.Pages[1].Name != "/about" {
		t.Errorf("pages: %+v", tr.Pages)
	}
	if len(tr.Countries) != 2 || tr.Countries[0] != (TrafficCountry{Code: "NL", Requests: 80, Visitors: 9}) {
		t.Errorf("countries: %+v", tr.Countries)
	}
	if len(tr.Referrers) != 1 || tr.Referrers[0] != (TrafficItem{Name: "example.com", Count: 4}) {
		t.Errorf("referrers: %+v", tr.Referrers)
	}

	tr, err = e.svc.GetTraffic(ctx, e.owner, "traffic-app", "7d")
	if err != nil {
		t.Fatal(err)
	}
	if tr.Granularity != "day" || len(tr.Points) != 7 || tr.Points[6].Requests != 100 || tr.Points[5].Visitors != 70 {
		t.Errorf("7d points: %+v", tr.Points)
	}
	if tr.Totals.Requests != 600 || tr.Totals.Visitors != 82 || tr.Totals.Errors != 7 || tr.Totals.ErrorRate != 1.2 {
		t.Errorf("7d totals: %+v", tr.Totals)
	}

	tr, err = e.svc.GetTraffic(ctx, e.owner, "traffic-app", "30d")
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Points) != 30 || tr.Totals.Requests != 1500 || tr.Totals.Visitors != 172 {
		t.Errorf("30d: %d points, totals %+v", len(tr.Points), tr.Totals)
	}
	if len(tr.Pages) != 3 {
		t.Errorf("30d pages: %+v", tr.Pages)
	}
}

func TestGetTrafficToday(t *testing.T) {
	e := newOpsEnv(t)
	e.addApp(t, "app_t", "traffic-app", "usr_owner", "web")
	e.exec(t, `INSERT INTO traffic_daily (app_id, day, requests, visitors) VALUES ('app_t', ?, 10, 4), ('app_t', ?, 99, 50)`,
		e.now.Format("2006-01-02"), e.now.AddDate(0, 0, -1).Format("2006-01-02"))
	e.exec(t, `INSERT INTO traffic_paths (app_id, day, path, views) VALUES ('app_t', ?, '/', 10)`, e.now.Format("2006-01-02"))
	tr, err := e.svc.GetTraffic(context.Background(), e.owner, "traffic-app", "today")
	if err != nil {
		t.Fatal(err)
	}
	if tr.VisitorsToday != 4 || tr.Totals.Requests != 10 || tr.Totals.Visitors != 4 {
		t.Errorf("today: %+v", tr)
	}
	if len(tr.Points) != 0 || len(tr.Pages) != 0 || tr.Points == nil || tr.Pages == nil {
		t.Errorf("today must carry no series or lists, as empty arrays: %+v", tr)
	}
}

func TestGetTrafficEmptyAndErrors(t *testing.T) {
	e := newOpsEnv(t)
	ctx := context.Background()
	e.addApp(t, "app_t", "traffic-app", "usr_owner", "web")

	tr, err := e.svc.GetTraffic(ctx, e.owner, "traffic-app", "")
	if err != nil {
		t.Fatal(err)
	}
	if tr.Window != "24h" || len(tr.Points) != 24 || tr.Totals.Requests != 0 || tr.Totals.ErrorRate != 0 {
		t.Errorf("empty: %+v", tr)
	}
	if tr.Pages == nil || tr.Countries == nil || tr.Referrers == nil {
		t.Error("empty lists must be [] not null")
	}
	if _, err := e.svc.GetTraffic(ctx, e.owner, "traffic-app", "1y"); depCode(err) != "invalid_window" {
		t.Errorf("bad window: %v", err)
	}
	if _, err := e.svc.GetTraffic(ctx, e.other, "traffic-app", "24h"); depCode(err) != "app_not_found" {
		t.Errorf("other user's app: %v", err)
	}
	if _, err := e.svc.GetTraffic(ctx, e.admin, "traffic-app", "24h"); err != nil {
		t.Errorf("admin session: %v", err)
	}
}

func TestGetTrafficPreviousAndNewCounts(t *testing.T) {
	e := newOpsEnv(t)
	ctx := context.Background()
	e.addApp(t, "app_t", "traffic-app", "usr_owner", "web")
	now := e.now // 2026-10-29 12:00 UTC
	hour := func(back int) int64 { return now.Truncate(time.Hour).Add(-time.Duration(back) * time.Hour).Unix() }
	day := func(back int) string { return now.AddDate(0, 0, -back).Format("2006-01-02") }

	// Current 24 hours: hour 0. Previous 24 hours: hours 24 to 47.
	e.exec(t, `INSERT INTO traffic_hourly (app_id, hour, requests, errors_4xx, errors_5xx, visitors, bots) VALUES
		('app_t', ?, 100, 7, 1, 10, 40), ('app_t', ?, 50, 3, 5, 20, 10), ('app_t', ?, 30, 0, 0, 30, 0), ('app_t', ?, 9, 0, 0, 9, 0)`,
		hour(0), hour(47), hour(30), hour(48))
	e.exec(t, `INSERT INTO traffic_daily (app_id, day, requests, errors_4xx, errors_5xx, visitors, bots) VALUES
		('app_t', ?, 100, 7, 1, 8, 40), ('app_t', ?, 30, 0, 0, 20, 0), ('app_t', ?, 50, 3, 5, 15, 10),
		('app_t', ?, 30, 0, 0, 5, 0), ('app_t', ?, 70, 0, 0, 7, 0), ('app_t', ?, 999, 0, 0, 99, 0)`,
		day(0), day(1), day(2), day(7), day(13), day(14))
	e.exec(t, `INSERT INTO traffic_not_found (app_id, day, path, hits) VALUES ('app_t', ?, '/gone', 3), ('app_t', ?, '/old.png', 5), ('app_t', ?, '(other)', 9)`,
		day(0), day(1), day(0))
	e.exec(t, `INSERT INTO traffic_referrers (app_id, day, host, visits) VALUES ('app_t', ?, '(direct)', 6), ('app_t', ?, 'example.com', 2)`, day(0), day(0))

	tr, err := e.svc.GetTraffic(ctx, e.owner, "traffic-app", "24h")
	if err != nil {
		t.Fatal(err)
	}
	if want := (TrafficTotals{Requests: 100, Visitors: 10, Errors: 1, ErrorRate: 1, ClientErrors: 7, Bots: 40}); tr.Totals != want {
		t.Errorf("24h totals: %+v, want %+v", tr.Totals, want)
	}
	if last := tr.Points[23]; last.ClientErrors != 7 {
		t.Errorf("last point: %+v", last)
	}
	// Hours 47 and 30 (not 48). Visitors: the hours say 50, the two days they touch say 35.
	if tr.Previous == nil {
		t.Fatal("24h: no previous")
	}
	if want := (TrafficTotals{Requests: 80, Visitors: 35, Errors: 5, ErrorRate: 6.3, ClientErrors: 3, Bots: 10}); *tr.Previous != want {
		t.Errorf("24h previous: %+v, want %+v", *tr.Previous, want)
	}
	if len(tr.NotFound) != 2 || tr.NotFound[0] != (TrafficItem{Name: "/old.png", Count: 5}) {
		t.Errorf("not found: %+v", tr.NotFound)
	}
	if len(tr.Referrers) != 2 || tr.Referrers[0] != (TrafficItem{Name: "(direct)", Count: 6}) {
		t.Errorf("referrers: %+v", tr.Referrers)
	}

	// 7 days: the 7 before are days 7 to 13.
	tr, err = e.svc.GetTraffic(ctx, e.owner, "traffic-app", "7d")
	if err != nil {
		t.Fatal(err)
	}
	if tr.Totals.Requests != 180 || tr.Totals.Bots != 50 || tr.Totals.ClientErrors != 10 {
		t.Errorf("7d totals: %+v", tr.Totals)
	}
	// At 12:00 half of today has passed, so half of day 7 counts: 70 + 15 requests, 7 + 3 visitors.
	if tr.Previous == nil || tr.Previous.Requests != 85 || tr.Previous.Visitors != 10 {
		t.Errorf("7d previous: %+v", tr.Previous)
	}
	// 30 days: stats go back 14 days only, so there is nothing to compare with.
	if tr, err = e.svc.GetTraffic(ctx, e.owner, "traffic-app", "30d"); err != nil || tr.Previous != nil {
		t.Errorf("30d previous: %+v, %v", tr.Previous, err)
	}
	if tr, err = e.svc.GetTraffic(ctx, e.owner, "traffic-app", "today"); err != nil || tr.Previous != nil || tr.NotFound == nil {
		t.Errorf("today: %+v, %v", tr, err)
	}

	// Half an hour into the current hour, half of hour 24 counts too.
	e.exec(t, `INSERT INTO traffic_hourly (app_id, hour, requests, visitors) VALUES ('app_t', ?, 10, 2)`, hour(24))
	e.now = now.Add(30 * time.Minute)
	if tr, err = e.svc.GetTraffic(ctx, e.owner, "traffic-app", "24h"); err != nil || tr.Previous == nil || tr.Previous.Requests != 85 {
		t.Errorf("24h previous at half past: %+v, %v", tr.Previous, err)
	}
	e.now = now

	// An app younger than the previous period has nothing to compare with either.
	e.exec(t, `UPDATE apps SET created_at = ? WHERE id = 'app_t'`, now.AddDate(0, 0, -10).Unix())
	if tr, err = e.svc.GetTraffic(ctx, e.owner, "traffic-app", "7d"); err != nil || tr.Previous != nil {
		t.Errorf("young app 7d previous: %+v, %v", tr.Previous, err)
	}
	if tr, err = e.svc.GetTraffic(ctx, e.owner, "traffic-app", "24h"); err != nil || tr.Previous == nil {
		t.Errorf("young app 24h previous: %+v, %v", tr.Previous, err)
	}
}

// Page views and answer times come from the hour and day rows like the other
// totals; the times are estimated from the buckets, per point and in total.
func TestGetTrafficViewsAndSpeed(t *testing.T) {
	e := newOpsEnv(t)
	ctx := context.Background()
	e.addApp(t, "app_t", "traffic-app", "usr_owner", "web")
	now := e.now // 2026-10-29 12:00 UTC
	hour := func(back int) int64 { return now.Truncate(time.Hour).Add(-time.Duration(back) * time.Hour).Unix() }
	day := func(back int) string { return now.AddDate(0, 0, -back).Format("2006-01-02") }

	// Hour 0: 10 answers between 100 and 200 ms. Hour 2: 8 under 50 ms, 2 between 1 and 2 s.
	e.exec(t, `INSERT INTO traffic_hourly (app_id, hour, requests, views, speed_0, speed_2, speed_5) VALUES
		('app_t', ?, 20, 12, 0, 10, 0), ('app_t', ?, 15, 6, 8, 0, 2)`, hour(0), hour(2))
	e.exec(t, `INSERT INTO traffic_daily (app_id, day, requests, views, speed_0, speed_2, speed_5) VALUES
		('app_t', ?, 35, 18, 8, 10, 2), ('app_t', ?, 10, 4, 0, 0, 0)`, day(0), day(1))

	tr, err := e.svc.GetTraffic(ctx, e.owner, "traffic-app", "24h")
	if err != nil {
		t.Fatal(err)
	}
	ms := func(p *int64) any {
		if p == nil {
			return nil
		}
		return *p
	}
	last, quiet := tr.Points[23], tr.Points[22]
	if last.PageViews != 12 || ms(last.MedianMS) != int64(150) || ms(last.P95MS) != int64(195) {
		t.Errorf("last point: views %d, median %v, p95 %v", last.PageViews, ms(last.MedianMS), ms(last.P95MS))
	}
	if quiet.MedianMS != nil || quiet.P95MS != nil {
		t.Errorf("an hour without answers has no times: %v %v", ms(quiet.MedianMS), ms(quiet.P95MS))
	}
	// 20 answers: 8 fast, 10 middling, 2 slow. The 10th is in the 100 to 200 ms bucket (the
	// 2nd of 10: 120 ms); the 19th is in the 1 to 2 s one (half way: 1500 ms).
	to := tr.Totals
	if to.PageViews != 18 || to.Timed != 20 || to.Slow != 2 || ms(to.MedianMS) != int64(120) || ms(to.P95MS) != int64(1500) {
		t.Errorf("24h totals: views %d, timed %d, slow %d, median %v, p95 %v", to.PageViews, to.Timed, to.Slow, ms(to.MedianMS), ms(to.P95MS))
	}

	tr, err = e.svc.GetTraffic(ctx, e.owner, "traffic-app", "7d")
	if err != nil {
		t.Fatal(err)
	}
	if tr.Totals.PageViews != 22 || tr.Points[6].PageViews != 18 || tr.Points[5].MedianMS != nil {
		t.Errorf("7d: totals %+v, points %+v %+v", tr.Totals, tr.Points[5], tr.Points[6])
	}
}

func TestGetTrafficList(t *testing.T) {
	e := newOpsEnv(t)
	ctx := context.Background()
	e.addApp(t, "app_t", "traffic-app", "usr_owner", "web")
	for i := 0; i < 15; i++ {
		e.exec(t, `INSERT INTO traffic_paths (app_id, day, path, views) VALUES ('app_t', ?, ?, ?)`, e.now.Format("2006-01-02"), fmt.Sprintf("/p%d", i), i+1)
	}
	tr, err := e.svc.GetTraffic(ctx, e.owner, "traffic-app", "7d")
	if err != nil || len(tr.Pages) != 10 {
		t.Fatalf("top: %d pages, %v", len(tr.Pages), err)
	}
	tr, err = e.svc.GetTrafficList(ctx, e.owner, "traffic-app", "7d", "pages")
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Pages) != 15 || tr.Pages[0].Name != "/p14" || tr.Totals.Requests != 0 || tr.Points == nil || tr.Countries == nil || tr.NotFound == nil {
		t.Errorf("full list: %+v", tr)
	}
	if tr, err = e.svc.GetTrafficList(ctx, e.owner, "traffic-app", "7d", "not_found"); err != nil || tr.NotFound == nil || len(tr.Pages) != 0 {
		t.Errorf("not found list: %+v, %v", tr, err)
	}
	if _, err := e.svc.GetTrafficList(ctx, e.owner, "traffic-app", "7d", "users"); depCode(err) != "invalid_list" {
		t.Errorf("bad list: %v", err)
	}
	if _, err := e.svc.GetTrafficList(ctx, e.owner, "traffic-app", "1y", "pages"); depCode(err) != "invalid_window" {
		t.Errorf("bad window: %v", err)
	}
	if _, err := e.svc.GetTrafficList(ctx, e.other, "traffic-app", "7d", "pages"); depCode(err) != "app_not_found" {
		t.Errorf("other user's app: %v", err)
	}
}

func TestGetVisitorsCountsEachPersonOnce(t *testing.T) {
	e := newOpsEnv(t)
	ctx := context.Background()
	now := e.now
	hour := func(back int) int64 { return now.Truncate(time.Hour).Add(-time.Duration(back) * time.Hour).Unix() }
	e.exec(t, `INSERT INTO projects (id, user_id, name, created_at, updated_at) VALUES ('prj_a', 'usr_owner', 'a', 1, 1), ('prj_b', 'usr_owner', 'b', 2, 2), ('prj_x', 'usr_other', 'x', 3, 3)`)
	for _, a := range []struct{ id, slug, user, typ, project string }{
		{"app_a1", "a1", "usr_owner", "web", "prj_a"}, {"app_a2", "a2", "usr_owner", "web", "prj_a"},
		{"app_a3", "a3", "usr_owner", "worker", "prj_a"}, {"app_b1", "b1", "usr_owner", "web", "prj_b"},
		{"app_x1", "x1", "usr_other", "web", "prj_x"},
	} {
		e.addApp(t, a.id, a.slug, a.user, a.typ)
		e.exec(t, `UPDATE apps SET project_id = ?, alias = ? WHERE id = ?`, a.project, a.slug, a.id)
	}
	// People 0-9 used a1, 5-14 used a2, 0-2 and 20-21 used b1; x1 is someone else's.
	sketch := func(people ...int) []byte {
		var s traffic.Sketch
		for _, p := range people {
			b := sha256.Sum256([]byte(fmt.Sprint("person", p)))
			s.Add(binary.BigEndian.Uint64(b[:]))
		}
		out, _ := s.MarshalBinary()
		return out
	}
	span := func(from, to int) []int {
		var out []int
		for i := from; i < to; i++ {
			out = append(out, i)
		}
		return out
	}
	e.exec(t, `INSERT INTO traffic_visitor_sketches (app_id, hour, sketch) VALUES ('app_a1', ?, ?), ('app_a2', ?, ?), ('app_b1', ?, ?), ('app_x1', ?, ?), ('app_a1', ?, ?)`,
		hour(0), sketch(span(0, 10)...), hour(3), sketch(span(5, 15)...), hour(0), sketch(0, 1, 2, 20, 21), hour(0), sketch(span(100, 150)...),
		hour(47), sketch(span(0, 4)...)) // the first hour of the 24 before
	v, err := e.svc.GetVisitors(ctx, e.owner)
	if err != nil {
		t.Fatal(err)
	}
	if v.Visitors != 17 || len(v.Points) != 24 || v.Points[23].Visitors != 12 || v.Points[20].Visitors != 10 {
		t.Errorf("all: %d visitors, points %+v", v.Visitors, v.Points)
	}
	if len(v.Projects) != 2 || v.Projects[0].ID != "prj_b" || v.Projects[0].Visitors != 5 || v.Projects[1].Visitors != 15 {
		t.Errorf("projects: %+v", v.Projects)
	}
	if v.Previous == nil || *v.Previous != 4 {
		t.Errorf("previous = %v", v.Previous)
	}
}
