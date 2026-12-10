import { expect, it, vi } from 'vitest';
import { attachTerminalTab } from './attach-session.js';

const resource = { id: 'host', hostname: 'server' };
function fixture() {
  const sessions = new Map([
    ['old', { id: 'old', resourceId: 'host', ordinal: 2, closed: true }],
    ['other', { id: 'other', resourceId: 'host' }],
    ['pending', { id: 'pending', resourceId: 'host', pending: true }],
  ]);
  return {
    state: { sessions, activeSessionId: 'old', sessionFocusHistory: ['other', 'old'], lastSessionByResource: new Map() },
    files: { replaceTab: vi.fn() }, output: { flush: vi.fn(), discard: vi.fn() },
    terminals: { createTerminal: vi.fn(() => ({})), dispose: vi.fn() },
  };
}
const reconnect = deps => attachTerminalTab(deps, 'new', resource, 'ssh', 'alice@server', 'old');

it('reconnects in place with the original Files workspace, leaving sibling tabs untouched', () => {
  const deps = fixture();
  expect(reconnect(deps)).toBe(true);
  expect([...deps.state.sessions.keys()]).toEqual(['new', 'other', 'pending']);
  expect(deps.state.sessions.get('new').title).toBe('server #2');
  expect(deps.files.replaceTab.mock.calls).toEqual([['host', 'old', 'new']]);
  expect(deps.state.activeSessionId).toBe('new');
});

it('does not steal focus if the user moved on during the connection attempt', () => {
  const deps = fixture();
  deps.state.activeSessionId = 'other';
  expect(reconnect(deps)).toBe(false);
  expect(deps.state.activeSessionId).toBe('other');
});

it('leaves the old tab and Files intact after a terminal initialization failure', () => {
  const deps = fixture();
  deps.terminals.createTerminal.mockImplementationOnce(() => { throw Error('init failed'); });
  expect(() => reconnect(deps)).toThrow('init failed');
  expect([...deps.state.sessions.keys()]).toEqual(['old', 'other', 'pending']);
  expect(deps.files.replaceTab).not.toHaveBeenCalled();
  expect(reconnect(deps)).toBe(true);
});

it('does not resurrect a tab closed during reconnection', () => {
  const deps = fixture();
  deps.state.sessions.delete('old');
  expect(() => reconnect(deps)).toThrow('no longer available');
  expect(deps.terminals.createTerminal).not.toHaveBeenCalled();
});
