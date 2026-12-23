import { it, expect } from 'vitest';
import { toolbarActions } from './plugin-actions.js';

const plugin = { id: 'test', name: 'Test', available: true, enabled: true,
  action: { placement: 'session-toolbar', context: 'ssh', connection: 'existing', badge: true } };

it('hides disabled, unavailable or out-of-context plugins', () => {
  const list = [{ ...plugin, enabled: false }, { ...plugin, available: false }, { ...plugin, action: null }];
  expect(toolbarActions(list, 'ssh', true, () => false)).toEqual([]);
  expect(toolbarActions([plugin], 'local', true, () => false)).toEqual([]);
});

it('keeps focus available for an open window even after disconnect', () => {
  const actions = (connected, open) => toolbarActions([plugin], 'ssh', connected, () => open)[0];
  expect(actions(false, false)).toMatchObject({ disabled: true, title: 'Connect via SSH to use Test' });
  expect(actions(true, false)).toMatchObject({ disabled: false, badge: false });
  expect(actions(false, true)).toMatchObject({ disabled: false, badge: true });
});

it.each(['on-demand', 'none'])('allows %s before connection', connection => {
  const p = { ...plugin, action: { ...plugin.action, connection } };
  expect(toolbarActions([p], 'ssh', false, () => false)[0].disabled).toBe(false);
});
