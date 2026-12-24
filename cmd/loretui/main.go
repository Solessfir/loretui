package main

import (
	"bufio"
	"fmt"
	"image/color"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/solessfir/loretui/internal/config"
	"github.com/solessfir/loretui/internal/lore"
	"github.com/solessfir/loretui/internal/ui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "loretui: "+err.Error())
		os.Exit(1)
	}
}

func run() error {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return fmt.Errorf("resolving config dir: %w", err)
	}
	configDir = filepath.Join(configDir, "loretui")
	cfg, err := config.Load(configDir)
	if err != nil {
		return err
	}

	binPath, err := lore.ResolveBinaryPath(cfg.LorePath, exec.LookPath, fileExists, runtime.GOOS)
	if err != nil {
		return err
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("resolving working directory: %w", err)
	}
	repoRoot, err := lore.FindRepoRoot(cwd)
	if err != nil {
		cloned, cloneErr := promptCloneHere(binPath, cwd)
		if cloneErr != nil {
			return cloneErr
		}
		if !cloned {
			return nil
		}
		repoRoot, err = lore.FindRepoRoot(cwd)
		if err != nil {
			return err
		}
	}

	runner := lore.NewExecRunner(binPath, repoRoot)
	defer runner.Shutdown()
	ui.SetNerdFontIcons(cfg.NerdFontIcons)
	ui.SetTheme(themePalette(cfg.Theme))
	model := ui.NewModel(runner, filepath.Base(repoRoot), repoRoot)
	model.SetConfigPath(config.Path(configDir))

	program := tea.NewProgram(model)
	// Closing the terminal window sends SIGHUP, which would kill the process
	// halfway through a discard and before its undo copies are deleted.
	hangup := make(chan os.Signal, 1)
	signal.Notify(hangup, syscall.SIGHUP)
	go func() {
		<-hangup
		program.Send(ui.QuitMsg{})
	}()
	final, err := program.Run()
	if model, ok := final.(ui.Model); ok {
		model.Cleanup()
	}
	return err
}

// themePalette applies configured colors over the default palette.
func themePalette(t config.Theme) ui.Palette {
	p := ui.DefaultPalette()
	for _, field := range []struct {
		value  string
		target *color.Color
	}{
		{t.Accent, &p.Accent}, {t.Border, &p.Border}, {t.CursorBg, &p.CursorBg},
		{t.Staged, &p.Staged}, {t.Unstaged, &p.Unstaged}, {t.Add, &p.Add},
		{t.Delete, &p.Delete}, {t.Edit, &p.Edit}, {t.Info, &p.Info},
	} {
		if field.value != "" {
			*field.target = lipgloss.Color(field.value)
		}
	}
	return p
}

// promptCloneHere asks for a repository URL and clones it into dir when the
// working directory isn't a lore repository - lazygit's own "not a git
// repository, create one?" prompt, except lore repos are server-registered
// (see lore repository create), so cloning an existing one is the closer
// equivalent to a bare local init. Leaving the prompt empty (or EOF on stdin)
// reports false so loretui exits cleanly; a clone that fails (bad URL, no
// auth, ...) returns an error. Neither case starts the TUI.
func promptCloneHere(binPath, dir string) (bool, error) {
	fmt.Fprint(os.Stderr, "Not a lore repository. Please provide repository URL or Enter to exit: ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	url := strings.TrimSpace(line)
	if url == "" {
		return false, nil
	}

	cmd := exec.Command(binPath, "clone", url, dir)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		return false, fmt.Errorf("cloning %q: %w", url, err)
	}
	return true, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
