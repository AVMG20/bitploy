package app

// OWNER: deploy agent. Apps, deployments, sources (files, uploads), env vars,
// lifecycle, logs, the deploy worker and the reconciler. Signatures are a
// shared contract used by internal/api and internal/mcp; implement the
// bodies, keep the signatures.
//
// Files: apps.go (app CRUD, quotas, slugs), apps_env.go, apps_lifecycle.go,
// apps_logs.go, deploy_queue.go (sources and queueing), deploy_worker.go,
// deploy_pipeline.go, deploy_container.go, deploy_reconcile.go,
// deploy_cleanup.go, deploy_runtime.go.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/AVMG20/bitploy/internal/apperr"
	"github.com/AVMG20/bitploy/internal/deploy"
	"github.com/AVMG20/bitploy/internal/dockerx"
	"github.com/AVMG20/bitploy/internal/ids"
	"github.com/AVMG20/bitploy/internal/store/db"
)

const (
	defaultMemoryMB  = 512
	defaultCPUMillis = 500
	// A static site (live deployment built from bitploy's own nginx templates)
	// uses a few MB. It has these fixed limits and does not count towards the
	// memory and CPU allowance of the account.
	staticMemoryMB  = 64
	staticCPUMillis = 500
	minMemoryMB     = 64
	minCPUMillis    = 50
	defaultVolumeMB = 5120
	minVolumeMB     = 100
	maxVolumeMB     = 1 << 20 // 1 TB
	slugReserveDays = 30
)

// normalizeBuildMode validates a build mode; empty means dockerfile.
func normalizeBuildMode(m string) (string, error) {
	m = strings.ToLower(strings.TrimSpace(m))
	if m == "" {
		return deploy.BuildModeDockerfile, nil
	}
	if !deploy.ValidBuildMode(m) {
		return "", apperr.BadRequest("build_mode_invalid", "The build mode "+quote(m)+" is not known.",
			"Use dockerfile (the source needs a Dockerfile, the default), auto (detect what the source is), node (a Node.js app), static_build (build a site and serve the output folder), static (always a plain website) or compose (run the services of the compose file in the source).")
	}
	return m, nil
}

// normalizeComposePath validates where the compose file is: empty (the usual
// names) or a relative path to a .yaml or .yml file inside the project.
func normalizeComposePath(p string) (string, error) {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	if p == "" {
		return "", nil
	}
	clean, err := deploy.CleanRelPath(p)
	lower := strings.ToLower(clean)
	if err != nil || len(clean) > 200 || !(strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml")) {
		return "", apperr.BadRequest("compose_path_invalid", "The compose file path "+quote(p)+" is not allowed.",
			"Use a relative path to a .yaml or .yml file inside the source, like compose.yaml or deploy/compose.prod.yaml, or leave it empty.")
	}
	return clean, nil
}

// normalizeOutputDir validates the folder a static build serves: empty (the
// default of the detected framework) or a relative folder such as dist.
func normalizeOutputDir(d string) (string, error) {
	clean, err := deploy.CleanOutputDir(d)
	if err != nil {
		return "", apperr.BadRequest("output_dir_invalid", "The output folder "+quote(d)+" is not allowed: "+err.Error()+".",
			"Use the folder the build writes to, like dist, build or out, or leave it empty.")
	}
	return clean, nil
}

// normalizeHomePage validates the page served at "/" for a static site without
// index.html: empty (decide from the files) or the name of an .html or .htm
// file at the top of the source. The name is only ever compared with file
// names and copied in Go (see writeInjected), never put in a Dockerfile.
func normalizeHomePage(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	bad := len(p) > 255 || !utf8.ValidString(p) || strings.ContainsAny(p, "/\\") ||
		p != strings.TrimSpace(p) || p == "." || p == ".." || !deploy.IsHTMLName(p)
	for _, r := range p {
		if unicode.IsControl(r) {
			bad = true
		}
	}
	if bad {
		return "", apperr.BadRequest("home_page_invalid", "The home page "+quote(p)+" is not the name of a page.",
			"Use the name of an .html or .htm file in the top folder, like Planning tool.html, or leave it empty.")
	}
	return p, nil
}

// ---- apps ----

// CreateApp makes an app. One with /data on gets the default automatic
// backups (defaultBackups).
func (s *Service) CreateApp(ctx context.Context, a Actor, in CreateAppInput) (App, error) {
	created, err := s.createApp(ctx, a, in)
	if err != nil || !in.Volume {
		return created, err
	}
	s.defaultBackups(ctx, created.ID)
	row, err := s.Q.GetApp(ctx, created.ID)
	if err != nil {
		return created, nil
	}
	return s.appView(ctx, a, row), nil
}

