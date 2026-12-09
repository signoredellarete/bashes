import { settingsPanelData } from './model.js';
import {
  clampNumber,
  DEFAULT_TERMINAL_FONT_FAMILY,
  DEFAULT_TERMINAL_FONT_SIZE,
  DEFAULT_TERMINAL_SCROLLBACK,
  terminalAppearancePreview,
} from '../terminal-settings.js';

export function createSettingsController({
  state,
  panel,
  fontOptions,
  limits,
  loadBrowserSettings,
  saveBrowserSettings,
  persistTerminalSettings,
  applyTerminalSettings,
  restoreFocus,
  notifyError,
  notifySuccess,
}) {
  function data() {
    return settingsPanelData(state, fontOptions, limits);
  }

  async function open() {
    try {
      await loadBrowserSettings();
    } catch (error) {
      notifyError(`Could not load settings: ${errorMessage(error)}`);
    }
    await panel.open(data());
  }

  function close({ restore = true } = {}) {
    if (restore) applyTerminalSettings(state, { focus: false });
    panel.close();
    restoreFocus();
  }

  function render() {
    panel.update(data());
  }

  function preview(values) {
    applyTerminalSettings(terminalAppearancePreview(
      state,
      values.terminalFontSize,
      values.terminalFontFamily,
    ), { focus: false });
  }

  async function submit(values) {
    state.terminalFontSize = clampNumber(
      values.terminalFontSize,
      limits.min,
      limits.max,
      DEFAULT_TERMINAL_FONT_SIZE,
    );
    state.terminalScrollback = clampNumber(values.terminalScrollback, 1000, 500000, DEFAULT_TERMINAL_SCROLLBACK);
    state.terminalFontFamily = values.terminalFontFamily || DEFAULT_TERMINAL_FONT_FAMILY;
    state.terminalCopyOnSelect = values.terminalCopyOnSelect;
    try {
      state.webAppBrowserSettings = await saveBrowserSettings({
        preferredBrowserId: values.webAppBrowser,
        customBrowserPath: values.customBrowserPath.trim(),
      });
    } catch (error) {
      notifyError(`Could not save browser settings: ${errorMessage(error)}`);
      return false;
    }
    persistTerminalSettings(state);
    applyTerminalSettings(state);
    notifySuccess('Settings saved.');
    close({ restore: false });
    return true;
  }

  function adjustFontSize(delta) {
    state.terminalFontSize = clampNumber(
      state.terminalFontSize + delta,
      limits.min,
      limits.max,
      DEFAULT_TERMINAL_FONT_SIZE,
    );
    persistTerminalSettings(state);
    applyTerminalSettings(state);
    if (panel.isOpen()) render();
  }

  return { adjustFontSize, close, open, preview, render, submit };
}

function errorMessage(error) {
  return error?.message ?? String(error);
}
