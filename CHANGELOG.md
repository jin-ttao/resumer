# Changelog

All notable changes to this project are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and releases use [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.0] - 2026-06-11

### Added
- Native Go implementation with a shared session model and Claude Code and Codex providers.
- Plain-text and JSON list output, a native interactive terminal picker, and automated release builds.

### Changed
- Replaced the earlier Python and fzf implementation with a single static Go binary.
- Updated the installer and release process for macOS and Linux binaries.

### Fixed
- Bypassed checksum-cache misses in the installer.
- Enforced strict weak ordering when sorting sessions.

## [0.1.1] - 2026-05-13

### Added
- First public release with a unified Claude Code and Codex session picker.
- Project labels, stale working-directory recovery, and a guarded first-run prompt.

### Notes
- The initial release used Python and fzf; this implementation was replaced in 0.2.0.
