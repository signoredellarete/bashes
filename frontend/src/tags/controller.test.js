import { expect, it, vi } from 'vitest';
import { createTagController } from './controller.js';

it('refreshes persisted tag assignments before restoring the filtered list', async () => {
  const resource = { id: 'host', hostname: 'server', tags: [] };
  const deps = { state: { activeTagFilters: [] }, findResource: () => ({ resource }), withBusy: task => task(),
    api: { setResourceTags: vi.fn() }, refreshHosts: vi.fn(), refreshSelection: vi.fn(), writeNotice: vi.fn() };
  const controller = createTagController(deps);
  await controller.updateResourceTagAssignment('host', 'Ops', true);
  expect(deps.api.setResourceTags).toHaveBeenCalledWith('host', ['Ops']);
  expect(deps.refreshHosts).toHaveBeenCalledOnce();
  controller.toggleTagFilter('Ops');
  expect(deps.state.activeTagFilters).toEqual(['ops']);
});
