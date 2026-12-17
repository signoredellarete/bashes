import { expect, it, vi } from 'vitest';
import { createEscapeHandler, restoreAfterOverlay } from './overlay-navigation.js';

it('dismisses only the highest visible overlay per Escape', () => {
  const visible = [true, true];
  const fallback = vi.fn();
  const handle = createEscapeHandler(visible.map((_, i) => [() => visible[i], () => { visible[i] = false; }]), fallback);
  handle({ key: 'Enter' });
  expect(visible).toEqual([true, true]);
  handle({ key: 'Escape' });
  expect(visible).toEqual([false, true]);
  handle({ key: 'Escape' });
  expect(fallback).not.toHaveBeenCalled();
  handle({ key: 'Escape' });
  expect(fallback).toHaveBeenCalledOnce();
});

it('returns focus only if the underlying modal is gone at paint time', () => {
  const root = { querySelector: vi.fn().mockReturnValueOnce({}).mockReturnValueOnce(null) };
  const focus = vi.fn(), frame = vi.fn(), defer = vi.fn();
  for (let i = 0; i < 2; i++) {
    restoreAfterOverlay(focus, root, defer, frame);
    defer.mock.calls[i][0]();
    frame.mock.calls[i][0]();
    expect(focus).toHaveBeenCalledTimes(i);
  }
});
