import test from 'node:test';
import assert from 'node:assert/strict';
import { setImmediate } from 'node:timers/promises';
import { filePicker } from './file-search.js';

function search(list) {
  const picker = {
    onDidAccept(fn) { this.accept = fn; return { dispose() {} }; },
    hide() { this.hidden = true; },
    selectedItems: [],
  };
  const handle = filePicker(picker, '/', list, async path => { picker.opened = path; },
    error => { picker.error = error; });
  return { picker, handle };
}

test('opens the selected file among duplicate names and skips inaccessible folders', async () => {
  const { picker } = search(async dir => {
    if (dir === '/private') throw Error('permission denied');
    if (dir === '/') return [{ Name: 'private', Directory: true }, { Name: 'src', Directory: true }, { Name: 'notes' }];
    return [{ Name: 'notes' }];
  });
  await setImmediate();
  assert.equal(picker.busy, false);
  assert.match(picker.title, /Partial results/);
  assert.deepEqual(picker.items.map(item => item.path), ['/notes', '/src/notes']);
  assert.equal(picker.opened, undefined);
  picker.selectedItems = [picker.items[1]];
  picker.accept();
  assert.equal(picker.opened, '/src/notes');
});

test('closing the picker stops traversal after the pending listing', async () => {
  const calls = [];
  const { handle } = search(async dir => {
    calls.push(dir);
    return [{ Name: 'next', Directory: true }];
  });
  handle.dispose();
  await setImmediate();
  assert.deepEqual(calls, ['/']);
});

test('reports a partial list at the file limit', async () => {
  const { picker } = search(async () => Array.from({ length: 10001 }, (_, i) => ({ Name: String(i) })));
  await setImmediate();
  assert.equal(picker.items.length, 10000);
  assert.match(picker.title, /limit reached/);
});
