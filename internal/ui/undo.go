package ui

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/solessfir/loretui/internal/lore"
)

// maxUndoBytes bounds what one discard copies aside. Beyond it the discard
// still goes ahead, without undo.
const maxUndoBytes = 4 << 30

// discardUndo holds the working files a discard is about to throw away. Lore
// has no stash, so the copies live in the user's cache directory until quit.
type discardUndo struct {
	dir   string
	root  string
	files []undoFile
	keep  bool // the user was pointed at dir, so quitting must not delete it
}

type fileState struct {
	exists  bool
	size    int64
	modTime time.Time
}

type undoFile struct {
	path   string
	staged bool
	saved  bool // has a copy in dir under the same path; false when it was missing (a deletion)
	mode   fs.FileMode
	after  fileState // as the discard left it, to notice later edits
	done   bool      // already put back by an undo that failed on another file
}

func stateOf(path string) (fileState, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fileState{}, nil
	}
	if err != nil {
		return fileState{}, err
	}
	return fileState{exists: true, size: info.Size(), modTime: info.ModTime()}, nil
}

func copyFile(from, to string) error {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	return errors.Join(err, target.Close())
}

// snapshotDiscard copies the given files aside.
func snapshotDiscard(root string, paths []string, staged map[string]bool) (*discardUndo, error) {
	undo := &discardUndo{root: root}
	seen := map[string]bool{}
	var total int64
	for _, path := range paths {
		if seen[path] {
			continue
		}
		seen[path] = true
		if !filepath.IsLocal(filepath.FromSlash(path)) {
			return nil, fmt.Errorf("%s is outside the repository", path)
		}
		file := undoFile{path: path, staged: staged[path]}
		info, err := os.Lstat(filepath.Join(root, path))
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return nil, err
		case !info.Mode().IsRegular():
			return nil, fmt.Errorf("%s is not a regular file", path)
		default:
			total += info.Size()
			file.saved, file.mode = true, info.Mode()
		}
		undo.files = append(undo.files, file)
	}
	if total > maxUndoBytes {
		return nil, fmt.Errorf("%s of changes is too much to keep", formatSize(total))
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	parent := filepath.Join(cache, "loretui")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return nil, err
	}
	if undo.dir, err = os.MkdirTemp(parent, "undo-"); err != nil {
		return nil, err
	}
	for _, file := range undo.files {
		if !file.saved {
			continue
		}
		target := filepath.Join(undo.dir, file.path)
		err := os.MkdirAll(filepath.Dir(target), 0o700)
		if err == nil {
			err = copyFile(filepath.Join(root, file.path), target)
		}
		if err != nil {
			undo.remove()
			return nil, err
		}
	}
	return undo, nil
}

func (u *discardUndo) remove() {
	if u != nil && u.dir != "" {
		os.RemoveAll(u.dir)
	}
}

// recordResult remembers how the discard left each file.
func (u *discardUndo) recordResult() error {
	for i, file := range u.files {
		state, err := stateOf(filepath.Join(u.root, file.path))
		if err != nil {
			return err
		}
		u.files[i].after = state
	}
	return nil
}

// restore puts the discarded files back, refusing to touch anything if one of
// them changed since. After a failure the copies are the only full record, so
// they outlive the session and the error says where they are.
func (u *discardUndo) restore() error {
	if err := u.putBack(); err != nil {
		u.keep = true
		return fmt.Errorf("%w; the discarded files are in %s", err, u.dir)
	}
	return nil
}

