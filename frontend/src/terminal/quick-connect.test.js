import { expect, it, vi } from 'vitest';
import { createQuickConnect } from './quick-connect.js';

const resource = { id: 'host', hostname: 'server', user: 'user', port: 22 };
function fixture() {
  const deps = { state: { selectedId: 'host', activeSessionId: 'old', sessions: new Map([['old', { id: 'old' }]]) },
    runConnection: (_, task) => task(), isLocal: () => false, startSSH: vi.fn(async () => 'new'),
    attach: vi.fn(), pendingFor: () => ({ id: 'pending' }), failed: vi.fn(), promptAuth: vi.fn(),
    refreshHosts: vi.fn(), notify: vi.fn(), describeError: error => error.message, isAuthError: vi.fn() };
  return { ...deps, connect: () => createQuickConnect(deps)(resource, { failureSessionID: 'old' }) };
}

it('keeps a successful reconnect even if refreshing the sidebar fails', async () => {
  const f = fixture();
  f.refreshHosts.mockRejectedValue(Error('read error'));
  expect(await f.connect()).toBe('new');
  expect(f.attach).toHaveBeenCalledWith('new', resource, 'ssh', 'old');
  expect(f.failed).not.toHaveBeenCalled();
  expect(f.notify).toHaveBeenLastCalledWith(expect.stringContaining('read error'), 'error');
});

it('reports failure on the requested tab, not on a pending sibling', async () => {
  const f = fixture();
  f.startSSH.mockRejectedValue(Error('timeout'));
  expect(await f.connect()).toBeNull();
  expect(f.failed).toHaveBeenCalledWith('old', resource, 'timeout');
});

it('prompts for the reconnect target only while that tab remains selected', async () => {
  const f = fixture();
  f.startSSH.mockRejectedValue(Error('password'));
  f.isAuthError.mockReturnValue(true);
  await f.connect();
  f.state.activeSessionId = 'other';
  await f.connect();
  expect(f.promptAuth.mock.calls).toEqual([['password', 'error', 'old']]);
});
