# Changelog

All notable changes to ghm are listed here. Versions follow [Semantic Versioning](https://semver.org).

## [1.0.0] - 2026-12-16

First release.

### Added
- Desktop app `ghm` (Windows, macOS 13+, Linux) and command-line twin `ghmctl`, sharing `~/.config/ghm/config.json`.
- One default account for the whole machine, plus accounts scoped to folders. Inside a scoped folder, commits, HTTPS push/pull and `gh` commands use that account.
- Each account has its own gh config dir (`~/.config/gh-<id>`), with browser or token sign-in and import of existing gh logins.
- Commit identity and a credential helper per account, generated as git config files and wired into the global git config with `includeIf "gitdir"`. ghm edits only its own marked block and backs files up first.
- Optional SSH key per account: create it, upload it to GitHub and test the connection.
- Shell hooks for bash, zsh, fish and PowerShell that switch gh's account when you change folder.
- Optional `.claude/settings.local.json` entry per folder so Claude Code sessions run gh as the right account.
- A map of which account applies where, with a live "check any folder" lookup.
- Health check, a review of pending changes before applying, and uninstall.
- System, light and dark themes.
- App icon, packages for every platform, and a tag-triggered release workflow.

[1.0.0]: https://github.com/unicorn03080406/gh_manager/releases/tag/v1.0.0
