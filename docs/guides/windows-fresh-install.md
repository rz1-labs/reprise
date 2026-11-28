# Guide: reinstall Windows and get your setup back with reprise

This guide takes you from your current Windows PC to a fresh install of Windows, with your apps, dotfiles, settings and personal folders restored by reprise.

> **Read this first.** Reinstalling Windows erases your drive. reprise is new and this is its first real run on Windows, so this guide makes you **check the snapshot and rehearse the restore before you wipe anything**, and keep a second copy of your important files. Don't skip Part 2.

Run every command in **PowerShell**, not Git Bash. Git Bash removes the backslashes from Windows paths.

In the examples, the USB drive is `E:` and your machine name is `ws-dev-win11`. Replace both with yours.

## What you need

- A USB drive with enough free space for your personal folders, plus a few GB. NTFS or exFAT format.
- Optionally, a cloud folder that syncs, like OneDrive or Google Drive, for a second copy.
- About an hour before the reinstall, and one to a few hours after, depending on how many apps you have.
- A passphrase you'll write down on paper. Without it, the snapshot can't be opened by anyone, including you.

## Part 1: Before the reinstall

### 1. Build reprise and put it on the USB drive

The fresh install won't have Go, so take a ready-built `reprise.exe` with you.

```powershell
cd C:\Users\Rizwan\Storage\Projects\rz1-labs\apps\reprise
go test ./...
New-Item -ItemType Directory -Force E:\tools | Out-Null
go build -o E:\tools\reprise.exe .
E:\tools\reprise.exe version
```

`go build -o` saves the program wherever you point it, so it goes straight onto the USB drive. The last line should print `reprise dev`.

### 2. Write your config file

The config file holds your own paths, so you don't have to type them into every command. It says:

- where snapshots are saved and read from (`snapshot_folders`),
- where to keep restic, the program reprise uses to store and read snapshots (`restic`). reprise puts it there itself during the first capture, so the restore works even before the fresh install is online,
- which extra folders to save, like your projects in `C:\Users\Rizwan\Storage`, which is **not** saved by default (`extra_paths`). By default reprise saves Desktop, Documents, Pictures, Music, Videos and Downloads, plus known dotfiles and app configs.

Create it:

```powershell
New-Item -ItemType Directory -Force "$HOME\.reprise" | Out-Null
notepad "$HOME\.reprise\reprise.config.yaml"
```

Paste this, edit it to match your folders, and save:

```yaml
snapshot_folders:
  - E:\reprise
  - ~/OneDrive/reprise   # remove this line if you don't want a cloud copy
restic: E:\tools\restic.exe
extra_paths:
  - ~/Storage
skip_paths:
  - ~/Downloads          # remove this line if you want Downloads saved too
```

Then copy it next to `reprise.exe` on the USB drive:

```powershell
Copy-Item "$HOME\.reprise\reprise.config.yaml" E:\tools\
```

reprise looks for the config in your home folder first, then next to `reprise.exe`. On the fresh install your home folder has no config yet, so the copy on the USB drive is the one it uses. Every option is explained in [docs/reprise.config.example.yaml](../reprise.config.example.yaml). If you change the config later, copy it to the USB drive again.

Things reprise can't save, so you need to handle them yourself:

- **Folders outside your home folder**, like `C:\Development\go-sdk`. Copy them to the USB drive by hand, or plan to reinstall them.
- **Documents moved into OneDrive.** If your Documents folder is really `C:\Users\Rizwan\OneDrive\Documents`, OneDrive already backs it up. reprise only saves `C:\Users\Rizwan\Documents`.
- **Git work that isn't pushed.** It's saved as files if its folder is included, but pushing it too is safer.
- **Browser data, passwords and licences.** Turn on sync in your browser and check you can sign in to your password manager.
- **WSL Linux installs and virtual machines.** Export those separately (for example `wsl --export`).

### 3. Check the Windows Installer service

Earlier, installing Go failed because the Windows Installer service wasn't working. Many apps install through it, so check now. If it's broken here, it will probably be broken after the reinstall too.

```powershell
Get-Service msiserver
```

It should print `Stopped` or `Running`, not an error. If it shows an error, fix that first (see "Troubleshooting" below).

### 4. Capture

```powershell
E:\tools\reprise.exe capture
```

It saves to every folder in `snapshot_folders`. To save somewhere else just this once, add `--to <folder>`.

- The first time, it asks you to choose a passphrase and type it twice. **Write it down on paper now.**
- The first time, it also downloads restic and copies it to `E:\tools\restic.exe`, the path in your config. You'll see `Copied restic to E:\tools\restic.exe`.
- It lists apps from winget, reads your settings, and then saves everything. Saving your personal folders can take a while the first time.
- At the end it prints how many apps, settings, dotfiles and folders it saved, plus any warnings. Read the warnings.

### 5. Check the snapshot

```powershell
E:\tools\reprise.exe list
E:\tools\reprise.exe show > E:\reprise-snapshot.txt
notepad E:\reprise-snapshot.txt
```

In that file, check:

- `apps:` lists the apps you expect.
- `manual_installs:` lists the apps winget can't reinstall. **Keep this list.** You'll install those yourself.
- `dotfiles:` and `personal_files:` include everything you care about, including `Storage` if you added it.