// createApp is CreateApp without the default backups, for AddService: those
// depend on the service template, which is set after the app is made.
func (s *Service) createApp(ctx context.Context, a Actor, in CreateAppInput) (App, error) {
	if err := RequireDeploy(a); err != nil {
		return App{}, err
	}
	user, err := s.activeUser(ctx, a.UserID)
	if err != nil {
		return App{}, err
	}
	// The project: the one given (the caller's own, or one shared with them),
	// else a new one below. An app is always its project owner's: in a shared
	// project it counts against the owner's quotas and uses the owner's
	// domains, and created_by remembers the member who made it.
	projectID, createdBy := "", ""
	if strings.TrimSpace(in.Project) != "" {
		p, err := s.loadProject(ctx, a, in.Project, projectUse)
		if err != nil {
			return App{}, err
		}
		if p.UserID != user.ID {
			owner, err := s.Q.GetUser(ctx, p.UserID)
			if err != nil {
				return App{}, apperr.Internal(err)
			}
			if owner.Status != "active" {
				return App{}, projectOwnerSuspended()
			}
			user, createdBy = owner, a.UserID
		}
		projectID = p.ID
	}

	typ := strings.ToLower(strings.TrimSpace(in.Type))
	if typ == "" {
		typ = "web"
	}
	if typ != "web" && typ != "worker" {
		return App{}, apperr.BadRequest("app_type_invalid", "The app type "+quote(in.Type)+" is not known.", "Use web (an HTTP site or API, the default) or worker (a bot or queue consumer without a port).")
	}
	var port sql.NullInt64
	if in.Port != nil && *in.Port != 0 {
		if err := validPort(*in.Port); err != nil {
			return App{}, err
		}
		port = sql.NullInt64{Int64: *in.Port, Valid: true}
	}
	buildMode, err := normalizeBuildMode(in.BuildMode)
	if err != nil {
		return App{}, err
	}
	mem, cpu := int64(defaultMemoryMB), int64(defaultCPUMillis)
	if deploy.AlwaysStaticMode(buildMode) {
		// Always a static site: fixed limits, nothing to choose (see staticSizeErr).
		mem, cpu = staticMemoryMB, staticCPUMillis
	} else {
		if in.MemoryMB != nil {
			mem = *in.MemoryMB
		}
		if in.CPUMillis != nil {
			cpu = *in.CPUMillis
		}
		if err := validResources(mem, cpu); err != nil {
			return App{}, err
		}
	}
	homePage, err := normalizeHomePage(in.HomePage)
	if err != nil {
		return App{}, err
	}
	outputDir, err := normalizeOutputDir(in.OutputDir)
	if err != nil {
		return App{}, err
	}
	composePath, err := normalizeComposePath(in.ComposePath)
	if err != nil {
		return App{}, err
	}
	volMB := int64(defaultVolumeMB)
	if in.VolumeMB != nil {
		volMB = *in.VolumeMB
	}
	if err := validVolumeMB(volMB); err != nil {
		return App{}, err
	}
	cmds, err := checkDeployCommands(in.Slug, buildMode, in.BeforeDeployCommand, in.AfterDeployCommand)
	if err != nil {
		return App{}, err
	}

	// The app-count limits are checked here for a quick answer and again inside
	// the insert transaction, so parallel create_app calls cannot all pass.
	checkAppCaps := func(q *db.Queries) error {
		n, err := q.CountAppsByUser(ctx, user.ID)
		if err != nil {
			return apperr.Internal(err)
		}
		if n >= user.QuotaApps {
			if createdBy != "" {
				// A member: the owner's other apps are none of their business.
				return apperr.Forbidden("apps_quota_exceeded",
					fmt.Sprintf("The owner of this project already has %d apps, which is the maximum for their account.", n),
					"Apps in a shared project count against its owner's quota. Ask the owner to make room or to ask a bitploy admin for a higher quota.")
			}
			if user.QuotaApps == 0 && n == 0 {
				return noOwnApps()
			}
			return appsQuotaErr(ctx, q, user.ID, n)
		}
		if s.Cfg.MaxApps > 0 {
			total, err := q.CountAllApps(ctx)
			if err != nil {
				return apperr.Internal(err)
			}
			if total >= int64(s.Cfg.MaxApps) {
				// The server's limit, not the user's: only an admin hears the
				// numbers and the setting behind it.
				if a.IsAdmin() {
					return apperr.Forbidden("server_app_limit",
						fmt.Sprintf("This bitploy server already holds %d apps, which is its maximum.", total),
						"Raise BITPLOY_MAX_APPS in the server's environment, or delete apps that are no longer needed.")
				}
				return apperr.Forbidden("server_app_limit",
					"The server holds as many apps as it can right now.",
					"This is the server's limit, not yours. Tell the bitploy admin.")
			}
		}
		return nil
	}
	if err := checkAppCaps(s.Q); err != nil {
		return App{}, err
	}
	// A new app reserves nothing until it runs (first deploy, start_app): the
	// memory and CPU quota is checked then. Here only reject what can never fit.
	if err := checkFitsQuota(user, mem, cpu); err != nil {
		return App{}, err
	}
	// Storage is reserved as soon as the volume is on, running or not.
	if in.Volume {
		if err := s.checkVolumeQuota(ctx, user, "", volMB); err != nil {
			return App{}, err
		}
	}

	baseDomain, err := s.pickAppDomain(ctx, user, in.Domain)
	if err != nil {
		return App{}, err
	}
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	generated := slug == ""
	if !generated {
		if err := s.checkSlugFree(ctx, slug, user.ID, baseDomain); err != nil {
			return App{}, err
		}
	} else {
		for i := 0; ; i++ {
			slug = deploy.GenerateSlug()
			if s.checkSlugFree(ctx, slug, user.ID, baseDomain) == nil {
				break
			}
			if i > 50 {
				return App{}, apperr.Internal(errors.New("no free generated slug"))
			}
		}
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = slug
	}
	if len([]rune(name)) > 80 {
		return App{}, apperr.BadRequest("app_name_invalid", "The app name is longer than 80 characters.", "Use a shorter name.")
	}
	alias := ""
	if strings.TrimSpace(in.Alias) != "" {
		al, ae := normalizeAlias(in.Alias)
		if ae != nil {
			return App{}, ae
		}
		alias = al
	}

	now := s.now()
	id := ids.New(ids.App)
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		if err := checkAppCaps(q); err != nil {
			return err
		}
		if err := checkDomainStillThere(ctx, q, baseDomain); err != nil {
			return err
		}
		// The volume is named after the slug, unless a renamed app still uses that
		// name for its own volume (volumes keep their name across renames).
		volName := dockerx.VolumeName(slug)
		if n, err := q.VolumeNameExists(ctx, volName); err != nil {
			return err
		} else if n > 0 {
			volName = dockerx.VolumeName(id)
		}
		// The project: the one given (it lasts from now on, also when empty), or
		// a new one named after the app that goes with it.
		pid := projectID
		if pid == "" {
			var err error
			if pid, err = newAutoProject(ctx, q, user.ID, name, now); err != nil {
				return err
			}
		} else if err := q.SetProjectManual(ctx, db.SetProjectManualParams{UpdatedAt: now, ID: pid}); err != nil {
			return err
		}
		al := alias
		if al != "" {
			if err := checkHostNames(ctx, q, pid, id, al, nil); err != nil {
				return err
			}
		} else {
			var err error
			if al, err = freeAlias(ctx, q, pid, slug, id, nil); err != nil {
				return err
			}
		}
		if err := q.InsertApp(ctx, db.InsertAppParams{
			ID: id, UserID: user.ID, Slug: slug, Name: name, Type: typ, Port: port,
			VolumeEnabled: b2i(in.Volume), VolumeMb: volMB, VolumeName: volName,
			MemoryMb: mem, CpuMillis: cpu, BuildMode: buildMode, HomePage: homePage, OutputDir: outputDir, BaseDomain: baseDomain,
			ProjectID: pid, Alias: al, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return err
		}
		if err := syncSingleLayout(ctx, q, id); err != nil {
			return err
		}
		if createdBy != "" {
			if err := q.SetAppCreatedBy(ctx, db.SetAppCreatedByParams{CreatedBy: createdBy, ID: id}); err != nil {
				return err
			}
		}
		if composePath != "" {
			if err := q.SetAppComposePath(ctx, db.SetAppComposePathParams{ComposePath: composePath, UpdatedAt: now, ID: id}); err != nil {
				return err
			}
		}
		if cmds != (deployCommands{}) {
			if err := q.SetAppDeployCommands(ctx, db.SetAppDeployCommandsParams{
				AppID: id, BeforeDeploy: cmds.Before, AfterDeploy: cmds.After, UpdatedAt: now,
			}); err != nil {
				return err
			}
		}
		// The slug is now really in use; the owner's old reservation is spent.
		return q.DeleteSlugReservation(ctx, slug)
	})
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) {
			return App{}, ae
		}
		if strings.Contains(err.Error(), "UNIQUE constraint failed: apps.slug") {
			return App{}, slugTaken(slug)
		}
		if strings.Contains(err.Error(), "UNIQUE constraint failed: apps.project_id, apps.alias") {
			return App{}, aliasTaken(alias)
		}
		return App{}, apperr.Internal(err)
	}
	row, err := s.Q.GetApp(ctx, id)
	if err != nil {
		return App{}, apperr.Internal(err)
	}
	if projectID != "" {
		// The project may have reached two apps: its network joins the others.
		s.wireProject(context.WithoutCancel(ctx), projectID)
	}
	created := map[string]any{"slug": slug, "type": typ, "build_mode": buildMode, "project": row.ProjectID, "alias": row.Alias}
	if createdBy != "" {
		created["owner"] = user.ID // made by a member in the owner's project
	}
	if baseDomain != "" {
		created["domain"] = baseDomain
	}
	s.Audit(ctx, a, "app.create", "app", id, created)
	return s.appView(ctx, a, row), nil
}

