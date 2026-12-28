import { activateSession, newTabId, pendingSessionForResource, preferredSessionForResource } from '../session-state.js';
import { isWebAppResource } from '../web-apps/model.js';

export function createTabNavigation({ state, clearPending, createPane, isLocal, target, refresh }) {
  function focus(id) {
    const tab = state.sessions.get(id);
    if (!tab) return;
    if (!tab.pending) clearPending(tab.resourceId);
    activateSession(state, id);
    refresh(true);
    return id;
  }

  function add(tab) {
    state.sessions.set(tab.id, tab);
    activateSession(state, tab.id);
    refresh(false);
    return tab.id;
  }

  function pending(resource) {
    clearPending(resource.id);
    const existing = pendingSessionForResource(state.sessions, resource.id);
    if (existing) return focus(existing.id);
    const id = newTabId();
    return add({
      id, tabId: id, resourceId: resource.id, title: `${resource.hostname} new`, target: target(resource),
      element: createPane(id, isLocal(resource) ? 'Ready to start local shell'
        : `Ready to connect to ${resource.user}@${resource.ip || resource.hostname}:${resource.port}`),
      pending: true, closed: false,
    });
  }

  const webTab = resourceId => state.sessions.get(`webapp-${resourceId}`);
  function webApp(resource, promote = false) {
    clearPending(resource.id);
    const existing = webTab(resource.id);
    if (existing) {
      if (promote) Object.assign(existing, { pending: false, title: resource.name, target: target(resource) });
      return focus(existing.id);
    }
    return add({
      id: `webapp-${resource.id}`, tabId: newTabId(), resourceId: resource.id, title: resource.name, target: target(resource),
      kind: 'webapp', pending: !promote && !state.webAppRuntimes.has(resource.id), closed: false,
    });
  }

  function select(resource) {
    if (isWebAppResource(resource)) return webApp(resource);
    const tab = preferredSessionForResource(state.sessions, state.lastSessionByResource, resource.id);
    return tab ? focus(tab.id) : pending(resource);
  }

  return { focus, pending, select, webTab, promoteWebApp: resource => webApp(resource, true) };
}
