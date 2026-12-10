package app

import (
	"archive/tar"
	"context"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestExcludeSet(t *testing.T) {
	e := excludeSet{"media/cache", "backups"}
	for name, want := range map[string]bool{
		"media/cache": true, "media/cache/x/1.jpg": true, "backups": true, "backups/a.db": true,
		"media": false, "media/cache2": false, "media/cachex/y": false, "backupsx": false, "a/backups": false, "": false,
	} {
		if got := e.has(name); got != want {
			t.Errorf("has(%q) = %v, want %v", name, got, want)
		}
	}
	if (excludeSet{}).skip() != nil {
		t.Error("an empty set needs no skip func")
	}
}

func TestSanitizeTarSkip(t *testing.T) {
	skip := excludeSet{"cache"}.skip()
	_, hs, err := sanitize(t, tarLimits{Trusted: true, Skip: skip},
		tent{name: "./", typ: tar.TypeDir},
		tent{name: "./cache/", typ: tar.TypeDir},
		tent{name: "./cache/big", body: "xxxx"},
		tent{name: "./cache/link", typ: tar.TypeSymlink, link: "../keep"},
		tent{name: "./keep", body: "k"},
		tent{name: "./alias2", typ: tar.TypeLink, link: "keep"},
	)
	if err != nil {
		t.Fatal(err)
	}
	// A link whose data went with a left-out name: refused, not dropped.
	_, _, err = sanitize(t, tarLimits{Trusted: true, Skip: skip},
		tent{name: "./cache/big", body: "xxxx"},
		tent{name: "./node_modules/big", typ: tar.TypeLink, link: "cache/big"},
	)
	if err == nil || !strings.Contains(err.Error(), "hard link") {
		t.Errorf("link to a left-out file = %v", err)
	}
	var names []string
	for _, h := range hs {
		names = append(names, h.Name)
	}
	if want := []string{"keep", "alias2"}; !reflect.DeepEqual(names, want) {
		t.Errorf("entries = %v, want %v", names, want)
	}
}

func TestBackupExcludes(t *testing.T) {
	e := newBkEnv(t)
	ctx := context.Background()
	e.vol.files = map[string]string{"a.txt": "one", "media/cache/x.jpg": "thumb", "media/orig.jpg": "orig", "backups/old.db": "old"}

	set := func(p string, on bool) (BackupExcludeList, error) {
		return e.s.SetBackupExclude(ctx, e.user, e.app.Slug, BackupExcludeInput{Path: p, Excluded: on}, "")
	}
	paths := func(l []BackupExclude) []string {
		out := []string{}
		for _, x := range l {
			out = append(out, x.Path)
		}
		sort.Strings(out)
		return out
	}
	if _, err := set("/media/cache/", true); err != nil {
		t.Fatal(err)
	}
	l, err := set("backups", true)
	if err != nil {
		t.Fatal(err)
	}
	if got := paths(l.Items); !reflect.DeepEqual(got, []string{"backups", "media/cache"}) {
		t.Errorf("excludes = %v", got)
	}
	// Something inside a left-out folder: nothing changes, or it is refused.
	if l, err := set("media/cache/x.jpg", true); err != nil || len(l.Items) != 2 {
		t.Errorf("exclude below a left-out folder = %v, %v", l, err)
	}
	if _, err := set("media/cache/x.jpg", false); depCode(err) != "exclude_parent" {
		t.Errorf("include below a left-out folder = %v", err)
	}
	for p, code := range map[string]string{"": "path_invalid", "/": "path_invalid", "../x": "path_invalid"} {
		if _, err := set(p, true); depCode(err) != code {
			t.Errorf("exclude %q = %v, want %s", p, err, code)
		}
	}
	ro := e.user
	ro.Scope = ScopeRead
	if _, err := e.s.SetBackupExclude(ctx, ro, e.app.Slug, BackupExcludeInput{Path: "a.txt", Excluded: true}, ""); depCode(err) != "token_read_only" {
		t.Errorf("read-only token = %v", err)
	}
	if got := paths(e.list(t).Excludes); !reflect.DeepEqual(got, []string{"backups", "media/cache"}) {
		t.Errorf("list excludes = %v", got)
	}

	// The backup leaves them out.
	b := e.makeBackup(t)
	if got := e.readBackup(t, b); !reflect.DeepEqual(got, map[string]string{"a.txt": "one", "media/orig.jpg": "orig"}) {
		t.Errorf("backup holds %v", got)
	}

	// A restore keeps what is left out and puts the rest back.
	e.vol.files = map[string]string{"a.txt": "changed", "media/cache/x.jpg": "new thumb", "media/cache/y.jpg": "y", "backups/new.db": "new", "media/orig.jpg": "gone?", "extra": "x"}
	if _, err := e.s.RestoreBackup(ctx, e.user, e.app.Slug, b.ID); err != nil {
		t.Fatal(err)
	}
	if r := e.waitRestore(t); r.State != "done" {
		t.Fatalf("restore = %+v", r)
	}
	want := map[string]string{"a.txt": "one", "media/orig.jpg": "orig", "media/cache/x.jpg": "new thumb", "media/cache/y.jpg": "y", "backups/new.db": "new"}
	if got := e.vol.snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("after restore: %v, want %v", got, want)
	}

	// The helper was asked to leave them out (it does not read them at all).
	if got := e.vol.excluded[0]; !reflect.DeepEqual([]string(got), []string{"backups", "media/cache"}) {
		t.Errorf("PrepareArchive left out %v", got)
	}

	// Backed up again, then a backup that holds the folder overwrites it on restore.
	if _, err := set("backups", false); err != nil {
		t.Fatal(err)
	}
	e.vol.files = map[string]string{"a.txt": "one", "backups/new.db": "in backup"}
	withBackups := e.makeBackup(t)
	if _, err := set("backups", true); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, it := range e.list(t).Items {
		seen[it.ID] = true
	}
	e.vol.files = map[string]string{"a.txt": "two", "backups/new.db": "live", "backups/other.db": "other"}
	if _, err := e.s.RestoreBackup(ctx, e.user, e.app.Slug, withBackups.ID); err != nil {
		t.Fatal(err)
	}
	if r := e.waitRestore(t); r.State != "done" {
		t.Fatalf("restore = %+v", r)
	}
	want = map[string]string{"a.txt": "one", "backups/new.db": "in backup", "backups/other.db": "other"}
	if got := e.vol.snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("after restoring a backup that holds a left-out folder: %v, want %v", got, want)
	}
	// That restore overwrote a left-out folder, so its before-restore backup
	// keeps it: undoing the restore puts the live files back.
	var safe Backup
	for _, it := range e.list(t).Items {
		if it.Kind == BackupBeforeRestore && !seen[it.ID] {
			safe = it
		}
	}
	if got := e.readBackup(t, safe); got["backups/new.db"] != "live" || got["backups/other.db"] != "other" {
		t.Errorf("before-restore backup of an overwriting restore holds %v", got)
	}
}

