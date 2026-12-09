import { expect, it, vi } from 'vitest';
import { createPluginPreferences } from './preferences.js';

const original = ['a', 'b'].map(id => ({ id, enabled: false }));
const requested = original.map(plugin => ({ ...plugin, enabled: true }));

it('does not change trust when confirmation is declined', async () => {
  const setPluginEnabled = vi.fn();
  const save = createPluginPreferences({ setPluginEnabled, confirmPluginEnable: () => false });
  expect(await save(original, requested)).toBe(false);
  expect(setPluginEnabled).not.toHaveBeenCalled();
});

it('restores previous changes if the next save fails', async () => {
  const setPluginEnabled = vi.fn().mockResolvedValueOnce({}).mockRejectedValueOnce(Error('failed'));
  const save = createPluginPreferences({ setPluginEnabled, confirmPluginEnable: () => true, notifyError: vi.fn() });
  expect(await save(original, requested)).toBe(false);
  expect(setPluginEnabled.mock.calls).toEqual([['a', true], ['b', true], ['a', false]]);
});