func (u *discardUndo) putBack() error {
	for _, file := range u.files {
		if file.done {
			continue
		}
		state, err := stateOf(filepath.Join(u.root, file.path))
		if err != nil {
			return err
		}
		if state.exists != file.after.exists || state.size != file.after.size || !state.modTime.Equal(file.after.modTime) {
			return fmt.Errorf("%s changed since the discard", file.path)
		}
	}
	for i, file := range u.files {
		if file.done {
			continue
		}
		target := filepath.Join(u.root, file.path)
		if !file.saved {
			if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			u.files[i].done = true
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := replaceFile(filepath.Join(u.dir, file.path), target, file.mode); err != nil {
			return err
		}
		u.files[i].done = true
	}
	return nil
}

// replaceFile copies next to the target first, so a full disk cannot leave half
// a file behind.
func replaceFile(from, target string, mode fs.FileMode) error {
	temp, err := os.CreateTemp(filepath.Dir(target), ".loretui-undo-*")
	if err != nil {
		return err
	}
	partial := temp.Name()
	temp.Close()
	if err = copyFile(from, partial); err == nil {
		// Windows refuses to replace a read-only file.
		if info, statErr := os.Stat(target); statErr == nil && info.Mode().Perm()&0o200 == 0 {
			os.Chmod(target, info.Mode().Perm()|0o200)
		}
		err = os.Rename(partial, target)
	}
	if err != nil {
		os.Remove(partial)
		return err
	}
	// The content is back, so failing to restore its mode must not count as a
	// failed undo that could never be retried.
	os.Chmod(target, mode.Perm())
	return nil
}

// undoableDiscard copies the files aside before discard runs. Failing to copy
// does not stop the discard the user confirmed.
func undoableDiscard(root string, paths []string, staged map[string]bool, discard tea.Cmd) tea.Cmd {
	return func() tea.Msg {
		undo, undoErr := snapshotDiscard(root, paths, staged)
		done := discard().(actionDoneMsg)
		done.discard = true
		if len(done.commands) == 0 { // rejected before anything ran
			undo.remove()
			return done
		}
		if undoErr == nil {
			undoErr = undo.recordResult()
		}
		if undoErr != nil {
			undo.remove()
			done.note = "No undo: " + undoErr.Error()
			return done
		}
		done.undo = undo
		done.note = "Press z to undo"
		return done
	}
}

func undoDiscardCmd(r lore.Runner, undo *discardUndo) tea.Cmd {
	return func() tea.Msg {
		done := actionDoneMsg{label: "Undo discard", discard: true}
		if done.err = undo.restore(); done.err != nil {
			done.undo = undo
			return done
		}
		var staged []string
		for _, file := range undo.files {
			if file.staged {
				staged = append(staged, file.path)
			}
		}
		if len(staged) > 0 {
			rr := &runRecorder{inner: r}
			_, done.err = lore.StageAll(rr, staged)
			done.commands = rr.commands
		}
		undo.remove()
		return done
	}
}

// startDiscard runs a discard of paths that can be undone with z.
func (m *Model) startDiscard(name string, paths []string, discard tea.Cmd) tea.Cmd {
	// Two of these at once could copy or restore each other's half-done files.
	if m.discarding > 0 {
		m.err = errors.New("Another discard is still running")
		return nil
	}
	staged := map[string]bool{}
	for _, change := range m.status.Staged {
		staged[change.Path] = true
	}
	m.discarding++
	return m.activityCmd(name, undoableDiscard(m.repoRoot, paths, staged, discard))
}

func (m *Model) undoLastDiscard() tea.Cmd {
	if m.discarding > 0 {
		return nil
	}
	if len(m.undos) == 0 {
		m.err = errors.New("Nothing to undo")
		return nil
	}
	undo := m.undos[len(m.undos)-1]
	m.undos = m.undos[: len(m.undos)-1 : len(m.undos)-1]
	m.discarding++
	return m.activityCmd("Undoing discard", undoDiscardCmd(m.runner, undo))
}

// QuitMsg asks loretui to quit once a running discard or undo is finished.
type QuitMsg struct{}

// quit lets a running discard or undo finish first, because stopping halfway
// would leave files neither discarded nor restored. Asking twice quits at once.
func (m *Model) quit() tea.Cmd {
	if m.discarding > 0 && !m.quitting {
		m.quitting = true
		m.err = errors.New("Finishing the discard before quitting, press again to quit now")
		return nil
	}
	return tea.Quit
}

// Cleanup deletes the copies kept for undo, except those the user was told about.
// One still being written by an interrupted discard is left behind on purpose.
func (m Model) Cleanup() {
	for _, undo := range m.undos {
		if !undo.keep {
			undo.remove()
		}
	}
}
