package dockerx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"

	"github.com/AVMG20/bitploy/internal/ids"
)

// ErrNoVolume is returned when an app's data volume does not exist (yet).
// The helper containers below must never be the ones to create it: Docker
// would make an unlabelled volume that the app can then never adopt.
var ErrNoVolume = errors.New("the data volume does not exist")

// helperCaps lets the helper root user delete and chown files of any owner.
var helperCaps = []string{"CHOWN", "DAC_OVERRIDE", "FOWNER"}

// VolumeArchive is a throwaway helper container that can read a volume as a
// tar stream. It is created (never started) first, so that the slow parts, the
// image pull and the container create, happen before an app is paused.
type VolumeArchive struct {
	c    *Client
	name string
	tar  bool // the helper runs tar (paths are left out); else the daemon reads the volume
}

// archiveScript writes the volume as a tar stream to stdout, leaving out the
// patterns given as arguments ("./media/cache": that path and what is below
// it). The left-out folders are not read at all, and a file with several
// names (a hard link) goes in under the first name that is not left out.
const archiveScript = `printf '%s\n' "$@" > /tmp/exclude && cd /data && exec tar -cf - -X /tmp/exclude .`

// PrepareArchive creates the read-only helper for a volume. The paths in
// exclude (relative to /data, cleaned) are left out with everything below
// them. Close removes the helper.
func (c *Client) PrepareArchive(ctx context.Context, volume string, exclude []string) (*VolumeArchive, error) {
	cmd := []string{"true"}
	if len(exclude) > 0 {
		cmd = []string{"sh", "-c", archiveScript, "sh"}
		for _, p := range exclude {
			cmd = append(cmd, "./"+globEscape(p))
		}
	}
	name, err := c.createHelper(ctx, volume, true, cmd)
	if err != nil {
		return nil, err
	}
	return &VolumeArchive{c: c, name: name, tar: len(exclude) > 0}, nil
}

// Open returns the contents of the volume as a tar stream (paths relative to
// /data, possibly with a leading "./"). When paths are left out, read the
// stream to its end and call Finish: tar reports a file it could not read
// only in its exit code.
func (a *VolumeArchive) Open(ctx context.Context) (io.ReadCloser, error) {
	if !a.tar {
		res, err := a.c.API.CopyFromContainer(ctx, a.name, client.CopyFromContainerOptions{SourcePath: DataMount + "/."})
		if err != nil {
			return nil, err
		}
		return res.Content, nil
	}
	att, err := a.c.API.ContainerAttach(ctx, a.name, client.ContainerAttachOptions{Stream: true, Stdout: true, Stderr: true})
	if err != nil {
		return nil, err
	}
	if err := a.c.StartContainer(ctx, a.name); err != nil {
		att.Close()
		return nil, err
	}
	pr, pw := io.Pipe()
	s := &tarStream{pr: pr, done: make(chan struct{})}
	go func() {
		defer close(s.done)
		tail := &TailBuffer{Max: 4 << 10}
		_, err := stdcopy.StdCopy(pw, tail, att.Reader)
		att.Close()
		if err == nil {
			w := a.c.API.ContainerWait(context.WithoutCancel(ctx), a.name, client.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})
			select {
			case res := <-w.Result:
				if res.StatusCode != 0 {
					err = fmt.Errorf("reading the volume failed (tar exited with status %d): %s", res.StatusCode, strings.TrimSpace(tail.String()))
				}
			case werr := <-w.Error:
				err = werr
			}
		}
		s.err = err
		pw.CloseWithError(err)
	}()
	return s, nil
}

// tarStream is the output of the tar helper.
type tarStream struct {
	pr   *io.PipeReader
	done chan struct{}
	err  error // set before done is closed
}

func (s *tarStream) Read(p []byte) (int, error) { return s.pr.Read(p) }

// Close stops reading; the helper is killed when it is removed.
func (s *tarStream) Close() error { return s.pr.Close() }

// Finish reads what is left after the end of the archive (padding) and
// returns how tar ended.
func (s *tarStream) Finish() error {
	if _, err := io.Copy(io.Discard, io.LimitReader(s.pr, 1<<20)); err != nil {
		return err
	}
	<-s.done
	return s.err
}

// Close removes the helper container.
func (a *VolumeArchive) Close() error {
	return a.c.RemoveContainer(context.Background(), a.name)
}

// HelperPrefix starts the name of every volume helper container.
const HelperPrefix = "bp-copy-"

// CleanupHelpers removes helper containers a crash left behind and resumes
// paused app containers (an app is only ever paused by a backup, and a crash
// in between would leave it frozen). It returns how many of each it fixed.
func (c *Client) CleanupHelpers(ctx context.Context) (removed, resumed int, err error) {
	cs, err := c.ListManagedContainers(ctx)
	if err != nil {
		return 0, 0, err
	}
	for _, it := range cs {
		name := SummaryName(it)
		switch {
		case strings.HasPrefix(name, HelperPrefix):
			if c.RemoveContainer(ctx, name) == nil {
				removed++
			}
		case it.Labels[LabelAppID] != "" && string(it.State) == "paused":
			if c.UnpauseContainer(ctx, name) == nil {
				resumed++
			}
		}
	}
	return removed, resumed, nil
}

