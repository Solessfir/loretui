package ui

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/solessfir/loretui/internal/lore"
)

// maxFolderDiffFiles bounds what selecting a folder reads, since a repository
// of large binary assets can have thousands of changed files.
const maxFolderDiffFiles = 50

// loadFolderDiffCmd shows the combined diff of the changed files in a folder.
func loadFolderDiffCmd(r lore.Runner, paths []string, request mainContentRequest) tea.Cmd {
	return func() tea.Msg {
		shown := paths[:min(len(paths), maxFolderDiffFiles)]
		text, err := lore.DiffPaths(r, shown)
		header := ""
		if hidden := len(paths) - len(shown); hidden > 0 {
			header = diffMetaStyle.Render(fmt.Sprintf("Showing %d of %d changed files", len(shown), len(paths))) + "\n\n"
		}
		return diffMsg{request: request, header: header, text: text, err: err}
	}
}

// changedFilesUnder lists each changed file under dirPath once, staged first.
func (m Model) changedFilesUnder(dirPath string) []string {
	var paths []string
	for _, path := range changedFilePaths(m.status) {
		if dirPrefixMatches(dirPath, path) && !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
		if len(paths) > maxFolderDiffFiles*20 {
			break // enough to say there are many more
		}
	}
	return paths
}

// binaryDetails describes a binary change, which has no diff worth showing.
func binaryDetails(info lore.FileInfo, lock lore.Lock, locked bool) string {
	var rows [][2]string
	switch {
	case info.Added:
		rows = append(rows, [2]string{"Size", formatSize(info.LocalSize)})
	case info.Deleted || info.LocalSize == 0 && info.Size > 0:
		rows = append(rows, [2]string{"Size", formatSize(info.Size) + " (deleted)"})
	default:
		size := formatSize(info.LocalSize)
		if info.LocalSize != info.Size {
			size = formatSize(info.Size) + " → " + size
		}
		rows = append(rows, [2]string{"Size", size})
	}
	if locked && lock.LockedAt > 0 {
		rows = append(rows, [2]string{"Locked since", formatTime(lock.LockedAt)})
	}
	return formatRows(rows)
}

func formatRows(rows [][2]string) string {
	width := 0
	for _, row := range rows {
		width = max(width, len(row[0]))
	}
	var b strings.Builder
	for _, row := range rows {
		if row[1] != "" {
			b.WriteString(fg(infoColor).Render(padRight(row[0], width)) + "  " + singleLineDisplay(row[1]) + "\n")
		}
	}
	return b.String()
}

func formatSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	value, suffix := float64(bytes)/unit, 0
	for value >= unit && suffix < 3 {
		value /= unit
		suffix++
	}
	return fmt.Sprintf("%.1f %ciB", value, "KMGT"[suffix])
}

func formatTime(millis int64) string {
	return time.UnixMilli(millis).Format("02 Jan 2006 15:04")
}

// revisionHeader is the block above a revision's patch, like `git show`.
func revisionHeader(revision lore.Revision) string {
	var b strings.Builder
	b.WriteString(diffMetaStyle.Render(fmt.Sprintf("revision %d  %s", revision.Number, revision.Hash)) + "\n")
	author := authorName(revision.Author)
	b.WriteString("Author: " + fg(authorColor(author)).Render(author) + "\n")
	if revision.Created > 0 {
		b.WriteString("Date:   " + formatTime(revision.Created) + "\n")
	}
	b.WriteString("\n")
	for _, line := range strings.Split(strings.TrimRight(strings.ReplaceAll(revision.Message, "\r", ""), "\n"), "\n") {
		b.WriteString("    " + singleLineDisplay(strings.ReplaceAll(line, "\t", "    ")) + "\n")
	}
	return b.String() + "\n"
}

// loadRevisionPatchCmd fills the main panel with a revision's description and
// patch. The first revision has no parent to diff against, so its files are
// listed instead.
func loadRevisionPatchCmd(r lore.Runner, revision lore.Revision, request mainContentRequest) tea.Cmd {
	return func() tea.Msg {
		header := revisionHeader(revision)
		if !lore.IsZeroHash(revision.Parent) {
			text, err := lore.DiffRevision(r, revision.Parent, revision.Hash)
			return diffMsg{request: request, header: header, text: text, err: err}
		}
		files, err := lore.RevisionFiles(r, revision.Hash)
		if err != nil {
			return diffMsg{request: request, err: err}
		}
		var b strings.Builder
		b.WriteString(header + "Initial revision\n\n")
		for _, file := range files {
			b.WriteString(diffAddStyle.Render(string(file.Status)) + " " + singleLineDisplay(file.Path) + "  " + formatSize(file.Size) + "\n")
		}
		return diffMsg{request: request, text: b.String(), raw: true}
	}
}

// loadStatusInfoCmd describes the server, repository, and working copy for the
// Status panel. Details the server cannot give are left out, so it works offline.
func loadStatusInfoCmd(r lore.Runner, status lore.Status, repoRoot, userID, configPath string, request mainContentRequest) tea.Cmd {
	return func() tea.Msg {
		info, err := lore.GetRepositoryInfo(r)
		section := func(title string, rows ...[2]string) string {
			return diffHeaderStyle.Render(title) + "\n" + formatRows(rows) + "\n"
		}
		connection := "connected"
		if !status.HasRemoteInfo {
			connection = "offline or not signed in"
		}
		created := ""
		if info.Created > 0 {
			created = strings.TrimSpace(formatTime(info.Created) + " " + info.Creator)
		}
		remote := "in sync"
		switch {
		case !status.HasRemoteInfo:
			remote = "unknown"
		case !status.Pushed:
			remote = "not pushed yet"
		case status.AheadCount > 0 || status.BehindCount > 0:
			remote = fmt.Sprintf("%d ahead, %d behind", status.AheadCount, status.BehindCount)
		}
		if userID == lore.AnonymousOwner {
			userID = "anonymous (server has no authentication)"
		}
		text := section("Server",
			[2]string{"Address", info.RemoteURL},
			[2]string{"Status", connection}) +
			section("Repository",
				[2]string{"Name", info.Name},
				[2]string{"Description", info.Description},
				[2]string{"ID", status.Repository},
				[2]string{"Default branch", info.DefaultBranch},
				[2]string{"Created", created}) +
			section("Working copy",
				[2]string{"Path", repoRoot},
				[2]string{"Branch", status.Branch},
				[2]string{"Revision", fmt.Sprintf("%d  %s", status.RevisionNumber, shortHash(status.Revision))},
				[2]string{"Remote", remote},
				[2]string{"User", userID}) +
			section("loretui",
				[2]string{"Lore", lore.Version(r)},
				[2]string{"Config", configPath},
				[2]string{"Issues", "https://github.com/Solessfir/loretui/issues"},
				[2]string{"Help", "press ? for keybindings"})
		if err != nil {
			text += errorStyle.Render(err.Error()) + "\n"
		}
		return diffMsg{request: request, text: text, raw: true}
	}
}

// localFileExists reports whether path can be handed to another program.
func localFileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
