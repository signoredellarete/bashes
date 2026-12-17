import { describe, expect, it } from 'vitest';
import {
  activateSession,
  removeSession,
  closedSessionShortcut,
  lastFocusedSessionId,
  orderSessions,
  preferredSessionForResource,
  rememberFocus,
  replaceSession,
} from './session-state.js';

describe('session state', () => {
  it('restores the prior resource and focus after dismissing a pending tab', () => {
    const state = { sessions: new Map([
      ['a', { id: 'a', resourceId: 'host-a' }],
      ['b', { id: 'b', resourceId: 'host-b', pending: true }],
    ]), lastSessionByResource: new Map(), sessionFocusHistory: [] };
    activateSession(state, 'a');
    activateSession(state, 'b');
    expect(state.lastSessionByResource.has('host-b')).toBe(false);
    removeSession(state, 'b');
    expect(state.selectedId).toBe('host-a');
    expect(state.activeSessionId).toBe('a');
    expect(state.sessionFocusHistory).toEqual(['a']);
    removeSession(state, 'a');
    expect(state.activeSessionId).toBeNull();
    expect(state.lastSessionByResource.size).toBe(0);
  });
  it('prefers the last live session for a resource', () => {
    const sessions = new Map([
      ['one', { id: 'one', resourceId: 'host', closed: false }],
      ['two', { id: 'two', resourceId: 'host', closed: false }],
    ]);
    expect(preferredSessionForResource(sessions, new Map([['host', 'one']]), 'host')?.id).toBe('one');
  });

  it('orders tabs from their rendered order and keeps omitted sessions', () => {
    const sessions = new Map([['one', { id: 'one' }], ['two', { id: 'two' }], ['three', { id: 'three' }]]);
    expect([...orderSessions(sessions, ['three', 'one']).keys()]).toEqual(['three', 'one', 'two']);
  });

  it('replaces a reconnected session without changing its tab position', () => {
    const sessions = new Map([['one', { id: 'one' }], ['closed', { id: 'closed' }], ['three', { id: 'three' }]]);
    const replacement = { id: 'reconnected' };
    const result = replaceSession(sessions, 'closed', replacement);

    expect([...result.keys()]).toEqual(['one', 'reconnected', 'three']);
    expect(result.get('reconnected')).toBe(replacement);
  });

  it('tracks focus history without duplicates', () => {
    const history = rememberFocus(['one', 'two'], 'one');
    expect(history).toEqual(['two', 'one']);
    expect(lastFocusedSessionId(history, new Map([['two', {}]]))).toBe('two');
  });

  it('maps closed-session control shortcuts without intercepting normal keys', () => {
    expect(closedSessionShortcut({ type: 'keydown', key: 'd', ctrlKey: true })).toBe('close');
    expect(closedSessionShortcut({ type: 'keydown', key: 'R', ctrlKey: true })).toBe('reconnect');
    expect(closedSessionShortcut({ type: 'keydown', key: 'r', metaKey: true })).toBe('');
    expect(closedSessionShortcut({ type: 'keydown', key: 'd', ctrlKey: true, repeat: true })).toBe('');
  });
});
