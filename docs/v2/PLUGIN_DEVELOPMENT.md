# Bashes plugin development rules

Read this guide before designing, changing, testing or publishing a plugin,
the plugin manager or a plugin release workflow. The decisions below are not
a claim that the planned features have shipped.

## Current foundation

Bashes discovers manually installed packages, checks compatibility, requests
explicit enablement and supervises native plugin processes. Follow the
[manifest and process contract](PLUGIN_MANIFEST.md) for executable paths,
permissions, handshake and shutdown. A separate process is not a sandbox.
Manage Plugins combines local inventory and compatible GitHub offers. Use
Install, then Enable. See the [Editor preview](EDITOR_PREVIEW.md).
To reclaim disk space, disable a managed plugin and choose Uninstall. Close
any Editor windows first; removal affects the local package, not remote files.

Distribution trust: the desktop client trusts the official repository's
GitHub API over verified HTTPS for asset names, versions and SHA-256 digests.
It accepts no frontend-supplied download URL or digest. Stable packages use
API-prefixed release assets. Preview builds pin the Actions run at compile
time and verify the outer ZIP against GitHub's digest before unpacking it;
nightly.link provides anonymous transport only. Stable archives additionally
require an Ed25519 detached signature. Before the first stable plugin release,
the maintainer generates an Ed25519 key offline, puts the private PKCS8 PEM
in the publishing secret `PLUGIN_RELEASE_ED25519_PEM` and pins the Base64 raw
32-byte public key in `internal/plugin/publisher.pub` in a
reviewed core commit. An empty key fails closed. Rotate by shipping the new
public key to the core before publishing with the new private key. Preview
builds trust GitHub Actions provenance, not this stable publishing key.

Release checklist for Remote Editor:

1. Generate the Ed25519 key on the maintainer's own machine, outside this
   repository. Never send the private PEM in chat or commit it. The public
   file contains base64 of the raw key, not PEM or an SSH public key.
2. Verify all six package jobs and test install, enable, open/save and close
   on macOS, Windows and Linux. Test Linux amd64 with both supported WebKit
   ABIs; the arm64 package uses WebKitGTK 4.1.
3. With the signing secret configured and the matching public key committed,
   an approved `editorv2-v<manifest version>` tag builds all six archives.
   The workflow checks the key, verifies each signature, then publishes
   the plugin release without marking it as the latest Bashes release.
4. Verify the production client against those assets with the stable index
   on main before tagging Bashes 2.0.0. Preview installs alone do not test
   the stable channel.

## One repository, independent releases

- Keep official plugin source under `plugins/<slug>/` in this repository
  (Editor: `plugins/editor/`). Do not bundle optional executables, editor
  libraries or plugin assets in the core download.
- Give each plugin its own version and release workflow. Core tags such as
  `v2.0.0` build Bashes; `editor-v1.0.1` builds only Editor. A plugin fix
  requires neither a core tag nor a core rebuild. Test trigger isolation
  in both directions.
- Publish installable packages as GitHub Release assets, not expiring Actions
  artifacts. Publish stable plugin releases with `make_latest: false`, not
  as prereleases. Verify the Linux installer and core update checker still
  resolve a core release.
- The live official index is `plugins/catalog.json` in this repository. Clients
  read it on Refresh (main for production, the matching Remote Editor branch for previews). Add a
  slug, display name and preview version there; use a trusted Actions run or
  plugin-specific push workflow for preview packages. Stable clients ignore
  those preview fields and resolve signed assets from the plugin's release tags.
  A new provider of the existing remote-editor capability needs no core change.
- Generate release metadata and checksums from the build. Include plugin ID,
  version, compatible host/API versions and packages by OS and architecture.
  Keep official plugin IDs and tag prefixes in the same repository; do not
  maintain a separate repository or hand-edit a catalogue of release versions.
- Follow [AGENTS.md](../../AGENTS.md) for branches, preview builds and Git
  publication. Never tag a release without an explicit request.

## Plugins > Manage Plugins

- Update notifications belong to the invoked plugin. Check on open and on
  explicit recall from the toolbar, not on application startup or a timer.
  Fail quietly offline, and leave installation to Manage Plugins.

- Offer **Install** and **Update**. Discover releases by the official plugin's
  tag prefix, never by the repository-wide latest release. Compare semantic
  versions and offer the newest compatible stable package for this platform.
- Authenticate release metadata and verify the downloaded package's checksum
  before use. A checksum delivered with an untrusted archive is not proof of
  origin. Define the signing and trust-key procedure before shipping installs.
- Installation does not grant permission to execute. Keep a new plugin disabled
  until explicitly enabled. Require fresh consent for additional permissions
  on update. Start enabled plugins only when invoked.
- An update may download while a plugin runs, but must wait for it to close
  before replacing files. Preserve the installed version on verification or
  installation failure. Never close an editor or discard edits to apply an update.

## Toolbar integration

- Declare session commands in [action.json](PLUGIN_MANIFEST.md#toolbar-action).
  Never add plugin IDs, custom buttons or per-plugin launch handlers to the
  shell. Extend the host only for a new reusable service or integration point.
- Keep authentication, host verification and SSH ownership in Bashes. Test
  disconnected, connected, recalled and disabled states. Test that a failed
  launch or an exited process releases dedicated resources, not the terminal.
- Package the action alongside the manifest and verify the archive. Keep
  API 1 manifests readable by earlier hosts.

## First candidate: remote text editor

- Expose **Editor** in the session toolbar when the capability is available.
  No Files context-menu entry or open Files window is required. Files stays
  built in; extracting it later is a separate decision. X11 is not the first plugin.
- One separate editor window per SSH tab, not per host. First click opens it;
  subsequent clicks restore/raise the existing window. If the OS denies focus,
  request attention instead of opening a duplicate. An orange badge on the
  owning tab's Editor button means **window open**, not **unsaved changes**.
  Clear it on actual close or process exit, not on minimize or canceled close.
- Use a dedicated SFTP session. Reuse backend authentication and filesystem
  operations, not the Files workspace, transfer queue or raw SSH credentials.
  Keep Bashes usable when the plugin is absent, disabled or crashes.
- Reuse Monaco for editing and visual comparison. Monaco has no file explorer:
  use a ready-made Svelte tree (Ark UI Tree View is the candidate), loading
  directories on expansion. Ship frontend assets with the plugin, not via a CDN.
- Preserve dirty buffers. Check the remote revision before saving; if it
  changed, offer comparison and require an explicit resolution. Preserve edits
  on network failure and ask before discarding them on close. This detects
  conflicts, not an absolute lock against concurrent writers. Reuse the
  [save and recovery rules](REMOTE_EDITING.md), not the external-editor workflow.

## Verification before shipping

Test incompatible packages, corrupt downloads, permission changes, deferred
updates and process cleanup headlessly. For Editor also test two tabs on the
same host, window reuse, badge cleanup and save conflicts. Check native
focus/restore and the directory tree on supported desktops before release.
