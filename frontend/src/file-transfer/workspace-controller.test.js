import { describe, expect, it, vi } from 'vitest';
import { createFileTransferWorkspaceController } from './workspace-controller.js';

const host = { id: 'host-1', hostname: 'server', user: 'alice', port: 22 };

function harness(overrides = {}) {
  const elements = [];
  const shell = {
    workspaceRoot: () => ({ append: el => elements.push(el) }),
    open: vi.fn(), hide: vi.fn(),
  };
  const controller = createFileTransferWorkspaceController({
    shell,
    createElement() {
      return {
        addEventListener(_, listener) { this.setActive = active => listener({ detail: { active } }); },
        remove: vi.fn(), unmount: vi.fn(),
      };
    },
    mountWorkspace: async el => el.unmount,
    confirmBackground: async () => true,
    ...overrides,
  });
  return { controller, elements, shell };
}

describe('tab-owned Files workspaces', () => {
  it('mounts once per tab, not once per host, and isolates activity and close', async () => {
    const { controller: c, elements } = harness();
    await c.open(host, 'A');
    const [a] = elements;
    a.setActive(true);
    await c.requestClose();
    await c.open(host, 'B');
    const b = elements[1];
    expect(a.hidden).toBe(true);
    expect(b.hidden).toBe(false);
    c.background();
    expect(c.indicator(host.id, 'A')).toEqual({ active: true, backgrounded: true });
    expect(c.indicator(host.id, 'B')).toEqual({ active: false, backgrounded: true });
    b.setActive(true);
    expect(c.isActive('A') && c.isActive('B')).toBe(true);
    b.setActive(false);
    await c.open(host, 'B');
    await c.requestClose();
    expect(b.unmount).toHaveBeenCalledOnce();
    expect(c.indicator(host.id, 'A').active).toBe(true);
    c.replaceTab(host.id, 'A', 'reconnected');
    expect(c.hasTab('A')).toBe(false);
    await c.open(host, 'reconnected');
    expect(a.hidden).toBe(false);
    expect(elements).toHaveLength(2);
    c.forgetTab(host.id, 'reconnected');
    expect(a.unmount).toHaveBeenCalledOnce();
  });

  it('keeps an active workspace visible when the background prompt is declined', async () => {
    const { controller: c, elements, shell } = harness({ confirmBackground: async () => false });
    await c.open(host, 'A');
    elements[0].setActive(true);
    expect(await c.requestClose()).toBe(false);
    expect(shell.hide).not.toHaveBeenCalled();
    c.closeAll();
    expect(elements[0].unmount).toHaveBeenCalledOnce();
  });

  it('disposes late mounts without disturbing the next tab', async () => {
    let finish;
    const unmount = vi.fn();
    const { controller: c } = harness({
      mountWorkspace: vi.fn().mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }))
        .mockResolvedValue(vi.fn()),
    });
    const opening = c.open(host, 'A');
    await Promise.resolve();
    c.forgetTab(host.id, 'A');
    await c.open(host, 'B');
    finish(unmount);
    expect(await opening).toBe(false);
    expect(unmount).toHaveBeenCalledOnce();
    expect(c.hasTab('B')).toBe(true);
  });

  it('cleans up a failed mount so the tab can retry', async () => {
    const { controller: c, shell } = harness({
      mountWorkspace: vi.fn().mockRejectedValueOnce(Error('mount failed')).mockResolvedValue(vi.fn()),
    });
    await expect(c.open(host, 'A')).rejects.toThrow('mount failed');
    expect(c.hasTab('A')).toBe(false);
    expect(shell.hide).toHaveBeenCalledOnce();
    expect(await c.open(host, 'A')).toBe(true);
  });
});
