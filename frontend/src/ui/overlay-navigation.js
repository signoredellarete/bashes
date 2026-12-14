// Check at paint time: closing a dialog can uncover another blocking panel.
export function restoreAfterOverlay(focus, root = document, defer = setTimeout, frame = requestAnimationFrame) {
  defer(() => frame(() => {
    if (!root.querySelector('.slide-panel:not([hidden]), .confirm-modal:not([hidden]), .app-modal:not([hidden]), .file-transfer-modal:not([hidden])')) focus();
  }), 0);
}

export function createEscapeHandler(overlays, fallback) {
  return event => {
    if (event.key !== 'Escape') return;
    const active = overlays.find(([isOpen]) => isOpen());
    if (active) active[1]();
    else fallback();
  };
}