Finally, check the USB drive has everything the fresh install needs:

```powershell
Get-ChildItem E:\tools
```

You should see `reprise.exe`, `reprise.config.yaml` and `restic.exe`.

## Part 2: Rehearse the restore (don't skip this)

Rehearse in a second Windows user account, so your own account isn't touched.

1. Open **Settings > Accounts > Other users > Add account**, and add a local account called `reprise-test`.
2. Sign out, then sign in as `reprise-test`.
3. Open PowerShell and run a dry run. It only shows what would happen. This account has no config yet, so reprise uses the one next to `reprise.exe`, just like on the fresh install:

   ```powershell
   E:\tools\reprise.exe restore --machine ws-dev-win11 --dry-run
   ```

4. Now restore for real, without apps (they're already installed on this PC):

   ```powershell
   E:\tools\reprise.exe restore --machine ws-dev-win11 --skip-apps
   ```

5. Check that `C:\Users\reprise-test` now has your Documents, `.gitconfig`, `.ssh`, `Storage` and so on, and that dark mode and the other settings changed.
6. Sign out, sign back in to your own account, and delete the `reprise-test` account in Settings.

If anything looked wrong, stop here and tell Claude what you saw. Don't reinstall yet.

## Part 3: Reinstall Windows

1. Run one last capture, so the snapshot has your latest files:

   ```powershell
   E:\tools\reprise.exe capture
   ```

2. Safely eject the USB drive and keep it unplugged during the reinstall.
3. Reinstall Windows: **Settings > System > Recovery > Reset this PC > Remove everything**, or boot from Windows installation media.
4. During setup, sign in with the same Microsoft account if you use one. Your new user name and computer name don't need to match the old ones.

## Part 4: Restore on the fresh install

### 1. Get the fresh install ready

1. Connect to the internet and run **Windows Update** until it's up to date. Restart if asked.
2. Open the **Microsoft Store**, go to **Library**, and update everything, especially **App Installer**, which provides winget.
3. Open PowerShell and check:

   ```powershell
   winget --version
   Get-Service msiserver
   ```

### 2. Dry run

Plug in the USB drive, then:

```powershell
E:\tools\reprise.exe restore --machine ws-dev-win11 --dry-run
```

It prints `Using snapshots in E:\reprise`, then asks for your passphrase. The dry run lists the apps it will install, how many files it will put back, and every setting it will change.

### 3. Restore

```powershell
E:\tools\reprise.exe restore --machine ws-dev-win11
```

- Apps are installed one at a time, like `[12/48] Installing Git.Git...`. Some may show a Windows prompt asking for permission. Click **Yes**.
- Then your files are unpacked and put in place. If a file already exists and is different, the old one is kept with `.reprise-backup` added to its name.
- Then your settings are applied.
- At the end there's a summary of what worked, what failed, and which apps to install yourself.

If something fails, you can run the same command again. It skips everything that's already done.

### 4. Finish up

1. **Sign out and back in**, so every setting takes effect.
2. Install the apps from the "To install yourself" list, and the ones from `manual_installs` in step 5 of Part 1.
3. Sign in to your browser, password manager and other apps.
4. Reinstall things from outside your home folder, like Go in `C:\Development\go-sdk`.
5. Check your SSH keys work: `ssh -T git@github.com`.
6. Find any files that were replaced, and delete the backups once you're happy:

   ```powershell
   Get-ChildItem $HOME -Recurse -Force -Filter "*.reprise-backup*" -ErrorAction SilentlyContinue | Select-Object FullName
   ```

Keep the USB drive with the snapshot for a few weeks, in case you notice something missing later.

## Troubleshooting

| Problem | What to do |
| --- | --- |
| `"C:Temp" isn't a full path` | You're in Git Bash. Use PowerShell, or put the path in quotes. |
| `that passphrase doesn't open this snapshot folder` | Check the passphrase on your paper. Passphrases are case-sensitive. |
| `found snapshots for ws-dev-win11; pass --machine ...` | Add `--machine ws-dev-win11` to the command. |
| `Downloading restic ...` fails | You're offline and reprise can't find restic. Check `restic: E:\tools\restic.exe` is in your config and that the file is there. |
| `none of the snapshot_folders ... has snapshots in it` | Plug in the USB drive, or add `--from <folder>`. |
| `needs to know where the snapshots are` | reprise found no config. Check `reprise.config.yaml` is next to `reprise.exe`, or add `--from E:\reprise`. |
| An app fails with error `0x80070424` or 1601-1603 | The Windows Installer service is broken. In an admin PowerShell, run `Set-Service msiserver -StartupType Manual` and `Start-Service msiserver`, then run the restore again. |
| An app keeps failing | Install it by hand from its website, then run the restore again to finish the rest. |
| A setting didn't change | reprise tells Windows to reload its settings, but File Explorer windows that were already open, and some apps, only pick up a change when they restart. Close and reopen them, or sign out and back in. |
| Dark mode looks wrong after a restore | Read the "Settings" lines at the end of the restore, like `Colour mode for apps: light -> dark`. They show the mode reprise set, taken from your snapshot. If it's the mode you didn't want, change it in **Settings > Personalisation > Colours**, run a new capture, and it'll be right next time. |
