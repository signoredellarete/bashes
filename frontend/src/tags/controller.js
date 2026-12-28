import { canonicalTag, displayTags, resourceTags } from '../resource-tags.js';
import { isLocalResource, resourceName } from '../features/resources/model.js';
import { tagPanelData as createTagPanelData } from './panel-model.js';
import { tagFilterData } from './filter-model.js';

export function createTagController({ state, api, tagPanel, tagFilters, findResource, withBusy, refreshHosts, writeNotice, refreshSelection, openConfirmModal, restoreTerminalFocusAfterOverlay, sidebarSorting }) {
  let tagPopover = null;
  let tagPopoverRequest = 0;

  function renderTagFilters() {
    const data = tagFilterData({
      catalog: state.tags,
      hosts: state.hosts,
      webApps: state.webApps,
      activeFilters: state.activeTagFilters,
      mode: state.tagFilterMode,
    });
    state.activeTagFilters = data.activeFilters;
    tagFilters.update(data);
  }

  function toggleTagPopover(anchor, resourceID) {
    if (tagPopover?.resourceID === resourceID) {
      closeTagPopover();
      return;
    }
    void openTagPopover(anchor, resourceID);
  }

  async function openTagPopover(anchor, resourceID) {
    const found = findResource(resourceID);
    const tags = displayTags(found?.resource);
    if (!anchor?.isConnected || tags.length <= 3) return;

    closeTagPopover();
    const request = tagPopoverRequest;
    const root = document.createElement('div');
    root.className = 'tag-popover-root';
    document.body.append(root);
    const entry = { anchor, resourceID, root, unmount: null };
    tagPopover = entry;
    anchor.setAttribute('aria-expanded', 'true');

    const { mountTagPopover } = await import('../tag-popover/mount.js');
    if (request !== tagPopoverRequest || tagPopover !== entry || !anchor.isConnected) {
      root.remove();
      return;
    }
    entry.unmount = mountTagPopover(root, {
      anchor,
      resourceId: resourceID,
      tags,
      oncancel: () => closeTagPopover(),
      onDragStart: () => sidebarSorting.beginTagSorting('assigned'),
      onDragEnd: () => sidebarSorting.finishTagSorting(),
    });
  }

  function closeTagPopover() {
    tagPopoverRequest += 1;
    if (!tagPopover) return;
    const { anchor, root, unmount } = tagPopover;
    tagPopover = null;
    if (anchor?.isConnected) anchor.setAttribute('aria-expanded', 'false');
    unmount?.();
    root.remove();
  }

  function restoreTagPopover(resourceID) {
    const anchor = [...document.querySelectorAll('.resource-tag.overflow')]
      .find((element) => element.dataset.resourceId === resourceID);
    if (anchor) void openTagPopover(anchor, resourceID);
  }

  async function updateResourceTagAssignment(resourceID, tagName, assigned) {
    const found = findResource(resourceID);
    const normalizedName = String(tagName ?? '').trim();
    if (!found || isLocalResource(found.resource) || !normalizedName) return;

    const currentTags = resourceTags(found.resource).map((tag) => tag.name);
    const key = canonicalTag(normalizedName);
    const alreadyAssigned = currentTags.some((tag) => canonicalTag(tag) === key);
    if (assigned === alreadyAssigned) return;
    const restorePopover = tagPopover?.resourceID === resourceID;

    const nextTags = assigned
      ? [...currentTags, normalizedName]
      : currentTags.filter((tag) => canonicalTag(tag) !== key);
    await withBusy(async () => {
      await api.setResourceTags(resourceID, nextTags);
      await refreshHosts();
      if (restorePopover) restoreTagPopover(resourceID);
      writeNotice(`${assigned ? 'Added' : 'Removed'} tag ${normalizedName} ${assigned ? 'to' : 'from'} ${resourceName(found.resource)}.`);
    });
  }

  function toggleTagFilter(tag) {
    tag = canonicalTag(tag);
    state.activeTagFilters = state.activeTagFilters.includes(tag)
      ? state.activeTagFilters.filter((active) => active !== tag)
      : [...state.activeTagFilters, tag];
    refreshSelection();
  }

  function clearTagFilters() {
    state.activeTagFilters = [];
    refreshSelection();
  }

  function setTagFilterMode(mode) {
    state.tagFilterMode = mode === 'all' ? 'all' : 'any';
    refreshSelection();
  }

  function openTagPanel() {
    tagPanel.open(tagPanelData());
  }

  function closeTagPanel() {
    tagPanel.close();
    restoreTerminalFocusAfterOverlay();
  }

  function renderTagPanel() {
    tagPanel.update(tagPanelData());
  }

  function tagPanelData() {
    return createTagPanelData({
      catalog: state.tags,
      hosts: state.hosts,
      webApps: state.webApps,
      activeFilters: state.activeTagFilters,
      busy: state.busy,
    });
  }

  async function createManagedTag(name) {
    let created = false;
    await withBusy(async () => {
      await api.createTag(name);
      created = true;
      await refreshHosts();
      renderTagPanel();
    });
    return created;
  }

  async function renameManagedTag(tag, newName) {
    let renamed = false;
    await withBusy(async () => {
      await api.renameTag(tag.name, newName);
      const replacement = canonicalTag(newName);
      state.activeTagFilters = state.activeTagFilters.map((active) => active === tag.key ? replacement : active);
      renamed = true;
      await refreshHosts();
      renderTagPanel();
    });
    return renamed;
  }

  async function deleteManagedTag(tag) {
    const accepted = await openConfirmModal({
      kicker: 'Tags',
      title: `Delete ${tag.name}?`,
      message: tag.count > 0
        ? `This tag will be removed from ${tag.count} system${tag.count === 1 ? '' : 's'}.`
        : 'This tag is not assigned to any system.',
      confirmLabel: 'Delete',
    });
    if (!accepted) return;

    await withBusy(async () => {
      await api.deleteTag(tag.name);
      state.activeTagFilters = state.activeTagFilters.filter((active) => active !== tag.key);
      await refreshHosts();
      renderTagPanel();
    });
  }

  function toggleTagPanelTag(tag) {
    toggleTagFilter(tag.key);
    renderTagPanel();
  }

  function clearTagPanelSelection() {
    clearTagFilters();
    renderTagPanel();
  }

  return { renderTagFilters, toggleTagPopover, closeTagPopover, updateResourceTagAssignment, toggleTagFilter, clearTagFilters, setTagFilterMode, openTagPanel, closeTagPanel, createManagedTag, renameManagedTag, deleteManagedTag, toggleTagPanelTag, clearTagPanelSelection };
}
