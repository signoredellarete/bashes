import { activateSession, pendingSessionForResource, realSessionsForResource, replaceSession } from '../session-state.js';

// Keep the previous pane and its Files workspace until the new terminal exists.
export function attachTerminalTab({ state, terminals, files, output }, id, resource, kind, target, reconnectId) {
  const previous = reconnectId ? state.sessions.get(reconnectId) : pendingSessionForResource(state.sessions, resource.id);
  if (reconnectId && (!previous?.closed || previous.resourceId !== resource.id)) {
    throw new Error('The tab to reconnect is no longer available.');
  }
  const ordinal = previous?.ordinal ?? realSessionsForResource(state.sessions, resource.id).length + 1;
  const session = {
    id, resourceId: resource.id, kind, target, ordinal, closed: false,
    title: ordinal > 1 ? `${resource.hostname} #${ordinal}` : resource.hostname,
    ...terminals.createTerminal(id, kind),
  };
  const activate = !reconnectId || state.activeSessionId === previous.id;
  if (previous) {
    session.pluginTabId = previous.pluginTabId;
    state.sessions = replaceSession(state.sessions, previous.id, session);
    state.sessionFocusHistory = state.sessionFocusHistory.map(key => key === previous.id ? id : key);
    if (state.lastSessionByResource.get(resource.id) === previous.id) state.lastSessionByResource.set(resource.id, id);
    files.replaceTab(resource.id, previous.id, id);
    output.discard(previous.id);
    terminals.dispose(previous);
  } else {
    state.sessions.set(id, session);
  }
  output.flush(id);
  if (activate) activateSession(state, id);
  return activate;
}
