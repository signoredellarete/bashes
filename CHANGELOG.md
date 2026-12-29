# Changelog

All notable changes to Bashes are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [2.2.1] - 2026-12-29

### Changed

- The active tab now has a distinct blue background so it stands out even when other tabs have a light blue border for open tools.

## [2.2.0] - 2026-12-28

### Added

- Each tab can run its own SSH tunnel, including multiple tabs on the same host.
- Before connecting a shell, reopen Files, SSH Tunnel or active plugins from the tab. A dialog lists tools that must be closed before closing the tab.

### Fixed

- Dragging a tab while SSH connects no longer leaves a frozen copy. Tools stay with their tab across connections and reconnects.

### Removed

- Retired the original Editor source. Remote Editor now contains its own native backend and tests.

## [2.1.2] - 2026-12-28

### Fixed

- Removing a tag by dragging it to the removal area no longer leaves a stale copy on the card.
- The local Podman build script now recovers from stale runtime directories after a reboot.

### Changed

- Cards, tooltips, tag popovers and edit forms now display tags alphabetically without reordering stored data.

## [2.1.1] - 2026-12-23

### Added

- Open Remote Editor without starting a terminal. Bashes reuses the active SSH connection or opens a dedicated one on demand.
- Plugins can declare toolbar actions, connection requirements and per-tab window badges.

## [2.1.0] - 2026-12-23

### Added

- Route SSH connections through one or more saved or manually entered jump hosts.
- Show the host's display name in configuration panels and identify automatic authentication in SSH Keys.

### Fixed

- Detect stalled SSH connections after standby and allow reconnection in the same tab.
- Select the configured SSH key per host and remember the last key tried after a failed login.
- Keep scrollbars clear of terminal tabs, align compact sidebar controls and wrap long tooltips.

## [2.0.0] - 2026-12-17

### Added

- Install, enable, update and remove optional plugins from Plugins > Manage Plugins.
- Remote Editor is the first available plugin. Browse remote folders, edit files with syntax highlighting and save changes over SFTP without leaving your SSH session.
- Run independent file transfers in separate tabs, even on the same host. Choose Overwrite or Skip for existing files and optionally apply the choice to the rest of the transfer.

### Changed

- Reorganized Bashes into a modular core so plugins can be distributed and updated independently.
- Newly created hosts, subsystems and Web Apps are selected and scrolled into view automatically.

## [1.7.7] - 2026-11-06

### Fixed

- Fixed database imports from native Linux desktop dialogs.
- Kept sidebar scrollbars separate from connection cards across desktop platforms.

## [1.7.6] - 2026-11-04

### Fixed

- Fixed right-click terminal paste on macOS after extending a word selection.

## [1.7.5] - 2026-11-02

### Added

- Bundled terminal font choices with live Settings preview and JetBrains Mono as the default for new installations.
- Background indicators for file manager instances and active transfers.

### Changed

- Organized Settings into clearer visual groups.

### Fixed

- Corrected multiline right-click paste behavior in terminal editors.

## [1.7.4] - 2026-10-28

### Fixed

- Corrected the Add menu position and item visibility when the sidebar is collapsed.
- Let the Linux installer offer the required WebKitGTK 4.1 runtime on apt-based distributions.

## [1.7.3] - 2026-10-14

### Changed

- Applied a dark Web App workspace theme consistent with SSH terminal tabs.
- Improved Web App card and type-label contrast.

## [1.7.2] - 2026-10-14

### Added

- Integrated Web Apps into the shared session tab bar.
- Added temporary Web App tabs that become persistent when opened.

## [1.7.1] - 2026-10-14

### Fixed

- Made Web App tag selection on macOS use the same searchable chip editor as host forms.

## [1.7.0] - 2026-10-14

### Added

- Added direct and SSH SOCKS Web Apps with browser discovery, isolated profiles and configurable privacy retention.
- Added managed Web App tunnel status, assigned port display and stop/start controls.
- Added Windows SSH X11 forwarding with an on-demand bundled VcXsrv server.

## [1.6.8] - 2026-10-07

### Changed

