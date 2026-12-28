import { isLocalResource } from '../features/resources/model.js';
import { isAuthError } from '../ssh-errors.js';
import { connectErrorMessage, isAuthMessage } from './messages.js';
import { connectPanelData } from './connect-model.js';
import { loadTunnelPreference, saveTunnelPreference } from '../tunnel-preferences.js';
import { tunnelLabel, tunnelPanelData } from '../tunnels/model.js';

export function createConnectionPanels({
  state, findResource, quickConnect, connectPanel, tunnelPanel, withBusy, writeNotice, startSSHSessionWithHostKeyPrompt,
  attachStartedSession, refreshHosts, scheduleTerminalFit, tunnelForTab, startingTunnels, renderTunnelStatus, startSSHTunnelWithHostKeyPrompt,
  storage, renderSidebar, loadKeys, hasSavedPasswordFor, realSessionsForResource, restoreTerminalFocusAfterOverlay, loadTunnels,
}) {
  async function submitConnect({ resourceId, input, reconnectId, action }) {
    const selected = findResource(resourceId)?.resource;
    if (!selected) return;
    if (isLocalResource(selected)) {
      await quickConnect(selected);
      closeConnectPanel();
      return;
    }
    await withBusy(async () => {
      state.retryKeys.delete(resourceId);
      const target = `${selected.user}@${selected.ip || selected.hostname}:${selected.port}`;
      connectPanel.setStatus('', '');
      writeNotice(`Connecting to ${target} ...`);
      try {
        if (action) {
          await action.run(input);
          closeConnectPanel();
          await refreshHosts();
          return;
        }
        const sessionID = await startSSHSessionWithHostKeyPrompt({
          ...input,
          resourceId: selected.id,
        }, selected, 'Trust and connect');
        await attachStartedSession(sessionID, selected, 'ssh', reconnectId);
        closeConnectPanel();
        await refreshHosts();
        scheduleTerminalFit();
      } catch (error) {
        if (input.keyName) state.retryKeys.set(resourceId, { method: 'key', keyName: input.keyName });
        else if (input.privateKeyPath) state.retryKeys.set(resourceId, { method: 'path', privateKeyPath: input.privateKeyPath });
        const message = connectErrorMessage(error, selected);
        connectPanel.setStatus(message, 'error');
        writeNotice(message);
        if (isAuthError(error)) connectPanel.focusAuth();
      }
    });
  }

  async function submitTunnel({ resourceId, input }) {
    const selected = findResource(resourceId)?.resource;
    if (!selected) return;
    if (isLocalResource(selected)) return;

    const owner = state.sessions.get(state.activeSessionId);
    if (!owner || owner.resourceId !== selected.id) return;
    const active = tunnelForTab(owner);
    if (active) {
      writeNotice(`Tunnel already active on ${active.localAddress}.`);
      renderTunnelStatus();
      return;
    }
    await withBusy(async () => {
      startingTunnels.add(owner.tabId);
      try {
        const tunnel = await startSSHTunnelWithHostKeyPrompt({ ...input, tabId: owner.tabId }, selected);
        state.tunnels.set(tunnel.tunnelId, tunnel);
        saveTunnelPreference(storage, selected.id, input);
        tunnelPanel.markPasswordSaved(input.savePassword === true);
        await refreshHosts();
        renderSidebar();
        renderTunnelStatus();
        writeNotice(`${tunnelLabel(tunnel.type)} active on ${tunnel.localAddress}.`);
      } catch (error) {
        writeNotice(connectErrorMessage(error, selected));
      } finally {
        startingTunnels.delete(owner.tabId);
      }
    });
  }

  async function openConnectPanel(statusMessage = '', statusKind = '', reconnectId = '', action = null) {
    const selected = findResource(state.selectedId)?.resource;
    if (!selected) return;
    if (isLocalResource(selected)) {
      await quickConnect(selected);
      return;
    }

    await loadKeys();
    const hasSavedPassword = await hasSavedPasswordFor(selected);
    const realSessionCount = realSessionsForResource(selected.id).length;
    if (reconnectId && state.activeSessionId !== reconnectId) return;
    const retry = state.retryKeys.get(selected.id);
    connectPanel.open({ reconnectId, action, ...connectPanelData({
      resource: retry ? { ...selected, auth: retry } : selected,
      keys: state.keys,
      sessionCount: realSessionCount,
      hasSavedPassword,
      statusMessage,
      statusKind,
      forcePassword: !retry && statusKind === 'error'
        && isAuthMessage(statusMessage)
        && (!selected.auth?.method || selected.auth.method === 'password'),
    }) });
  }

  function closeConnectPanel() {
    connectPanel.close();
    restoreTerminalFocusAfterOverlay();
  }

  async function openTunnelPanel() {
    const selected = findResource(state.selectedId)?.resource;
    if (!selected) return;
    if (isLocalResource(selected)) return;

    const owner = state.sessions.get(state.activeSessionId);
    if (!owner || owner.resourceId !== selected.id) return;
    await loadKeys();
    await loadTunnels();
    const preference = loadTunnelPreference(storage, selected.id);
    const hasSavedPassword = await hasSavedPasswordFor(selected);
    if (state.sessions.get(state.activeSessionId)?.tabId !== owner.tabId) return;
    tunnelPanel.open(tunnelPanelData({
      resource: selected,
      keys: state.keys,
      preference,
      hasSavedPassword,
      tunnel: tunnelForTab(owner),
    }));
  }

  function closeTunnelPanel() {
    tunnelPanel.close();
    restoreTerminalFocusAfterOverlay();
  }

  return { submitConnect, submitTunnel, openConnectPanel, closeConnectPanel, openTunnelPanel, closeTunnelPanel };
}
