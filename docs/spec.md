# reprise: snapshot spec (v0.1, draft)

This spec describes what `reprise` saves, how it stores it, and how it puts it back.
It covers the MVP only: Windows, macOS and Linux, restoring onto a fresh install of the **same** OS.

## 1. The two commands

```text
reprise capture [--machine <name>]
reprise restore [--machine <name>] [--snapshot <id or date>] [--dry-run]
```

Both use the snapshot folders set in the config file (section 6). `--to <folder>` on `capture`, or `--from <folder>` on the other commands, uses another folder just this once.

- `capture` looks at this machine and saves a snapshot into one or more folders.
- `restore` reads a snapshot and rebuilds the setup on this machine.
- `--dry-run` prints every change `restore` would make, and changes nothing.
- `--machine` names the machine. On `capture` it defaults to the computer's name. On `restore` it picks whose snapshots to use, because a fresh install usually has a different, random name (like `DESKTOP-7F3K2LQ`). If it's left out and no snapshots match this computer's name, `restore` offers the machines it finds: it asks you to confirm when there's one, and to pick from a list when there are several. Section 2 has a worked example.
- `--snapshot` restores an older snapshot instead of the newest, by its ID or date (for example `--snapshot 2026-11-01`).

A few helper commands make life easier, but are not required for the MVP:

```text
reprise list                      # show the snapshots stored
reprise show                      # show what one snapshot contains
reprise prune --keep-last <n>     # delete all but the newest n snapshots
```

## 2. Where snapshots live

Snapshots can go to a **USB drive**, a **cloud folder**, or **both** at once.

- A cloud folder is any folder your cloud app already syncs, such as Google Drive, OneDrive, Dropbox or iCloud Drive.
  reprise just writes files there and lets the cloud app upload them. It never talks to cloud services directly in the MVP.
- Listing two folders in `snapshot_folders` writes the same snapshot to both places, for example:

  ```yaml
  snapshot_folders:
    - E:\reprise
    - G:\My Drive\reprise
  ```

Inside each folder, reprise keeps one area per machine:

```text
<folder>/
  machines/
    <machine-name>/        # e.g. rizwan-laptop
      repo/                # an encrypted restic repository
```

### Example: restoring after a reinstall

1. **On your current laptop, you capture:**

   ```text
   reprise capture
   ```

   Your config's `snapshot_folders` is `E:\reprise`. No `--machine` was given, so reprise uses the computer's name, say `rizwan-laptop`.
   The snapshot goes into `E:\reprise\machines\rizwan-laptop\`.

2. **You wipe the laptop and reinstall Windows.** The fresh install gets a random name like `DESKTOP-7F3K2LQ`.

3. **On the fresh install, you restore:**

   ```text
   reprise restore
   ```

   reprise finds no snapshots for `DESKTOP-7F3K2LQ`, so it looks at what's in the folder:
   - **One machine there:** it offers `rizwan-laptop` and asks you to confirm.
   - **Several machines there** (say you also back up a desktop PC): it shows a list and you pick one.

   To skip the question, name the machine yourself:

   ```text
   reprise restore --machine rizwan-laptop
   ```

You can also choose a friendlier name when capturing, like `--machine work-laptop`, so it's easy to recognise later.

### Keeping old snapshots

- Snapshots are **kept until you remove them**. reprise never deletes a snapshot on its own.
- **Every snapshot is complete on its own.** Any one of them restores your full setup as it was then, without needing the others.
- Even so, old snapshots take little space. restic splits files into pieces, and a new snapshot reuses pieces already saved instead of storing them again.
- Files you delete from your computer still take space inside older snapshots. To free it, run `reprise prune --keep-last 10` (or any number).
- `capture` warns you when the target folder is running low on space, which matters most for cloud folders with a quota.
- Automatic cleanup rules, like "keep one per month", come after the MVP.

## 3. Encryption

Everything in a snapshot is encrypted with **one passphrase** you choose on first capture.
reprise uses restic's encryption for this, so no file is ever stored in plain text, including SSH keys and tokens.

- If you lose the passphrase, the snapshot cannot be opened. reprise says this clearly on first run.
- The passphrase is never saved to disk by reprise. It can be typed in, or read from the `REPRISE_PASSWORD` environment variable.
- reprise uses a restic already on your computer if there is one. Otherwise it downloads a pinned restic version from GitHub the first time, checks it against the SHA-256 fingerprint built into reprise, and keeps it in your user cache folder. So a fresh install still only needs the reprise program itself.
- reprise first looks for restic next to the reprise program, and copies restic there when it's missing and the folder is writable. A USB drive with reprise on it therefore also carries restic, for a restore without internet. `REPRISE_RESTIC` overrides all of this.

## 4. What a snapshot contains

Every snapshot has a **manifest** (`reprise.yaml`) plus the saved files. The manifest is a readable list of everything captured.

### 4.1 Apps

reprise asks each OS's own installer what you installed, and saves the list. It does not save the app files themselves.

| OS | Sources read during capture |
| --- | --- |
| Windows | winget (`winget export`) |
| macOS | Homebrew formulae and casks (`brew bundle dump`), Mac App Store apps through `mas` if installed |
| Linux | the distro's installer: apt (`apt-mark showmanual`), dnf (`dnf repoquery --userinstalled`) or pacman (`pacman -Qqe`), plus Flatpak (`flatpak list --app`) |

Apps that no installer knows about (for example a `.exe` you downloaded) are listed as **manual installs**.
`restore` prints them as a to-do list at the end instead of guessing.

### 4.2 System settings

The MVP only saves settings on a **known list**, so restoring never breaks the OS. Examples:

| OS | How settings are read | First settings on the list |
| --- | --- | --- |
| Windows | registry keys under `HKEY_CURRENT_USER` | dark mode, taskbar alignment, file extensions shown, mouse speed |
| macOS | `defaults` domains | dark mode, Dock size and position, key repeat, Finder shows hidden files |
| Linux (GNOME) | `dconf` | dark mode, keyboard shortcuts, favourite apps in the dock |

The OS doesn't provide this list. reprise maintains it, and only includes settings that are safe to copy between machines.
Each entry pairs a friendly name with where each OS stores it, for example:

```yaml
# settings/windows.yaml
- name: dark_mode
  description: Use dark mode for apps
  registry:
    key: HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize
    value: AppsUseLightTheme