- Redesigned SSH key management around searchable, grouped key sources.
- Made key management available for localhost, empty workspaces and the Tools menu.

### Added

- Added safe deletion for Bashes-managed keys, native directory selection and source rescanning.

## [1.6.7] - 2026-10-07

### Fixed

- Fixed SSH key generation on Windows filesystems without hard-link support.
- Prevented existing SSH keys from being overwritten.

## [1.6.6] - 2026-10-06

### Added

- Bundled WebKitGTK 4.0 and 4.1 builds in the Linux amd64 archive with automatic selection.

## [1.6.5] - 2026-10-05

### Added

- Reconnected dropped SSH sessions in the same tab.
- Added pasted SSH key-pair import, private-key reveal and WSL key discovery.
- Increased the maximum terminal font size to 36 px.

## [1.6.4] - 2026-09-05

### Fixed

- Fixed file manager scrolling on Linux.

### Changed

- Allowed remote browsing outside the user's home when server permissions permit it.

## [1.6.3] - 2026-09-04

### Added

- Opened local and remote files through double-click or the file manager context menu.
- Added transfer progress before remote files are opened and cleanup for stale cached files.

## [1.6.2] - 2026-09-04

### Fixed

- Preserved terminal response ordering so OSC color sequences do not leak into SSH output.

## [1.6.1] - 2026-09-01

### Added

- Remembered the last successful SSH tunnel configuration per host or subsystem.

### Changed

- Improved saved-password fields with a replaceable masked credential indicator.

## [1.6.0] - 2026-08-27

### Added

- Added portable connection tags, filtering and drag-and-drop assignment or removal.
- Added saved-password authentication and file manager refresh.

### Changed

- Improved host and terminal tab reordering, session headers, sidebar controls, tooltips and terminal layout.

Release history before 1.6.0 remains available in the Git tags and commit history.

[Unreleased]: https://github.com/signoredellarete/bashes/compare/v2.2.1...HEAD
[2.2.1]: https://github.com/signoredellarete/bashes/releases/tag/v2.2.1
[2.2.0]: https://github.com/signoredellarete/bashes/releases/tag/v2.2.0
[2.1.2]: https://github.com/signoredellarete/bashes/releases/tag/v2.1.2
[2.1.1]: https://github.com/signoredellarete/bashes/releases/tag/v2.1.1
[2.1.0]: https://github.com/signoredellarete/bashes/releases/tag/v2.1.0
[2.0.0]: https://github.com/signoredellarete/bashes/releases/tag/v2.0.0
[1.7.7]: https://github.com/signoredellarete/bashes/releases/tag/v1.7.7
[1.7.6]: https://github.com/signoredellarete/bashes/releases/tag/v1.7.6
[1.7.5]: https://github.com/signoredellarete/bashes/releases/tag/v1.7.5
[1.7.4]: https://github.com/signoredellarete/bashes/releases/tag/v1.7.4
[1.7.3]: https://github.com/signoredellarete/bashes/releases/tag/v1.7.3
[1.7.2]: https://github.com/signoredellarete/bashes/releases/tag/v1.7.2
[1.7.1]: https://github.com/signoredellarete/bashes/releases/tag/v1.7.1
[1.7.0]: https://github.com/signoredellarete/bashes/releases/tag/v1.7.0
[1.6.8]: https://github.com/signoredellarete/bashes/releases/tag/v1.6.8
[1.6.7]: https://github.com/signoredellarete/bashes/releases/tag/v1.6.7
[1.6.6]: https://github.com/signoredellarete/bashes/releases/tag/v1.6.6
[1.6.5]: https://github.com/signoredellarete/bashes/releases/tag/v1.6.5
[1.6.4]: https://github.com/signoredellarete/bashes/releases/tag/v1.6.4
[1.6.3]: https://github.com/signoredellarete/bashes/releases/tag/v1.6.3
[1.6.2]: https://github.com/signoredellarete/bashes/releases/tag/v1.6.2
[1.6.1]: https://github.com/signoredellarete/bashes/releases/tag/v1.6.1
[1.6.0]: https://github.com/signoredellarete/bashes/releases/tag/v1.6.0
