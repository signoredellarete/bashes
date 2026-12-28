import Sortable from 'sortablejs';

export function createTerminalTabSorting({ onReorder, onClearDragOutline, onFocus, onRelease } = {}) {
  let sortable = null;
  let enabled = false;

  function initialize(container, canDrag) {
    enabled = canDrag;
    if (sortable) {
      sortable.option('disabled', !enabled);
      return;
    }
    sortable = Sortable.create(container, {
      disabled: !enabled,
      animation: 170,
      easing: 'cubic-bezier(0.2, 0.8, 0.2, 1)',
      direction: 'horizontal',
      draggable: '.session-tab-wrap',
      handle: '.session-tab',
      forceFallback: true,
      fallbackOnBody: true,
      fallbackTolerance: 4,
      ghostClass: 'tab-drag-ghost',
      chosenClass: 'tab-drag-chosen',
      fallbackClass: 'tab-drag-mirror',
      onUnchoose() {
        onClearDragOutline?.();
        if (onRelease) requestAnimationFrame(onRelease);
      },
      onStart() {
        document.documentElement.classList.add('sorting-tabs');
      },
      onEnd() {
        onClearDragOutline?.();
        document.documentElement.classList.remove('sorting-tabs');
        const order = [...container.querySelectorAll(':scope > .session-tab-wrap')]
          .map((tab) => tab.dataset.tabId);
        onReorder?.(order);
        onFocus?.();
      },
    });
  }

  function destroy() {
    sortable?.destroy();
    sortable = null;
    document.documentElement.classList.remove('sorting-tabs');
  }

  return {
    initialize,
    isDragging: () => Boolean(sortable && Sortable.dragged?.parentElement === sortable.el),
    destroy,
    isActive: () => enabled && Boolean(sortable),
  };
}
