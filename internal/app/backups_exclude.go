package app

// Files and folders that backups of a volume leave out: a cache, generated
// thumbnails, the app's own backup folder. They are not in the archive. A
// restore does not delete them: the volume is emptied except for them, then
// the backup is unpacked, so a backup that does hold them (one made before
// they were left out) overwrites them, and one that does not leaves them as
// they are.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/AVMG20/bitploy/internal/apperr"
	"github.com/AVMG20/bitploy/internal/dockerx"
	"github.com/AVMG20/bitploy/internal/store/db"
)

// maxBackupExcludes is how many paths one volume can leave out.
const maxBackupExcludes = 50

// BackupExclude is a file or folder that backups leave out.
type BackupExclude struct {
	Volume string `json:"volume,omitempty" doc:"The volume of an app with several; empty for the first (the only one of a normal app)"`
	Path   string `json:"path" doc:"Relative to the volume's root (/data), like media/cache. A folder is left out with everything in it."`
}

// BackupExcludeList is what PUT /apps/{app}/backup-excludes answers.
type BackupExcludeList struct {
	Items []BackupExclude `json:"items"`
}

// BackupExcludeInput turns leaving out one path on or off.
type BackupExcludeInput struct {
	Path     string `json:"path" doc:"File or folder, relative to /data (or the volume's root)"`
	Excluded bool   `json:"excluded" doc:"true: backups leave it out; false: back it up again"`
}

// excludeSet is the paths one volume leaves out, relative to its root.
type excludeSet []string

// has reports whether name (relative to the root) is left out: one of the
// paths or anything below one.
func (e excludeSet) has(name string) bool {
	for _, p := range e {
		if within(name, p) {
			return true
		}
	}
	return false
}

// within reports whether name is p or below it.
func within(name, p string) bool {
	return name == p || (len(name) > len(p) && name[len(p)] == '/' && strings.HasPrefix(name, p))
}

// skip is the tarLimits.Skip func for the set, or nil when it is empty.
func (e excludeSet) skip() func(string) bool {
	if len(e) == 0 {
		return nil
	}
	return e.has
}

// backupExcludes loads what the volume called volume leaves out.
func (s *Service) backupExcludes(ctx context.Context, appID, volume string) (excludeSet, error) {
	if volume == "" {
		volume = singleVolume
	}
	rows, err := s.Q.ListBackupExcludes(ctx, appID)
	if err != nil {
		return nil, err
	}
	var out excludeSet
	for _, r := range rows {
		if r.Volume == volume {
			out = append(out, r.Path)
		}
	}
	return out, nil
}

