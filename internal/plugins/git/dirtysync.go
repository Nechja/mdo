package git

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/merge"
	"mdoffice/internal/ports"
)

const keepLimit = 4 << 20

type dirtyFile struct {
	abs     string
	rel     string
	target  string
	mine    []byte
	base    []byte
	index   []byte
	gone    bool
	added   bool
	staged  bool
	touched bool
}

type dirtySync struct {
	upstream  gitstate.Upstream
	dirty     []dirtyFile
	authors   []string
	conflicts []string
}

type applied struct {
	merged   []string
	conflict []string
	kept     []string
	returned []string
}

var (
	errChangedMeanwhile = errors.New("a file changed while syncing")
	errHistoryOff       = errors.New("local history is off")
)

func keepDirty(plan dirtySync, keeps bool, keep func(string, []byte, history.Reason) error) error {
	if !keeps && len(plan.touched()) > 0 {
		return errHistoryOff
	}
	reason := history.BeforePulled(whom(plan.authors))
	var errs []error
	for _, f := range plan.dirty {
		if f.gone || !f.touched && gitstate.IsBinary(f.mine) {
			continue
		}
		if err := keep(f.abs, f.mine, reason); err != nil && f.touched {
			errs = append(errs, err)
		}
		if f.index == nil {
			continue
		}
		if err := keep(f.abs, f.index, reason); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func integrateWork(ctx context.Context, w worktree, plan dirtySync, merging bool) (got pulled, res applied, stopped []string, err error) {
	repo := w.repo
	if err := setAside(ctx, w, plan); err != nil {
		if err == errChangedMeanwhile {
			return got, res, nil, err
		}
		return got, res, nil, errors.Join(err, putBack(w, plan))
	}
	if merging {
		err = repo.MergeUpstream(ctx, plainMergeMessage(plan))
	} else {
		err = repo.FastForward(ctx)
	}
	if err != nil {
		if repo.MergeInProgress() {
			return got, res, unmergedPaths(ctx, repo), err
		}
		return got, res, nil, errors.Join(err, putBack(w, plan))
	}
	got.files, got.authors = changesBetween(ctx, repo, plan.upstream.Head, "HEAD")
	res, err = applyDirty(ctx, w, plan, theirsMarker(plan))
	return got, res, nil, err
}

func replayWork(ctx context.Context, w worktree, plan dirtySync) (got pulled, res applied, err error) {
	repo, u := w.repo, plan.upstream
	if err := setAside(ctx, w, plan); err != nil {
		if err == errChangedMeanwhile {
			return got, res, err
		}
		return got, res, errors.Join(err, putBack(w, plan))
	}
	if err := repo.RebaseOnto(ctx, u.Tip, u.Fork); err != nil {
		if repo.OperationInProgress() {
			return got, res, err
		}
		return got, res, errors.Join(err, putBack(w, plan))
	}
	got.files, got.authors = changesBetween(ctx, repo, u.Head, u.Tip)
	res, err = applyDirty(ctx, w, plan, theirsMarker(plan))
	return got, res, err
}

func (d dirtySync) touched() []dirtyFile {
	var out []dirtyFile
	for _, f := range d.dirty {
		if f.touched {
			out = append(out, f)
		}
	}
	return out
}

func readDirty(ctx context.Context, repo gitstate.Repo, u gitstate.Upstream, everyTracked bool) (dirtySync, error) {
	plan := dirtySync{upstream: u}
	s, err := repo.Status(ctx)
	if err != nil {
		return plan, err
	}
	for _, e := range s.Conflicts() {
		plan.conflicts = append(plan.conflicts, e.Path)
	}
	if len(plan.conflicts) > 0 || u.Behind == 0 && !everyTracked {
		return plan, nil
	}
	changed := map[string]string{}
	if files, err := repo.DiffNames(ctx, u.Head, u.Tip); err == nil {
		for _, f := range files {
			changed[f.Path] = f.Path
			if f.Orig != "" {
				changed[f.Orig] = f.Path
			}
		}
	} else {
		return plan, err
	}
	for _, e := range s.Entries {
		if e.Submodule || e.Kind == gitstate.Ignored {
			continue
		}
		f := dirtyFile{abs: repo.Abs(e.Path), rel: e.Path, target: e.Path, added: e.Untracked() || e.X == 'A', staged: e.X == 'A'}
		data, err := os.ReadFile(repo.Abs(e.Path))
		switch {
		case errors.Is(err, os.ErrNotExist):
			f.gone = true
		case err != nil:
			return plan, err
		default:
			f.mine = data
		}
		staged := e.Staged()
		target, ok := changed[e.Path]
		if !ok && (everyTracked && (!e.Untracked() || f.staged) || u.Ahead > 0 && staged) {
			target, ok = e.Path, true
		}
		if ok {
			f.touched, f.target = true, target
			if !f.added {
				if f.base, _, err = showIfThere(ctx, repo, "HEAD", e.Path); err != nil {
					return plan, err
				}
			}
			if staged && e.Unstaged() {
				if f.index, _, err = showIfThere(ctx, repo, "", e.Path); err != nil {
					return plan, err
				}
			}
		} else if f.gone || len(data) > keepLimit {
			continue
		}
		plan.dirty = append(plan.dirty, f)
	}
	return plan, nil
}

func showIfThere(ctx context.Context, repo gitstate.Repo, rev, rel string) ([]byte, bool, error) {
	data, err := repo.Show(ctx, rev, rel)
	switch {
	case err == nil:
		return data, true, nil
	case errors.Is(err, gitstate.ErrNotInRevision):
		return nil, false, nil
	}
	return nil, false, &unreadError{rel: rel, err: err}
}

type unreadError struct {
	rel      string
	err      error
	restored bool
}

func (e *unreadError) Error() string { return "git could not read " + e.rel + ": " + e.err.Error() }

func (e *unreadError) Unwrap() error { return e.err }

type unkeptError struct {
	rel string
	err error
}

func (e *unkeptError) Error() string {
	return e.rel + " not updated: version not saved: " + e.err.Error()
}

func (e *unkeptError) Unwrap() error { return e.err }

type worktree struct {
	repo   gitstate.Repo
	fs     ports.FS
	keep   func(string, []byte, history.Reason) error
	reason history.Reason
}

func (w worktree) write(ctx context.Context, rel string, data []byte, known ...[]byte) error {
	path := w.repo.Abs(rel)
	current, err := w.fs.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if err := w.fs.MkdirAll(filepath.Dir(path)); err != nil {
			return err
		}
		return ports.CreateExclusive(w.fs, path, data)
	}
	if err != nil {
		return err
	}
	return w.replace(ctx, rel, current, data, known...)
}

func (w worktree) replace(ctx context.Context, rel string, current, data []byte, known ...[]byte) error {
	if bytes.Equal(current, data) {
		return nil
	}
	if err := w.keepUnknown(ctx, rel, current, known...); err != nil {
		return err
	}
	return ports.WriteFileIf(w.fs, w.repo.Abs(rel), data, func(now []byte) bool { return bytes.Equal(now, current) })
}

func (w worktree) remove(ctx context.Context, rel string, known ...[]byte) error {
	path := w.repo.Abs(rel)
	current, err := w.fs.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := w.keepUnknown(ctx, rel, current, known...); err != nil {
		return err
	}
	if err := w.fs.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (w worktree) keepUnknown(ctx context.Context, rel string, current []byte, known ...[]byte) error {
	for _, k := range known {
		if bytes.Equal(current, k) {
			return nil
		}
	}
	if head, there, err := showIfThere(ctx, w.repo, "HEAD", rel); err == nil && there && bytes.Equal(head, current) {
		return nil
	}
	if err := w.keep(w.repo.Abs(rel), current, w.reason); err != nil {
		return &unkeptError{rel: rel, err: err}
	}
	return nil
}

func setAside(ctx context.Context, w worktree, plan dirtySync) error {
	repo := w.repo
	touched := plan.touched()
	for _, f := range touched {
		now, err := w.fs.ReadFile(repo.Abs(f.rel))
		if f.gone != errors.Is(err, fs.ErrNotExist) || !f.gone && (err != nil || !bytes.Equal(now, f.mine)) {
			return errChangedMeanwhile
		}
	}
	var restore []string
	for _, f := range touched {
		switch {
		case f.added && f.staged:
			if err := repo.Unstage(ctx, f.rel); err != nil {
				return err
			}
			fallthrough
		case f.added:
			if err := w.remove(ctx, f.rel, f.mine); err != nil {
				return err
			}
		default:
			restore = append(restore, f.rel)
		}
	}
	if len(restore) == 0 {
		return nil
	}
	return repo.RestoreFromHead(ctx, restore...)
}

func putBack(w worktree, plan dirtySync) error {
	ctx := context.Background()
	var errs []error
	for _, f := range plan.touched() {
		if f.gone {
			errs = append(errs, w.remove(ctx, f.rel))
			continue
		}
		errs = append(errs, w.write(ctx, f.rel, f.mine))
	}
	return errors.Join(errs...)
}

func applyDirty(ctx context.Context, w worktree, plan dirtySync, theirsLabel string) (applied, error) {
	var out applied
	touched := plan.touched()
	upstream := make([][]byte, len(touched))
	present := make([]bool, len(touched))
	for i, f := range touched {
		var err error
		if upstream[i], present[i], err = showIfThere(ctx, w.repo, "HEAD", f.target); err != nil {
			var unread *unreadError
			if errors.As(err, &unread) {
				unread.restored = true
			}
			return out, errors.Join(err, putBack(w, plan))
		}
	}
	var errs []error
	for i, f := range touched {
		theirs := upstream[i]
		switch {
		case f.gone && present[i] && !bytes.Equal(theirs, f.base):
			out.returned = append(out.returned, f.target)
			continue
		case f.gone:
			errs = append(errs, w.remove(ctx, f.target))
			continue
		case !present[i]:
			out.kept = append(out.kept, f.target)
			errs = append(errs, w.write(ctx, f.target, f.mine))
			continue
		case bytes.Equal(theirs, f.mine):
			continue
		}
		text, conflicts, ok := mergeDirty(f, theirs, theirsLabel)
		if !ok {
			out.kept = append(out.kept, f.target)
			errs = append(errs, w.write(ctx, f.target, f.mine, theirs))
			continue
		}
		if err := w.write(ctx, f.target, text, f.mine, theirs); err != nil {
			errs = append(errs, err)
			continue
		}
		if conflicts == 0 {
			out.merged = append(out.merged, f.target)
			continue
		}
		out.conflict = append(out.conflict, f.target)
		if err := w.repo.Unmerge(ctx, f.target, f.base, f.mine, theirs); err != nil {
			errs = append(errs, err)
		}
	}
	return out, errors.Join(errs...)
}

func mergeDirty(f dirtyFile, theirs []byte, theirsLabel string) ([]byte, int, bool) {
	mine, other, base := gitstate.SplitText(f.mine), gitstate.SplitText(theirs), gitstate.SplitText(f.base)
	if mine.Binary || other.Binary || base.Binary {
		return nil, 0, false
	}
	first, _, _ := strings.Cut(string(f.mine), "\n")
	prose := merge.ProseLanguage(markdown.DetectLanguage(f.target, first), f.target)
	r := merge.Three(base.Lines, mine.Lines, other.Lines, prose)
	mine.Lines = r.Mine
	if r.Conflicts > 0 {
		mine.Lines = withMarkers(r, "your edits", theirsLabel)
	}
	mine.CRs = nil
	return mine.Bytes(), r.Conflicts, true
}

func withMarkers(r merge.Result, mineLabel, theirsLabel string) []string {
	var out []string
	pos := 0
	for _, h := range gitstate.DiffLines(r.Mine, r.Theirs) {
		out = append(out, r.Mine[pos:h.OldStart]...)
		out = append(out, "<<<<<<< "+mineLabel)
		out = append(out, r.Mine[h.OldStart:h.OldStart+h.OldCount]...)
		out = append(out, "=======")
		out = append(out, r.Theirs[h.NewStart:h.NewStart+h.NewCount]...)
		out = append(out, ">>>>>>> "+theirsLabel)
		pos = h.OldStart + h.OldCount
	}
	return append(out, r.Mine[pos:]...)
}
