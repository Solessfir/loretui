# loretui

A terminal UI for [Lore](https://github.com/EpicGames/lore), Epic Games' open source version control system, inspired by [lazygit](https://github.com/jesseduffield/lazygit).

![Screenshot](.github/Screenshot.png)

## Requirements

- A Lore installation discoverable automatically or configured through
  `lorePath` in `config.yaml`, see below.
- Go 1.26 or newer when installing with Go or building from source.

## Installation

On Windows, once the package is available in WinGet:

```powershell
winget install --exact --id Solessfir.loretui
```

On Linux, install the latest release with:

```bash
curl -fsSL https://raw.githubusercontent.com/Solessfir/loretui/main/install.sh | sh
```

To choose another directory, run the downloaded script as `sh install.sh /your/bin`.

Or install with Go:

```bash
go install github.com/solessfir/loretui/cmd/loretui@latest
```

Go places the executable in `GOBIN`, or `GOPATH/bin` when `GOBIN` is unset.
Add that directory to your `PATH`.

Download the archive for your OS and architecture from the
[Releases page](https://github.com/Solessfir/loretui/releases), extract
`loretui` (`loretui.exe` on Windows), and place it on your `PATH`.

Or build from source:

```bash
git clone https://github.com/Solessfir/loretui.git
cd loretui
go build -o bin/loretui ./cmd/loretui
```

Run the executable from a Lore working repository, using its full path if
it is not on your `PATH`. When launched outside one, it prompts for a remote
URL and clones into the current directory.

## Configuration

Optional. `loretui` auto-detects the `lore` binary: first on `PATH`, then
the platform's default install location (`C:\Program Files\lore\lore.exe`
on Windows; `/usr/local/bin/lore`, then `/opt/lore/bin/lore`, on Linux and
macOS). Most installs need no configuration at all.

If `lore` lives somewhere else, set `lorePath` in `config.yaml`:

| Platform | Path |
|---|---|
| Linux | `~/.config/loretui/config.yaml` |
| macOS | `~/Library/Application Support/loretui/config.yaml` |
| Windows | `%AppData%\loretui\config.yaml` |

```yaml
lorePath: C:\custom\path\to\lore.exe
```

Relative binary paths resolve from the directory where `loretui` is launched.
On Linux, `$XDG_CONFIG_HOME/loretui` overrides the default config directory.
Existing `config.yml` files remain supported when `config.yaml` is absent.

To show file, folder, and lock icons in the Files panel, enable `nerdFontIcons`. This needs a [Nerd Fonts](https://www.nerdfonts.com/) v3 font in the terminal:

```yaml
nerdFontIcons: true
```

### Theme

Colors come from the terminal palette by default. Override any of them with `"#rrggbb"`, `"#rgb"`, or an ANSI index `"0"`-`"255"`:

```yaml
theme:
  accent: "#96ccff"    # focused border, keys
  border: "#404851"    # unfocused borders
  cursorBg: "#2d4c67"  # selected row
  staged: "2"          # staged files, your locks, pushed revisions
  unstaged: "1"        # unstaged files, unpushed revisions
  add: "2"             # added diff lines
  delete: "1"          # deleted diff lines
  edit: "3"            # other people's locks
  info: "6"            # diff hunks, branch ages
```

A `theme.yaml` in the same directory with the same `theme:` section takes precedence, so a tool such as [matugen](https://github.com/InioX/matugen) can generate it without touching `config.yaml`:

```yaml
theme:
  accent: "{{colors.primary.default.hex}}"
  border: "{{colors.outline_variant.default.hex}}"
  cursorBg: "{{colors.secondary_container.default.hex}}"
  unstaged: "{{colors.error.default.hex}}"
```

The theme is read at startup.

### Lore and editor

Lore handles repository and server configuration. For servers requiring
authentication, sign in with the Lore CLI before launching; `loretui` uses
the existing Lore credentials and environment.

File editing uses `$VISUAL`, then `$EDITOR`. With neither set, Windows uses
Notepad; Linux and macOS use the first installed editor from `vi`, `vim`,
`nvim`, and `nano`. Editor commands may include quoted arguments.

## Layout

The left column holds Status, Files, Branches, and History. Each panel takes the rows its content needs. The main view on the right shows what is selected:

- **Status:** server, repository, and working copy details
- **A file:** its diff, or size and lock details for a binary file
- **A folder:** the combined diff of its first 50 changed files
- **A branch:** its log
- **A revision:** its author, date, message, and patch

`+` and `_` switch between the normal, half-screen, and fullscreen layout. `@` hides the command log.

Status shows `✓` when the branch matches the server, or how many revisions it is ahead and behind. In History, a green hash is pushed and a red one is not. Rows show author initials, and dates and full names once the panel is wide enough.

## Keybindings

Press `?` or `x` for context-sensitive help. Type to search descriptions, or start with `@` to search keys. Arrow keys select a binding and `Enter` executes it. `Esc` clears the search first, then closes help.

### Global

| Key | Action |
|---|---|
| `Tab` / `Shift+Tab` or `l` / `h` | Cycle focused pane |
| `1`-`4` | Jump to Status, Files, Branches, or History |
| `0` / `6` | Jump to the main view / Command Log |
| `+` / `_` | Next / previous screen mode |
| `@` | Show / hide the command log |
| `[` / `]` | Cycle Branches sub-tab (Local / Remotes) |
| `p` / `P` | Pull / push the current branch |
| `z` | Undo the last discard |
| `R` | Refresh |
| `/` | Filter the focused list |
| `v` | Select mode (release mouse capture to copy text; any key restores capture) |
| Mouse click | Focus a pane / select a row |
| Mouse wheel | Scroll the list or diff under the cursor |
| `?` / `x` | Keybindings help |
| `q` / `Ctrl+C` | Quit |

Press `Enter` to apply a list filter and `Esc` to clear it. In confirmation dialogs, `Enter` or `y` confirms; `Esc` or `n` cancels.

### Files pane

| Key | Action |
|---|---|
| `↑↓` / `j` / `k` | Move selection |
| `Space` | Stage / unstage the selected file, or a whole folder recursively |
| `a` | Stage / unstage everything |
| `Enter` | Expand/collapse a folder, or view the selected file's diff |
| `c` | Commit staged changes; if none are staged, confirm staging all changes first |
| `e` | Edit the file in `$VISUAL`/`$EDITOR` |
| `o` | Open the file with its default application |
| `d` | Discard menu (`x` discard all, `u` discard unstaged - folders with a mix of staged/unstaged files only) |
| `D` | Confirm discarding changes in the files listed when the prompt opens |
| `L` | Lock / unlock a file; another owner's lock requires force-unlock confirmation |

A lock is green when it is yours, and yellow with the owner's name when it is someone else's. On a server without authentication every lock counts as yours, because Lore does not record who holds it.

Use arrow keys or `j` / `k` in the discard menu, `Enter` / `Space` to execute, and `Esc` to cancel. The `x` and `u` shortcuts execute their options directly.

Folder discard affects the files listed when confirmation opens. Discarding unstaged changes preserves files staged afterward.

The commit window has a summary and an optional description. `Tab` switches between them. `Enter` in the summary or `Ctrl+S` commits.

Discarded files are copied to the user cache directory first, so `z` can restore them until you quit. Undo refuses to overwrite files that changed after the discard. If it cannot finish, it shows where the copies are and keeps them. Discards larger than 4 GiB are not kept.

### Branches pane

| Key | Action |
|---|---|
| `Space` | Checkout the selected branch |
| `n` | Create a new branch |
| `g` | Reset the current branch to the selected branch |
| `M` | Merge the selected branch into the current branch |

Reset (`g`) changes the branch's latest revision without changing working files.

### History pane

| Key | Action |
|---|---|
| `Space` | Checkout the selected revision |
| `d` | Revert the selected revision by creating a new revision |
| `g` | Reset the current branch to the selected revision |

Clean merges and reverts commit automatically. Use the Lore CLI to resolve
or abort conflicts; the TUI reports them as errors.

## Development

```bash
go test ./...
go vet ./...
```

To exercise the real CLI and a disposable local server, set absolute paths
to matching Epic Lore binaries:

```bash
LORE_TEST_BINARY=/path/to/lore LORE_TEST_SERVER=/path/to/loreserver go test ./internal/lore -run TestNativeWorkflow -v
```

The native test creates its own repository, server storage, and configuration,
and removes them afterward. It is skipped when the binary paths are unset.

## License

Licensed under the [MIT License](LICENSE).
