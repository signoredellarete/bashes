// Native overlay scrollbars can expand on hover without changing clientHeight.
const EXPANDED_SCROLLBAR_HEIGHT = 18;

export function syncTabScrollbar(target) {
  const overflow = target.scrollWidth > target.clientWidth;
  // Overlay scrollbars take no layout space. Exclude the bottom border.
  const reserved = Math.max(0, target.offsetHeight - target.clientHeight - 1);
  const inset = overflow ? 3 + Math.max(0, EXPANDED_SCROLLBAR_HEIGHT - reserved) : 0;
  target.style.paddingBottom = inset ? `${inset}px` : '';
}
