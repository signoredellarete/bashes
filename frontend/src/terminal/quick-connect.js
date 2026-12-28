// Starting a session and refreshing the resource catalogue are separate operations.
export function createQuickConnect({
  state, runConnection, isLocal, startLocal, startSSH, attach, pendingFor, remove,
  failed, promptAuth, refreshHosts, notify, describeError, isAuthError,
}) {
  return (resource, { failureSessionID = '' } = {}) => runConnection(resource.id, async () => {
    const local = isLocal(resource);
    const targetId = failureSessionID || pendingFor(resource.id)?.id;
    notify(local ? 'Starting local shell ...' : `Connecting to ${resource.user}@${resource.ip || resource.hostname}:${resource.port} ...`);
    let id;
    try {
      id = local ? await startLocal() : await startSSH(resource);
      await attach(id, resource, local ? 'local' : 'ssh', targetId);
    } catch (error) {
      const message = describeError(error, resource);
      notify(message);
      const tab = state.sessions.get(targetId);
      if (local) {
        if (!failureSessionID && tab) remove(tab.id);
      } else if (isAuthError(error)) {
        if (state.selectedId === resource.id && (!failureSessionID || state.activeSessionId === failureSessionID)) {
          await promptAuth(message, 'error', failureSessionID);
        }
      } else if (tab) {
        failed(tab.id, resource, message);
      }
      return null;
    }
    if (!local) {
      try {
        await refreshHosts();
      } catch (error) {
        notify(`Connected, but could not refresh the host list: ${error?.message ?? error}`, 'error');
      }
    }
    return id;
  });
}
