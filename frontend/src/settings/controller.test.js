import { describe, expect, it, vi } from 'vitest';
import { createSettingsController } from './controller.js';

function harness(overrides = {}) {
  const state = {
    terminalFontSize: 14,
    terminalScrollback: 100000,
    terminalFontFamily: 'monospace',
    terminalCopyOnSelect: true,
    webAppBrowsers: [],
    webAppBrowserSettings: {},
    pluginInventory: {
      directory: '/plugins',
      plugins: [{ id: 'org.bashes.test', name: 'Test', enabled: false, available: true, permissions: [] }],
    },
  };
  const dependencies = {
    state,
    panel: { open: vi.fn(), close: vi.fn(), update: vi.fn(), isOpen: vi.fn(() => false) },
    fontOptions: [{ label: 'System', value: 'monospace' }],
    limits: { min: 8, max: 36 },
    loadBrowserSettings: vi.fn(),
    getPluginInventory: vi.fn(async () => state.pluginInventory),
    saveBrowserSettings: vi.fn(async (settings) => settings),
    setPluginEnabled: vi.fn(),
    confirmPluginEnable: vi.fn(async () => true),
    persistTerminalSettings: vi.fn(),
    applyTerminalSettings: vi.fn(),
    restoreFocus: vi.fn(),
    notifyError: vi.fn(),
    notifySuccess: vi.fn(),
    ...overrides,
  };
  return { controller: createSettingsController(dependencies), dependencies, state };
}

describe('settings controller', () => {
  it('previews appearance without mutating saved settings', () => {
    const test = harness();
    test.controller.preview({ terminalFontSize: '20', terminalFontFamily: 'JetBrains Mono' });

    expect(test.state.terminalFontSize).toBe(14);
    expect(test.dependencies.applyTerminalSettings).toHaveBeenCalledWith(
      expect.objectContaining({ terminalFontSize: 20, terminalFontFamily: 'JetBrains Mono' }),
      { focus: false },
    );
  });

  it('opens Settings without scanning plugins', async () => {
    const test = harness();
    await test.controller.open();
    expect(test.dependencies.panel.open).toHaveBeenCalledOnce();
    expect(test.dependencies.getPluginInventory).not.toHaveBeenCalled();
  });
});