// ListApps returns the caller's apps and the apps of the projects shared
// with them (shared: true), newest first.
func (s *Service) ListApps(ctx context.Context, a Actor) ([]App, error) {
	rows, err := s.Q.ListAppsForUser(ctx, a.UserID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return s.appViews(ctx, a, rows), nil
}

// ListAllApps is admin-only: every app on the server.
func (s *Service) ListAllApps(ctx context.Context, a Actor) ([]App, error) {
	if err := RequireAdmin(a); err != nil {
		return nil, err
	}
	rows, err := s.Q.ListAllApps(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return s.appViews(ctx, a, rows), nil
}

func (s *Service) GetApp(ctx context.Context, a Actor, ref string) (App, error) {
	row, err := s.LoadApp(ctx, a, ref, false)
	if err != nil {
		return App{}, err
	}
	return s.appView(ctx, a, row), nil
}

func (s *Service) UpdateApp(ctx context.Context, a Actor, ref string, in UpdateAppInput) (App, error) {
	row, err := s.LoadApp(ctx, a, ref, true)
	if err != nil {
		return App{}, err
	}
	owner, err := s.Q.GetUser(ctx, row.UserID)
	if err != nil {
		return App{}, apperr.Internal(err)
	}
	if owner.Status != "active" {
		return App{}, suspendedErr()
	}
	if err := perServiceSettings(row, in); err != nil {
		return App{}, err
	}
	ac, err := s.planAliasChange(ctx, row, in)
	if err != nil {
		return App{}, err
	}
	isStatic := s.appIsStatic(ctx, row)
	p := db.UpdateAppSettingsParams{
		ID: row.ID, Slug: row.Slug, Name: row.Name, Type: row.Type, Port: row.Port,
		HealthPath: row.HealthPath, DockerfilePath: row.DockerfilePath, ContextDir: row.ContextDir,
		VolumeEnabled: row.VolumeEnabled, VolumeMb: row.VolumeMb, MemoryMb: row.MemoryMb, CpuMillis: row.CpuMillis,
		BaseDomain: row.BaseDomain, UpdatedAt: s.now(),
	}
	changed := map[string]any{}

	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || len([]rune(n)) > 80 {
			return App{}, apperr.BadRequest("app_name_invalid", "The app name must be 1 to 80 characters.", "Use a short name such as \"Family photos\".")
		}
		p.Name = n
		changed["name"] = n
	}
	if in.Type != nil {
		t := strings.ToLower(strings.TrimSpace(*in.Type))
		if t != "web" && t != "worker" {
			return App{}, apperr.BadRequest("app_type_invalid", "The app type "+quote(*in.Type)+" is not known.", "Use web or worker.")
		}
		p.Type = t
		changed["type"] = t
	}
	if in.Port != nil {
		if *in.Port == 0 {
			p.Port = sql.NullInt64{}
		} else {
			if err := validPort(*in.Port); err != nil {
				return App{}, err
			}
			p.Port = sql.NullInt64{Int64: *in.Port, Valid: true}
		}
		changed["port"] = *in.Port
	}
	if in.HealthPath != nil {
		hp := strings.TrimSpace(*in.HealthPath)
		if !strings.HasPrefix(hp, "/") || len(hp) > 200 || strings.ContainsAny(hp, " \t\r\n") {
			return App{}, apperr.BadRequest("health_path_invalid", "The health path must start with / and contain no spaces.", "Use something like / or /healthz.")
		}
		p.HealthPath = hp
		changed["health_path"] = hp
	}
	if in.DockerfilePath != nil {
		dp, derr := deploy.CleanRelPath(strings.TrimSpace(*in.DockerfilePath))
		if derr != nil {
			return App{}, apperr.BadRequest("dockerfile_path_invalid", "The Dockerfile path is not allowed: "+derr.Error()+".", "Use a relative path such as Dockerfile or docker/Dockerfile.prod.")
		}
		p.DockerfilePath = dp
		changed["dockerfile_path"] = dp
	}
	if in.ContextDir != nil {
		cd := strings.ReplaceAll(strings.TrimSpace(*in.ContextDir), "\\", "/")
		if cd == "" {
			cd = "."
		}
		if strings.HasPrefix(cd, "/") || cd == ".." || strings.HasPrefix(cd, "../") || strings.Contains(cd, "/../") || strings.HasSuffix(cd, "/..") {
			return App{}, apperr.BadRequest("context_dir_invalid", "The build context folder must be inside the source.", "Use a relative folder such as . or backend.")
		}
		p.ContextDir = path.Clean(cd)
		changed["context_dir"] = p.ContextDir
	}
	buildMode := row.BuildMode
	if in.BuildMode != nil {
		bm, err := normalizeBuildMode(*in.BuildMode)
		if err != nil {
			return App{}, err
		}
		buildMode = bm
		changed["build_mode"] = bm
	}
	composePath := row.ComposePath
	if in.ComposePath != nil {
		cp, err := normalizeComposePath(*in.ComposePath)
		if err != nil {
			return App{}, err
		}
		composePath = cp
		changed["compose_path"] = cp
	}
	homePage := row.HomePage
	if in.HomePage != nil {
		hp, err := normalizeHomePage(*in.HomePage)
		if err != nil {
			return App{}, err
		}
		homePage = hp
		changed["home_page"] = hp
	}
	outputDir := row.OutputDir
	if in.OutputDir != nil {
		od, err := normalizeOutputDir(*in.OutputDir)
		if err != nil {
			return App{}, err
		}
		outputDir = od
		changed["output_dir"] = od
	}
	cmds, err := s.planDeployCommands(ctx, row, buildMode, in.BeforeDeployCommand, in.AfterDeployCommand, changed)
	if err != nil {
		return App{}, err
	}
	turningOff := in.Volume != nil && !*in.Volume && row.VolumeEnabled != 0
	if in.Volume != nil {
		if *in.Volume && row.VolumeEnabled == 0 && isStatic {
			return App{}, staticStorageErr()
		}
		p.VolumeEnabled = b2i(*in.Volume)
		changed["volume"] = *in.Volume
	}
	if in.VolumeMB != nil {
		if err := validVolumeMB(*in.VolumeMB); err != nil {
			return App{}, err
		}
		if *in.VolumeMB < row.VolumeMb {
			if d, err := s.Q.GetAppDisk(ctx, row.ID); err == nil && d.VolumeBytes > *in.VolumeMB<<20 {
				return App{}, apperr.BadRequest("volume_limit_below_usage",
					fmt.Sprintf("The /data folder of this app already holds %d MB, more than the new limit of %d MB.", d.VolumeBytes>>20, *in.VolumeMB),
					"Delete files you no longer need from /data first, or pick a limit above what the app already stores.")
			}
		}
		p.VolumeMb = *in.VolumeMB
		changed["volume_mb"] = *in.VolumeMB
	}
	// Turning the volume on, or raising its limit, takes storage from the allowance.
	if p.VolumeEnabled != 0 && (row.VolumeEnabled == 0 || p.VolumeMb > row.VolumeMb) {
		if err := s.checkVolumeQuota(ctx, owner, row.ID, p.VolumeMb); err != nil {
			return App{}, err
		}
	}
	if isStatic && ((in.MemoryMB != nil && *in.MemoryMB != staticMemoryMB) || (in.CPUMillis != nil && *in.CPUMillis != staticCPUMillis)) {
		return App{}, staticSizeErr()
	}
	if !isStatic && (in.MemoryMB != nil || in.CPUMillis != nil) {
		if in.MemoryMB != nil {
			p.MemoryMb = *in.MemoryMB
		}
		if in.CPUMillis != nil {
			p.CpuMillis = *in.CPUMillis
		}
		if err := validResources(p.MemoryMb, p.CpuMillis); err != nil {
			return App{}, err
		}
		if appConsumes(row) || row.Asleep != 0 { // asleep: it starts with the next visit
			if err := s.checkResourceQuota(ctx, owner, row.ID, p.MemoryMb, p.CpuMillis); err != nil {
				return App{}, err
			}
			if delta := p.MemoryMb - row.MemoryMb; delta > 0 && owner.Overallocate == 0 {
				if err := s.checkServerRoom(ctx, delta); err != nil {
					return App{}, err
				}
			}
		} else if err := checkFitsQuota(owner, p.MemoryMb, p.CpuMillis); err != nil {
			return App{}, err // not running: checked in full when it starts
		}
		changed["memory_mb"], changed["cpu_millis"] = p.MemoryMb, p.CpuMillis
	}

	// Turning /data off removes the volume and the backups. Refused while there
	// is something in them unless the caller says so (delete_data); the checks
	// come before anything is changed, and the backup lock is held until done.
	if turningOff {
		bl := s.backupLock(row.ID)
		if !bl.TryLock() {
			return App{}, backupBusyErr()
		}
		defer bl.Unlock()
		deleteData := in.DeleteData != nil && *in.DeleteData
		// A member of a shared project may turn off an empty /data, but
		// deleting what is in it (files and backups) is up to the owner.
		member := s.requireAppOwner(ctx, a, row, "delete files and backups") != nil
		if err := s.checkVolumeOff(ctx, row, deleteData && !member); err != nil {
			if member && apperr.As(err).Code == "volume_has_data" {
				return App{}, s.ownerOnlyErr(ctx, row, "delete files and backups")
			}
			return App{}, err
		}
	}

	// A new domain moves the address, like a new slug. The owner must be
	// allowed to use it; keeping the current one is always fine, also after an
	// admin took the domain away from them.
	moved := false
	if in.Domain != nil && s.normalizeBaseDomain(*in.Domain) != row.BaseDomain {
		nd, err := s.pickAppDomain(ctx, owner, *in.Domain)
		if err != nil {
			return App{}, err
		}
		p.BaseDomain = nd
		moved = true
		changed["domain"], changed["old_domain"] = s.appDomainOf(db.App{BaseDomain: nd}), s.appDomainOf(row)
	}

	// The domain itself (slug @): the slug stays and the address becomes
	// https://<domain>. Any other slug, or a move to another domain without @,
	// takes the app off it, which frees it at once: only admins claim roots,
	// so there is nothing to reserve.
	held := row.OnRoot != 0
	wantRoot := held && !moved
	slugIn := in.Slug
	atSign := slugIn != nil && strings.TrimSpace(*slugIn) == "@"
	if slugIn != nil {
		wantRoot = atSign
	}
	if atSign {
		slugIn = nil
	}
	if wantRoot && p.Type != "web" {
		if atSign {
			return App{}, rootNoAddress()
		}
		wantRoot = false // turned into a worker: it has no address left
	}
	claim := wantRoot && (!held || moved)
	if claim {
		if err := s.checkRootClaim(ctx, a, row, p.BaseDomain); err != nil {
			return App{}, err
		}
	}
	rootChanged := wantRoot != held || claim
	if rootChanged {
		changed["root"] = wantRoot
	}

	renamed := false
	if slugIn != nil {
		ns := strings.ToLower(strings.TrimSpace(*slugIn))
		if ns != row.Slug {
			if err := s.checkSlugFree(ctx, ns, row.UserID, p.BaseDomain); err != nil {
				return App{}, err
			}
			p.Slug = ns
			renamed = true
			changed["slug"] = ns
		}
	}
	if moved && !renamed {
		if err := s.reservedHostErr(row.Slug, p.BaseDomain); err != nil {
			return App{}, err
		}
		if err := s.hostClaimedErr(ctx, row.Slug, p.BaseDomain); err != nil {
			return App{}, err
		}
	}

	if renamed {
		if err := s.renameApp(ctx, row, p); err != nil {
			return App{}, err
		}
	} else if moved || rootChanged {
		err := s.Store.Tx(ctx, func(q *db.Queries) error {
			if err := checkDomainStillThere(ctx, q, p.BaseDomain); err != nil {
				return err
			}
			// Off the old root first, so the unique index sees only the new claim.
			if held {
				if err := q.SetAppRoot(ctx, db.SetAppRootParams{OnRoot: 0, UpdatedAt: p.UpdatedAt, ID: row.ID}); err != nil {
					return err
				}
			}
			if err := q.UpdateAppSettings(ctx, p); err != nil {
				return err
			}
			if wantRoot {
				if err := q.SetAppRoot(ctx, db.SetAppRootParams{OnRoot: 1, UpdatedAt: p.UpdatedAt, ID: row.ID}); err != nil {
					if strings.Contains(err.Error(), "UNIQUE constraint failed") {
						if holder, herr := q.GetRootApp(ctx, p.BaseDomain); herr == nil {
							return rootTaken(p.BaseDomain, holder)
						}
					}
					return err
				}
			}
			return syncSingleLayout(ctx, q, row.ID)
		})
		if err != nil {
			return App{}, apperr.As(err)
		}
	} else if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		if err := q.UpdateAppSettings(ctx, p); err != nil {
			return err
		}
		return syncSingleLayout(ctx, q, row.ID)
	}); err != nil {
		return App{}, apperr.Internal(err)
	}
	if buildMode != row.BuildMode || homePage != row.HomePage || outputDir != row.OutputDir {
		if err := s.Q.SetAppBuildMode(ctx, db.SetAppBuildModeParams{BuildMode: buildMode, HomePage: homePage, OutputDir: outputDir, UpdatedAt: s.now(), ID: row.ID}); err != nil {
			return App{}, apperr.Internal(err)
		}
	}
	if composePath != row.ComposePath {
		if err := s.Q.SetAppComposePath(ctx, db.SetAppComposePathParams{ComposePath: composePath, UpdatedAt: s.now(), ID: row.ID}); err != nil {
			return App{}, apperr.Internal(err)
		}
	}
	if cmds != nil {
		if err := s.Q.SetAppDeployCommands(ctx, db.SetAppDeployCommandsParams{
			AppID: row.ID, BeforeDeploy: cmds.Before, AfterDeploy: cmds.After, UpdatedAt: s.now(),
		}); err != nil {
			return App{}, apperr.Internal(err)
		}
	}
	if turningOff {
		if err := s.dropVolume(ctx, row); err != nil {
			return App{}, err
		}
	}
	if len(changed) > 0 {
		changed["old_slug"] = row.Slug
		s.Audit(ctx, a, "app.update", "app", row.ID, changed)
	}
	if ac != nil {
		if cur, err := s.Q.GetApp(ctx, row.ID); err == nil {
			row = cur
		}
		if err := s.applyAliasChange(ctx, a, row, ac); err != nil {
			return App{}, err
		}
	}
	// Port and health path changes apply to the route at once, and so does a
	// new domain (the route file is named after the slug, only its Host changes).
	if !renamed && (in.Port != nil || in.Type != nil || moved || rootChanged) {
		_ = s.SyncRoute(ctx, row.ID)
	}
	if in.Volume != nil && *in.Volume {
		s.defaultBackups(ctx, row.ID) // /data was turned on
	}
	fresh, err := s.Q.GetApp(ctx, row.ID)
	if err != nil {
		return App{}, apperr.Internal(err)
	}
	return s.appView(ctx, a, fresh), nil
}

