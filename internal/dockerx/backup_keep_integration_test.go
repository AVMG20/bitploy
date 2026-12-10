//go:build integration

package dockerx

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"os/exec"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/AVMG20/bitploy/internal/ids"
)

// Run: go test -tags=integration -count=1 -run 'ReplaceVolumeKeep|TreeVolume' ./internal/dockerx/
func TestReplaceVolumeKeepIntegration(t *testing.T) {
	ctx := context.Background()
	c, err := New(ctx)
	if err != nil {
		t.Skip("no docker: ", err)
	}
	defer c.Close()
	vol := "bp-test-keep-" + strings.ToLower(ids.Hex(5)) + "-data"
	if _, err := c.EnsureVolume(ctx, vol, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.RemoveVolume(context.Background(), vol) })
	seed := `mkdir -p /data/media/cache/x /data/media/keep "/data/we[ird]*" /data/backups /data/gone && ` +
		`echo t > /data/media/cache/x/1 && echo k > /data/media/keep/2 && echo o > /data/media/orig && ` +
		`echo w > "/data/we[ird]*/3" && echo b > /data/backups/old && echo top > /data/top && echo g > /data/gone/4`
	if err := c.runHelper(ctx, vol, []string{"sh", "-c", seed}); err != nil {
		t.Fatal(err)
	}

	// The tree: biggest first, folders told apart from files.
	tr, err := c.TreeVolumeDir(ctx, vol, "", 2, 100)
	if err != nil {
		t.Fatal(err)
	}
	dirs := map[string]bool{}
	for _, e := range tr.Entries {
		dirs[e.Path] = e.Dir
	}
	_, deepFile := dirs["media/orig"]
	if _, top := dirs["top"]; tr.Bytes == 0 || !dirs["media"] || !dirs["media/cache"] || !top || dirs["top"] || deepFile {
		t.Errorf("tree = %+v", tr)
	}
	if _, ok := dirs["media/cache/x"]; ok {
		t.Errorf("depth 2 lists media/cache/x: %+v", tr)
	}
	if tr, err := c.TreeVolumeDir(ctx, vol, "media", 1, 1); err != nil || len(tr.Entries) != 1 || !tr.Truncated {
		t.Errorf("capped tree = %+v, %v", tr, err)
	}

	// The archive holds media/cache/x/1 (overwrites it) and backups is kept.
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, body := range map[string]string{"top": "new top\n", "media/orig": "new orig\n", "media/cache/x/1": "from backup\n"} {
		_ = tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body))})
		_, _ = tw.Write([]byte(body))
	}
	_ = tw.Close()
	if err := c.ReplaceVolume(ctx, vol, &buf, false, []string{"media/cache", "we[ird]*", "backups"}); err != nil {
		t.Fatal(err)
	}
	out, err := c.runScript(ctx, vol, true, `cd /data && find . -type f | sort | while read f; do echo "$f=$(cat "$f")"; done`)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSpace(out), "\n")
	sort.Strings(got)
	want := []string{"./backups/old=b", "./media/cache/x/1=from backup", "./media/orig=new orig", "./top=new top", "./we[ird]*/3=w"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("after replace:\n%v\nwant\n%v", got, want)
	}
}

func TestArchiveExcludeIntegration(t *testing.T) {
	ctx := context.Background()
	c, err := New(ctx)
	if err != nil {
		t.Skip("no docker: ", err)
	}
	defer c.Close()
	vol := "bp-test-arch-" + strings.ToLower(ids.Hex(5)) + "-data"
	if _, err := c.EnsureVolume(ctx, vol, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.RemoveVolume(context.Background(), vol) })
	// .store/a and node_modules/a are one file: the store comes first in the walk.
	seed := `mkdir -p /data/.store /data/node_modules /data/media/cache "/data/we[ird]*" && echo data > /data/.store/a && ln /data/.store/a /data/node_modules/a && ` +
		`echo c > /data/media/cache/c && echo k > /data/media/keep && echo w > "/data/we[ird]*/w" && echo top > /data/top`
	if err := c.runHelper(ctx, vol, []string{"sh", "-c", seed}); err != nil {
		t.Fatal(err)
	}
	read := func(exclude []string) map[string]string {
		t.Helper()
		a, err := c.PrepareArchive(ctx, vol, exclude)
		if err != nil {
			t.Fatal(err)
		}
		defer a.Close()
		rc, err := a.Open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		got := map[string]string{}
		tr := tar.NewReader(rc)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(tr)
			name := strings.TrimPrefix(h.Name, "./")
			switch h.Typeflag {
			case tar.TypeReg:
				got[name] = strings.TrimSpace(string(b))
			case tar.TypeLink:
				got[name] = "link:" + strings.TrimPrefix(h.Linkname, "./")
			}
		}
		if fin, ok := rc.(interface{ Finish() error }); ok {
			if err := fin.Finish(); err != nil {
				t.Fatal(err)
			}
		}
		return got
	}
	got := read([]string{".store", "media/cache", "we[ird]*"})
	want := map[string]string{"node_modules/a": "data", "media/keep": "k", "top": "top"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("with excludes: %v, want %v", got, want)
	}
	if got := read(nil); got["node_modules/a"] != "link:.store/a" && got[".store/a"] != "link:node_modules/a" {
		t.Errorf("without excludes the hard link stays a link: %v", got)
	}
}

