package mcp

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/AVMG20/bitploy/internal/app"
	"github.com/AVMG20/bitploy/internal/apperr"
)

// The tools for env names, traffic, the backup schedule and catalog updates.
// Each has the scope of its REST endpoint: listEnv and getTraffic read,
// updateBackupSettings and updateCatalogApp deploy.

type listEnvIn struct {
	App   string   `json:"app" jsonschema:"The app's slug or ID (app_...). Find it with list_apps."`
	Names []string `json:"names,omitempty" jsonschema:"Variable names to check, like [\"DATABASE_URL\",\"DISCORD_TOKEN\"]. The result then says for each one whether it is set (missing lists those that are not). Leave it out to list every variable."`
}

type trafficIn struct {
	App    string `json:"app" jsonschema:"The app's slug or ID (app_...). Find it with list_apps."`
	Window string `json:"window,omitempty" jsonschema:"24h (default, per hour), 7d or 30d (per day)."`
}

type backupScheduleIn struct {
	App      string   `json:"app" jsonschema:"The app's slug or ID (app_...). Find it with list_apps."`
	Schedule string   `json:"schedule,omitempty" jsonschema:"off, every_6h or every_12h (at the app's own backup time and every 6 or 12 hours after it), daily (every night), weekly (every Sunday) or monthly (on the 1st), at the app's own backup time between 02:00 and 06:00 UTC. Leave it out to keep the current schedule."`
	KeepMode string   `json:"keep_mode,omitempty" jsonschema:"last: keep the newest keep backups; days: keep backups for keep days. Leave it out to keep the current one."`
	Keep     *int64   `json:"keep,omitempty" jsonschema:"How many backups (keep_mode last, 1 to 100) or how many days (keep_mode days, 1 to 365). Leave it out to keep the current number."`
	Exclude  []string `json:"exclude,omitempty" jsonschema:"Files or folders (relative to /data, like media/cache) that backups leave out from now on: caches, generated thumbnails, the app's own backup folder. A folder goes with everything in it. A restore does not delete them."`
	Include  []string `json:"include,omitempty" jsonschema:"Left-out files or folders to back up again."`
	Volume   string   `json:"volume,omitempty" jsonschema:"Only with exclude or include, for an app with several volumes (get_app lists them): the volume's name. Default: the app's first volume."`
}

// excludesLine says in one sentence what backups leave out.
func excludesLine(items []app.BackupExclude) string {
	if len(items) == 0 {
		return "Backups leave nothing out."
	}
	paths := make([]string, len(items))
	for i, e := range items {
		paths[i] = e.Path
		if e.Volume != "" {
			paths[i] = e.Volume + ":" + e.Path
		}
	}
	return "Backups leave out: " + strings.Join(paths, ", ") + "."
}

// scheduleLine says in one sentence when an app's automatic backups run.
func scheduleLine(st app.BackupSettings) string {
	keep := fmt.Sprintf("the newest %d are kept", st.Keep)
	if st.KeepMode == "days" {
		keep = fmt.Sprintf("kept %d days", st.Keep)
	}
	switch st.Schedule {
	case "daily":
		return fmt.Sprintf("Automatic backups: every night at %s UTC, %s.", st.TimeUTC, keep)
	case "weekly":
		return fmt.Sprintf("Automatic backups: every Sunday at %s UTC, %s.", st.TimeUTC, keep)
	case "monthly":
		return fmt.Sprintf("Automatic backups: on the 1st of every month at %s UTC, %s.", st.TimeUTC, keep)
	case "every_6h":
		return fmt.Sprintf("Automatic backups: every 6 hours, from %s UTC on, %s.", st.TimeUTC, keep)
	case "every_12h":
		return fmt.Sprintf("Automatic backups: every 12 hours, from %s UTC on, %s.", st.TimeUTC, keep)
	}
	return "Automatic backups are off."
}

