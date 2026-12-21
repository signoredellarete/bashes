import { mount } from 'svelte';
import TerminalTabs from './TerminalTabs.svelte';
import { syncTabScrollbar } from './scroll.js';

export function mountTerminalTabs(target, callbacks) {
  let controller;
  let pendingData;
  const observer = new ResizeObserver(() => syncTabScrollbar(target));
  observer.observe(target);
  mount(TerminalTabs, {
    target,
    props: {
      onready: (api) => {
        controller = api;
        if (pendingData) controller.update(pendingData);
      },
      ...callbacks,
      onrender(data) {
        syncTabScrollbar(target);
        callbacks.onrender?.(data);
      },
    },
  });
  return {
    update(data) {
      pendingData = data;
      target.hidden = data.tabs.length === 0;
      controller?.update(data);
    },
  };
}
