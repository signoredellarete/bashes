import { errorDetail, isAuthError } from '../ssh-errors.js';
import { connectErrorMessage } from '../connections/messages.js';
import { webAppAuthPanelData } from './auth-model.js';
import { webAppPanelData } from './panel-model.js';

export function createWebAppController({
  state, api, webAppPanel, webAppAuthPanel, openURL, resourceTagCatalog, showAppModal, writeNotice,
  restoreTerminalFocusAfterOverlay, findResource, withBusy, renderSidebar, renderSelection, renderTabs,
  authInputFromPreference, launchWebAppWithHostKeyPrompt, promoteWebAppTab, loadKeys,
}) {
  async function loadWebAppBrowserSettings() {
    const [browsers, settings] = await Promise.all([api.listWebAppBrowsers(), api.getWebAppBrowserSettings()]);
    state.webAppBrowsers = browsers ?? [];
    state.webAppBrowserSettings = settings ?? { preferredBrowserId: '', customBrowserPath: '' };
  }

  async function openWebAppPanel(webApp = null) {
    try {
      await loadWebAppBrowserSettings();
    } catch (error) {
      writeNotice(`Could not detect Web App browsers: ${errorDetail(error)}`, 'error');
      return;
    }
    if (!webApp && state.webAppBrowsers.length === 0 && !state.webAppBrowserSettings.customBrowserPath) {
      showAppModal({
        kicker: 'Web App Browser',
        title: 'A supported browser is required',
        message: 'Install Firefox, Chrome, Chromium, or Microsoft Edge before adding a Web App.',
        primaryLabel: 'Firefox',
        primaryAction: () => openURL('https://www.mozilla.org/firefox/new/'),
        secondaryLabel: 'Chrome',
        secondaryAction: () => openURL('https://www.google.com/chrome/'),
      });
      return;
    }

    webAppPanel.open(webAppPanelData({
      webApp,
      hosts: state.hosts,
      catalog: resourceTagCatalog(),
    }));
  }

  function closeWebAppPanel() {
    webAppPanel.close();
    restoreTerminalFocusAfterOverlay();
  }

  async function openSelectedWebApp() {
    const selected = findResource(state.selectedId);
    if (selected?.type !== 'webapp') return;
    await launchWebApp(selected.resource);
  }

  async function toggleSelectedWebAppTunnel() {
    const selected = findResource(state.selectedId);
    if (selected?.type !== 'webapp') return;
    const runtime = state.webAppRuntimes.get(selected.resource.id);
    if (!runtime?.tunnel) return;

    await withBusy(async () => {
      const updated = runtime.tunnelActive
        ? await api.stopWebAppTunnel(selected.resource.id)
        : await api.startWebAppTunnel(selected.resource.id);
      state.webAppRuntimes.set(selected.resource.id, updated);
      writeNotice(`${updated.tunnelActive ? 'Started' : 'Stopped'} Web App tunnel on 127.0.0.1:${updated.socksPort}.`);
      renderSidebar();
      renderSelection();
    });
  }

  async function launchWebApp(webApp, auth = null, { promptAuth = true } = {}) {
    const gateway = webApp.connectionMode === 'tunnel'
      ? findResource(webApp.gatewayResourceId)?.resource
      : null;
    const input = {
      webAppId: webApp.id,
      ...(gateway ? auth ?? authInputFromPreference(gateway) : {}),
      trustHostKey: gateway ? auth?.trustHostKey ?? false : false,
    };
    return await withBusy(async () => {
      try {
        const runtime = await launchWebAppWithHostKeyPrompt(input, gateway);
        state.webAppRuntimes.set(webApp.id, runtime);
        promoteWebAppTab(webApp);
        writeNotice(`Opened ${webApp.name} in ${runtime.browser}.`);
        renderSidebar();
        renderTabs();
        renderSelection();
        return true;
      } catch (error) {
        const detail = errorDetail(error);
        if (/supported browser|selected browser|browser.*not installed/i.test(detail)) {
          showAppModal({
            kicker: 'Web App Browser',
            title: 'A supported browser is required',
            message: detail,
            primaryLabel: 'Firefox',
            primaryAction: () => openURL('https://www.mozilla.org/firefox/new/'),
            secondaryLabel: 'Chrome',
            secondaryAction: () => openURL('https://www.google.com/chrome/'),
          });
          return false;
        }
        if (gateway && isAuthError(error)) {
          const message = connectErrorMessage(error, gateway);
          if (promptAuth) await openWebAppAuthPanel(webApp, gateway, message);
          else {
            webAppAuthPanel.setStatus(message, 'error');
            webAppAuthPanel.focusAuth();
          }
          return false;
        }
        if (gateway && !promptAuth) {
          webAppAuthPanel.setStatus(connectErrorMessage(error, gateway), 'error');
          return false;
        }
        writeNotice(gateway ? connectErrorMessage(error, gateway) : `Could not open ${webApp.name}: ${detail}`, 'error');
        return false;
      }
    });
  }


  async function openWebAppAuthPanel(webApp, gateway, message = '') {
    await loadKeys();
    let hasSavedPassword = false;
    if (gateway.auth?.method === 'password') {
      try {
        hasSavedPassword = await api.hasSavedPassword(gateway.id);
      } catch {
        // The keyring error is reported if the user explicitly requests password storage.
      }
    }
    webAppAuthPanel.open(webAppAuthPanelData({
      webApp,
      gateway,
      keys: state.keys,
      hasSavedPassword,
      message,
    }));
  }

  async function submitWebAppAuth({ webAppId, gatewayId, auth }) {
    const webApp = findResource(webAppId)?.resource;
    const gateway = findResource(gatewayId)?.resource;
    if (!webApp || !gateway) return;
    webAppAuthPanel.setStatus('', '');
    try {
      const opened = await launchWebApp(webApp, auth, { promptAuth: false });
      if (opened) closeWebAppAuthPanel();
    } catch (error) {
      const message = connectErrorMessage(error, gateway);
      webAppAuthPanel.setStatus(message, 'error');
      if (isAuthError(error)) webAppAuthPanel.focusAuth();
    }
  }

  function closeWebAppAuthPanel() {
    webAppAuthPanel.close();
    restoreTerminalFocusAfterOverlay();
  }

  return { loadWebAppBrowserSettings, openWebAppPanel, closeWebAppPanel, openSelectedWebApp, toggleSelectedWebAppTunnel, launchWebApp, submitWebAppAuth, closeWebAppAuthPanel };
}
