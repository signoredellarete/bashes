export function createFileTransferWorkspaceController({
  shell, createElement, mountWorkspace, confirmBackground, confirmCancellation, resolveConflict,
  notify = () => {}, restoreFocus = () => {}, onIndicatorChange = () => {},
}) {
  const workspaces = new Map();
  let visible = null;

  async function open(resource, tabId) {
    const root = shell.workspaceRoot();
    if (!tabId || !root) return false;
    let workspace = workspaces.get(tabId);
    if (!workspace) {
      const element = createElement(resource);
      workspace = { tabId, resourceId: resource.id, element, active: false, disposed: false };
      workspaces.set(tabId, workspace);
      element.addEventListener('bashes-file-transfer-active', (event) => {
        workspace.active = Boolean(event.detail?.active);
        onIndicatorChange();
      });
      root.append(element);
      workspace.ready = Promise.resolve().then(async () => {
        if (workspace.disposed) return;
        const unmount = await mountWorkspace(element, resource, { confirmCancellation, resolveConflict });
        if (workspace.disposed) unmount();
        else workspace.unmount = unmount;
      });
    }

    if (visible) visible.element.hidden = true;
    visible = workspace;
    workspace.element.hidden = false;
    shell.open(`${resource.user}@${resource.ip || resource.hostname}:${resource.port}`);
    onIndicatorChange();
    try {
      await workspace.ready;
      return !workspace.disposed;
    } catch (error) {
      if (!workspace.disposed) dispose(workspace);
      throw error;
    }
  }

  function background() {
    if (!visible) return;
    visible.element.hidden = true;
    visible = null;
    shell.hide();
    restoreFocus();
    onIndicatorChange();
  }

  async function requestClose() {
    const workspace = visible;
    if (!workspace) return true;
    if (workspace.active) {
      if (!await confirmBackground() || visible !== workspace) return false;
      background();
      notify('File transfer continues in background.');
    } else {
      dispose(workspace);
    }
    return true;
  }

  function dispose(workspace) {
    workspace.disposed = true;
    workspaces.delete(workspace.tabId);
    if (visible === workspace) background();
    workspace.unmount?.();
    workspace.element.remove();
    onIndicatorChange();
  }

  function indicator(resourceId, tabId) {
    const workspace = workspaces.get(tabId);
    const backgrounded = Boolean(workspace && workspace.resourceId === resourceId && workspace !== visible);
    return { backgrounded, active: backgrounded && workspace.active };
  }

  function replaceTab(resourceId, previousId, nextId) {
    const workspace = workspaces.get(previousId);
    if (!workspace || workspace.resourceId !== resourceId) return;
    workspaces.delete(previousId);
    workspace.tabId = nextId;
    workspaces.set(nextId, workspace);
  }

  function forgetTab(resourceId, tabId) {
    const workspace = workspaces.get(tabId);
    if (workspace && workspace.resourceId === resourceId) dispose(workspace);
  }

  function closeAll() {
    for (const workspace of workspaces.values()) dispose(workspace);
  }

  return { background, closeAll, forgetTab, indicator, open, replaceTab, requestClose,
    hasTab: tabId => workspaces.has(tabId), isActive: tabId => Boolean(workspaces.get(tabId)?.active) };
}