// renameApp changes an app's slug. Simplest correct approach (decisions.md):
// the old container and network are replaced, not renamed. Images are
// re-tagged to the new name first, then the database changes, then the old
// container, network and route go and the current image starts again under
// the new names. The app is down for a few seconds. The data volume keeps its
// name (apps.volume_name), because Docker cannot rename a volume.
func (s *Service) renameApp(ctx context.Context, row db.App, p db.UpdateAppSettingsParams) error {
	oldSlug, newSlug := row.Slug, p.Slug
	if !s.settled(row.ID) {
		return busyErr()
	}
	if n, err := s.Q.CountPendingDeploymentsByApp(ctx, row.ID); err == nil && n > 0 {
		return busyErr()
	}
	lock := s.appLock(row.ID)
	lock.Lock()
	defer lock.Unlock()

	// 1. Add the new image tags (non-destructive).
	var oldTags []string
	if s.Docker != nil {
		tags, err := s.Docker.ListAppImages(ctx, row.ID)
		if err != nil {
			return apperr.Internal(err)
		}
		for _, t := range tags {
			// bitploy/<slug>:<n>, or bitploy/<slug>_<service>:<n> for an app with several services.
			if rest, ok := strings.CutPrefix(t, "bitploy/"+oldSlug); ok && (strings.HasPrefix(rest, ":") || strings.HasPrefix(rest, "_")) {
				if err := s.Docker.TagImage(ctx, t, "bitploy/"+newSlug+rest); err != nil {
					return apperr.Internal(err)
				}
				oldTags = append(oldTags, t)
			}
		}
	}

	// 2. Database: new slug, deployment names, reservation of the old slug.
	now := s.now()
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		if p.BaseDomain != row.BaseDomain {
			if err := checkDomainStillThere(ctx, q, p.BaseDomain); err != nil {
				return err
			}
		}
		// A new name takes the app off the domain itself (slug @ keeps the name).
		if row.OnRoot != 0 {
			if err := q.SetAppRoot(ctx, db.SetAppRootParams{OnRoot: 0, UpdatedAt: p.UpdatedAt, ID: row.ID}); err != nil {
				return err
			}
		}
		if err := q.UpdateAppSettings(ctx, p); err != nil {
			return err
		}
		names := db.RewriteDeploymentNamesParams{OldSlug: nullStr(oldSlug), NewSlug: nullStr(newSlug), AppID: row.ID}
		if err := q.RewriteDeploymentNames(ctx, names); err != nil {
			return err
		}
		if err := q.RewriteDeploymentServiceNames(ctx, db.RewriteDeploymentServiceNamesParams(names)); err != nil {
			return err
		}
		if err := syncSingleLayout(ctx, q, row.ID); err != nil {
			return err
		}
		if err := q.UpsertSlugReservation(ctx, db.UpsertSlugReservationParams{
			Slug: oldSlug, UserID: row.UserID, ExpiresAt: now + slugReserveDays*86400,
		}); err != nil {
			return err
		}
		return q.DeleteSlugReservation(ctx, newSlug)
	})
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) {
			return ae
		}
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return slugTaken(newSlug)
		}
		return apperr.Internal(err)
	}

	// 3. Remove everything named after the old slug.
	_ = s.Routes.Remove(oldSlug)
	// The forwarder of a public port is on the old network; it comes back on
	// the new one below (same port).
	s.dropPublicPortForwarder(context.WithoutCancel(ctx), row.ID)
	if s.Docker != nil {
		bg := context.WithoutCancel(ctx)
		if cs, err := s.Docker.ListAppContainers(bg, row.ID); err == nil {
			for _, c := range cs {
				_ = s.Docker.RemoveContainer(bg, dockerx.SummaryName(c))
			}
		}
		_ = s.Docker.DisconnectNetwork(bg, dockerx.NetworkName(oldSlug), s.Cfg.TraefikContainer)
		_ = s.Docker.RemoveNetwork(bg, dockerx.NetworkName(oldSlug))
		for _, t := range oldTags {
			_ = s.Docker.RemoveImage(bg, t)
		}
	}

	// 4. Start the current image again under the new names, also when the
	// client is gone by now: the old containers are.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), bringUpTimeout)
	defer cancel()
	fresh, err := s.Q.GetApp(ctx, row.ID)
	if err != nil {
		return apperr.Internal(err)
	}
	if fresh.DesiredState == "running" && fresh.CurrentDeploymentID.Valid && s.Docker != nil {
		if rerr := s.startCurrentLocked(ctx, fresh); rerr != nil {
			s.Log.Warn("start after rename failed; the reconciler will retry", "app", newSlug, "err", rerr)
		}
	}
	if _, err := s.Q.GetPublicPort(ctx, row.ID); err == nil {
		if ae := s.ensurePublicPort(context.WithoutCancel(ctx), row.ID); ae != nil {
			s.Log.Warn("public port after rename; the reconciler will retry", "app", newSlug, "err", ae.Message)
		}
	}
	return nil
}

