import { expect, it, vi } from 'vitest';
import { createResourceSaves } from './save-controller.js';

function fixture() {
  const saved = { id: 'new', hostname: 'server', type: 'vm', name: 'Docs' };
  const deps = {
    api: Object.fromEntries(['addHost', 'addSubsystem', 'addWebApp', 'updateResource', 'updateWebApp']
      .map(key => [key, vi.fn().mockResolvedValue(saved)])),
    run: task => task(), find: () => ({ resource: saved }), sessions: vi.fn(() => []),
    closeHost: vi.fn(), closeApp: vi.fn(), refresh: vi.fn(), select: vi.fn(), reveal: vi.fn(), renderTabs: vi.fn(), notify: vi.fn(),
  };
  return { ...deps, saved, ...createResourceSaves(deps) };
}

it.each(['host', 'subsystem', 'webapp'])('selects and reveals a newly saved %s after refresh', async mode => {
  const f = fixture();
  if (mode === 'webapp') await f.submitWebApp({ input: {} });
  else await f.submitResource({ mode, input: {}, parentId: 'parent' });
  if (mode === 'subsystem') expect(f.api.addSubsystem).toHaveBeenCalledWith('parent', {});
  expect(f.refresh.mock.invocationCallOrder[0]).toBeLessThan(f.select.mock.invocationCallOrder[0]);
  expect(f.select).toHaveBeenCalledWith(f.saved);
  expect(f.reveal).toHaveBeenCalledWith('new');
});

it('keeps session ordinals and selection when editing a host', async () => {
  const f = fixture();
  const tabs = [{ ordinal: 1 }, { ordinal: 2 }];
  f.sessions.mockReturnValue(tabs);
  await f.submitResource({ mode: 'edit', editId: 'old', input: { hostname: 'renamed', user: 'user', port: 22 } });
  expect(tabs.map(tab => tab.title)).toEqual(['renamed', 'renamed #2']);
  expect(f.select).not.toHaveBeenCalled();
});

it('leaves the form open after a failed save', async () => {
  const f = fixture();
  f.api.addWebApp.mockRejectedValue(Error('write failed'));
  await expect(f.submitWebApp({ input: {} })).rejects.toThrow('write failed');
  expect(f.closeApp).not.toHaveBeenCalled();
  expect(f.refresh).not.toHaveBeenCalled();
});
