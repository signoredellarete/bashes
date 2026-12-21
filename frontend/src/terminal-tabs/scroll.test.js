import { expect, it } from 'vitest';
import { syncTabScrollbar } from './scroll.js';

it.each([[0, 21], [6, 15], [8, 13], [15, 6], [18, 3], [22, 3]])('allows for a %i px native scrollbar', (height, padding) => {
  const tabs = { scrollWidth: 700, clientWidth: 600, offsetHeight: 40 + height + 1, clientHeight: 40, style: {} };
  syncTabScrollbar(tabs);
  expect(tabs.style.paddingBottom).toBe(`${padding}px`);
  tabs.clientWidth = 700;
  syncTabScrollbar(tabs);
  expect(tabs.style.paddingBottom).toBe('');
});