func TestBackupExcludeLimitAndCover(t *testing.T) {
	e := newBkEnv(t)
	ctx := context.Background()
	for _, p := range []string{"media/a", "media/b", "other"} {
		if _, err := e.s.SetBackupExclude(ctx, e.user, e.app.Slug, BackupExcludeInput{Path: p, Excluded: true}, ""); err != nil {
			t.Fatal(err)
		}
	}
	// A folder replaces what was left out inside it.
	l, err := e.s.SetBackupExclude(ctx, e.user, e.app.Slug, BackupExcludeInput{Path: "media", Excluded: true}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Items) != 2 || l.Items[0].Path != "media" || l.Items[1].Path != "other" {
		t.Errorf("excludes = %+v", l.Items)
	}
	for i := len(l.Items); i < maxBackupExcludes; i++ {
		if _, err := e.s.SetBackupExclude(ctx, e.user, e.app.Slug, BackupExcludeInput{Path: "f" + string(rune('a'+i%26)) + string(rune('a'+i/26)), Excluded: true}, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.s.SetBackupExclude(ctx, e.user, e.app.Slug, BackupExcludeInput{Path: "one-more", Excluded: true}, ""); depCode(err) != "backup_excludes_limit" {
		t.Errorf("over the limit = %v", err)
	}
}

func TestFilesExcludedFlags(t *testing.T) {
	e, _ := newFilesEnv(t)
	ctx := context.Background()
	if _, err := e.s.SetBackupExclude(ctx, e.user, e.app.Slug, BackupExcludeInput{Path: "data/Archive", Excluded: true}, ""); err != nil {
		t.Fatal(err)
	}
	l, err := e.s.ListFiles(ctx, e.user, e.app.Slug, "data")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, f := range l.Items {
		got[f.Name] = f.Excluded
	}
	if !reflect.DeepEqual(got, map[string]bool{"Archive": true, "app.db": false, "z.txt": false}) || l.Excluded {
		t.Errorf("flags = %v, folder excluded = %v", got, l.Excluded)
	}
	if l, err := e.s.ListFiles(ctx, e.user, e.app.Slug, "data/Archive"); err != nil || !l.Excluded {
		t.Errorf("inside a left-out folder: %+v, %v", l, err)
	}

	tr, err := e.s.FileTree(ctx, e.user, e.app.Slug, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Bytes != int64(len(`{"a":1}`)+len("sqlite")+len("z")) || tr.Depth != 2 {
		t.Errorf("tree = %+v", tr)
	}
	if len(tr.Items) != 3 || tr.Items[0].Bytes != 7 || tr.Items[2].Bytes != 0 {
		t.Errorf("biggest first: %+v", tr.Items)
	}
	for _, it := range tr.Items {
		if it.Path == "data" && (it.Type != "dir" || it.Bytes != 7) {
			t.Errorf("item %+v", it)
		}
		if (it.Path == "data/Archive") != it.Excluded {
			t.Errorf("item %+v", it)
		}
	}
	if _, err := e.s.FileTree(ctx, e.user, e.app.Slug, "", 9); depCode(err) != "depth_invalid" {
		t.Errorf("depth 9 = %v", err)
	}
}
