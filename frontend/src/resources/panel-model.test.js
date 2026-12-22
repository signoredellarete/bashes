import { describe, expect, it } from 'vitest';
import { resourcePanelData } from './panel-model.js';

describe('resource panel model', () => {
  it('offers nested jump hosts by stable ID and excludes the edited node', () => {
    const vm = { id: 'vm', hostname: 'VM', ip: 'guest', user: 'sid', port: 2222 };
    const host = { id: 'server', hostname: 'Host', subsystems: [vm], jumpHosts: [{ resourceId: 'vm' }] };
    const panel = resourcePanelData({ mode: 'edit', resourceType: 'host', resource: host, hosts: [host] });
    expect(panel.choices).toEqual([{ id: 'vm', label: 'VM (sid@guest:2222)' }]);
    expect(panel.jumpHosts).toEqual(host.jumpHosts);
  });
  it('builds defaults for a new host', () => {
    expect(resourcePanelData()).toMatchObject({
      mode: 'host',
      subsystem: false,
      title: 'Add host',
      submitLabel: 'Save host',
      values: { port: 22, type: '', tags: [] },
    });
  });

  it('keeps a top-level host in host edit mode', () => {
    const resource = { id: 'host-1', hostname: 'Host', ip: '10.0.0.1', port: 22, user: 'root', tags: [] };
    expect(resourcePanelData({ mode: 'edit', resourceType: 'host', resource })).toMatchObject({
      editId: 'host-1',
      subsystem: false,
      title: 'Edit host',
      parentSummary: '',
      values: { type: '', hostname: 'Host' },
    });
  });

  it('shows the immediate parent name without prefilling the new subsystem', () => {
    const parent = { id: 'vm-1', hostname: 'Lab VM', user: 'sid' };
    expect(resourcePanelData({ mode: 'subsystem', parent })).toMatchObject({
      displayName: 'Lab VM',
      title: 'Add subsystem',
      values: { hostname: '' },
    });
  });

  it('describes a nested subsystem edit', () => {
    const parent = { id: 'host-1', hostname: 'Host', ip: '10.0.0.1', user: 'root' };
    const resource = { id: 'vm-1', type: 'vm', hostname: 'VM', ip: '10.0.0.2', port: 2222, user: 'sid', tags: ['Lab'] };
    expect(resourcePanelData({ mode: 'edit', resourceType: 'vm', parent, resource })).toMatchObject({
      parentId: 'host-1',
      editId: 'vm-1',
      displayName: 'VM',
      subsystem: true,
      title: 'Edit subsystem',
      submitLabel: 'Save changes',
      parentSummary: 'Parent: Host (root@10.0.0.1)',
      values: {
        type: 'vm',
        hostname: 'VM',
        ip: '10.0.0.2',
        port: 2222,
        user: 'sid',
        tags: ['Lab'],
      },
    });
  });
});
