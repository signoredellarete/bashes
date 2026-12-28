import { expect, it, vi } from 'vitest';
import { createSessionLifecycle } from './session-lifecycle.js';

function fixture(blockers) {
  const terminal = { options: {}, write: vi.fn(), scrollToBottom: vi.fn() };
  const a = { id: 'a', resourceId: 'host', terminal };
  const b = { id: 'b', resourceId: 'host', pending: true };
  const state = { sessions: new Map([['a', a], ['b', b]]), activeSessionId: 'b',
    sessionFocusHistory: ['a', 'b'], lastSessionByResource: new Map([['host', 'a']]) };
  const deps = { state, blockers, terminals: { dispose: vi.fn(), createTerminal: vi.fn(() => ({ terminal })) },
    files: { forgetTab: vi.fn(), isActive: vi.fn(), hasTab: vi.fn() },
    output: { flush: vi.fn(), clear: vi.fn(), discard: vi.fn() },
    refresh: vi.fn(), confirmStop: vi.fn(), stopNative: vi.fn(), notify: vi.fn() };
  return { ...deps, terminal, a, b, controller: createSessionLifecycle(deps) };
}

it.each(['SSH Tunnel', 'Remote Editor'])('keeps the owner of %s on navigation and explicit close', async name => {
  const f = fixture(tab => tab.id === 'b' ? [name] : []);
  f.controller.clearPending('other');
  await f.controller.stop('b');
  expect(f.state.sessions.get('b')).toBe(f.b);
  expect(f.notify).toHaveBeenCalledWith(expect.stringContaining(name), 'error');
  expect(f.files.forgetTab).not.toHaveBeenCalled();
});

it('retains a disconnected tab and prints the reconnect instructions once', () => {
  const f = fixture();
  f.controller.closed('a', 'bad\x1b[2J');
  f.controller.closed('a');
  expect(f.output.flush).toHaveBeenCalledOnce();
  expect(f.terminal.write).toHaveBeenCalledOnce();
  expect(f.terminal.write.mock.calls[0][0]).not.toContain('\x1b[2J');
  expect(f.a.closed).toBe(true);
  expect(f.terminal.options.disableStdin).toBe(true);
  expect(f.state.activeSessionId).toBe('b');
  expect(f.files.forgetTab).not.toHaveBeenCalled();
});

it('makes a failed preview retryable without closing its sibling', () => {
  const f = fixture();
  f.controller.failed('b', 'server', 'user@server', 'timeout');
  expect(f.b).toMatchObject({ pending: false, closed: true, title: 'server' });
  expect(f.terminals.createTerminal).toHaveBeenCalledWith('b', 'ssh', true);
  expect(f.state.lastSessionByResource.get('host')).toBe('a');
  expect(f.terminal.write.mock.calls[0][0]).toContain('Ctrl+R');
});

it('never stops a replacement session while awaiting transfer confirmation', async () => {
  const f = fixture();
  f.files.isActive.mockReturnValue(true);
  f.confirmStop.mockResolvedValueOnce(false);
  await f.controller.stop('a');
  expect(f.state.sessions.get('a')).toBe(f.a);
  f.confirmStop.mockImplementationOnce(() => { f.state.sessions.set('a', { ...f.a }); return true; });
  await f.controller.stop('a');
  expect(f.stopNative).not.toHaveBeenCalled();
  expect(f.files.forgetTab).not.toHaveBeenCalled();
});

it('closes a live session once and discards late events', async () => {
  const f = fixture();
  await f.controller.stop('a');
  await f.controller.stop('a');
  f.controller.closed('a');
  expect(f.stopNative.mock.calls).toEqual([['a']]);
  expect(f.state.activeSessionId).toBe('b');
  expect(f.output.discard).toHaveBeenCalledWith('a');
  expect(f.terminal.write).not.toHaveBeenCalled();
});

it('keeps pending tabs with Files until explicit bulk cleanup', () => {
  const f = fixture();
  f.files.hasTab.mockReturnValueOnce(true);
  f.controller.clearPending('other');
  expect(f.state.sessions.size).toBe(2);
  f.controller.clearAll();
  expect(f.state.sessions.size).toBe(0);
  expect(f.state.activeSessionId).toBeNull();
  expect(f.files.forgetTab).toHaveBeenCalledTimes(2);
  expect(f.refresh).toHaveBeenCalledOnce();
});
