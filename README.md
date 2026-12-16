# ghm: one GitHub account per folder

ghm manages several GitHub accounts on one machine (Windows, macOS or Linux) using `gh`, git config and small shell hooks:

- One **default** account applies everywhere.
- Every other account owns one or more **folders**. Inside them, commits, push/pull (HTTPS or SSH) and `gh` commands all use that account.

It ships as two binaries that share one config (`~/.config/ghm/config.json`):

| Binary   | What it is |
|----------|------------|
| `ghm`    | Desktop app (Wails: a native window around an HTML UI) |
| `ghmctl` | Command-line twin for servers and scripts (pure Go) |

## What it writes

The setup is the same one you would build by hand with `GH_CONFIG_DIR`, generated and kept in sync for every account:

| Piece | File | Effect |
|---|---|---|
| gh login per account | `~/.config/gh-<id>/` | Each account has its own gh config dir. The default account keeps gh's normal one. |
| Git identity + credentials | `~/.config/ghm/git/<id>.gitconfig` | `user.name/email`; a credential helper `!GH_CONFIG_DIR=… gh auth git-credential` for github.com; `core.sshCommand = ssh -i <key> -o IdentitiesOnly=yes` if the account has a key |
| Folder rules | a marked block at the end of `~/.gitconfig` | `[include]` for the default, then one `[includeIf "gitdir/i:<folder>/"]` per folder, most specific last |
| gh in your terminal | `~/.config/ghm/hooks/ghm.{bash,zsh,ps1}`, loaded from your shell profiles; `fish/conf.d/ghm.fish` | Sets `GH_CONFIG_DIR` when you `cd` into a scoped folder and unsets it when you leave |
| gh in Claude Code (opt-in per account) | `<folder>/.claude/settings.local.json` | `env.GH_CONFIG_DIR` for Claude sessions there |

ghm backs up a file (`*.ghm-backup-<time>`) the first time it edits it, only rewrites its own marked blocks, and edits through symlinks. **Settings → Uninstall** (or `ghmctl uninstall`) removes everything it wrote. gh logins and SSH keys stay.

Notes:
- Git applies `includeIf "gitdir"` only **inside a repository**, including one you `git clone` into a scoped folder. A plain folder that isn't a repo shows your global identity in `git config user.email`; that's expected.
- A repo-level `user.email` (`git config user.email` run inside the repo) overrides ghm. The "Check a folder" tool flags this.
- gh stores tokens in the OS keyring (Windows Credential Manager, macOS Keychain, libsecret), keyed by host and user. Two accounts that sign in as the **same** GitHub user share one keyring entry, so signing one out signs out both.

## Using it

1. Start `ghm`. On first run it picks up your current `gh` login and global git identity as the default account. Nothing changes on disk until you click **Apply changes**.
2. **+ Add account**, then give it a name (`work`). ghm starts the browser sign-in: the code is copied to your clipboard and GitHub opens. Make sure the browser is signed in as the right GitHub user before you approve.
3. Add the account's folders. Optionally generate an SSH key, which is uploaded to that GitHub account.
4. **Apply changes**, then open a new terminal.
5. Use **Check a folder** and **Doctor** to see who git and gh are in any path.

If gh already holds several accounts (`gh auth login` run more than once), **Import from gh…** moves each one into its own config dir.

CLI equivalent:

```sh
ghmctl add work --name "Jane Doe" --email jane@company.com --folder ~/work
ghmctl login work          # interactive gh auth login into ~/.config/gh-work
ghmctl which ~/work/repo   # who am I here?
ghmctl doctor
```

## Building

You need Go 1.27+. No Node or Wails CLI: the UI is plain files in `frontend/dist`. Each script writes a ready-to-install package to `dist/`.

| OS | Command | Output |
|---|---|---|
| Windows | `powershell -File scripts/build-windows.ps1` | `dist/ghm-windows-amd64.zip` (ghm.exe with icon, ghmctl.exe) |
| macOS (on a Mac, Xcode CLT installed) | `bash scripts/build-macos.sh` | `dist/ghm-macos-universal.zip` (ghm.app for Apple silicon + Intel, ghmctl) |
| Linux (with libgtk-3-dev, libwebkit2gtk-4.1-dev) | `bash scripts/build-linux.sh` | `dist/ghm-linux-<arch>.tar.gz` |
| Linux from any OS, with Docker | `bash scripts/build-linux-docker.sh [amd64\|arm64]` | same |

Installing:
- **Windows**: unzip anywhere and run `ghm.exe`.
- **macOS**: unzip and move `ghm.app` to Applications. It is ad-hoc signed, not notarized: the first time, right-click → Open (or `xattr -dr com.apple.quarantine /Applications/ghm.app`). Put `ghmctl` on your PATH, e.g. `/usr/local/bin`.
- **Linux**: untar and run `./install.sh`. It installs to `~/.local/bin` plus a menu entry and icons, with no sudo. `./install.sh --uninstall` removes it. The desktop app needs the runtime libraries `libgtk-3-0` and `libwebkit2gtk-4.1-0`, which most desktop distributions already have.

**CI**: `.github/workflows/build.yml` runs only when a version tag is pushed (`git tag v1.2.3 && git push origin v1.2.3`). It runs the tests, builds every package above (Linux x64 and arm64) and publishes them as a GitHub release.

**Icon**: the source is `build/icon.svg`. `bash scripts/gen-icons.sh` regenerates the PNG, ICO and ICNS files, the in-app logo and the Windows resource `.syso` files.

Tests: `go test ./internal/...`. They run real git, bash and PowerShell against generated files in temp dirs.

## Layout

```
main.go, app.go        desktop app and the API the UI calls
frontend/dist/         UI (HTML/CSS/JS, no build step)
cmd/ghmctl/            CLI
internal/assets/       embedded icon
build/                 icon source and generated icon files
packaging/             Linux .desktop + installer, macOS Info.plist
scripts/               build scripts per OS
tools/genicon/         renders build/icon.svg to PNG/ICO/ICNS
internal/core/         everything that touches the machine
  config.go            account model, folder resolution, validation
  gitcfg.go            per-account gitconfig + global includeIf block
  gh.go                gh auth (browser/token), whoami, ssh-key upload
  hooks.go             bash/zsh/fish/PowerShell hooks and profile edits
  claude.go            .claude/settings.local.json
  apply.go             apply, doctor, check-a-folder, import, uninstall
```
