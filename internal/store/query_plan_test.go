package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// These run often on tables that keep growing, so they must not read all of
// them (migration 00580).
func TestGrowingTablesAreNotScanned(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	for name, q := range map[string]string{
		"ListAfterDeployBusy":     `SELECT id FROM deployments WHERE after_deploy IN ('pending', 'running')`,
		"OpsRunningSecondsSince":  `SELECT SUM(running_seconds) FROM usage_daily WHERE user_id = 'u' AND day >= '2026-12-01'`,
		"ListQueuedDeployments":   `SELECT id FROM deployments WHERE state = 'queued'`,
		"ListAllDeploymentsByApp": `SELECT * FROM deployments WHERE app_id = 'a' ORDER BY seq DESC`,
	} {
		rows, err := st.DB.Query("EXPLAIN QUERY PLAN " + q)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var id, parent, x int
			var detail string
			if err := rows.Scan(&id, &parent, &x, &detail); err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(detail, "SCAN") {
				t.Errorf("%s: %s", name, detail)
			}
		}
		rows.Close()
	}
}
