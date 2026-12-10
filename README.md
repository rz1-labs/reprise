# reprise

reprise saves your computer's setup and brings it back on a fresh install of the same OS.
It works on Windows, macOS and Linux.

```text
reprise capture        # on your current machine
reprise restore        # on the fresh install
```

Both use the snapshot folders in your [config file](#config-file), like a USB drive and a OneDrive folder.

A snapshot holds:

- **Apps** you installed, as listed by winget, Homebrew, the Mac App Store (`mas`), apt, dnf, pacman or Flatpak
- **System settings** from a known, safe list, like dark mode, Dock and taskbar layout, and key repeat
- **Dotfiles and app configs**, like `.gitconfig`, `.ssh`, shell profiles and VS Code settings
- **Personal files** in Desktop, Documents, Pictures, Music, Videos and Downloads

Everything is encrypted with one passphrase, using [restic](https://restic.net).
reprise downloads restic automatically the first time, checks the download's fingerprint, and copies it next to the reprise program. So a USB drive with reprise on it can restore without internet.

## Build and run

You need [Go](https://go.dev/dl/) 1.22 or newer.

```text
go build -o reprise.exe .      # on macOS or Linux: go build -o reprise .
./reprise.exe capture
```

Or run without building: `go run . capture`.
Before the first run, set `snapshot_folders` in your [config file](#config-file).

## Commands

| Command | What it does |
| --- | --- |
| `reprise capture [--machine <name>]` | Save a snapshot to every folder in `snapshot_folders`. |
| `reprise restore [--machine <name>] [--snapshot <id or date>] [--dry-run]` | Rebuild a snapshot on this machine. `--dry-run` shows what would change first. |
| `reprise list` | Show the machines and snapshots stored. |
| `reprise show [--snapshot <id or date>]` | Show what a snapshot contains. |
| `reprise prune --keep-last <n>` | Delete all but the newest n snapshots. |

`restore`, `list`, `show` and `prune` read from the first of the config file's `snapshot_folders` that has snapshots in it.
To use another folder just this once, add `--to <folder>` to `capture` (give it twice for two folders), or `--from <folder>` to the others.
`capture` and `restore` also take `--skip-apps`, `--skip-settings`, `--skip-dotfiles` and `--skip-personal`.
Set `REPRISE_PASSWORD` to give the passphrase without being asked, for example in a script.

## Config file

Create `~/.reprise/reprise.config.yaml` to set your own paths, and to save more, or less.
reprise also looks for `reprise.config.yaml` next to the reprise program, which helps on a fresh install with reprise on a USB drive.

```yaml
snapshot_folders:          # used when you leave out --to or --from
  - E:\reprise
  - ~/OneDrive/reprise
extra_paths:
  - ~/Projects/notes
skip_paths:
  - ~/Downloads
skip_apps:
  - winget: Some.App
```

With `snapshot_folders` set, `reprise capture` and `reprise restore` need no folder at all.
See [docs/reprise.config.example.yaml](docs/reprise.config.example.yaml) for what each line does.

## Simple copy, without encryption

`reprise-copy` is a second, simpler program in this repo. It doesn't use restic: it copies a list of files and folders into a backup folder as plain files you can open, and copies them back.

```text
go build -o reprise-copy.exe ./cmd/reprise-copy
./reprise-copy.exe backup  --list my-paths.txt --to E:\backup
./reprise-copy.exe restore --list my-paths.txt --from E:\backup
```

The list is a `.txt` file with one full path per line, or a `.yaml` file with `paths:`, an optional `destination:`, and an optional `exclude:` list of names to leave out wherever they appear, such as `node_modules` or `*.tmp` (see [docs/reprise-copy.example.txt](docs/reprise-copy.example.txt), [docs/reprise-copy.example.yaml](docs/reprise-copy.example.yaml), and the fuller [docs/reprise-copy-paths.example.yaml](docs/reprise-copy-paths.example.yaml)).
Each path keeps its full location inside the backup, so `C:\Users\you\Documents` is saved as `E:\backup\C\Users\you\Documents`.
Running `backup` again copies only files that changed. Both commands take `--dry-run`, and `restore` asks before overwriting unless you add `--yes`.
Nothing is encrypted, so keep the backup folder somewhere private.
See [the reprise-copy guide](docs/guides/reprise-copy.md) for a full walkthrough.

## Guides

- [Reinstall Windows and get your setup back](docs/guides/windows-fresh-install.md)
- [Back up your files with reprise-copy](docs/guides/reprise-copy.md)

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
| `cmd/reprise-copy`, `internal/simplecopy` | The simple, unencrypted copy program |

See [docs/spec.md](docs/spec.md) for the full design.
