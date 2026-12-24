package app

import (
	"context"
	"os"
	"strings"
	"testing"
)

// The app and project lists carry no build logs: the dashboard asks for them
// all the time, and 50 log lines per app were most of the answer. One app
// still has the log tail of its deployment.
func TestListsLeaveOutTheLogTail(t *testing.T) {
	e := depTestSvc(t)
	ctx := context.Background()
	row := e.mustApp(t, CreateAppInput{})
	d, err := e.s.DeployFiles(ctx, e.user, row.Slug, staticFiles())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(e.s.Cfg.LogsDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	log := strings.Repeat("#5 0.512 added 12 packages in 3s\n", 100)
	if err := os.WriteFile(e.s.Cfg.BuildLog(d.ID), []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.Store.DB.Exec(`UPDATE deployments SET state = 'running' WHERE id = ?`, d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.Store.DB.Exec(`UPDATE apps SET current_deployment_id = ? WHERE slug = ?`, d.ID, row.Slug); err != nil {
		t.Fatal(err)
	}

	one, err := e.s.GetApp(ctx, e.user, row.Slug)
	if err != nil || one.Current == nil || len(one.Current.LogTail) != maxStoredLogTail {
		t.Fatalf("get app: %+v %v", one.Current, err)
	}
	apps, err := e.s.ListApps(ctx, e.user)
	if err != nil || len(apps) != 1 || apps[0].Current == nil || apps[0].Current.ID != d.ID {
		t.Fatalf("list: %+v %v", apps, err)
	}
	projects, err := e.s.ListProjects(ctx, e.user)
	if err != nil || len(projects) != 1 || len(projects[0].Apps) != 1 || projects[0].Apps[0].Current == nil {
		t.Fatalf("projects: %+v %v", projects, err)
	}
	for what, v := range map[string]*Deployment{"apps": apps[0].Current, "projects": projects[0].Apps[0].Current} {
		if len(v.LogTail) != 0 {
			t.Errorf("%s: %d log lines", what, len(v.LogTail))
		}
	}
}
