package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/solessfir/loretui/internal/lore"
)

type runnerFunc func(args ...string) (lore.Result, error)

func (f runnerFunc) Run(args ...string) (lore.Result, error) { return f(args...) }

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// discardFixture is a working copy with an edited, a new and a deleted file,
// and a runner that discards them the way lore does.
func discardFixture(t *testing.T) (Model, *[]string) {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, "edited"), "my edit")
	write(t, filepath.Join(root, "new"), "my file")
	calls := &[]string{}
	m := NewModel(runnerFunc(func(args ...string) (lore.Result, error) {
		command := strings.Join(args, " ")
		*calls = append(*calls, command)
		if strings.Contains(command, "reset --purge") {
			write(t, filepath.Join(root, "edited"), "original")
			write(t, filepath.Join(root, "deleted"), "original")
			os.Remove(filepath.Join(root, "new"))
		}
		return lore.Result{Stdout: `{"tagName":"complete","data":{"status":0,"error":{"errorCode":0,"message":"","traceLocations":[]}}}`}, nil
	}), "repo", root)
	m.status = lore.Status{
		Staged:   []lore.FileChange{{Status: 'M', Path: "edited"}},
		Unstaged: []lore.FileChange{{Status: 'A', Path: "new"}, {Status: 'D', Path: "deleted"}},
	}
	return m, calls
}

func runDiscard(t *testing.T, m Model) Model {
	t.Helper()
	paths := []string{"edited", "new", "deleted"}
	cmd := (&m).startDiscard("Discarding", paths, discardAllCmd(m.runner, m.repoRoot, paths))
	updated, _ := m.Update(commandResult(cmd))
	return updated.(Model)
}

func TestUndoDiscardRestoresFilesAndStaging(t *testing.T) {
	m, calls := discardFixture(t)
	m = runDiscard(t, m)
	if len(m.undos) != 1 || m.discarding != 0 {
		t.Fatalf("undos = %d, discarding = %d", len(m.undos), m.discarding)
	}
	dir := m.undos[0].dir
	*calls = nil
	updated, _ := m.Update(commandResult((&m).undoLastDiscard()))
	m = updated.(Model)
	for name, want := range map[string]string{"edited": "my edit", "new": "my file"} {
		if got, err := os.ReadFile(filepath.Join(m.repoRoot, name)); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
	if localFileExists(filepath.Join(m.repoRoot, "deleted")) {
		t.Error("undo did not repeat the deletion")
	}
	staged := false
	for _, call := range *calls {
		staged = staged || strings.HasSuffix(call, "stage -- edited")
	}
	if !staged {
		t.Errorf("undo did not stage the staged file again: %q", *calls)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) || len(m.undos) != 0 {
		t.Errorf("finished undo left its copies behind: %v", err)
	}
}

func TestUndoDiscardKeepsLaterEdits(t *testing.T) {
	m, _ := discardFixture(t)
	m = runDiscard(t, m)
	write(t, filepath.Join(m.repoRoot, "edited"), "newer work")
	updated, _ := m.Update(commandResult((&m).undoLastDiscard()))
	m = updated.(Model)
	if got, _ := os.ReadFile(filepath.Join(m.repoRoot, "edited")); string(got) != "newer work" {
		t.Fatalf("undo overwrote a later edit with %q", got)
	}
	if localFileExists(filepath.Join(m.repoRoot, "new")) || len(m.undos) != 1 {
		t.Fatal("refused undo changed files or lost its copies")
	}
	m.Cleanup()
	if got, err := os.ReadFile(filepath.Join(m.undos[0].dir, "edited")); err != nil || string(got) != "my edit" {
		t.Fatalf("quitting deleted the copy the error pointed to: %q, %v", got, err)
	}
}

func TestCleanupDeletesUndoCopies(t *testing.T) {
	m, _ := discardFixture(t)
	m = runDiscard(t, m)
	m.Cleanup()
	if _, err := os.Stat(m.undos[0].dir); !os.IsNotExist(err) {
		t.Fatalf("Cleanup left the copies behind: %v", err)
	}
}

func TestDiscardsDoNotOverlap(t *testing.T) {
	m, _ := discardFixture(t)
	paths := []string{"edited"}
	discard := discardAllCmd(m.runner, m.repoRoot, paths)
	if (&m).startDiscard("Discarding", paths, discard) == nil {
		t.Fatal("first discard did not start")
	}
	if (&m).startDiscard("Discarding", paths, discard) != nil || (&m).undoLastDiscard() != nil || m.discarding != 1 {
		t.Fatal("a second discard or undo started while one was running")
	}
}

func TestQuitWaitsForDiscard(t *testing.T) {
	m, _ := discardFixture(t)
	paths := []string{"edited"}
	done := commandResult((&m).startDiscard("Discarding", paths, discardAllCmd(m.runner, m.repoRoot, paths)))
	if cmd := (&m).quit(); cmd != nil {
		t.Fatal("quit did not wait for the discard")
	}
	_, cmd := m.Update(done)
	if cmd == nil {
		t.Fatal("finished discard did not quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("finished discard did not quit")
	}
}

func TestFailedUndoKeepsCopiesAndSaysWhere(t *testing.T) {
	m, _ := discardFixture(t)
	m = runDiscard(t, m)
	undo := m.undos[0]
	// A non-empty folder where the deleted file was cannot be removed again.
	path := filepath.Join(m.repoRoot, "deleted")
	os.Remove(path)
	os.MkdirAll(filepath.Join(path, "child"), 0o755)
	state, err := stateOf(path)
	if err != nil {
		t.Fatal(err)
	}
	undo.files[2].after = state
	err = undo.restore()
	if err == nil || !strings.Contains(err.Error(), undo.dir) || !undo.keep {
		t.Fatalf("err = %v, keep = %v", err, undo.keep)
	}
}
