import { expect, it, vi } from 'vitest';
import { attachTerminalTab } from './attach-session.js';

const resource = { id: 'host', hostname: 'server' };
function fixture() {
  const sessions = new Map([
    ['old', { id: 'old', tabId: 'stable', resourceId: 'host', ordinal: 2, closed: true }],
    ['other', { id: 'other', resourceId: 'host' }],
    ['pending', { id: 'pending', tabId: 'preview', resourceId: 'host', pending: true }],
  ]);
  return {
    state: { sessions, activeSessionId: 'old', sessionFocusHistory: ['other', 'old'], lastSessionByResource: new Map() },
    output: { flush: vi.fn(), discard: vi.fn() },
    terminals: { createTerminal: vi.fn(() => ({})), dispose: vi.fn() },
  };
}
const reconnect = deps => attachTerminalTab(deps, 'new', resource, 'ssh', 'alice@server', 'old');

it('keeps the tab identity when SSH connects after focus moved elsewhere', () => {
  const deps = fixture();
  expect(attachTerminalTab(deps, 'sshid', resource, 'ssh', 'alice@server', 'pending')).toBe(false);
  expect(deps.state.sessions.get('sshid').tabId).toBe('preview');
  expect(deps.state.activeSessionId).toBe('old');
});

it('reconnects in place with the original Files workspace, leaving sibling tabs untouched', () => {
  const deps = fixture();
  expect(reconnect(deps)).toBe(true);
  expect([...deps.state.sessions.keys()]).toEqual(['new', 'other', 'pending']);
  expect(deps.state.sessions.get('new').title).toBe('server #2');
  expect(deps.state.sessions.get('new').tabId).toBe('stable');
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
  expect(deps.state.sessions.get('old').tabId).toBe('stable');
  expect(reconnect(deps)).toBe(true);
});

it('does not resurrect a tab closed during reconnection', () => {
  const deps = fixture();
  deps.state.sessions.delete('old');
  expect(() => reconnect(deps)).toThrow('no longer available');
  expect(deps.terminals.createTerminal).not.toHaveBeenCalled();
});
