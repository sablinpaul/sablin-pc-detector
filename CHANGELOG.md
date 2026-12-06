# Changelog

## [0.1.0-preview.1] - 2026-12-06

### Features

- Extract the Sablin Index desktop detector as a standalone Go project with MIT-licensed source, per-user installation and an uninstall command.
- Build Windows and Linux packages for x64 and ARM64, and a universal app bundle for macOS.
- Prepare an unsigned preview and GitHub-hosted Windows release signing through SignPath Foundation.

### Design Rationale

- Preserve the `sablin-pc:` activation and local hardware response expected by the website, so users can request a new reading with one click after installation.
- Limit the app to hardware information used by the picker. It waits on loopback only during a requested detection session.

### Notes & Caveats

- Browsers can prompt for permission to open the helper or connect to its loopback endpoint.
- Windows production signing requires SignPath approval. macOS public distribution uses Apple's separate signing and notarization process.
