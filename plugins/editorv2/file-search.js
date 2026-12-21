// Bound SFTP traffic on large home directories. List returns regular files
// and directories only; never open files or follow links while searching.
const maxDirectories = 500;
const maxFiles = 10000;

export function filePicker(picker, root, list, open, report) {
  let closed = false;
  const accept = picker.onDidAccept(() => {
    const item = picker.selectedItems[0] ?? picker.activeItems[0];
    if (!item) return;
    picker.hide();
    void open(item.path).catch(report);
  });

  async function scan() {
    const dirs = [root];
    const items = [];
    let skipped = 0;
    let limited = false;
    let lastUpdate = 0;
    for (const dir of dirs) {
      let entries;
      try {
        entries = await list(dir);
      } catch (error) {
        if (closed) return;
        if (dir === root) throw error;
        skipped++;
        continue;
      }
      if (closed) return;
      for (const { Name: name, Directory: directory } of entries) {
        if (!name || name === '.' || name === '..' || name.includes('/')) continue;
        const path = dir === '/' ? '/' + name : dir + '/' + name;
        if (directory) {
          if (dirs.length < maxDirectories) dirs.push(path);
          else limited = true;
        } else {
          items.push({ label: name, description: dir, path });
          if (items.length === maxFiles) break;
        }
      }
      if (items.length === maxFiles) {
        limited = true;
        break;
      }
      if (Date.now() - lastUpdate >= 250) {
        picker.items = items.slice();
        lastUpdate = Date.now();
      }
    }
    picker.items = items;
    if (limited || skipped) {
      picker.title = 'Partial results: ' + [limited && 'search limit reached',
        skipped && skipped + ' folders skipped'].filter(Boolean).join(', ');
    }
  }

  picker.busy = true;
  void scan().catch(report).finally(() => {
    if (!closed) picker.busy = false;
  });
  return { dispose() { closed = true; accept.dispose(); } };
}
