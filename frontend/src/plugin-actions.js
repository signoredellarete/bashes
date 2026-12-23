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

export function createPluginToolbar({ state, tools, api, selected, isLocal, icon, prompt, auth, connect, notify }) {
  const windows = new Set();
  const opening = new Set();
  const key = (plugin, id) => JSON.stringify([plugin, id]);
  let plugins = [];
  let nextTab = 0;

  function hasTab(tab) {
    return plugins.some(p => windows.has(key(p.id, tab.pluginTabId)) || opening.has(key(p.id, tab.pluginTabId)));
  }

  async function invoke(p, tab, resource, sessionId) {
    const owner = tab.pluginTabId ??= String(++nextTab);
    const token = key(p.id, owner);
    if (opening.has(token)) return;
    const run = input => prompt(
      data => api.openPluginWindow(p.id, owner, sessionId, data),
      { ...input, resourceId: resource.id }, resource);
    opening.add(token);
    render();
    try {
      await run(sessionId || p.action.connection === 'none' ? {} : auth(resource));
    } catch (error) {
      const message = errorDetail(error);
      if (!sessionId && p.action.connection === 'on-demand' && (isAuthError(error) || /passphrase|encrypted private key/i.test(message))
          && state.activeSessionId === tab.id && state.selectedId === resource.id) {
        await connect(message, 'error', tab.id, { name: p.name, run });
      } else notify(message, 'error');
    } finally {
      opening.delete(token);
      render();
    }
  }

  function render() {
    tools.replaceChildren();
    const tab = state.sessions.get(state.activeSessionId);
    const current = selected();
    if (!tab || !current || current.type === 'webapp' || tab.resourceId !== current.resource.id) return;
    const context = isLocal(current.resource) ? 'local' : 'ssh';
    const sessionId = tab.kind === 'ssh' && !tab.closed && !tab.pending ? tab.id : '';
    const active = id => windows.has(key(id, tab.pluginTabId));
    for (const p of toolbarActions(plugins, context, Boolean(sessionId), active)) {
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'secondary icon-action';
      button.append(icon(p.action.icon));
      button.title = p.title;
      button.setAttribute('aria-label', p.name);
      button.classList.toggle('plugin-window-open', p.badge);
      button.disabled = p.disabled || opening.has(key(p.id, tab.pluginTabId));
      button.onclick = () => invoke(p, tab, current.resource, sessionId).catch(e => notify(errorDetail(e), 'error'));
      tools.append(button);
    }
  }

  function windowChanged({ id, plugin, open }) {
    if (open) windows.add(key(plugin, id));
    else windows.delete(key(plugin, id));
    render();
  }
  async function refresh() {
    const inventory = await api.getPluginInventory();
    plugins = inventory.plugins ?? [];
    render();
    return inventory;
  }
  return { render, refresh, windowChanged, hasTab };
}
