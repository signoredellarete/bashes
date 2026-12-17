import { expect, it, vi } from 'vitest';
import { createTabNavigation } from './tab-navigation.js';

function fixture() {
  const state = { sessions: new Map(), webAppRuntimes: new Map(), lastSessionByResource: new Map(), sessionFocusHistory: [] };
  const deps = { state, clearPending: vi.fn(), createPane: vi.fn(), isLocal: () => false,
    target: resource => resource.id, refresh: vi.fn() };
  return { ...deps, nav: createTabNavigation(deps) };
}

it('reuses an SSH preview and selects the preferred live sibling when available', () => {
  const f = fixture();
  const host = { id: 'h', user: 'a', hostname: 'server', port: 22 };
  const preview = f.nav.select(host);
  expect(f.nav.select(host)).toBe(preview);
  expect(f.createPane).toHaveBeenCalledOnce();
  for (const id of ['one', 'two']) f.state.sessions.set(id, { id, resourceId: host.id });
  f.nav.focus('one');
  expect(f.nav.select(host)).toBe('one');
  expect(f.state.selectedId).toBe(host.id);
});

it('promotes the existing Web App tab without creating a terminal or another tab', () => {
  const f = fixture();
  const app = { id: 'w', name: 'Docs', url: 'https://example.test', connectionMode: 'direct' };
  const preview = f.nav.select(app);
  expect(f.nav.webTab(app.id).pending).toBe(true);
  expect(f.nav.promoteWebApp(app)).toBe(preview);
  expect(f.state.sessions.size).toBe(1);
  expect(f.nav.webTab(app.id).pending).toBe(false);
  expect(f.createPane).not.toHaveBeenCalled();
});
