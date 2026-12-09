export function createFileTransferWorkspaceController({
  shell,
  createElement,
  mountWorkspace,
  confirmBackground,
  confirmCancellation,
  resolveConflict,
  notify = () => {},
  restoreFocus = () => {},
  onIndicatorChange = () => {},
}) {
  const workspaces = new Map();
  let activeResourceId = null;
  let activeTabId = null;

  async function open(resource, tabId) {
    const root = shell.workspaceRoot();
    if (!root) return false;

    shell.open(`${resource.user}@${resource.ip || resource.hostname}:${resource.port}`);
    let workspace = workspaces.get(resource.id);
    if (!workspace) {
      const element = createElement(resource);
      workspace = { active: false, backgroundTabs: new Set(), element, resource, unmount: () => {} };
      element.addEventListener('bashes-file-transfer-active', (event) => {
        workspace.active = Boolean(event.detail?.active);
        renderIndicator();
      });
      root.append(element);
      workspaces.set(resource.id, workspace);
      try {
        workspace.unmount = await mountWorkspace(element, resource, {
          confirmCancellation,
          resolveConflict,
        });
      } catch (error) {
        destroy(resource.id);
        hide();
        throw error;
      }
    }

    show(resource.id, tabId);
    return true;
  }

  async function requestClose() {
    const workspace = workspaces.get(activeResourceId);
    if (workspace?.active) {
      if (!await confirmBackground()) return false;
      background();
      notify('File transfer continues in background.');
      return true;
    }
    if (workspace && !workspace.backgroundTabs.size) destroy(activeResourceId);
    hide();
    return true;
  }

  function background() {
    if (activeTabId != null) workspaces.get(activeResourceId)?.backgroundTabs.add(activeTabId);
    hide();
    renderIndicator();
  }

  function hide() {
    activeResourceId = null;
    activeTabId = null;
    shell.hide();
    restoreFocus();
  }

  function show(resourceId, tabId) {
    for (const [id, workspace] of workspaces) {
      workspace.element.hidden = id !== resourceId;
    }
    activeResourceId = resourceId;
    activeTabId = tabId;
    workspaces.get(resourceId).backgroundTabs.delete(tabId);
    renderIndicator();
  }

  function destroy(resourceId) {
    if (!resourceId) return;
    const workspace = workspaces.get(resourceId);
    if (!workspace) return;
    workspace.unmount?.();
    workspace.element.remove();
    workspaces.delete(resourceId);
    if (activeResourceId === resourceId) {
      activeResourceId = null;
      activeTabId = null;
    }
    renderIndicator();
  }

  function closeAll() {
    for (const resourceId of [...workspaces.keys()]) destroy(resourceId);
    hide();
  }

  function renderIndicator() {
    onIndicatorChange();
  }

  function indicator(resourceId, tabId) {
    const workspace = workspaces.get(resourceId);
    const backgrounded = workspace?.backgroundTabs.has(tabId) ?? false;
    return { backgrounded, active: backgrounded && workspace.active };
  }

  function replaceTab(resourceId, previousId, nextId) {
    const workspace = workspaces.get(resourceId);
    if (workspace?.backgroundTabs.delete(previousId)) workspace.backgroundTabs.add(nextId);
    if (activeResourceId === resourceId && activeTabId === previousId) activeTabId = nextId;
  }

  function forgetTab(resourceId, tabId) {
    workspaces.get(resourceId)?.backgroundTabs.delete(tabId);
    if (activeResourceId === resourceId && activeTabId === tabId) activeTabId = null;
  }

  function snapshot() {
    return {
      activeResourceId,
      backgroundResourceIds: [...workspaces.keys()].filter(id => workspaces.get(id).backgroundTabs.size),
      workspaceResourceIds: [...workspaces.keys()],
    };
  }

  return { background, closeAll, destroy, forgetTab, hide, indicator, open, replaceTab, requestClose, show, snapshot };
}
