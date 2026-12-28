# Tab ownership

- `resourceId` identifies the saved host or subsystem. Several tabs can share it.
- `tabId` identifies one tab for its lifetime, starting at preview. Use it for
  the Svelte key, drag order, Files workspace, plugin windows and SSH tunnel.
- `id` keys the session map. A preview initially uses its tab ID; after SSH
  connects, the backend session ID routes terminal input, output and resize.

`attachTerminalTab` replaces the session in place, keeping the tab ID and
updating focus history. Bind asynchronous work to the original tab, not the
selection at completion. Never key a tool by the host alone.

`createSessionLifecycle` keeps previews with tools open when navigating away.
Explicit close lists blockers, including background Files and starting tools.
The host card's tunnel indicator aggregates tabs; the toolbar is tab-specific.

Regression test: `npm --prefix frontend run test:tabs` (Playwright Chromium).
