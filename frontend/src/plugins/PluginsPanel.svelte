<script>
  import iconX from '@tabler/icons/outline/x.svg?raw';
  let { load, save, restoreFocus, notifyError } = $props();
  let visible = $state(false);
  let busy = $state(false);
  let pluginDirectory = $state('');
  let plugins = $state([]);
  let original = [];
  export function isOpen() { return visible; }
  export async function open() {
    if (busy || visible) return;
    busy = true;
    try {
      const inventory = await load();
      pluginDirectory = inventory.directory;
      original = inventory.plugins ?? [];
      plugins = original.map(plugin => ({ ...plugin }));
      visible = true;
    } catch (error) {
      notifyError('Could not load plugins: ' + (error?.message ?? error));
    } finally { busy = false; }
  }
  export function close() {
    if (busy) return;
    visible = false;
    restoreFocus();
  }
  async function submit(event) {
    event.preventDefault();
    if (busy) return;
    busy = true;
    try {
      if (await save(original, plugins)) {
        visible = false;
        restoreFocus();
      }
    } finally { busy = false; }
  }
</script>

<section id="plugins-panel" class="slide-panel" class:open={visible} hidden={!visible}>
  <button class="panel-scrim" type="button" aria-label="Close plugins" onclick={close}></button>
  <form id="plugins-form" class="panel-card" onsubmit={submit}>
    <header class="panel-header">
      <div><p class="eyebrow">Bashes</p><h3>Plugins</h3></div>
      <button class="close-panel" type="button" title="Close" onclick={close}>{@html iconX}</button>
    </header>
    <fieldset class="settings-group" disabled={busy}>
      <legend>Installed plugins</legend>
      <p class="settings-group-note">
        {#if pluginDirectory}Directory: <code>{pluginDirectory}</code>{:else}No plugin directory is available.{/if}
      </p>
      {#if plugins.length === 0}
        <p class="settings-empty">No plugins installed.</p>
      {:else}
        <div class="settings-plugin-list">
          {#each plugins as plugin, index}
            <label class:unavailable={!plugin.available} class="settings-plugin-row">
              <input
                type="checkbox"
                bind:checked={plugins[index].enabled}
                disabled={!plugin.id || (!plugin.available && !plugin.enabled)}
              />
              <span class="settings-plugin-copy">
                <strong>{plugin.name}</strong>
                {#if plugin.version}<span class="settings-plugin-version">v{plugin.version}</span>{/if}
                {#if plugin.description}<small>{plugin.description}</small>{/if}
                {#if plugin.permissions?.length}<small>Permissions: {plugin.permissions.join(', ')}</small>{/if}
                {#if plugin.error}<small class="settings-plugin-error">{plugin.error}</small>{/if}
              </span>
            </label>
          {/each}
        </div>
      {/if}
    </fieldset>

    <footer class="panel-actions">
      <button class="secondary" type="button" disabled={busy} onclick={close}>Cancel</button>
      <button type="submit" disabled={busy || !plugins.length}>Save</button>
    </footer>
  </form>
</section>