// DeleteApp requires confirmSlug == the app's slug.
// DeleteApp deletes an app with its containers, images, volumes and
// backups. It is refused with 409 app_in_use while other apps of its project
// refer to its variables (${{<alias>.VAR}}): they would fail to start. Only
// the project's owner deletes apps (also database services); a member of a
// shared project gets 403 owner_only, except for an app they made that never
// ran: taking back what they just made (the dashboard does when the first
// deploy of a new app cannot start) loses nothing.
func (s *Service) DeleteApp(ctx context.Context, a Actor, ref, confirmSlug string) error {
	row, err := s.LoadApp(ctx, a, ref, true)
	if err != nil {
		return err
	}
	if err := s.requireAppOwner(ctx, a, row, "delete apps"); err != nil && !neverRanOwnApp(a, row) {
		return err
	}
	return s.deleteApp(ctx, a, row.ID, confirmSlug, true)
}

// neverRanOwnApp: the actor made the app and no version of it ever went live.
func neverRanOwnApp(a Actor, row db.App) bool {
	return a.UserID != "" && row.CreatedBy == a.UserID && !row.CurrentDeploymentID.Valid
}

// deleteApp is DeleteApp; checkUse false skips the app_in_use check, for
// callers that remove the apps that refer to it as well (delete_project
// with_apps, undoing a failed catalog deploy or add_service).
func (s *Service) deleteApp(ctx context.Context, a Actor, ref, confirmSlug string, checkUse bool) error {
	row, err := s.LoadApp(ctx, a, ref, true)
	if err != nil {
		return err
	}
	if strings.TrimSpace(strings.ToLower(confirmSlug)) != row.Slug {
		return apperr.BadRequest("confirm_mismatch",
			"The confirmation does not match this app's subdomain, so nothing was deleted.",
			"Call delete_app again with confirm_slug set to exactly "+quote(row.Slug)+".").WithNext("delete_app")
	}
	if checkUse {
		deps, err := s.dependents(ctx, row, row.Alias)
		if err != nil {
			return apperr.Internal(err)
		}
		if len(deps) > 0 {
			return appInUse(row, deps)
		}
	}
	// A backup or restore in progress holds files and the volume of this app.
	bl := s.backupLock(row.ID)
	if !bl.TryLock() {
		return backupBusyErr()
	}
	defer bl.Unlock()
	s.cancelAllDeployments(ctx, row.ID)
	lock := s.appLock(row.ID)
	lock.Lock()
	defer lock.Unlock()

	bg := context.WithoutCancel(ctx)
	deps, _ := s.Q.ListAllDeploymentsByApp(bg, row.ID)
	_ = s.Routes.Remove(row.Slug)
	// The public port first: its forwarder is on the app network. When the
	// forwarder cannot be removed now, the row goes with the app and the
	// reconciler removes the forwarder that nobody wants.
	if err := s.closePublicPort(bg, a, row, "app_deleted"); err != nil {
		s.Log.Warn("close public port of a deleted app", "app", row.Slug, "err", err)
	}
	if s.Docker != nil {
		if cs, err := s.Docker.ListAppContainers(bg, row.ID); err == nil {
			for _, c := range cs {
				_ = s.Docker.RemoveContainer(bg, dockerx.SummaryName(c))
			}
		}
		_ = s.Docker.DisconnectNetwork(bg, dockerx.NetworkName(row.Slug), s.Cfg.TraefikContainer)
		if err := s.Docker.RemoveNetwork(bg, dockerx.NetworkName(row.Slug)); err != nil {
			s.Log.Warn("remove network", "app", row.Slug, "err", err)
		}
		if tags, err := s.Docker.ListAppImages(bg, row.ID); err == nil {
			for _, t := range tags {
				_ = s.Docker.RemoveImage(bg, t)
			}
		}
		for _, vol := range s.dockerVolumesOf(bg, row) {
			if err := s.Docker.RemoveVolume(bg, vol); err != nil {
				s.Log.Error("remove volume", "app", row.Slug, "volume", vol, "err", err)
				return apperr.Unavailable("volume_remove_failed",
					"The app's containers are gone, but Docker could not remove its data volume, so the app was not deleted.",
					"Call delete_app again in a minute. If it keeps failing, tell the bitploy admin to check the Docker volume "+quote(vol)+".").WithNext("delete_app")
			}
		}
	}
	for _, d := range deps {
		_ = os.Remove(s.Cfg.BuildLog(d.ID))
		_ = os.RemoveAll(s.Cfg.BuildDir(d.ID))
		_ = os.Remove(s.sourceZip(d.ID))
	}
	// Not the request's context: the containers and the volume are gone, so
	// the rows go too when the client has left.
	if err := s.Store.Tx(bg, func(q *db.Queries) error {
		if err := q.DeleteAppRow(bg, row.ID); err != nil {
			return err
		}
		if err := q.DeleteAutoProjectIfEmpty(bg, row.ProjectID); err != nil {
			return err
		}
		return q.UpsertSlugReservation(bg, db.UpsertSlugReservationParams{
			Slug: row.Slug, UserID: row.UserID, ExpiresAt: s.now() + slugReserveDays*86400,
		})
	}); err != nil {
		return apperr.Internal(err)
	}
	// The backup files go only now that the rows are gone for good: a failed
	// transaction must not leave an app whose backups are missing.
	if err := s.removeAppBackups(row.ID); err != nil {
		s.Log.Warn("removing backups of deleted app failed", "app", row.Slug, "err", err)
	}
	s.forgetBackupState(row.ID)
	for _, d := range deps {
		s.NotifyDeployment(d.ID)
	}
	s.trafficMgr().Forget(row.ID)    // the stored stats went with the app row (foreign key cascade)
	s.wireProject(bg, row.ProjectID) // one app left: the project network goes
	s.auditAbout(bg, a, appScope(row), "app.delete", "app", row.ID, map[string]any{"slug": row.Slug})
	s.metricsMgr().MeasureSoon()
	return nil
}

