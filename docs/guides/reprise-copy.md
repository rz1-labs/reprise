# Guide: back up your files with reprise-copy

`reprise-copy` copies a list of files and folders into a backup folder as plain files, and copies them back when you need them. It's the simple sibling of `reprise`: there's no restic, no encryption and no snapshots, so you can open the backup folder in Explorer and see your files as they are.

Use it when you want a quick, readable copy of your files on a USB drive or a second disk. Use `reprise` itself when you also want your apps and settings, or an encrypted backup.

> **Nothing is encrypted.** Anyone who can open the backup folder can read every file in it. Keep it on a drive you trust, and leave out files that hold keys or login tokens (see [What to leave out](#what-to-leave-out)).

Run the commands in **PowerShell**, not Git Bash. Git Bash removes the backslashes from Windows paths like `E:\backup`.

## 1. Build it

You need [Go](https://go.dev/dl/) to build it. From the repository folder:

```powershell
go build -o reprise-copy.exe ./cmd/reprise-copy
.\reprise-copy.exe help
```

`reprise-copy.exe` is a single file. Copy it anywhere, such as onto the backup drive itself, and it runs without Go.

## 2. Write your list

The list says what to copy. It can be a `.txt` file or a `.yaml` file.

### A .txt list

One full path per line. Lines starting with `#` are comments.

```text
# reprise-copy.txt
~/Documents
~/Pictures
~/.gitconfig
D:\Projects
```

A `.txt` list holds paths only, so you give the backup folder on the command line with `--to` and `--from`.

### A .yaml list

A YAML list can also say where the backup folder is and what to leave out:

```yaml
# reprise-copy.yaml
destination: E:\Backups\my-pc

paths:
  - ~/Documents
  - ~/Pictures
  - ~/.gitconfig
  - D:\Projects

exclude:
  - node_modules
  - "*.tmp"
```

| Key | What it does |
| --- | --- |
| `destination` | The backup folder. Optional: `--to` and `--from` on the command line win over it. |
| `paths` | The files and folders to copy. Required. |
| `exclude` | Names of files and folders to leave out wherever they turn up inside `paths`. Optional. |

To start from something real, copy one of the examples:

- [docs/reprise-copy.example.yaml](../reprise-copy.example.yaml): the shortest useful list.
- [docs/reprise-copy-paths.example.yaml](../reprise-copy-paths.example.yaml): a fuller list for a Windows developer PC, with dotfiles and app settings.

### Writing paths

- Every path must be a **full path**: `C:\Users\you\Documents`, not `Documents`.
- `~` means your home folder, so `~/Documents` is `C:\Users\you\Documents`.
- Variables work too: `%USERPROFILE%\Documents` or `$HOME/Documents`.
- In YAML you can write Windows paths as they are. If you put one in quotes, use single quotes (`'C:\Users\you'`), because double quotes treat `\` as an escape.
- A path that doesn't exist on this machine isn't an error. It's reported as "Not found, skipped" and the rest carry on, so one list can serve several machines.

### Writing exclude

- Each entry is just a **name**, not a path: `node_modules`, not `~/Projects/app/node_modules`.
- `*` and `?` work as wildcards: `*.tmp`, `~$*`. In YAML, put an entry that starts with `*` in quotes.
- A matching folder is skipped with everything in it.
- On Windows, matching ignores case, like Windows itself.
- A path you name under `paths` is always copied, even if its name matches. If you listed it, you meant it.

### What to leave out

Because the backup isn't encrypted, think twice before listing:

- `~/.ssh` (your SSH keys)
- `~/.npmrc`, `~/.azure`, `~/.aws` (tokens and keys)
- `~/AppData/Roaming/GitHub CLI/hosts.yml` (your GitHub login)
- App login files such as `~/.claude/.credentials.json`

Folders that can be rebuilt, like `node_modules`, `.venv` or `target`, are good candidates for `exclude`: they're large and you can recreate them.

## 3. Choose where the list lives

You can always point at a list with `--list`:

```powershell
.\reprise-copy.exe backup --list D:\lists\my-paths.yaml
```

If you leave out `--list`, reprise-copy looks for a file named `reprise-copy.yaml`, `reprise-copy.yml` or `reprise-copy.txt`, first in the folder you're in, then in the folder `reprise-copy.exe` is in. So the easiest setup is to keep both side by side on the backup drive:

```text
E:\
  reprise-copy.exe
  reprise-copy.yaml     <- with destination: E:\Backups\my-pc
  Backups\
```

Then a backup is just:

```powershell
E:\reprise-copy.exe backup
```

## 4. Back up

Always try a dry run first. It lists every file that would be copied, and copies nothing:

```powershell
.\reprise-copy.exe backup --list reprise-copy.yaml --dry-run
```

If that looks right, run it for real:

```powershell
.\reprise-copy.exe backup --list reprise-copy.yaml
```

With a `.txt` list, or to override the destination, add `--to`:

```powershell
.\reprise-copy.exe backup --list reprise-copy.txt --to E:\Backups\my-pc
```

At the end you'll see a summary like this:

```text
Copied 1240 files, 0 already up to date.
Left out 37 files and folders matching exclude.
Not found, skipped: C:\Users\you\.wslconfig
```

### Where your files end up

Each path keeps its full location inside the backup folder, with the drive letter as a folder:

| On your PC | In the backup |
| --- | --- |
| `C:\Users\you\Documents` | `E:\Backups\my-pc\C\Users\you\Documents` |
| `D:\Projects` | `E:\Backups\my-pc\D\Projects` |

That way two folders with the same name never clash, and `restore` knows exactly where each one goes back to.

### Running it again

Run `backup` as often as you like. Files that haven't changed since the last run (same size and last-changed time) are skipped, so later runs are much faster.

Two things to know:

- **Deleted files stay in the backup.** If you delete a file on your PC, its copy in the backup isn't deleted. To get a clean backup, delete the backup folder and run `backup` again.
- **Shortcuts (symlinks and junctions) aren't copied.** They're reported as failed, because following them could copy far more than you meant. Windows keeps three of these in every `Documents` folder (`My Music`, `My Pictures`, `My Videos`), so a backup of `~/Documents` always lists them under `Failed:` and ends with an error, even though everything else was copied. List `~/Music`, `~/Pictures` and `~/Videos` yourself if you want those folders.

If any file can't be copied, for example because a program has it locked, it's listed as `Failed:` and the rest are still copied. The program then exits with an error, so a script can notice. Close the program and run `backup` again to pick up the rest.

## 5. Restore

`restore` copies every path in the list back from the backup folder to where it came from, overwriting the files there now. Use the same list you backed up with.

Dry run first:

```powershell
.\reprise-copy.exe restore --list reprise-copy.yaml --dry-run
```

Then for real. It asks before overwriting anything:

```powershell
.\reprise-copy.exe restore --list reprise-copy.yaml
```

With a `.txt` list, or a backup in another place, add `--from`:

```powershell
.\reprise-copy.exe restore --list reprise-copy.txt --from E:\Backups\my-pc
```

Add `--yes` to skip the question, for example in a script. Without a terminal to ask in, `restore` refuses to run unless you add `--yes`.

A few things to know:

- Restore only **adds and overwrites** files. Files on your PC that aren't in the backup are left alone.
- Files that are already the same as the backup copy are skipped.
- To restore just one folder, make a small list with only that folder in it.
- To restore on a new PC where your user name is different, the paths in the backup still say the old name. Copy the files across from the backup folder in Explorer instead, or restore on a PC with the same user name.

## Command reference

```text
reprise-copy backup  [--list <file>] [--to <folder>]   [--dry-run]
reprise-copy restore [--list <file>] [--from <folder>] [--dry-run] [--yes]
reprise-copy help
```

| Option | Does |
| --- | --- |
| `--list <file>` | The list of paths, a `.txt` or `.yaml` file. Optional if a `reprise-copy.yaml`/`.yml`/`.txt` is in the current folder or next to the program. |
| `--to <folder>` | `backup` only. The backup folder. Wins over `destination` in the list. |
| `--from <folder>` | `restore` only. The backup folder. Wins over `destination` in the list. |
| `--dry-run` | Show what would be copied, without copying. |
| `--yes` | `restore` only. Don't ask before overwriting files. |

## Troubleshooting

**"isn't a full path"**: a path in the list is relative, like `Documents`. Write it as `~/Documents` or `C:\Users\you\Documents`. This also happens when a variable like `%ONEDRIVE%` isn't set on this machine; use `~/OneDrive` instead.

**"no backup folder"**: add `--to`/`--from`, or `destination:` to a YAML list.

**"no list file found"**: pass `--list`, or put a `reprise-copy.yaml` in the current folder or next to `reprise-copy.exe`.

**"exclude ... should be just a name"**: an `exclude` entry has a `\` or `/` in it. Use only the name, like `node_modules`.

**Paths come out as `E:backup` or similar**: you ran it in Git Bash, which removes backslashes. Use PowerShell, or write paths with forward slashes (`E:/backup`).