func TestReplaceVolumeOverwriteKeptIntegration(t *testing.T) {
	ctx := context.Background()
	c, err := New(ctx)
	if err != nil {
		t.Skip("no docker: ", err)
	}
	defer c.Close()
	vol := "bp-test-ow-" + strings.ToLower(ids.Hex(5)) + "-data"
	if _, err := c.EnsureVolume(ctx, vol, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.RemoveVolume(context.Background(), vol) })
	if err := c.runHelper(ctx, vol, []string{"sh", "-c", `chown 1000:1000 /data && mkdir -p /data/media/cache && echo c > /data/media/cache/c && chown 0:0 /data/media/cache/c && chmod 600 /data/media/cache/c`}); err != nil {
		t.Fatal(err)
	}
	// An older backup where media was a link: the backup wins over the kept folder.
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	_ = tw.WriteHeader(&tar.Header{Name: "media", Typeflag: tar.TypeSymlink, Linkname: "elsewhere", Mode: 0o777})
	_ = tw.WriteHeader(&tar.Header{Name: "f", Typeflag: tar.TypeReg, Mode: 0o644, Size: 2, Uid: 4242})
	_, _ = tw.Write([]byte("f\n"))
	_ = tw.Close()
	if err := c.ReplaceVolume(ctx, vol, &buf, true, []string{"media/cache"}); err != nil {
		t.Fatalf("a file over a kept folder: %v", err)
	}
	out, err := c.runScript(ctx, vol, true, `readlink /data/media; stat -c %u /data/f`)
	if err != nil || strings.Fields(out)[0] != "elsewhere" || strings.Fields(out)[1] != "1000" {
		t.Errorf("after replace: %q, %v", out, err)
	}

	// fixOwner leaves kept files alone.
	if err := c.runHelper(ctx, vol, []string{"sh", "-c", `rm -f /data/media && mkdir -p /data/media/cache && echo c > /data/media/cache/c && chown 0:0 /data/media/cache/c`}); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	tw = tar.NewWriter(&buf)
	_ = tw.WriteHeader(&tar.Header{Name: "g", Typeflag: tar.TypeReg, Mode: 0o644, Size: 2, Uid: 4242})
	_, _ = tw.Write([]byte("g\n"))
	_ = tw.Close()
	if err := c.ReplaceVolume(ctx, vol, &buf, true, []string{"media/cache"}); err != nil {
		t.Fatal(err)
	}
	out, err = c.runScript(ctx, vol, true, `stat -c %u /data/g /data/media/cache/c`)
	if err != nil || strings.Join(strings.Fields(out), " ") != "1000 0" {
		t.Errorf("owners after fixOwner: %q, %v (the kept file must keep its owner)", out, err)
	}
}

func TestTreeVolumeManyFilesIntegration(t *testing.T) {
	ctx := context.Background()
	c, err := New(ctx)
	if err != nil {
		t.Skip("no docker: ", err)
	}
	defer c.Close()
	vol := "bp-test-many-" + strings.ToLower(ids.Hex(5)) + "-data"
	if _, err := c.EnsureVolume(ctx, vol, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.RemoveVolume(context.Background(), vol) })
	// 300k empty files in one folder, plus one big one. Made without the
	// helper's memory limit: the kernel counts the new inodes against it.
	seed := `mkdir -p /data/cache && cd /data/cache && seq 1 300000 | while read i; do : > "$i"; done && head -c 2000000 /dev/zero > /data/cache/big`
	if out, err := exec.Command("docker", "run", "--rm", "-v", vol+":/data", VolumeInitImage, "sh", "-c", seed).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	tr, err := c.TreeVolumeDir(ctx, vol, "cache", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Bytes < 2000000 || len(tr.Entries) != 10 || !tr.Truncated || tr.Entries[0].Path != "big" {
		t.Errorf("tree of a big folder = bytes %d, %d entries, truncated %v, first %+v", tr.Bytes, len(tr.Entries), tr.Truncated, tr.Entries[0])
	}
}
