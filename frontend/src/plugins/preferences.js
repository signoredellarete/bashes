export function createPluginPreferences({ setPluginEnabled, confirmPluginEnable, notifyError }) {
  async function applyPlugins(original, requested) {
    const current = new Map(original.map((plugin) => [plugin.id, plugin]));
    const changes = requested.filter((plugin) => plugin.id && current.get(plugin.id)?.enabled !== plugin.enabled);
    const enabling = changes.filter((plugin) => plugin.enabled);
    if (enabling.length > 0 && !await confirmPluginEnable(enabling)) return false;

    const applied = [];
    try {
      for (const plugin of changes) {
        await setPluginEnabled(plugin.id, plugin.enabled);
        applied.push({ id: plugin.id, enabled: !plugin.enabled });
      }
      return true;
    } catch (error) {
      for (const plugin of applied.reverse()) {
        try {
          await setPluginEnabled(plugin.id, plugin.enabled);
        } catch {
          notifyError('Could not restore plugin ' + plugin.id);
        }
      }
      notifyError(`Could not save plugin settings: ${error?.message ?? error}`);
      return false;
    }
  }

  return applyPlugins;
}