func (s *Service) backupExcludeList(ctx context.Context, row db.App) ([]BackupExclude, error) {
	rows, err := s.Q.ListBackupExcludes(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	out := make([]BackupExclude, 0, len(rows))
	for _, r := range rows {
		e := BackupExclude{Path: r.Path}
		if isMulti(row) {
			e.Volume = r.Volume
		}
		out = append(out, e)
	}
	return out, nil
}

// SetBackupExclude makes backups leave out a file or folder of a volume, or
// back it up again. The path does not have to exist (yet).
func (s *Service) SetBackupExclude(ctx context.Context, a Actor, ref string, in BackupExcludeInput, volume string) (BackupExcludeList, error) {
	return s.SetBackupExcludes(ctx, a, ref, []BackupExcludeInput{in}, volume, false)
}

// SetBackupExcludes applies several changes in order, all or nothing: a
// change that is refused leaves the list as it was. dryRun only checks them.
func (s *Service) SetBackupExcludes(ctx context.Context, a Actor, ref string, changes []BackupExcludeInput, volume string, dryRun bool) (BackupExcludeList, error) {
	row, _, err := s.backupApp(ctx, a, ref, true)
	if err != nil {
		return BackupExcludeList{}, err
	}
	if e := noBackupsErr(row); e != nil {
		return BackupExcludeList{}, e
	}
	vol, ok, err := s.pickVolume(ctx, row, volume)
	if err != nil {
		return BackupExcludeList{}, err
	}
	if !ok {
		return BackupExcludeList{}, volumeOffErr()
	}
	if dumpEngineOf(row) != nil && vol.Name == singleVolume {
		return BackupExcludeList{}, apperr.Conflict("exclude_not_supported",
			"Backups of a database are dumps of its databases, so no files can be left out of them.",
			"Leave files out of the backups of the app that uses the database instead.")
	}
	// A backup or restore reads the list once at its start; a restore uses it
	// to the end (also to undo itself), so it may not change meanwhile.
	lock := s.backupLock(row.ID)
	if !lock.TryLock() {
		return BackupExcludeList{}, backupBusyErr()
	}
	defer lock.Unlock()

	cur, err := s.backupExcludes(ctx, row.ID, vol.Name)
	if err != nil {
		return BackupExcludeList{}, apperr.Internal(err)
	}
	next := append(excludeSet{}, cur...)
	type change struct {
		path     string
		excluded bool
	}
	var done []change
	for _, in := range changes {
		rel, err := excludePath(in.Path, vol)
		if err != nil {
			return BackupExcludeList{}, err
		}
		var parent string
		for _, p := range next {
			if p != rel && within(rel, p) {
				parent = p
			}
		}
		if in.Excluded {
			if parent != "" || next.has(rel) {
				continue
			}
			// A folder covers what was left out inside it.
			kept := next[:0:0]
			for _, p := range next {
				if !within(p, rel) {
					kept = append(kept, p)
				}
			}
			if len(kept) >= maxBackupExcludes {
				return BackupExcludeList{}, apperr.Conflict("backup_excludes_limit",
					fmt.Sprintf("Backups can leave out at most %d files or folders per volume.", maxBackupExcludes),
					"Leave out a folder that holds several of them, or back some up again.")
			}
			next = append(kept, rel)
			done = append(done, change{rel, true})
			continue
		}
		if parent != "" {
			return BackupExcludeList{}, apperr.Conflict("exclude_parent",
				fmt.Sprintf("%s is left out of backups because the folder %s is, with everything in it.", quote(rel), quote(parent)),
				"Back up the folder "+quote(parent)+" again instead.")
		}
		kept := next[:0:0]
		for _, p := range next {
			if p != rel {
				kept = append(kept, p)
			}
		}
		if len(kept) != len(next) {
			done = append(done, change{rel, false})
		}
		next = kept
	}

	if !dryRun {
		for _, p := range cur {
			if !slices.Contains(next, p) {
				if _, err := s.Q.DeleteBackupExclude(ctx, db.DeleteBackupExcludeParams{AppID: row.ID, Volume: vol.Name, Path: p}); err != nil {
					return BackupExcludeList{}, apperr.Internal(err)
				}
			}
		}
		for _, p := range next {
			if !slices.Contains(cur, p) {
				if err := s.Q.AddBackupExclude(ctx, db.AddBackupExcludeParams{AppID: row.ID, Volume: vol.Name, Path: p, CreatedAt: s.now()}); err != nil {
					return BackupExcludeList{}, apperr.Internal(err)
				}
			}
		}
		for _, c := range done {
			meta := map[string]any{"path": c.path, "excluded": c.excluded}
			if isMulti(row) {
				meta["volume"] = vol.Name
			}
			s.Audit(ctx, a, "backup.exclude", "app", row.ID, meta)
		}
		if len(done) > 0 {
			s.publishBackup(ctx, row.ID)
		}
	}
	items, err := s.backupExcludeList(ctx, row)
	if err != nil {
		return BackupExcludeList{}, apperr.Internal(err)
	}
	if dryRun {
		items = items[:0]
		for _, p := range next {
			e := BackupExclude{Path: p}
			if isMulti(row) {
				e.Volume = vol.Name
			}
			items = append(items, e)
		}
	}
	return BackupExcludeList{Items: items}, nil
}

// excludePath cleans a path to leave out. A path that starts with where the
// service sees the volume (/data/media/cache) is taken relative to it: it
// is easy to send, and kept as is it would name a folder that is not there.
func excludePath(p string, vol volumeSpec) (string, error) {
	p = volumeRelative(p, vol)
	rel, err := cleanFilePath(p)
	if err != nil {
		return "", err
	}
	if rel == "" {
		return "", apperr.BadRequest("path_invalid", "The whole folder cannot be left out of its own backups.",
			"Pick a file or folder inside it, or turn the automatic backups off.")
	}
	return rel, nil
}

// volumeRelative strips the volume's mount path (like /data) from the start
// of an absolute path. A relative path is left as it is.
func volumeRelative(p string, vol volumeSpec) string {
	mount := strings.TrimRight(vol.MountPath, "/")
	if mount == "" {
		mount = dockerx.DataMount
	}
	if p == mount {
		return ""
	}
	if rest, ok := strings.CutPrefix(p, mount+"/"); ok {
		return rest
	}
	return p
}
