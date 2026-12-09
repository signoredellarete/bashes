import { describe, expect, it, vi } from 'vitest';
import { createFileTransferWorkspaceController } from './workspace-controller.js';

function harness({ confirmBackground = vi.fn(async () => true) } = {}) {
  const listeners = new Map();
  const elements = [];
  const root = { append: vi.fn((element) => elements.push(element)) };
  const shell = {
    workspaceRoot: vi.fn(() => root),
    open: vi.fn(),
    hide: vi.fn(),
  };
  const unmount = vi.fn();
  const indicators = [];
  const controller = createFileTransferWorkspaceController({
    shell,
    createElement: (resource) => ({
      hidden: false,
      resource,
      addEventListener: (name, listener) => listeners.set(`${resource.id}:${name}`, listener),
      remove: vi.fn(),
    }),
    mountWorkspace: vi.fn(async () => unmount),
    confirmBackground,
    confirmCancellation: vi.fn(),
    resolveConflict: vi.fn(),
    notify: vi.fn(),
    restoreFocus: vi.fn(),
    onIndicatorChange: (indicator) => indicators.push(indicator),
  });
  return { controller, elements, indicators, listeners, shell, unmount };
}

const resource = { id: 'host-1', user: 'alice', hostname: 'server', ip: '', port: 22 };

describe('file transfer workspace controller', () => {
  it('reuses a workspace and backgrounds an active transfer', async () => {
    const test = harness();
    await test.controller.open(resource, 'tab1');
    await test.controller.open(resource, 'tab1');

    expect(test.elements).toHaveLength(1);
    test.listeners.get('host-1:bashes-file-transfer-active')({ detail: { active: true } });
    await test.controller.requestClose();

    expect(test.controller.snapshot()).toEqual({
      activeResourceId: null,
      backgroundResourceIds: ['host-1'],
      workspaceResourceIds: ['host-1'],
    });
    expect(test.controller.indicator(resource.id, 'tab1')).toEqual({ active: true, backgrounded: true });
  });

  it('tracks background badges independently on tabs sharing a workspace', async () => {
    const { controller, elements, listeners, unmount } = harness();
    await controller.open(resource, 'tab1');
    controller.background();
    expect(controller.indicator(resource.id, 'tab1').backgrounded).toBe(true);
    expect(controller.indicator(resource.id, 'tab2').backgrounded).toBe(false);
    expect(controller.indicator('other-host', 'tab1').backgrounded).toBe(false);
    controller.replaceTab(resource.id, 'tab1', 'reconnected');
    expect(controller.indicator(resource.id, 'tab1').backgrounded).toBe(false);
    expect(controller.indicator(resource.id, 'reconnected').backgrounded).toBe(true);
    await controller.open(resource, 'tab2');
    controller.background();
    expect(elements).toHaveLength(1);
    expect(controller.indicator(resource.id, 'tab2').backgrounded).toBe(true);
    expect(controller.indicator(resource.id, 'reconnected').backgrounded).toBe(true);
    listeners.get('host-1:bashes-file-transfer-active')({ detail: { active: true } });
    expect(controller.indicator(resource.id, 'tab2').active).toBe(true);
    expect(controller.indicator(resource.id, 'reconnected').active).toBe(true);
    expect(controller.indicator(resource.id, 'tab3').backgrounded).toBe(false);
    listeners.get('host-1:bashes-file-transfer-active')({ detail: { active: false } });
    await controller.open(resource, 'tab2');
    await controller.requestClose();
    expect(unmount).not.toHaveBeenCalled();
    expect(controller.indicator(resource.id, 'tab2').backgrounded).toBe(false);
    expect(controller.indicator(resource.id, 'reconnected').backgrounded).toBe(true);
    await controller.open(resource, 'reconnected');
    await controller.requestClose();
    expect(unmount).toHaveBeenCalledOnce();
  });

  it('forgets a closed tab without interrupting an ongoing transfer', async () => {
    const { controller, listeners, unmount } = harness();
    await controller.open(resource, 'pending-host-1');
    listeners.get('host-1:bashes-file-transfer-active')({ detail: { active: true } });
    controller.background();
    controller.forgetTab(resource.id, 'pending-host-1');
    expect(controller.indicator(resource.id, 'pending-host-1').backgrounded).toBe(false);
    expect(unmount).not.toHaveBeenCalled();
    await controller.open(resource, 'new-tab');
    controller.background();
    expect(controller.indicator(resource.id, 'new-tab')).toEqual({ active: true, backgrounded: true });
  });

  it('keeps an active workspace open when backgrounding is rejected', async () => {
    const test = harness({ confirmBackground: vi.fn(async () => false) });
    await test.controller.open(resource);
    test.listeners.get('host-1:bashes-file-transfer-active')({ detail: { active: true } });

    expect(await test.controller.requestClose()).toBe(false);
    expect(test.shell.hide).not.toHaveBeenCalled();
    expect(test.controller.snapshot().workspaceResourceIds).toEqual(['host-1']);
  });

  it('destroys inactive workspaces during close and shutdown', async () => {
    const test = harness();
    await test.controller.open(resource);
    await test.controller.requestClose();

    expect(test.unmount).toHaveBeenCalledOnce();
    expect(test.elements[0].remove).toHaveBeenCalledOnce();
    expect(test.controller.snapshot().workspaceResourceIds).toEqual([]);
  });

  it('removes a partial workspace when mounting fails', async () => {
    const test = harness();
    test.controller = createFileTransferWorkspaceController({
      shell: test.shell,
      createElement: () => test.elements[0] ?? {
        addEventListener: vi.fn(),
        remove: vi.fn(),
      },
      mountWorkspace: async () => { throw new Error('mount failed'); },
      confirmBackground: vi.fn(),
    });

    await expect(test.controller.open(resource)).rejects.toThrow('mount failed');
    expect(test.controller.snapshot().workspaceResourceIds).toEqual([]);
    expect(test.shell.hide).toHaveBeenCalledOnce();
  });
});
