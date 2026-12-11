package git

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/merge"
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

func integrateWork(ctx context.Context, repo gitstate.Repo, plan dirtySync, merging bool) (got pulled, res applied, stopped []string, err error) {
	if err := setAside(ctx, repo, plan); err != nil {
		if err == errChangedMeanwhile {
			return got, res, nil, err
		}
		return got, res, nil, errors.Join(err, putBack(repo, plan))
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
		return got, res, nil, errors.Join(err, putBack(repo, plan))
	}
	got.files, got.authors = changesBetween(ctx, repo, plan.upstream.Head, "HEAD")
	res, err = applyDirty(ctx, repo, plan, theirsMarker(plan))
	return got, res, nil, err
}

func replayWork(ctx context.Context, repo gitstate.Repo, plan dirtySync) (got pulled, res applied, err error) {
	u := plan.upstream
	if err := setAside(ctx, repo, plan); err != nil {
		if err == errChangedMeanwhile {
			return got, res, err
		}
		return got, res, errors.Join(err, putBack(repo, plan))
	}
	if err := repo.RebaseOnto(ctx, u.Tip, u.Fork); err != nil {
		if repo.OperationInProgress() {
			return got, res, err
		}
		return got, res, errors.Join(err, putBack(repo, plan))
	}
	got.files, got.authors = changesBetween(ctx, repo, u.Head, u.Tip)
	res, err = applyDirty(ctx, repo, plan, theirsMarker(plan))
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
				f.base, _ = repo.Show(ctx, "HEAD", e.Path)
			}
			if staged && e.Unstaged() {
				f.index, _ = repo.Show(ctx, "", e.Path)
			}
		} else if f.gone || len(data) > keepLimit {
			continue
		}
		plan.dirty = append(plan.dirty, f)
	}
	return plan, nil
}

func setAside(ctx context.Context, repo gitstate.Repo, plan dirtySync) error {
	touched := plan.touched()
	for _, f := range touched {
		now, err := os.ReadFile(repo.Abs(f.rel))
		if f.gone != errors.Is(err, os.ErrNotExist) || !f.gone && (err != nil || !bytes.Equal(now, f.mine)) {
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
			if err := os.Remove(repo.Abs(f.rel)); err != nil && !errors.Is(err, os.ErrNotExist) {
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

func putBack(repo gitstate.Repo, plan dirtySync) error {
	var errs []error
	for _, f := range plan.touched() {
		path := repo.Abs(f.rel)
		if f.gone {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, err)
			}
			continue
		}
		errs = append(errs, writeWorking(path, f.mine))
	}
	return errors.Join(errs...)
}

func writeWorking(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	return os.WriteFile(path, data, mode)
}

func applyDirty(ctx context.Context, repo gitstate.Repo, plan dirtySync, theirsLabel string) (applied, error) {
	var out applied
	var errs []error
	for _, f := range plan.touched() {
		path := repo.Abs(f.target)
		theirs, err := repo.Show(ctx, "HEAD", f.target)
		if err != nil {
			theirs = nil
		}
		switch {
		case f.gone && theirs != nil && !bytes.Equal(theirs, f.base):
			out.returned = append(out.returned, f.target)
			continue
		case f.gone:
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, err)
			}
			continue
		case theirs == nil:
			out.kept = append(out.kept, f.target)
			errs = append(errs, writeWorking(path, f.mine))
			continue
		case bytes.Equal(theirs, f.mine):
			continue
		}
		text, conflicts, ok := mergeDirty(f, theirs, theirsLabel)
		if !ok {
			out.kept = append(out.kept, f.target)
			errs = append(errs, writeWorking(path, f.mine))
			continue
		}
		if err := writeWorking(path, text); err != nil {
			errs = append(errs, err)
			continue
		}
		if conflicts == 0 {
			out.merged = append(out.merged, f.target)
			continue
		}
		out.conflict = append(out.conflict, f.target)
		if err := repo.Unmerge(ctx, f.target, f.base, f.mine, theirs); err != nil {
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
