import { expect, it, vi } from 'vitest';
import { createKeyController } from './controller.js';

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
