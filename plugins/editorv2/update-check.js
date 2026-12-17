export function updateBanner(lookup, banner) {
  banner.querySelector('button').onclick = () => { banner.hidden = true; };
  return updateCheck(lookup, version => {
    banner.querySelector('[role="status"]').textContent =
      `Remote Editor ${version} is available. Close the editor and open Plugins > Manage Plugins in Bashes to update.`;
    banner.hidden = false;
  });
}

// Scope deduplication to this editor window; never poll or interrupt editing.
export function updateCheck(lookup, notify) {
  let pending = false, announced = '';
  return async () => {
    if (pending) return;
    pending = true;
    try {
      const version = await lookup();
      if (version && version !== announced) {
        notify(version);
        announced = version;
      }
    } catch {
      // Offline is normal. The next invocation will retry.
    } finally {
      pending = false;
    }
  };
}
