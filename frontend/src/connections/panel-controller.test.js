import { expect, it, vi } from 'vitest';
import { createConnectionPanels } from './panel-controller.js';

it('retains only the failed key choice for the same host without changing saved auth', async () => {
  const state = { selectedId: 'a', keys: [{ name: 'imported' }], retryKeys: new Map() };
  const resources = { a: { id: 'a' }, b: { id: 'b' } };
  const panel = { setStatus: vi.fn(), open: vi.fn(), focusAuth: vi.fn() };
  const controller = createConnectionPanels({
    state, findResource: id => ({ resource: resources[id] }), connectPanel: panel,
    withBusy: fn => fn(), writeNotice: vi.fn(), loadKeys: vi.fn(), hasSavedPasswordFor: () => false,
    realSessionsForResource: () => [], startSSHSessionWithHostKeyPrompt: async () => { throw Error('unable to authenticate'); },
  });
  await controller.submitConnect({ resourceId: 'a', input: { keyName: 'imported', privateKeyPassphrase: 'secret' } });
  expect(state.retryKeys.get('a')).toEqual({ method: 'key', keyName: 'imported' });
  expect(resources.a.auth).toBeUndefined();
  await controller.openConnectPanel();
  expect(panel.open.mock.lastCall[0].values).toMatchObject({ authMethod: 'key', keyChoice: 'bashes:imported', privateKeyPassphrase: '' });
  state.selectedId = 'b';
  await controller.openConnectPanel();
  expect(panel.open.mock.lastCall[0].values.authMethod).toBe('agent');
});
