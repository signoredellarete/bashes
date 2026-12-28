import { isLocalResource, resourceIDsForSelection, nestedResourceIDs } from '../features/resources/model.js';

export function createResourceDeletion({
  state, findResource, openConfirmModal, withBusy, webAppTabForResource, removeSessionFromUI, api,
  writeNotice, refreshHosts, sessionsForResource, stopSession, blocked, tunnelsForResource, stopTunnel,
}) {
  async function deleteSelectedResource() {
    const selected = findResource(state.selectedId);
    if (!selected) return;
    if (isLocalResource(selected.resource)) return;
    const inUse = () => selected.type !== 'webapp' && resourceIDsForSelection(selected)
      .some(id => sessionsForResource(id).some(blocked));
    if (inUse()) return;
    if (!(await confirmDeleteResource(selected))) return;

    await withBusy(async () => {
      if (selected.type === 'webapp') {
        const tab = webAppTabForResource(selected.resource.id);
        if (tab) removeSessionFromUI(tab.id);
        await api.deleteWebApp(selected.resource.id);
        writeNotice(`Deleted ${selected.resource.name}.`);
        state.selectedId = state.activeSessionId
          ? state.sessions.get(state.activeSessionId)?.resourceId ?? null
          : null;
        await refreshHosts();
        return;
      }
      if (inUse()) return;
      const resourceIDs = resourceIDsForSelection(selected);
      for (const resourceID of resourceIDs) {
        for (const session of sessionsForResource(resourceID)) {
          await stopSession(session.id, { confirmedDelete: true });
        }
        for (const tunnel of tunnelsForResource(resourceID)) {
          await stopTunnel(tunnel.tunnelId);
        }
      }
      await api.deleteResource(selected.resource.id);
      writeNotice(`Deleted ${selected.resource.hostname}.`);
      if (!state.activeSessionId) state.selectedId = selected.parent?.id ?? null;
      await refreshHosts();
    });
  }

  function confirmDeleteResource(selected) {
    if (selected.type === 'webapp') {
      return openConfirmModal({
        kicker: 'Delete',
        title: `Delete ${selected.resource.name}?`,
        message: 'This action cannot be undone.',
        confirmLabel: 'Delete',
      });
    }
    const subsystemCount = nestedResourceIDs(selected.resource.subsystems ?? []).length;
    const extra = subsystemCount > 0
      ? `\n\nThis will also delete ${subsystemCount} subsystem${subsystemCount === 1 ? '' : 's'}.`
      : '';
    return openConfirmModal({
      kicker: 'Delete',
      title: `Delete ${selected.resource.hostname}?`,
      message: `This action cannot be undone.${extra}`,
      confirmLabel: 'Delete',
    });
  }

  return { deleteSelectedResource };
}