// ReplaceVolume empties the volume (the /data folder itself stays) and
// unpacks the tar stream into it. The paths in keep (relative to /data, with
// everything below them and the folders above them) are not deleted first;
// the archive overwrites them only where it holds the same files. The caller has stopped everything that uses
// the volume. With fixOwner the new files get the owner of /data itself, or,
// when /data belongs to root, are made readable and writable for every user:
// an archive made elsewhere carries user ids that mean nothing here.
func (c *Client) ReplaceVolume(ctx context.Context, volume string, archive io.Reader, fixOwner bool, keep []string) error {
	if err := c.runHelper(ctx, volume, EmptyVolumeCmd(keep)); err != nil {
		return fmt.Errorf("emptying the volume: %w", err)
	}
	name, err := c.createHelper(ctx, volume, false, []string{"true"})
	if err != nil {
		return err
	}
	defer func() { _ = c.RemoveContainer(context.WithoutCancel(ctx), name) }()
	// The backup wins over what was kept: a file in it may replace a kept folder.
	if _, err := c.API.CopyToContainer(ctx, name, client.CopyToContainerOptions{DestinationPath: DataMount, Content: archive, AllowOverwriteDirWithFile: true}); err != nil {
		return fmt.Errorf("unpacking into the volume: %w", err)
	}
	if fixOwner {
		// "$@" leaves out what was kept: it is not from the archive.
		const script = `o="$(stat -c %u:%g /data)"
if [ "$o" = "0:0" ]; then
  find /data -mindepth 1 "$@" -type d -exec chmod a+rwx {} +
  find /data -mindepth 1 "$@" -type f -exec chmod a+rw {} +
else
  find /data -mindepth 1 "$@" -exec chown -h "$o" {} +
fi`
		cmd := append([]string{"sh", "-c", script, "sh"}, keepExpr(keep)...)
		if err := c.runHelper(ctx, volume, cmd); err != nil {
			return fmt.Errorf("fixing owners: %w", err)
		}
	}
	return nil
}

// EmptyVolumeCmd is the command that deletes everything in /data except the
// paths in keep (relative to /data, already cleaned), what is below them and
// the folders above them. -delete works depth first, where -prune does
// nothing, so what is below a kept folder is matched by a pattern of its own.
func EmptyVolumeCmd(keep []string) []string {
	cmd := append([]string{"find", DataMount, "-mindepth", "1"}, keepExpr(keep)...)
	return append(cmd, "-delete")
}

// keepExpr is the find expression that is false for the paths in keep, what
// is below them and the folders above them; empty when keep is.
func keepExpr(keep []string) []string {
	if len(keep) == 0 {
		return nil
	}
	var match []string
	or := func(expr ...string) {
		if len(match) > 0 {
			match = append(match, "-o")
		}
		match = append(match, expr...)
	}
	parents := map[string]bool{}
	for _, k := range keep {
		full := DataMount + "/" + k
		or("-path", globEscape(full))
		or("-path", globEscape(full)+"/*")
		for i := 0; i < len(k); i++ {
			if k[i] == '/' && !parents[k[:i]] {
				parents[k[:i]] = true
				or("(", "-type", "d", "-path", globEscape(DataMount+"/"+k[:i]), ")")
			}
		}
	}
	out := append([]string{"!", "("}, match...)
	return append(out, ")")
}

// globEscape makes a path match itself as a find -path pattern.
func globEscape(p string) string {
	var b strings.Builder
	for _, r := range p {
		switch r {
		case '\\', '*', '?', '[', ']':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// PauseContainer freezes a running container; UnpauseContainer resumes it.
func (c *Client) PauseContainer(ctx context.Context, name string) error {
	_, err := c.API.ContainerPause(ctx, name, client.ContainerPauseOptions{})
	return err
}

func (c *Client) UnpauseContainer(ctx context.Context, name string) error {
	_, err := c.API.ContainerUnpause(ctx, name, client.ContainerUnpauseOptions{})
	return err
}

// createHelper creates (does not start) a throwaway busybox container with
// the volume at /data. It is labelled like the volume init container, has no
// network and keeps only the capabilities in helperCaps.
func (c *Client) createHelper(ctx context.Context, volume string, readOnly bool, cmd []string) (string, error) {
	if ok, err := c.VolumeExists(ctx, volume); err != nil {
		return "", err
	} else if !ok {
		return "", ErrNoVolume
	}
	if err := c.ensureInitImage(ctx); err != nil {
		return "", err
	}
	name := HelperPrefix + ids.Hex(10)
	pids, mem := int64(32), int64(64<<20)
	_, err := c.API.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: name,
		Config: &container.Config{
			Image: VolumeInitImage, User: "0", Cmd: cmd, Labels: c.initLabels(),
		},
		HostConfig: &container.HostConfig{
			NetworkMode: "none", CapDrop: []string{"ALL"}, CapAdd: helperCaps,
			SecurityOpt: []string{"no-new-privileges"},
			Resources:   container.Resources{Memory: mem, MemorySwap: mem, PidsLimit: &pids},
			Mounts:      []mount.Mount{{Type: mount.TypeVolume, Source: volume, Target: DataMount, ReadOnly: readOnly}},
		},
	})
	if err != nil {
		return "", err
	}
	return name, nil
}

// runHelper runs cmd in a helper container with the volume at /data and waits
// for it (at most 30 minutes).
func (c *Client) runHelper(ctx context.Context, volume string, cmd []string) error {
	name, err := c.createHelper(ctx, volume, false, cmd)
	if err != nil {
		return err
	}
	defer func() { _ = c.RemoveContainer(context.WithoutCancel(ctx), name) }()
	if err := c.StartContainer(ctx, name); err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	w := c.API.ContainerWait(wctx, name, client.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})
	select {
	case res := <-w.Result:
		if res.StatusCode != 0 {
			return fmt.Errorf("helper container exited with status %d", res.StatusCode)
		}
	case err := <-w.Error:
		return err
	}
	return nil
}
