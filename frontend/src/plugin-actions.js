import { errorDetail, isAuthError } from './ssh-errors.js';

export function toolbarActions(plugins, context, connected, active) {
  return plugins.filter(p => p.enabled && p.available && p.action?.placement === 'session-toolbar'
    && p.action.context === context).map(p => {
    const open = active(p.id);
    const disabled = !open && !connected && p.action.connection === 'existing';
    const title = disabled ? p.action.requiresHint || ('Connect via SSH to use ' + p.name) : p.name;
    return { ...p, disabled, title, badge: open && p.action.badge };
  });
}

export function createPluginToolbar({ state, tools, api, selected, isLocal, icon, prompt, auth, connect, notify, onChange }) {
  const windows = new Set();
  const opening = new Set();
  const key = (plugin, id) => JSON.stringify([plugin, id]);
  let plugins = [];
  function activeNames(tab) {
    return plugins.filter(p => windows.has(key(p.id, tab.tabId)) || opening.has(key(p.id, tab.tabId)))
      .map(p => p.name);
  }

  async function invoke(p, tab, resource, sessionId) {
    const owner = tab.tabId;
    const token = key(p.id, owner);
    if (opening.has(token)) return;
    const run = async input => {
      if (opening.has(token)) return;
      opening.add(token);
      render();
      try {
        await prompt(data => api.openPluginWindow(p.id, owner, sessionId, data),
          { ...input, resourceId: resource.id }, resource);
      } finally {
        opening.delete(token);
        render();
      }
    };
    try {
      await run(sessionId || p.action.connection === 'none' ? {} : auth(resource));
    } catch (error) {
      const message = errorDetail(error);
      if (!sessionId && p.action.connection === 'on-demand' && (isAuthError(error) || /passphrase|encrypted private key/i.test(message))
          && state.activeSessionId === tab.id && state.selectedId === resource.id) {
        await connect(message, 'error', tab.id, { name: p.name, run });
      } else notify(message, 'error');
    }
  }

  function render() {
    tools.replaceChildren();
    const tab = state.sessions.get(state.activeSessionId);
    const current = selected();
    if (!tab || !current || current.type === 'webapp' || tab.resourceId !== current.resource.id) return;
    const context = isLocal(current.resource) ? 'local' : 'ssh';
    const sessionId = tab.kind === 'ssh' && !tab.closed && !tab.pending ? tab.id : '';
    const active = id => windows.has(key(id, tab.tabId));
    const list = tab.pending ? tab.element?.querySelector('.pending-plugins') : null;
    list?.replaceChildren();
    for (const p of toolbarActions(plugins, context, Boolean(sessionId), active)) {
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'secondary icon-action';
      button.append(icon(p.action.icon));
      button.title = p.title;
      button.setAttribute('aria-label', p.name);
      button.classList.toggle('plugin-window-open', p.badge);
      button.disabled = p.disabled || opening.has(key(p.id, tab.tabId));
      button.onclick = () => invoke(p, tab, current.resource, sessionId).catch(e => notify(errorDetail(e), 'error'));
      tools.append(button);
      if (list && active(p.id)) {
        const recall = document.createElement('button');
        recall.type = 'button';
        recall.append(icon(p.action.icon), p.name);
        recall.disabled = button.disabled;
        recall.onclick = button.onclick;
        list.append(recall);
      }
    }
  }

  function windowChanged({ id, plugin, open }) {
    if (open) windows.add(key(plugin, id));
    else windows.delete(key(plugin, id));
    render();
    onChange();
  }
  async function refresh() {
    const inventory = await api.getPluginInventory();
    plugins = inventory.plugins ?? [];
    render();
    return inventory;
  }
  return { render, refresh, windowChanged, activeNames, hasTab: tab => activeNames(tab).length > 0 };
}
