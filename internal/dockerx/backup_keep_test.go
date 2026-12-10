package dockerx

import (
	"reflect"
	"testing"
)

func TestEmptyVolumeCmd(t *testing.T) {
	if got := EmptyVolumeCmd(nil); !reflect.DeepEqual(got, []string{"find", "/data", "-mindepth", "1", "-delete"}) {
		t.Errorf("no keep: %q", got)
	}
	got := EmptyVolumeCmd([]string{"a/b/c", "a/x", "w*"})
	want := []string{"find", "/data", "-mindepth", "1", "!", "(",
		"-path", "/data/a/b/c", "-o", "-path", "/data/a/b/c/*",
		"-o", "(", "-type", "d", "-path", "/data/a", ")",
		"-o", "(", "-type", "d", "-path", "/data/a/b", ")",
		"-o", "-path", "/data/a/x", "-o", "-path", "/data/a/x/*",
		"-o", "-path", `/data/w\*`, "-o", "-path", `/data/w\*/*`,
		")", "-delete"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestParseTree(t *testing.T) {
	out := "40\t.\n32\t./a\n28\t./a/b\n4\t./x\n0\t./a/we ird\nbad line\n--\n./x\n./a\n./a/b\n--end\n"
	tr, err := parseTree(out, 3)
	if err != nil || tr.Bytes != 40<<10 || !tr.Truncated || len(tr.Entries) != 3 {
		t.Fatalf("tree = %+v", tr)
	}
	want := []TreeEntry{{Path: "a", Dir: true, Bytes: 32 << 10}, {Path: "a/b", Dir: true, Bytes: 28 << 10}, {Path: "x", Dir: true, Bytes: 4 << 10}}
	if !reflect.DeepEqual(tr.Entries, want) {
		t.Errorf("entries = %+v", tr.Entries)
	}
	if tr, err := parseTree("4\t.\n--\n--end\n", 10); err != nil || tr.Bytes != 4<<10 || len(tr.Entries) != 0 || tr.Truncated {
		t.Errorf("empty folder = %+v, %v", tr, err)
	}
	if _, err := parseTree("40\t.\n32\t./a\n", 10); err == nil {
		t.Error("a cut-off output must fail, not look like an empty folder")
	}
}
