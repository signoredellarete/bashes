# Plugin Manifest

This document records the initial Bashes 2 plugin package contract. Plugin
packages are installed manually and remain disabled until the user explicitly
enables them under Plugins > Manage Plugins.

Each plugin is stored in its own directory and contains a `manifest.json` plus
one or more platform executables. The plugin root is the `plugins` directory
beside the Bashes data and settings files:

```text
org.bashes.example/
  manifest.json
  bin/
    example-windows-amd64.exe
    example-windows-arm64.exe
```

## Toolbar action

Ship optional `action.json` beside `manifest.json`. Older API 1 hosts ignore
this file but reject unknown manifest fields. Example:

```json
{
  "placement": "session-toolbar",
  "context": "ssh",
  "instance": "tab",
  "icon": "file-code",
  "connection": "on-demand",
  "requiresHint": "Connect via SSH first",
  "badge": true
}
```

Only available, enabled plugins appear. Context is `local` or `ssh`; icons
are names from the bundled toolbar set (fallback: file-text). One window per
tab; the optional badge means open. The process must acknowledge `open` and
`focus` with true. No action means no button, except legacy remote-editor
packages which default to the example above.

- `none`: open with an empty object, without network access from the host.
- `existing`: disable until SSH connects, showing requiresHint if provided.
- `on-demand`: borrow the tab's SSH connection or authenticate a dedicated
  connection without a shell. Only dedicated connections close with the plugin.

Both SSH modes require SSH context, network.connect and the sftp or
remote-editor capability. The open payload contains only a loopback address
and a one-use token. Write the ASCII token first, then speak SFTP. No raw
credentials or terminal stream are shared.

## Example manifest

```json
{
  "schemaVersion": 1,
  "id": "org.bashes.example",
  "name": "Example plugin",
  "version": "1.0.0",
  "apiVersion": 1,
  "description": "A diagnostic fixture",
  "capabilities": ["diagnostic"],
  "permissions": ["runtime-data.write"],
  "executables": {
    "windows/amd64": "bin/example-windows-amd64.exe",
    "windows/arm64": "bin/example-windows-arm64.exe"
  }
}
```

The host accepts only the current manifest schema and API version. Executable
paths must be relative and must resolve inside the plugin directory, including
after symlink resolution. Unknown manifest fields and permissions are rejected.

Initial permissions are:

- `credential.read`
- `network.connect`
- `network.listen`
- `process.launch`
- `runtime-data.write`

Declaring a permission does not grant it. The Plugins panel displays the requested
permissions and requires explicit confirmation before enabling a plugin.
Enablement records trust but does not start the executable automatically;
capability integrations must start their plugin on demand.

Discovery reads plugin directories without executing them. Invalid manifests,
unsupported platforms and incompatible API versions remain visible as
unavailable candidates with an explanatory error. Before a process can become
ready it must answer a versioned `hello` request with the same plugin ID,
version, API version and a subset of the capabilities declared here.

The native supervisor has a repository-tested process boundary. It starts only
previously validated candidates, passes a reduced environment without SSH
agent or arbitrary application variables, limits JSON frames and retained
diagnostics, requires a bounded handshake, serializes requests and escalates a
bounded shutdown to process termination. This contract is not an operating
system sandbox: installing and enabling a native plugin is an explicit trust
decision.

`cmd/bashes-plugin-fixture` is the repository-local diagnostic implementation.
It supports only `hello`, `diagnostic.echo` and `shutdown`; it exists to test
the transport and lifecycle contract and is not included in desktop releases.

[Back to the Bashes 2 architecture plan](ARCHITECTURE_PLAN.md)