func (s *srv) registerAppTools() {
	svc := s.svc

	addTool(s, "list_env", "List environment variables",
		"An app's environment variables with their values, except hidden ones: those are write-only and show only masked. Use it when an app complains about a missing or wrong variable: pass names to check which of them are set. Per variable: value (or hidden and masked), service (empty when every service of the app gets it), references (the ${{<alias>.VAR}} it uses, like ${{postgres.DATABASE_URL}}) and updated_at. Change them with set_env; a change reaches the running app at restart_app.",
		readOnly(), false, nil,
		func(ctx context.Context, a app.Actor, in listEnvIn) (*result, error) {
			vars, err := svc.ListEnv(ctx, a, in.App)
			if err != nil {
				return nil, err
			}
			type envName struct {
				Name       string   `json:"name"`
				Value      *string  `json:"value,omitempty"`
				Hidden     bool     `json:"hidden,omitempty"`
				Masked     string   `json:"masked,omitempty"`
				Service    string   `json:"service,omitempty"`
				References []string `json:"references,omitempty"`
				UpdatedAt  string   `json:"updated_at"`
			}
			out := make([]envName, len(vars))
			set := map[string]bool{}
			names := make([]string, 0, len(vars))
			for i, v := range vars {
				out[i] = envName{Name: v.Name, Value: v.Value, Hidden: v.Hidden, Service: v.Service, References: v.References, UpdatedAt: v.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z")}
				if v.Hidden || v.Value == nil {
					out[i].Masked = v.Masked
				}
				if !set[v.Name] {
					names = append(names, v.Name)
				}
				set[v.Name] = true
			}
			sort.Strings(names)
			d := data("env", out)
			sum := fmt.Sprintf("%s has %d variable(s)", in.App, len(vars))
			if len(names) > 0 {
				sum += ": " + strings.Join(names, ", ")
			}
			sum += "."
			next := []string{"Hidden values are never shown. To add or change one: set_env, then restart_app."}
			if len(in.Names) > 0 {
				checked := map[string]bool{}
				var missing []string
				for _, n := range in.Names {
					n = strings.TrimSpace(n)
					if n == "" || checked[n] {
						continue
					}
					checked[n] = set[n]
					if !set[n] {
						missing = append(missing, n)
					}
				}
				d["set"] = checked
				d["missing"] = nonNil(missing)
				if len(missing) == 0 {
					sum += " All of the names you asked about are set."
				} else {
					sum += " Not set: " + strings.Join(missing, ", ") + "."
					next = []string{"Ask the user for the missing values (or make up a random secret where any value works), then set_env and restart_app."}
				}
			}
			return &result{Summary: sum, Data: d, Next: next}, nil
		})

	addTool(s, "get_traffic", "Get traffic",
		"Requests, server errors, page views, visitors and answer times of a web app over a window (24h per hour, 7d or 30d per day), from bitploy's proxy. "+
			"Use it for \"is my site working\", \"why is it slow\" and \"how many visitors\": a running app can still answer every request with an error. "+
			"totals: requests, errors (status 500 or more) and error_rate (percent of requests), client_errors (400-499), page_views (pages people opened), visitors (browsers seen using the site, unique per day; scanners and scripts left out), "+
			"median_ms and p95_ms (answer times of people's requests, estimates; null without answers), slow (a second or longer). previous holds the same totals of the period before. "+
			"Also points (the series), the top pages, referrers, countries and not_found (paths answered 404). Workers have no traffic.",
		readOnly(), false,
		enums(map[string][]string{"window": {"24h", "7d", "30d"}}),
		func(ctx context.Context, a app.Actor, in trafficIn) (*result, error) {
			w := in.Window
			if w == "" {
				w = "24h"
			}
			t, err := svc.GetTraffic(ctx, a, in.App, w)
			if err != nil {
				return nil, err
			}
			tt := t.Totals
			sum := fmt.Sprintf("%s over %s: %d request(s), %d server error(s) (%.1f%%), %d page view(s), %d visitor(s).",
				in.App, w, tt.Requests, tt.Errors, tt.ErrorRate, tt.PageViews, tt.Visitors)
			if tt.MedianMS != nil && tt.P95MS != nil {
				sum += fmt.Sprintf(" Answer time: median %d ms, 95%% within %d ms.", *tt.MedianMS, *tt.P95MS)
			}
			var next []string
			switch {
			case tt.Requests == 0:
				next = []string{"No requests in this window. If the user expected visitors, check the address with get_app."}
			case tt.ErrorRate >= 5:
				next = []string{"Many requests fail with a server error. Call get_logs with app=" + in.App + " and kind=runtime to see why."}
			case tt.P95MS != nil && *tt.P95MS >= 2000:
				next = []string{"Some answers are slow. Look at memory and CPU with get_metrics, and at slow queries or calls in the app's code."}
			default:
				next = []string{"Tell the user the numbers that answer their question; not_found lists paths that answered 404."}
			}
			t.Points = nonNil(t.Points)
			return &result{Summary: sum, Data: toMap(t), Next: next}, nil
		})

	addTool(s, "set_backup_schedule", "Set automatic backups",
		"Changes when bitploy backs up an app by itself and how long it keeps those backups. Apps with something to back up start with daily backups kept 14 days. "+
			"schedule off, every_6h, every_12h, daily, weekly (Sunday) or monthly (the 1st), at the app's own time between 02:00 and 06:00 UTC (time_utc); keep_mode last keeps the newest keep backups, days keeps them keep days. "+
			"Retention applies to automatic and before-restore backups; manual ones (create_backup) stay until the user deletes them. Fields left out stay as they are. "+
			"Only turn backups off when the user asks: once set here, bitploy never changes the schedule by itself. Backups count towards the storage allowance (whoami). "+
			"Valkey, Redis, Meilisearch, Typesense and Mailpit get no backups (backups_not_needed). list_backups shows the settings, next_at and excludes. "+
			"exclude leaves files or folders out of the backups (a cache, thumbnails that can be made again, the app's own backup folder), include backs them up again; list_files shows what takes the space (excluded marks what is left out). Only leave out what the user agrees can be lost.",
		idempotent(), true,
		enums(map[string][]string{"schedule": {"off", "every_6h", "every_12h", "daily", "weekly", "monthly"}, "keep_mode": {"last", "days"}}),
		func(ctx context.Context, a app.Actor, in backupScheduleIn) (*result, error) {
			var body app.BackupSettingsInput
			if in.Schedule != "" {
				body.Schedule = &in.Schedule
			}
			if in.KeepMode != "" {
				body.KeepMode = &in.KeepMode
			}
			body.Keep = in.Keep
			var changes []app.BackupExcludeInput
			for _, p := range in.Exclude {
				changes = append(changes, app.BackupExcludeInput{Path: p, Excluded: true})
			}
			for _, p := range in.Include {
				changes = append(changes, app.BackupExcludeInput{Path: p})
			}
			if in.Volume != "" && len(changes) == 0 {
				return nil, apperr.BadRequest("volume_without_paths", "volume only picks the volume for exclude and include; the schedule is the same for every volume.",
					"Leave volume out, or send exclude or include with it.")
			}
			scheduled := body.Schedule != nil || body.KeepMode != nil || body.Keep != nil
			var excl *app.BackupExcludeList
			if len(changes) > 0 {
				// Check them first, so a refused schedule leaves them unsaved too.
				if _, err := svc.SetBackupExcludes(ctx, a, in.App, changes, in.Volume, true); err != nil {
					return nil, err
				}
			}
			var st app.BackupSettings
			if scheduled {
				var err error
				if st, err = svc.UpdateBackupSettings(ctx, a, in.App, body); err != nil {
					return nil, err
				}
			}
			if len(changes) > 0 {
				l, err := svc.SetBackupExcludes(ctx, a, in.App, changes, in.Volume, false)
				if err != nil {
					var ae *apperr.Error
					if scheduled && errors.As(err, &ae) {
						c := *ae
						c.Message = "The schedule was saved, but what backups leave out was not changed: " + c.Message
						return nil, &c
					}
					return nil, err
				}
				l.Items = nonNil(l.Items)
				excl = &l
			}
			// Saving the settings marks the schedule as the user's: only when one of them is given.
			if !scheduled {
				if excl == nil {
					return nil, apperr.BadRequest("nothing_to_change", "There is nothing to change.", "Send schedule, keep_mode, keep, exclude or include.")
				}
				return &result{
					Summary: in.App + ": " + excludesLine(excl.Items),
					Data:    data("excludes", excl.Items),
					Next:    []string{"Tell the user what backups leave out from now on. A restore does not delete those files; a backup made before still holds them."},
				}, nil
			}
			next := []string{"Tell the user when the backups run. They download and restore them in the dashboard (Storage tab of the app)."}
			if st.Schedule == "off" {
				next = []string{"Tell the user bitploy no longer backs up this app by itself; create_backup makes one when they ask."}
			}
			d := data("settings", st)
			sum := in.App + ": " + scheduleLine(st)
			if excl != nil {
				d["excludes"] = excl.Items
				sum += " " + excludesLine(excl.Items)
			}
			return &result{Summary: sum, Data: d, Next: next}, nil
		})

	addTool(s, "update_catalog_app", "Update a one-click app",
		"Updates an app made with deploy_catalog_app to the catalog's newer version (catalog_update on the app, from get_app or list_apps): bitploy replaces its Dockerfile with the catalog's and deploys. "+
			"Data in /data, variables and domains stay. Take a create_backup first: a new version can change its data in a way an older one cannot read. "+
			"Only when the user asks. Errors: not_catalog_app, catalog_up_to_date, git_source_linked. Databases from add_service are not upgraded by bitploy.",
		write(), true, nil,
		func(ctx context.Context, a app.Actor, in appIn) (*result, error) {
			d, err := svc.UpdateCatalogApp(ctx, a, in.App)
			if err != nil {
				return nil, err
			}
			return deploymentResult("Queued the update deployment", d), nil
		})
}