// ---- helpers ----

func b2i(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func busyErr() *apperr.Error {
	return apperr.Conflict("app_busy",
		"A deployment of this app is running or queued right now.",
		"Wait until it finishes (call get_deployment with wait_seconds=30), then try again.")
}

func suspendedErr() *apperr.Error {
	return apperr.Forbidden("account_suspended", "This account is suspended.", "Ask a bitploy admin to reactivate it.")
}

func slugTaken(slug string) *apperr.Error {
	return apperr.Conflict("slug_taken",
		"The subdomain "+quote(slug)+" is already taken or reserved.",
		"Pick another name, or leave the slug empty to get a random one like quiet-otter-3f9a.")
}

func validPort(p int64) *apperr.Error {
	if p < 1 || p > 65535 {
		return apperr.BadRequest("port_invalid", fmt.Sprintf("The port %d is not valid.", p), "Use a number between 1 and 65535, the port your app listens on.")
	}
	if p == deploy.ReservedPort {
		return apperr.BadRequest("port_reserved", fmt.Sprintf("Port %d is reserved for bitploy's own proxy, so an app cannot listen on it.", p), "Make the app listen on another port, for example 8080, and set that port.")
	}
	return nil
}

func validResources(memMB, cpuMillis int64) *apperr.Error {
	if memMB < minMemoryMB || memMB > deploy.MaxMemoryMB {
		return apperr.BadRequest("memory_invalid", fmt.Sprintf("%d MB of memory is not a valid amount.", memMB), fmt.Sprintf("Use at least %d MB.", minMemoryMB))
	}
	if cpuMillis < minCPUMillis || cpuMillis > deploy.MaxCPUMillis {
		return apperr.BadRequest("cpu_invalid", fmt.Sprintf("%d CPU millis is not a valid amount.", cpuMillis), "cpu_millis is thousandths of a CPU: 500 is half a CPU, 1000 is one. Use at least 50.")
	}
	return nil
}

func validVolumeMB(mb int64) *apperr.Error {
	if mb < minVolumeMB || mb > maxVolumeMB {
		return apperr.BadRequest("volume_mb_invalid", fmt.Sprintf("%d MB is not a valid storage limit.", mb),
			fmt.Sprintf("Use at least %d MB, for example 5120 for 5 GB.", minVolumeMB))
	}
	return nil
}

// appVolumeName is the Docker volume mounted at /data. Rows from before
// apps.volume_name existed (only in tests) fall back to the slug.
func appVolumeName(a db.App) string {
	if a.VolumeName != "" {
		return a.VolumeName
	}
	return dockerx.VolumeName(a.Slug)
}

// storageTaken is what the user's storage allowance already holds, in MB:
// the /data limits of their apps with a volume (except excludeID, may be ""),
// the measured app files (kept images and stored source) of all apps and
// their /data backups.
func (s *Service) storageTaken(ctx context.Context, userID, excludeID string) (int64, error) {
	return s.storageTakenBy(ctx, userID, excludeID, true)
}

// storageTakenBy is storageTaken; without scheduled it leaves the automatic
// backups out.
func (s *Service) storageTakenBy(ctx context.Context, userID, excludeID string, scheduled bool) (int64, error) {
	reserved, err := s.Q.SumVolumeMBByUser(ctx, db.SumVolumeMBByUserParams{UserID: userID, ID: excludeID})
	if err != nil {
		return 0, err
	}
	files, err := s.Q.OpsUserFilesBytes(ctx, userID)
	if err != nil {
		return 0, err
	}
	backups, err := s.Q.SumBackupBytesByUser(ctx, userID)
	if err != nil {
		return 0, err
	}
	if !scheduled {
		auto, err := s.Q.SumScheduledBackupBytesByUser(ctx, userID)
		if err != nil {
			return 0, err
		}
		backups -= auto
	}
	return reserved + (files+backups+mib-1)/mib, nil
}

// checkVolumeQuota verifies that this app's volume (excludeID, may be "") at
// volMB fits next to everything else in the user's storage allowance. An
// allowance of 0 or less means no limit.
func (s *Service) checkVolumeQuota(ctx context.Context, u db.User, excludeID string, volMB int64) error {
	if u.QuotaVolumeMb <= 0 {
		return nil
	}
	taken, err := s.storageTaken(ctx, u.ID, excludeID)
	if err != nil {
		return apperr.Internal(err)
	}
	if taken+volMB > u.QuotaVolumeMb {
		return apperr.Forbidden("storage_quota_exceeded",
			fmt.Sprintf("This needs %d MB of storage, but your apps already take %d MB of your %d MB storage (app files, backups and the space kept for /data).", volMB, taken, u.QuotaVolumeMb),
			"Use a smaller volume_mb for this app, lower it on another app, delete old backups, turn off a volume or delete an app you no longer need, or ask a bitploy admin for more storage.").WithNext("get_storage")
	}
	return nil
}

// checkStorageRoom refuses a new build while the user's storage allowance is
// full. Usage is measured after each deploy, so one build can go a little
// over; the next one is refused. Automatic backups do not count here: bitploy
// made them by itself and deletes the oldest when it needs the room
// (makeBackupRoom), so they never stop a deploy.
func (s *Service) checkStorageRoom(ctx context.Context, u db.User) error {
	if u.QuotaVolumeMb <= 0 {
		return nil
	}
	taken, err := s.storageTakenBy(ctx, u.ID, "", false)
	if err != nil {
		return apperr.Internal(err)
	}
	if taken >= u.QuotaVolumeMb {
		return apperr.Forbidden("storage_full",
			fmt.Sprintf("Your apps already take %d MB of your %d MB storage (app files, manual and uploaded backups and the space kept for /data; automatic backups are not counted), so no new version can be built. Nothing was queued.", taken, u.QuotaVolumeMb),
			"Make room: delete old backups or an app you no longer need, lower the /data limit (volume_mb) of an app, or slim the image (smaller base image, no big files in the source). Or ask a bitploy admin for more storage.").WithNext("get_storage")
	}
	return nil
}

// activeUser loads the acting user and refuses suspended accounts.
func (s *Service) activeUser(ctx context.Context, userID string) (db.User, error) {
	u, err := s.Q.GetUser(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return db.User{}, apperr.Unauthorized("not_logged_in", "This account does not exist.", "Log in again.")
	}
	if err != nil {
		return db.User{}, apperr.Internal(err)
	}
	if u.Status != "active" {
		return db.User{}, suspendedErr()
	}
	return u, nil
}

// appConsumes reports whether an app reserves memory and CPU: it is meant to
// run and has a current deployment. Same rule as SumAppResourcesByUser, which
// also leaves out static sites (appIsStatic): they are free.
func appConsumes(a db.App) bool {
	return a.DesiredState == "running" && a.CurrentDeploymentID.Valid
}

// appIsStatic reports whether the live deployment of an app was built from one
// of bitploy's own nginx templates (static, node-spa or node-static). Such an app is a static
// site: fixed small limits, free of the memory and CPU allowance. An app built
// from the user's own Dockerfile never is, even when it starts from nginx.
// The kind is stored on the deployment, so a rollback changes it with the
// version that goes live.
func (s *Service) appIsStatic(ctx context.Context, a db.App) bool {
	if !a.CurrentDeploymentID.Valid {
		return false
	}
	d, err := s.Q.GetDeployment(ctx, a.CurrentDeploymentID.String)
	return err == nil && deploy.IsStaticKind(d.BuildKind)
}

// checkFitsQuota rejects one app that is bigger than the user's whole quota.
// A user who may overallocate is never refused.
func checkFitsQuota(u db.User, mem, cpu int64) error {
	if u.Overallocate != 0 {
		return nil
	}
	if mem > u.QuotaMemoryMb {
		return apperr.Forbidden("memory_quota_exceeded",
			fmt.Sprintf("This needs %d MB of memory, but your whole quota is %d MB.", mem, u.QuotaMemoryMb),
			"Use a smaller memory_mb, or ask a bitploy admin for a bigger quota.").WithNext("update_app")
	}
	if cpu > u.QuotaCpuMillis {
		return apperr.Forbidden("cpu_quota_exceeded",
			fmt.Sprintf("This needs %d CPU millis, but your whole quota is %d.", cpu, u.QuotaCpuMillis),
			"Use a smaller cpu_millis, or ask a bitploy admin for a bigger quota.").WithNext("update_app")
	}
	return nil
}

// checkStartQuota is called when an app that is not running yet is about to
// consume memory and CPU (start_app, deploying a stopped or new app): the
// user's other running apps plus this one must fit the quota, and the server
// must have room. Apps that already consume pass without a check, and so do
// static sites, which are free.
func (s *Service) checkStartQuota(ctx context.Context, app db.App) error {
	if appConsumes(app) || s.appIsStatic(ctx, app) {
		return nil
	}
	return s.checkConsumeQuota(ctx, app, app.MemoryMb, app.CpuMillis, app.MemoryMb)
}

// checkDeployQuota is the early check when a deployment is queued. What the
// source builds into (a static site or an app) is only known once the build is
// planned, so apps in build mode auto or static are checked by the pipeline
// (settleResources) before the container starts, not here: a static site must
// not be refused because the account's allowance is full. In build mode
// dockerfile a source without a Dockerfile can be a static site too; the
// caller passes the planned kind when it knows it (deploy_files).
func (s *Service) checkDeployQuota(ctx context.Context, app db.App, rollbackKind string) error {
	if deploy.IsStaticKind(rollbackKind) || app.BuildMode != deploy.BuildModeDockerfile {
		return nil
	}
	return s.checkStartQuota(ctx, app)
}

// checkConsumeQuota verifies that app (counted at mem and cpu, as the user's
// other running apps are summed without it) fits the quota and that the server
// has room for extraMB more memory. A user who may overallocate skips both.
func (s *Service) checkConsumeQuota(ctx context.Context, app db.App, mem, cpu, extraMB int64) error {
	user, err := s.activeUser(ctx, app.UserID)
	if err != nil {
		return err
	}
	if user.Overallocate != 0 {
		return nil
	}
	if err := s.checkResourceQuota(ctx, user, app.ID, mem, cpu); err != nil {
		return err
	}
	return s.checkServerRoom(ctx, extraMB)
}

// checkResourceQuota verifies the sum of the memory and CPU of the user's
// running and sleeping apps (with a deployment), with this app
// (excludeID, may be "") counted at mem and cpu.
func (s *Service) checkResourceQuota(ctx context.Context, u db.User, excludeID string, mem, cpu int64) error {
	if u.Overallocate != 0 {
		return nil
	}
	sum, err := s.Q.SumAppResourcesByUser(ctx, db.SumAppResourcesByUserParams{UserID: u.ID, ID: excludeID})
	if err != nil {
		return apperr.Internal(err)
	}
	if sum.MemoryMb+mem > u.QuotaMemoryMb {
		return apperr.Forbidden("memory_quota_exceeded",
			fmt.Sprintf("This needs %d MB of memory, but your other apps already use %d MB of your %d MB quota.", mem, sum.MemoryMb, u.QuotaMemoryMb),
			"Lower the memory of this app or your other apps with update_app, delete an app, or ask a bitploy admin for a bigger quota.").WithNext("update_app")
	}
	if sum.CpuMillis+cpu > u.QuotaCpuMillis {
		return apperr.Forbidden("cpu_quota_exceeded",
			fmt.Sprintf("This needs %d CPU millis, but your other apps already use %d of your %d quota.", cpu, sum.CpuMillis, u.QuotaCpuMillis),
			"Lower cpu_millis on this app or your other apps with update_app, or ask a bitploy admin for a bigger quota.").WithNext("update_app")
	}
	return nil
}

func (s *Service) checkServerRoom(ctx context.Context, extraMB int64) error {
	ok, err := s.ServerHasRoom(ctx, extraMB)
	if err != nil {
		s.Log.Warn("server room check failed", "err", err)
		if runtime.GOOS != "linux" {
			return nil // no host memory stats off Linux (dev machines)
		}
		return apperr.Unavailable("server_room_unknown",
			"bitploy could not check whether the server has room for this app.",
			"This is a problem on the server, not with your app or your quota. Tell the bitploy admin.")
	}
	if !ok {
		return apperr.Unavailable("server_full",
			fmt.Sprintf("The server has no room for another %d MB of app memory right now.", extraMB),
			"Tell the bitploy admin that the server is full, or try a smaller memory_mb.")
	}
	return nil
}

// checkSlugFree validates a slug and checks it is not taken or reserved for
// someone else. Slugs are unique across all app domains; baseDomain (empty
// for the default) is the domain the app's address will be on.
func (s *Service) checkSlugFree(ctx context.Context, slug, userID, baseDomain string) error {
	if slug == "@" { // UpdateApp handles @ before this; a new app needs a name
		return apperr.BadRequest("slug_invalid", "A new app needs a name for its address.",
			"Create it with a name. An admin can then set its address to @ in its Settings.")
	}
	if e := deploy.ValidateSlug(slug); e != nil {
		return e
	}
	// The dashboard and the edge host may live below an app domain
	// (BITPLOY_PUBLIC_URL, BITPLOY_EDGE_HOST). An app with that label would get
	// a router for the same hostname and could serve a fake login page there.
	if err := s.reservedHostErr(slug, baseDomain); err != nil {
		return err
	}
	if err := s.hostClaimedErr(ctx, slug, baseDomain); err != nil {
		return err
	}
	n, err := s.Q.AppSlugExists(ctx, slug)
	if err != nil {
		return apperr.Internal(err)
	}
	if n > 0 {
		return slugTaken(slug)
	}
	res, err := s.Q.GetSlugReservation(ctx, slug)
	if err == nil && res.ExpiresAt > s.now() && res.UserID != userID {
		return slugTaken(slug)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return apperr.Internal(err)
	}
	return nil
}

// appViewsAtOnce is how many apps of a list are looked up at the same time.
// Most of the time goes into asking Docker about each running app.
const appViewsAtOnce = 6

// appViews builds the App of every row, in the same order.
func (s *Service) appViews(ctx context.Context, a Actor, rows []db.App) []App {
	out := make([]App, len(rows))
	var next atomic.Int64
	var wg sync.WaitGroup
	var panicked atomic.Value
	for range min(appViewsAtOnce, len(rows)) {
		wg.Go(func() {
			defer func() {
				if r := recover(); r != nil {
					panicked.Store(fmt.Sprintf("%v\n%s", r, debug.Stack()))
				}
			}()
			for i := next.Add(1) - 1; i < int64(len(rows)); i = next.Add(1) - 1 {
				out[i] = s.appViewWith(ctx, a, rows[i], s.deploymentSummary)
			}
		})
	}
	wg.Wait()
	if p := panicked.Load(); p != nil {
		panic(p) // on the caller's goroutine, where the HTTP server recovers it
	}
	return out
}

// appView builds the public App: URL, current deployment, domains, and the
// container's start time and restart count from Docker.
func (s *Service) appView(ctx context.Context, a Actor, r db.App) App {
	return s.appViewWith(ctx, a, r, s.deploymentView)
}

// appViewWith is appView with the current deployment as deployment makes it.
func (s *Service) appViewWith(ctx context.Context, a Actor, r db.App, deployment func(context.Context, db.Deployment, db.App) Deployment) App {
	v := App{
		ID: r.ID, Slug: r.Slug, Name: r.Name, Type: r.Type, Domain: s.appDomainOf(r), OwnerID: r.UserID,
		Shared: r.UserID != a.UserID && a.UserID != "" && s.isProjectMember(ctx, r.ProjectID, a.UserID),
		Status: r.Status, StatusMessage: r.StatusMessage, DesiredState: r.DesiredState,
		HealthPath: r.HealthPath, DockerfilePath: r.DockerfilePath, ContextDir: r.ContextDir, BuildMode: r.BuildMode, ComposePath: r.ComposePath, ServiceLayout: r.ServiceLayout, HomePage: r.HomePage, OutputDir: r.OutputDir,
		Volume: r.VolumeEnabled != 0, VolumeMB: r.VolumeMb, MemoryMB: r.MemoryMb, CPUMillis: r.CpuMillis,
		Domains: []Domain{}, CreatedAt: ts(r.CreatedAt), UpdatedAt: ts(r.UpdatedAt),
	}
	if r.Asleep != 0 {
		v.Status = "sleeping"
	}
	if st := s.bringingStatus(r.ID); st != "" {
		v.Status, v.StatusMessage = st, ""
	}
	if d, err := s.Q.GetAppDisk(ctx, r.ID); err == nil {
		files := round1(float64(d.ImageBytes+d.SourceBytes) / mib)
		at := ts(d.MeasuredAt)
		v.FilesMB, v.DiskMeasuredAt = &files, &at
		if r.VolumeEnabled != 0 {
			used := round1(float64(d.VolumeBytes) / mib)
			v.VolumeUsedMB = &used
		}
	}
	if n, err := s.Q.SumBackupBytesByApp(ctx, r.ID); err == nil {
		v.BackupsMB = round1(float64(n) / mib)
	}
	v.BackupsSupported = noBackupsErr(r) == nil
	if r.Type == "web" {
		v.URL, v.Root = s.appURL(r), appRoot(r) != ""
		if r.ProtectEnabled != 0 {
			v.Protected, v.ProtectedUsername = true, r.ProtectUsername
		}
	}
	if r.Port.Valid {
		p := r.Port.Int64
		v.Port = &p
	}
	v.PublicPort = s.publicPortView(ctx, r)
	v.CatalogID, v.CatalogVersion = r.CatalogID, r.CatalogVersion
	v.CatalogUpdate = catalogUpdateFor(r)
	v.GitSource = s.gitSourceState(ctx, a, r)
	if r.CurrentDeploymentID.Valid {
		if d, err := s.Q.GetDeployment(ctx, r.CurrentDeploymentID.String); err == nil {
			dv := deployment(ctx, d, r)
			v.Current = &dv
			v.Static = deploy.IsStaticKind(d.BuildKind)
			if s.Docker != nil && r.DesiredState == "running" && d.ContainerName.Valid {
				if c, err := s.Docker.InspectContainer(ctx, d.ContainerName.String); err == nil && c.State != nil {
					v.RestartCount = int64(c.RestartCount)
					if t, err := time.Parse(time.RFC3339Nano, c.State.StartedAt); err == nil && c.State.Running {
						t = t.UTC()
						v.StartedAt = &t
					}
				}
			}
		}
	}
	if ds, err := s.ListDomains(ctx, a, r.Slug); err == nil && ds != nil {
		v.Domains = ds
	}
	if r.DesiredState == "running" {
		v.Live = s.LatestSample(r.ID)
	}
	v.Services, v.Volumes = s.serviceViews(ctx, r)
	s.projectFields(ctx, &v, r)
	cmds := s.deployCommandsOf(ctx, r.ID)
	v.BeforeDeployCommand, v.AfterDeployCommand = cmds.Before, cmds.After
	return v
}

// noOwnApps is apps_quota_exceeded for an account whose app limit is 0, like
// one made with a project invite while those may not deploy apps of their
// own: it can still add apps to the projects shared with it.
func noOwnApps() *apperr.Error {
	return apperr.Forbidden("apps_quota_exceeded", "Your account can't create apps of its own.",
		"Ask an admin to raise your limits. Apps in a project shared with you count against its owner: pass that project (list_projects shows them) to add one there.").WithNext("list_projects")
}

// maxQuotaApps is how many apps the apps_quota_exceeded message names.
const maxQuotaApps = 20

// appsQuotaErr is the apps_quota_exceeded error. It lists the user's apps
// (slug, status, last deploy) in the message and in details.apps, so an agent
// can ask the user which one to remove without calling list_apps first.
func appsQuotaErr(ctx context.Context, q *db.Queries, userID string, n int64) *apperr.Error {
	msg := fmt.Sprintf("You already have %d apps, which is the maximum for your account.", n)
	rows, err := q.ListAppsByUser(ctx, userID)
	if err != nil {
		rows = nil // the list only helps; the refusal stands without it
	}
	var list []map[string]any
	var parts []string
	for i, r := range rows {
		item := map[string]any{"slug": r.Slug, "status": r.Status, "last_deployed_at": nil}
		when := "never deployed"
		if ds, err := q.ListDeploymentsByApp(ctx, db.ListDeploymentsByAppParams{AppID: r.ID, Seq: math.MaxInt64, Limit: 1}); err == nil && len(ds) > 0 {
			at := ts(ds[0].QueuedAt)
			item["last_deployed_at"] = at
			when = "last deployed " + at.Format("2006-01-02")
		}
		list = append(list, item)
		if i < maxQuotaApps {
			parts = append(parts, fmt.Sprintf("%s (%s, %s)", r.Slug, r.Status, when))
		}
	}
	if len(parts) > 0 {
		msg = fmt.Sprintf("You already have %d apps, which is the maximum for your account: %s", n, strings.Join(parts, ", "))
		if len(rows) > maxQuotaApps {
			msg += fmt.Sprintf(" and %d more", len(rows)-maxQuotaApps)
		}
		msg += "."
	}
	e := apperr.Forbidden("apps_quota_exceeded", msg,
		"Ask the user which of these apps they no longer need and delete only that one with delete_app, or ask a bitploy admin to raise the quota.").WithNext("delete_app")
	if list != nil {
		e.WithDetail("apps", list)
	}
	return e
}