```

The list lives in separate files, one per OS (`settings/windows.yaml`, `settings/macos.yaml`, `settings/linux-gnome.yaml`), so anyone can add a setting without writing Go.
These files are built into the reprise program itself, so users still download a single file. KDE and other Linux desktops come after the MVP.

### 4.3 Dotfiles and app configs

"Dotfiles" are the small, often hidden files where apps keep settings, like `~/.gitconfig` or VS Code's `settings.json`.

- reprise ships with a known list of common ones (git, shells, SSH config and keys, VS Code, terminal apps).
- You can add your own paths in `reprise.config.yaml` (section 6).
- Caches and very large folders are skipped by default.

### 4.4 Personal files

Your user folders: **Desktop, Documents, Pictures, Music, Videos** and **Downloads** (Downloads can be turned off).
restic stores them in the encrypted repo, and only saves what changed since the last snapshot, so later captures are fast.

## 5. The manifest (`reprise.yaml`)

This is an example of what `capture` writes. It is shown to the user with `reprise show`.

```yaml
reprise: 1                    # format version
machine: rizwan-laptop
os: windows                   # windows | macos | linux
os_version: "11 23H2"
captured_at: 2026-11-28T01:00:00+05:30

apps:
  - source: winget
    id: Git.Git
  - source: winget
    id: Microsoft.VisualStudioCode
manual_installs:
  - name: Some Downloaded App

settings:
  - key: windows.dark_mode
    value: true

dotfiles:
  - path: ~/.gitconfig
  - path: ~/AppData/Roaming/Code/User/settings.json

personal_files:
  - ~/Documents
  - ~/Pictures
```

## 6. User config (`reprise.config.yaml`)

An optional file where you set your own paths and tell reprise what to add or skip. reprise reads the first of these it finds:

1. `~/.reprise/reprise.config.yaml`. This one is saved inside every snapshot, so it comes back on restore too.
2. `reprise.config.yaml` next to the reprise program, for example on a USB drive. On a fresh install the home folder has no config yet, so this is the one used.

Paths can start with `~` or use variables like `%USERPROFILE%` or `$HOME`.

- `snapshot_folders`: used when `--to` or `--from` is left out. `capture` saves to all of them, skipping a drive letter that isn't connected. The other commands use the first that has snapshots in it.

```yaml
snapshot_folders:
  - E:\reprise
  - ~/OneDrive/reprise
extra_paths:
  - ~/Projects/notes
skip_paths:
  - ~/Downloads
skip_apps:
  - winget: Some.App
```

## 7. How `restore` works

`restore` runs these steps in order, and each step can be skipped with a flag:

1. **Pick the snapshot:** the newest one for the chosen machine, unless `--snapshot` says otherwise. Then **check** it was taken on the same OS. If not, stop with a clear message.
2. **Get the installer ready.** Install Homebrew on macOS if missing. winget comes with Windows 11, and Linux already has its installer.
3. **Install apps** from the list, one at a time, with progress shown as it goes (for example `[12/48] Installing Git...`). Apps already installed are skipped. This is slower than installing in one batch, but it's always clear which app failed.
4. **Restore dotfiles, configs and personal files.** The snapshot is unpacked into a temporary folder inside your home folder (`~/.reprise/restore-...`), then each file is moved into place. If a file already exists and differs, the old one is kept as `<name>.reprise-backup` first. Identical files are left alone.
5. **Apply settings** from the known list, only where the current value differs.
6. **Print a summary:** what was done, what failed, and the manual-install to-do list.

The flags `--skip-apps`, `--skip-settings`, `--skip-dotfiles` and `--skip-personal` leave out a step, on both `capture` and `restore`.
`--yes` answers "yes" to confirmation questions, for scripts.

Rules for every step:

- **Safe to run twice.** A second run only does what is still missing.
- **Keeps going on errors.** One app failing does not stop the rest. Failures are listed in the summary.
- **Asks for admin rights only when needed**, such as installing apps.

## 8. What reprise can't bring back

reprise is honest about these, and lists them in the summary:

- **Licenses and sign-ins.** Paid app activations, Microsoft or Apple accounts, and browser logins need you to sign in again.
- **Passwords stored by the OS**, like Windows Credential Manager or macOS Keychain. Use a password manager for these.
- **Drivers and hardware settings**, like printers or graphics card settings.
- **Apps installed without an installer**, beyond listing them as manual installs.
- **Settings outside the known list.**

## 9. Out of scope for the MVP

- Restoring onto a different OS (Windows snapshot onto a Mac).
- Talking to cloud services directly (reprise only writes to synced folders).
- A graphical app. The MVP is a command-line tool.
- Scheduled, automatic captures.

## 10. Open questions

None right now.

## Where things are in the code

See the "How the code is laid out" table in the README. In short: each command has its own file at the top level, and each part of a snapshot (apps, settings, files) is its own package.
