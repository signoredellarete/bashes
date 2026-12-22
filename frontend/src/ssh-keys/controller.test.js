import { expect, it, vi } from 'vitest';
import { createKeyController } from './controller.js';

it('opens on the configured host key instead of the last browsed key', async () => {
  const resource = { id: 'server', auth: { method: 'key', keyName: 'two' } };
  const state = { selectedId: resource.id, selectedKeyValue: 'bashes:one' };
  const panel = { open: vi.fn(), update: vi.fn(), hidePrivate: vi.fn(), setStatus: vi.fn(), setPublicKey: vi.fn() };
  const controller = createKeyController({
    state, sshKeysPanel: panel, findResource: () => ({ resource }),
    api: {
      getSSHKeySettings: async () => ({}),
      getSSHKeyInventory: async () => ({ keys: [{ name: 'one' }, { name: 'two' }, { source: 'system', privateKey: '/key' }] }),
      readSSHPublicKey: async name => name, readSSHPublicKeyPath: async path => path,
    },
  });
  await controller.openKeysPanel();
  expect(state.selectedKeyValue).toBe('bashes:two');
  await controller.selectSSHKey('bashes:one');
  await controller.openKeysPanel();
  expect(state.selectedKeyValue).toBe('bashes:two');
  resource.auth = { method: 'path', privateKeyPath: '/key' };
  await controller.openKeysPanel();
  expect(state.selectedKeyValue).toBe('path:/key');
  resource.auth = { method: 'agent' };
  await controller.openKeysPanel();
  expect(state.selectedKeyValue).toBe('');
});

it('discards a late private-key read after the panel has closed', async () => {
  let finish;
  const panel = { setPrivateKey: vi.fn(), close: vi.fn(), setStatus: vi.fn() };
  const controller = createKeyController({
    state: { keys: [{ name: 'one' }], selectedKeyValue: 'bashes:one' }, sshKeysPanel: panel,
    restoreTerminalFocusAfterOverlay: vi.fn(), api: { readSSHPrivateKey: () => new Promise(resolve => { finish = resolve; }) },
  });
  const reading = controller.showSelectedPrivateKey('bashes:one');
  controller.closeKeysPanel();
  finish('test value');
  await reading;
  expect(panel.setPrivateKey).not.toHaveBeenCalled();
});
