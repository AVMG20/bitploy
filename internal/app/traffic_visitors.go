package app

import (
	"context"
	"math"
	"time"

	"github.com/AVMG20/bitploy/internal/apperr"
	"github.com/AVMG20/bitploy/internal/traffic"
)

// VisitorsSummary is the visitors of all the caller's websites together over
// the last 24 hours (GET /traffic/visitors): someone who used three of them
// counts once, unlike adding up each app's own number.
type VisitorsSummary struct {
	Window   string            `json:"window" doc:"Always 24h, per hour"`
	Visitors int64             `json:"visitors" doc:"Distinct visitors over all websites (estimate, close to exact for small numbers)"`
	Previous *int64            `json:"previous" doc:"The same for the 24 hours before; null when that is not known yet"`
	Points   []VisitorsPoint   `json:"points" doc:"Distinct visitors per hour, 24 points"`
	Projects []ProjectVisitors `json:"projects" doc:"The same per project, for projects with a running website"`
}

type VisitorsPoint struct {
	TS       time.Time `json:"ts"`
	Visitors int64     `json:"visitors"`
}

type ProjectVisitors struct {
	ID       string          `json:"id"`
	Visitors int64           `json:"visitors"`
	Points   []VisitorsPoint `json:"points"`
}

// GetVisitors counts the distinct visitors of the running websites in the
// caller's projects (their own and the ones shared with them), in all and per
// project, from the hourly visitor sketches. Visitor hashes change at
// midnight UTC, so over the 24 hours someone seen before and after midnight
// counts twice, as on an app's own page.
func (s *Service) GetVisitors(ctx context.Context, a Actor) (VisitorsSummary, error) {
	s.trafficMgr().Watch()
	projects, err := s.Q.ListProjectsForUser(ctx, a.UserID)
	if err != nil {
		return VisitorsSummary{}, apperr.Internal(err)
	}
	projectOf := map[string]string{} // app id -> project id
	var order []string
	for _, p := range projects {
		apps, err := s.Q.ListAppsByProject(ctx, p.ID)
		if err != nil {
			return VisitorsSummary{}, apperr.Internal(err)
		}
		has := false
		for _, ap := range apps {
			// The websites Home counts: running web apps that are not a service template.
			if ap.Type == "web" && ap.Template == "" && ap.Status == "running" {
				projectOf[ap.ID] = p.ID
				has = true
			}
		}
		if has {
			order = append(order, p.ID)
		}
	}

	now := s.Now().UTC()
	hourStart := now.Truncate(time.Hour).Add(-(trafficHours - 1) * time.Hour)
	prevHourStart := hourStart.Add(-trafficHours * time.Hour)
	rows, err := s.Q.TrafficSketchesSince(ctx, prevHourStart.Unix())
	if err != nil {
		return VisitorsSummary{}, apperr.Internal(err)
	}
	type key struct {
		project string // "" is all projects
		hour    int64
	}
	sketches := map[key]*traffic.Sketch{}
	add := func(k key, b []byte) {
		sk := sketches[k]
		if sk == nil {
			sk = new(traffic.Sketch)
			sketches[k] = sk
		}
		_ = sk.UnmarshalBinary(b) // a damaged row counts as nobody
	}
	for _, r := range rows {
		pid, ok := projectOf[r.AppID]
		if !ok {
			continue
		}
		add(key{"", r.Hour}, r.Sketch)
		add(key{pid, r.Hour}, r.Sketch)
	}

	// over merges the sketches of a project (or all) from hour from up to, not including, to.
	over := func(project string, from, to time.Time) *traffic.Sketch {
		var u traffic.Sketch
		for h := from; h.Before(to); h = h.Add(time.Hour) {
			if sk := sketches[key{project, h.Unix()}]; sk != nil {
				u.Merge(sk)
			}
		}
		return &u
	}
	end := hourStart.Add(trafficHours * time.Hour)
	series := func(project string) (int64, []VisitorsPoint) {
		pts := make([]VisitorsPoint, 0, trafficHours)
		for i := 0; i < trafficHours; i++ {
			ts := hourStart.Add(time.Duration(i) * time.Hour)
			var n int64
			if sk := sketches[key{project, ts.Unix()}]; sk != nil {
				n = sk.Count()
			}
			pts = append(pts, VisitorsPoint{TS: ts, Visitors: n})
		}
		return over(project, hourStart, end).Count(), pts
	}

	out := VisitorsSummary{Window: "24h", Projects: make([]ProjectVisitors, 0, len(order))}
	out.Visitors, out.Points = series("")
	for _, pid := range order {
		n, pts := series(pid)
		out.Projects = append(out.Projects, ProjectVisitors{ID: pid, Visitors: n, Points: pts})
	}

	// The 24 hours before end where the current ones are now, partway into the
	// current hour: of the hour just before the window, only that share counts
	// (as on an app's own page), taken as that share of the visitors it adds.
	first, err := s.Q.TrafficFirstSketchHour(ctx)
	if err != nil {
		return VisitorsSummary{}, apperr.Internal(err)
	}
	if first > 0 && first <= prevHourStart.Unix() {
		lastHour := hourStart.Add(-time.Hour)
		without := over("", prevHourStart, lastHour).Count()
		with := over("", prevHourStart, hourStart).Count()
		share := float64(now.Sub(now.Truncate(time.Hour))) / float64(time.Hour)
		p := without + int64(math.Round(float64(with-without)*share))
		out.Previous = &p
	}
	return out, nil
}
