import { removeSession } from '../session-state.js';
import { terminalKindLabel } from '../terminal-tabs/model.js';

function safeText(value) {
  return String(value ?? '').replace(/[\x00-\x1f\x7f-\x9f]/g, ' ').replace(/\s+/g, ' ').trim();
}

export function createSessionLifecycle({ state, terminals, output, files, pluginActive = () => false, stopNative, confirmStop, notify, refresh }) {
  function dispose(session) {
    files.forgetTab(session.resourceId, session.id);
    removeSession(state, session.id);
    output.discard(session.id);
    terminals.dispose(session);
  }

  function remove(id) {
    const session = state.sessions.get(id);
    if (!session) return;
    dispose(session);
    refresh(true);
  }

  async function stop(id, { confirmedDelete = false } = {}) {
    const session = state.sessions.get(id);
    if (!session) return;
    if (!confirmedDelete && files.isActive(id) && !await confirmStop()) return;
    if (state.sessions.get(id) !== session) return;
    remove(id);
    if (session.kind !== 'webapp' && !session.pending && !session.closed) {
      await stopNative(id);
      notify(`${terminalKindLabel(session.kind)} session disconnected: ${session.title}.`);
    }
  }

  function finish(session, notice) {
    session.closed = true;
    session.pending = false;
    session.element?.classList.remove('pending-pane');
    session.element?.classList.add('closed-pane');
    if (session.terminal) {
      session.terminal.options.disableStdin = true;
      session.terminal.write(`\r\n${notice}\r\n\x1b[90m[Ctrl+D close tab | Ctrl+R reconnect]\x1b[0m\r\n`);
      session.terminal.scrollToBottom();
    }
    if (state.lastSessionByResource.get(session.resourceId) === session.id) {
      state.lastSessionByResource.delete(session.resourceId);
    }
  }

  function closed(id, message) {
    const session = state.sessions.get(id);
    if (!session) return output.discard(id);
    if (session.closed) return;
    output.flush(id);
    finish(session, `[Session closed: ${safeText(message || terminalKindLabel(session.kind) + ' session closed')}]`);
    refresh(false);
  }

  function failed(id, hostname, target, message) {
    const session = state.sessions.get(id);
    if (!session) return;
    if (!session.terminal) {
      const view = terminals.createTerminal(id, 'ssh', true);
      session.element?.remove();
      Object.assign(session, view);
    }
    session.kind = 'ssh';
    if (!session.ordinal) session.title = hostname;
    session.target = target;
    finish(session, `\x1b[31m[Connection failed]\x1b[0m ${safeText(message)}`);
    refresh(id === state.activeSessionId);
  }

  function clearPending(exceptResourceId) {
    for (const session of state.sessions.values()) {
      if (session.pending && session.resourceId !== exceptResourceId && !files.hasTab(session.id) && !pluginActive(session)) dispose(session);
    }
  }

  function clearAll() {
    for (const session of state.sessions.values()) dispose(session);
    output.clear();
    state.lastSessionByResource.clear();
    state.sessionFocusHistory = [];
    state.activeSessionId = null;
    refresh(true);
  }

  return { remove, stop, closed, failed, clearPending, clearAll };
}
