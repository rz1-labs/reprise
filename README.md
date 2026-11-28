# reprise

reprise saves your computer's setup and brings it back on a fresh install of the same OS.
It works on Windows, macOS and Linux.

```text
reprise capture --to E:\reprise          # on your current machine
reprise restore --from E:\reprise        # on the fresh install
```

A snapshot holds:

- **Apps** you installed, as listed by winget, Homebrew, the Mac App Store (`mas`), apt, dnf, pacman or Flatpak
- **System settings** from a known, safe list, like dark mode, Dock and taskbar layout, and key repeat
- **Dotfiles and app configs**, like `.gitconfig`, `.ssh`, shell profiles and VS Code settings
- **Personal files** in Desktop, Documents, Pictures, Music, Videos and Downloads

Everything is encrypted with one passphrase, using [restic](https://restic.net).
reprise downloads restic automatically the first time, and checks the download's fingerprint.

## Build and run

You need [Go](https://go.dev/dl/) 1.22 or newer.

```text
go build -o reprise.exe .      # on macOS or Linux: go build -o reprise .
./reprise.exe capture --to test-snapshots
```

Or run without building: `go run . capture --to test-snapshots`.

## Commands

| Command | What it does |
| --- | --- |
| `reprise capture [--to <folder>] [--to <folder>] [--machine <name>]` | Save a snapshot. Give `--to` twice to save to a USB drive and a cloud folder at once. Without `--to`, uses `snapshot_folders` from the config file. |
| `reprise restore --from <folder> [--machine <name>] [--snapshot <id or date>] [--dry-run]` | Rebuild a snapshot on this machine. `--dry-run` shows what would change first. |
| `reprise list --from <folder>` | Show the machines and snapshots in a folder. |
| `reprise show --from <folder> [--snapshot <id or date>]` | Show what a snapshot contains. |
| `reprise prune --from <folder> --keep-last <n>` | Delete all but the newest n snapshots. |

Without `--from`, `restore`, `list`, `show` and `prune` use the first of the config file's `snapshot_folders` that has snapshots in it.
`capture` and `restore` also take `--skip-apps`, `--skip-settings`, `--skip-dotfiles` and `--skip-personal`.
Set `REPRISE_PASSWORD` to give the passphrase without being asked, for example in a script.

## Config file

Create `~/.reprise/reprise.config.yaml` to set your own paths, and to save more, or less.
reprise also looks for `reprise.config.yaml` next to the reprise program, which helps on a fresh install with reprise on a USB drive.

```yaml
snapshot_folders:          # used when you leave out --to or --from
  - E:\reprise
  - ~/OneDrive/reprise
restic: E:\tools\restic.exe  # optional: a restic to use instead of downloading one
extra_paths:
  - ~/Projects/notes
skip_paths:
  - ~/Downloads
skip_apps:
  - winget: Some.App
```

With `snapshot_folders` set, `reprise capture` and `reprise restore` need no folder at all.
See [docs/reprise.config.example.yaml](docs/reprise.config.example.yaml) for what each line does.

## Guides

- [Reinstall Windows and get your setup back](docs/guides/windows-fresh-install.md)

## Tests

```text
go test ./...
```

The tests include a real capture and restore into temporary folders, so the first run downloads restic.

## How the code is laid out

| Path | What's there |
| --- | --- |
| `main.go` | Reads the command and runs it |
| `capture.go`, `restore.go`, `manage.go` | The commands |
| `common.go` | Helpers the commands share, like picking a machine or snapshot |
| `internal/manifest` | The `reprise.yaml` manifest saved in every snapshot |
| `internal/apps` | One file per installer: winget, Homebrew and mas, and the Linux ones |
| `settings` | The known settings lists (`*.yaml`) and the code that reads and writes them |
| `internal/files` | Which dotfiles and folders to save, and how restored files are put back |
| `internal/restic` | Downloads restic and runs it |
| `internal/config` | Reads `reprise.config.yaml` |
| `internal/run`, `internal/prompt`, `internal/diskfree` | Running programs, asking questions, checking free space |

See [docs/spec.md](docs/spec.md) for the full design.
