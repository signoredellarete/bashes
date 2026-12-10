<script>
  import { onDestroy, onMount } from 'svelte';
	import { Filemanager, WillowDark, getMenuOptions } from '@svar-ui/svelte-filemanager';
	import { onRuntimeEvent, RUNTIME_EVENT } from '../api/runtime.js';
	import { isAuthError, isCredentialStoreError, isHostKeyMismatchError, isUnknownHostKeyError, parseCodedError } from '../ssh-errors.js';
	import { visibleFileEntries } from './file-visibility.js';
	import { resolveConflictActions } from './conflict-policy.js';
	import { normalizeRemoteStartId, remotePathChain } from './remote-path.js';
	import { formatDuration, remainingSeconds } from './transfer-progress.js';
  import {
		cancelJob,
		checkCopyConflicts,
		checkUploadConflicts,
		closeFileTransfer,
    createItem,
		deleteItems,
		dismissJob as dismissBackendJob,
    hasSavedPassword,
    listJobs,
    listFiles,
    renameItem,
    resolveDroppedFilePaths,
    startCopyJob,
    startFileTransfer,
    startOpenJob,
    startUploadJob,
  } from './api.js';

  export let resource;
  export let onconfirmcancel = null;
  export let onresolveconflict = null;

  const roots = [
    { id: '/local', type: 'folder', lazy: true },
    { id: '/remote', type: 'folder', lazy: true },
  ];

  let api = null;
  let data = roots;
  let remoteStartId = '/remote';
  let initialLoad = null;
  let managerElement = null;
  let transferShell = null;
  let session = null;
  let status = 'Connecting...';
  let error = '';
  let busy = false;
  let needsPassword = false;
  let password = '';
  let savePassword = false;
  let hadSavedPassword = false;
  let trustHostKey = trustHostKeyFromResource();
  let passwordInput = null;
  let dragging = false;
  let dragDepth = 0;
  let cleanupDragEvents = () => {};
  let cleanupDraggableObserver = () => {};
  let cleanupJobEvents = () => {};
  let jobs = [];
  let jobRefreshTargets = new Map();
  let jobSpeedSamples = new Map();
  let pointerDrag = null;
  let dragGhost = null;
  let dragGhostX = 0;
  let dragGhostY = 0;
  let activeJobState = false;
  let disposed = false;
  let showHiddenFiles = false;
  let cancelingJobIds = new Set();

  $: publishActiveTransferState(hasActiveJobs(jobs));

  onMount(() => {
    cleanupJobEvents = registerJobEvents();
    void initializeSession();
  });

  async function initializeSession() {
    if (resource?.auth?.method === 'password') {
      try {
        hadSavedPassword = await hasSavedPassword(resource.id);
        savePassword = hadSavedPassword;
      } catch {
        hadSavedPassword = false;
        savePassword = false;
      }
    }
    if (!disposed) await startSession();
  }

  async function startSession(authInput = {}) {
    busy = true;
    error = '';
    try {
      const nextSession = await startFileTransfer({
        resourceId: resource.id,
        trustHostKey: trustHostKeyFromResource(),
        ...authInput,
      });
      if (disposed) {
        await closeFileTransfer(nextSession.sessionId);
        return;
      }
      remoteStartId = normalizeRemoteStartId(nextSession.remoteStartId);
      initialLoad = null;
      session = nextSession;
      if (authInput.managePassword) hadSavedPassword = authInput.savePassword === true;
      needsPassword = false;
      password = '';
      status = `Local: ${session.localRoot} | Remote: ${session.remoteHome || session.remoteRoot}`;
      await loadJobs();
      await loadInitial();
    } catch (err) {
      const message = errorMessage(err);
      if (isCredentialStoreError(message)) {
        showPasswordPrompt('Could not access the system keyring. Enter the password and leave the save option disabled.');
      } else if (isAuthError(message)) {
        showPasswordPrompt(authInput.password ? 'Authentication failed. Check the password and try again.' : 'Enter the SSH password to open file transfer.');
      } else if (isUnknownHostKeyError(message)) {
        error = 'SSH host key is not trusted yet. Open a terminal or tunnel for this node first, verify the fingerprint, and trust the host key.';
        status = 'Host key not trusted';
      } else if (isHostKeyMismatchError(message)) {
        error = 'SSH host key changed for this node. Check the server before connecting.';
        status = 'Host key mismatch';
      } else {
        error = message;
        status = 'Connection failed';
      }
    } finally {
      busy = false;
    }
  }

  onDestroy(() => {
    disposed = true;
    cleanupDragEvents();
    cleanupDraggableObserver();
    cleanupJobEvents();
    publishActiveTransferState(false);
    if (session?.sessionId) {
      closeFileTransfer(session.sessionId).catch(() => {});
    }
  });

  function init(instance) {
    api = instance;
    api.intercept('request-data', handleRequestData);
    api.intercept('create-file', handleCreateFile);
    api.intercept('rename-file', handleRenameFile);
    api.intercept('delete-files', handleDeleteFiles);
    api.intercept('copy-files', handleCopyFiles);
    api.intercept('move-files', handleMoveFiles);
    api.intercept('download-file', handleDownloadFile);
    api.intercept('open-file', handleOpenFile);
    cleanupDragEvents();
    cleanupDragEvents = setupDragAndDrop();
    setupDraggableItems();
    void loadInitial().catch((err) => {
      error = errorMessage(err);
    });
  }

  async function submitPassword(event) {
    event.preventDefault();
    if (!password.trim()) {
      error = 'Password is required.';
      return;
    }
    await startSession({
      password,
      managePassword: savePassword || hadSavedPassword,
      savePassword,
      trustHostKey,
    });
  }

  function showPasswordPrompt(message) {
    needsPassword = true;
    status = 'Password required';
    error = message;
    requestAnimationFrame(() => passwordInput?.focus());
  }

  function trustHostKeyFromResource() {
    return Boolean(resource?.auth?.trustHostKey);
  }

  async function loadInitial() {
    if (!api || !session?.sessionId) return;
    if (!initialLoad) initialLoad = loadInitialPaths();
    await initialLoad;
  }

  async function loadInitialPaths() {
    await provide('/local');
    for (const id of remotePathChain(remoteStartId)) await provide(id);
    await api.exec('set-path', { id: remoteStartId, panel: 1 });
  }

  async function handleRequestData(event) {
    await provide(event.id);
    return false;
  }

  async function handleCreateFile(event) {
    await runOperation(async () => {
      if (event.file?.file) {
        const paths = await resolveDroppedFilePaths([event.file.file]);
        const job = await startUploadWithConflictPolicy(paths, event.parent);
        if (!job) return;
        trackJob(job, [event.parent]);
        status = `Uploading ${event.file.name}`;
        return;
      }
      const created = await createItem(session.sessionId, event.parent, event.file);
      await provide(event.parent);
      await api.exec('select-file', { id: created.id });
      status = `Created ${event.file.name}`;
    });
    return false;
  }

  async function handleRenameFile(event) {
    await runOperation(async () => {
      const parent = parentId(event.id);
      await renameItem(session.sessionId, event.id, event.name);
      await provide(parent);
      status = `Renamed ${basename(event.id)} to ${event.name}`;
    });
    return false;
  }

  async function handleDeleteFiles(event) {
    await runOperation(async () => {
      const parents = unique(event.ids.map(parentId));
      await deleteItems(session.sessionId, event.ids);
      for (const parent of parents) await provide(parent);
      status = `Deleted ${event.ids.length} item${event.ids.length === 1 ? '' : 's'}`;
    });
    return false;
  }

  async function handleCopyFiles(event) {
    await runTransfer(event, false);
    return false;
  }

  async function handleMoveFiles(event) {
    await runTransfer(event, true);
    return false;
  }

  async function runTransfer(event, move) {
    await runOperation(async () => {
      if (!canTransferToTarget(event.ids, event.target)) {
        status = 'Choose a different destination';
        return;
      }
      const parents = unique([...event.ids.map(parentId), event.target]);
      const job = await startCopyWithConflictPolicy(event.ids, event.target, move);
      if (!job) return;
      trackJob(job, parents);
      status = `${move ? 'Moving' : 'Copying'} ${event.ids.length} item${event.ids.length === 1 ? '' : 's'}`;
    });
  }

  async function handleDownloadFile(event) {
    await runOperation(async () => {
      if (event.id.startsWith('/remote/')) {
        const job = await startCopyWithConflictPolicy([event.id], '/local', false);
        if (!job) return;
        trackJob(job, ['/local']);
        status = `Downloading ${basename(event.id)} to local root`;
      } else {
        status = 'Local files are already on this machine';
      }
    });
    return false;
  }

  async function handleOpenFile(event) {
    await runOperation(async () => {
      const id = event?.id;
      if (!isTransferItem(id)) throw new Error('Select a file to open.');
      const job = await startOpenJob(session.sessionId, id);
      if (job?.jobId) {
        trackJob(job);
        status = `Opening ${basename(id)}...`;
      } else {
        status = `Opened ${basename(id)}`;
      }
    });
    return false;
  }

  function fileManagerMenuOptions(mode) {
    const options = getMenuOptions(mode) ?? [];
    if (mode !== 'file') return options;
    return [
      { icon: 'wxi-eye', text: 'Open', id: 'open' },
      ...options,
    ];
  }

  async function provide(id) {
    if (!api || !session?.sessionId) return;
    const files = await listFiles(session.sessionId, id);
    await api.exec('provide-data', { id, data: visibleFileEntries(files, showHiddenFiles) });
    scheduleDraggableRefresh();
  }

  async function changeHiddenFileVisibility(event) {
    showHiddenFiles = event.currentTarget.checked;
    await runOperation(async () => {
      const paths = unique((api?.getState()?.panels ?? []).map((panel) => panel.path).filter(Boolean));
      for (const path of paths) await provide(path);
      status = showHiddenFiles ? 'Hidden files shown' : 'Hidden files hidden';
    });
  }

  async function runOperation(operation) {
    if (!session?.sessionId) return;
    busy = true;
    error = '';
    try {
      await operation();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  function errorMessage(value) {
    return parseCodedError(value)?.message ?? String(value?.message ?? value ?? 'File transfer failed.');
  }

  async function startCopyWithConflictPolicy(ids, targetId, move) {
    const conflicts = await checkCopyConflicts(session.sessionId, ids, targetId, move);
    const conflictActions = await collectConflictActions(conflicts);
    if (conflictActions === null) {
      status = 'Transfer canceled';
      return null;
    }
    return await startCopyJob(session.sessionId, ids, targetId, move, conflictActions);
  }

  async function startUploadWithConflictPolicy(paths, targetId) {
    const conflicts = await checkUploadConflicts(session.sessionId, paths, targetId);
    const conflictActions = await collectConflictActions(conflicts);
    if (conflictActions === null) {
      status = 'Transfer canceled';
      return null;
    }
    return await startUploadJob(session.sessionId, paths, targetId, false, conflictActions);
  }

  async function collectConflictActions(conflicts) {
    if (!conflicts?.length) return {};
    if (!onresolveconflict) throw new Error('Destination conflict requires a user decision.');
    return await resolveConflictActions(conflicts, onresolveconflict);
  }

  function registerJobEvents() {
    return onRuntimeEvent(RUNTIME_EVENT.fileTransferJob, (job) => {
      if (!session || job?.sessionId !== session.sessionId) return;
      upsertJob(job);
      handleJobRefresh(job);
      updateStatusFromJob(job);
    });
  }

  async function loadJobs() {
    if (!session?.sessionId) return;
    try {
      jobs = await listJobs(session.sessionId);
    } catch {
      jobs = [];
    }
  }

  function trackJob(job, refreshTargets = []) {
    upsertJob(job);
    if (job?.jobId && refreshTargets.length) {
      jobRefreshTargets.set(job.jobId, unique(refreshTargets));
    }
  }

  function upsertJob(job) {
    if (!job?.jobId) return;
    if (job.status !== 'queued' && job.status !== 'running' && cancelingJobIds.has(job.jobId)) {
      const next = new Set(cancelingJobIds);
      next.delete(job.jobId);
      cancelingJobIds = next;
    }
    updateJobSpeed(job);
    const next = jobs.filter((item) => item.jobId !== job.jobId);
    next.unshift(job);
    jobs = next.slice(0, 8);
  }

  async function handleJobRefresh(job) {
    if (job.status !== 'completed' && job.status !== 'failed' && job.status !== 'canceled') return;
    const targets = jobRefreshTargets.get(job.jobId) ?? [job.targetId];
    jobRefreshTargets.delete(job.jobId);
    for (const target of targets.filter(Boolean)) {
      try {
        await provide(target);
      } catch {
        // The status event is still useful even if a folder refresh fails.
      }
    }
  }

	async function dismissJob(jobId) {
		try {
			await dismissBackendJob(jobId);
		} catch (err) {
			error = errorMessage(err);
			return;
		}
		jobs = jobs.filter((job) => job.jobId !== jobId);
    jobSpeedSamples.delete(jobId);
  }

  function updateStatusFromJob(job) {
    if (job.status === 'completed') {
      if (job.operation === 'open') {
        status = `Opened ${displayName(job.current || job.sourceIds?.[0])}`;
        return;
      }
      status = `${job.move ? 'Moved' : 'Copied'} ${job.sourceIds?.length || job.sourcePaths?.length || 1} item${(job.sourceIds?.length || job.sourcePaths?.length || 1) === 1 ? '' : 's'}`;
      return;
    }
    if (job.status === 'failed') {
      error = job.error || 'File transfer failed.';
      status = job.operation === 'open' ? 'Open failed' : 'Transfer failed';
      return;
    }
    if (job.status === 'canceled') {
      status = 'Transfer canceled';
      return;
    }
    const action = job.operation === 'open' ? 'Opening' : job.move ? 'Moving' : 'Copying';
    status = `${action} ${formatBytes(job.transferredBytes)}${job.totalBytes ? ` / ${formatBytes(job.totalBytes)}` : ''}`;
  }

  async function cancelTransferJob(job) {
    if (!job?.jobId || cancelingJobIds.has(job.jobId)) return;
    const confirmed = await onconfirmcancel?.(job);
    if (confirmed === false) return;

    cancelingJobIds = new Set([...cancelingJobIds, job.jobId]);
    status = 'Canceling transfer...';
    error = '';
    try {
      await cancelJob(job.jobId);
      status = 'Cancel requested. Waiting for the current I/O operation to stop...';
    } catch (err) {
      const next = new Set(cancelingJobIds);
      next.delete(job.jobId);
      cancelingJobIds = next;
      error = errorMessage(err);
    }
  }

  async function retryTransferJob(job) {
    if (!job || job.status === 'queued' || job.status === 'running') return;
    await runOperation(async () => {
      let retried = null;
      let refreshTargets = [];
      if (job.operation === 'open') {
        retried = await startOpenJob(session.sessionId, job.sourceIds?.[0]);
      } else if (job.sourcePaths?.length) {
        retried = await startUploadWithConflictPolicy(job.sourcePaths, job.targetId);
        refreshTargets = [job.targetId];
      } else if (job.sourceIds?.length) {
        retried = await startCopyWithConflictPolicy(job.sourceIds, job.targetId, job.move);
        refreshTargets = job.move
          ? unique([...job.sourceIds.map(parentId), job.targetId])
          : [job.targetId];
      }
      if (!retried) return;
      trackJob(retried, refreshTargets.filter(Boolean));
      status = job.operation === 'open' ? 'Retrying file open...' : 'Retrying transfer...';
    });
  }

  function hasActiveJobs(items) {
    return items.some((job) => job.status === 'queued' || job.status === 'running');
  }

  function publishActiveTransferState(active) {
    if (active === activeJobState) return;
    activeJobState = active;
    transferShell?.dispatchEvent(new CustomEvent('bashes-file-transfer-active', {
      bubbles: true,
      detail: { resourceId: resource.id, active },
    }));
  }

  function progressValue(job) {
    if (job?.status === 'completed' && !job?.totalBytes) return 100;
    if (!job?.totalBytes) return 0;
    return Math.min(100, Math.round((job.transferredBytes / job.totalBytes) * 100));
  }

  function progressBarValue(job) {
    if (job?.status === 'completed' && !job?.totalBytes) return 1;
    return job?.transferredBytes || 0;
  }

  function progressBarMax(job) {
    return job?.totalBytes || 1;
  }

  function updateJobSpeed(job) {
    const now = Date.now();
    const bytes = Number(job.transferredBytes || 0);
    const previous = jobSpeedSamples.get(job.jobId);
    if (!previous) {
      jobSpeedSamples.set(job.jobId, { lastAt: now, lastBytes: bytes, speed: 0, samples: [] });
      return;
    }
    const elapsed = (now - previous.lastAt) / 1000;
    const delta = bytes - previous.lastBytes;
    if (elapsed <= 0 || delta < 0) {
      previous.lastAt = now;
      previous.lastBytes = bytes;
      return;
    }
    if (delta > 0 && (job.status === 'queued' || job.status === 'running')) {
      const samples = [...previous.samples, delta / elapsed].slice(-5);
      previous.samples = samples;
      previous.speed = samples.reduce((sum, value) => sum + value, 0) / samples.length;
    }
    previous.lastAt = now;
    previous.lastBytes = bytes;
  }

  function jobSpeed(job) {
    return jobSpeedSamples.get(job?.jobId)?.speed || 0;
  }

  function formatSpeed(job) {
    const speed = jobSpeed(job);
    return speed > 0 ? `${formatBytes(speed)}/s` : '--';
  }

  function formatETA(job) {
    if (job?.status !== 'queued' && job?.status !== 'running') return '';
    const seconds = remainingSeconds(job.totalBytes, job.transferredBytes, jobSpeed(job));
    return seconds > 0 ? formatDuration(seconds) : '--';
  }

  function formatBytes(value) {
    const bytes = Number(value || 0);
    if (bytes < 1024) return `${bytes} B`;
    const units = ['KB', 'MB', 'GB', 'TB'];
    let current = bytes / 1024;
    let index = 0;
    while (current >= 1024 && index < units.length - 1) {
      current /= 1024;
      index += 1;
    }
    return `${current >= 10 ? current.toFixed(1) : current.toFixed(2)} ${units[index]}`;
  }

  function parentId(id) {
    const index = id.lastIndexOf('/');
    return index <= 0 ? id : id.slice(0, index);
  }

  function basename(id) {
    return id.slice(id.lastIndexOf('/') + 1);
  }

  function displayName(value) {
    const clean = String(value ?? '').replaceAll('\\', '/');
    const trimmed = clean.endsWith('/') ? clean.slice(0, -1) : clean;
    const name = trimmed.slice(trimmed.lastIndexOf('/') + 1);
    return name || trimmed || 'Transfer';
  }

  function unique(values) {
    return [...new Set(values)];
  }

  function localIcon(file, size) {
    const type = file?.type === 'folder' ? 'folder' : 'file';
    const ext = type === 'file' ? String(file?.ext || '').slice(0, 5).toUpperCase() : '';
    const large = size === 'big';
    const width = large ? 96 : 24;
    const height = large ? 96 : 24;
    const labelSize = large ? 17 : 0;
    const fileSvg =
      `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 96 96">` +
      '<path fill="#eef4f8" stroke="#7f93a5" stroke-width="3" d="M24 8h33l17 17v63H24z"/>' +
      '<path fill="#d9e6ee" d="M57 8v18h17z"/>' +
      '<path fill="#5c7488" d="M33 47h30v5H33zm0 12h30v5H33zm0 12h20v5H33z"/>' +
      (large && ext ? `<text x="48" y="39" fill="#2f3945" font-family="Arial, sans-serif" font-size="${labelSize}" font-weight="700" text-anchor="middle">${escapeSvg(ext)}</text>` : '') +
      '</svg>';
    const folderSvg =
      `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 96 96">` +
      '<path fill="#f2b84b" d="M8 24h31l8 10h41v10H8z"/>' +
      '<path fill="#f7ca6b" stroke="#c88a28" stroke-width="3" d="M8 35h80l-7 45H15z"/>' +
      '<path fill="#ffe09a" d="M17 43h61l-2 10H15z"/>' +
      '</svg>';
    return `data:image/svg+xml,${encodeURIComponent(type === 'folder' ? folderSvg : fileSvg)}`;
  }

  function escapeSvg(value) {
    return value.replace(/[&<>"']/g, (char) => {
      const entities = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&apos;' };
      return entities[char];
    });
  }

  function setupDraggableItems() {
    cleanupDraggableObserver();
    if (!managerElement) return;
    const observer = new MutationObserver(scheduleDraggableRefresh);
    observer.observe(managerElement, { childList: true, subtree: true });
    cleanupDraggableObserver = () => observer.disconnect();
    scheduleDraggableRefresh();
  }

  function scheduleDraggableRefresh() {
    requestAnimationFrame(() => {
      if (!managerElement) return;
      const selectors = [
        '[data-id^=":/local/"]',
        '[data-id^=":/remote/"]',
        '[data-row-id^=":/local/"]',
        '[data-row-id^=":/remote/"]',
      ].join(', ');
      managerElement.querySelectorAll(selectors).forEach((item) => {
        item.draggable = true;
        item.setAttribute('draggable', 'true');
      });
    });
  }

  function setupDragAndDrop() {
    requestAnimationFrame(() => setupDraggableItems());
    const target = () => managerElement;
    const listeners = [
      ['dragstart', handleDragStart, false],
      ['dragenter', handleDragEnter, true],
      ['dragleave', handleDragLeave, true],
      ['dragover', handleDragOver, true],
      ['drop', handleDrop, true],
      ['pointerdown', handlePointerDown, true],
    ];

    const attached = [];
    requestAnimationFrame(() => {
      if (!target()) return;
      for (const [eventName, handler, capture] of listeners) {
        target().addEventListener(eventName, handler, { capture });
        attached.push([eventName, handler, capture]);
      }
    });

    return () => {
      if (target()) {
        for (const [eventName, handler, capture] of attached) {
          target().removeEventListener(eventName, handler, { capture });
        }
      }
      cleanupPointerDrag();
    };
  }

  function handlePointerDown(event) {
    if (event.button !== 0 || event.target.closest('button, input, textarea, select, a')) return;
    const id = transferIdFromElement(event.target);
    if (!isTransferItem(id)) return;
    pointerDrag = {
      active: false,
      id,
      ids: selectedDragIds(id),
      pointerId: event.pointerId,
      shiftKey: event.shiftKey,
      startX: event.clientX,
      startY: event.clientY,
    };
    window.addEventListener('pointermove', handlePointerMove, true);
    window.addEventListener('pointerup', handlePointerUp, true);
    window.addEventListener('pointercancel', handlePointerCancel, true);
  }

  function handlePointerMove(event) {
    if (!pointerDrag || pointerDrag.pointerId !== event.pointerId) return;
    const distance = Math.hypot(event.clientX - pointerDrag.startX, event.clientY - pointerDrag.startY);
    if (!pointerDrag.active && distance < 8) return;
    if (!pointerDrag.active) {
      pointerDrag.active = true;
      dragging = true;
      dragDepth = 1;
      status = `Dragging ${pointerDrag.ids.length} item${pointerDrag.ids.length === 1 ? '' : 's'}`;
      dragGhost = buildDragGhost(pointerDrag.ids);
      document.body.classList.add('dragging-file-transfer-item');
    }
    dragGhostX = event.clientX + 12;
    dragGhostY = event.clientY + 12;
    pointerDrag.shiftKey = event.shiftKey;
    event.preventDefault();
    event.stopPropagation();
  }

  async function handlePointerUp(event) {
    if (!pointerDrag || pointerDrag.pointerId !== event.pointerId) return;
    const drag = pointerDrag;
    cleanupPointerDrag();
    if (!drag.active) return;
    event.preventDefault();
    event.stopPropagation();
    const targetElement = document.elementFromPoint(event.clientX, event.clientY);
    const target = dropTargetFromElement(targetElement);
    if (!target || !session?.sessionId) return;
    if (!canTransferToTarget(drag.ids, target)) {
      status = 'Choose a different destination';
      return;
    }
    await runOperation(async () => {
      const parents = unique([...drag.ids.map(parentId), target]);
      const job = await startCopyWithConflictPolicy(drag.ids, target, drag.shiftKey);
      if (!job) return;
      trackJob(job, parents);
      status = `${drag.shiftKey ? 'Moving' : 'Copying'} ${drag.ids.length} item${drag.ids.length === 1 ? '' : 's'}`;
    });
  }

  function handlePointerCancel(event) {
    if (!pointerDrag || pointerDrag.pointerId !== event.pointerId) return;
    cleanupPointerDrag();
  }

  function cleanupPointerDrag() {
    pointerDrag = null;
    dragGhost = null;
    dragging = false;
    dragDepth = 0;
    document.body.classList.remove('dragging-file-transfer-item');
    window.removeEventListener('pointermove', handlePointerMove, true);
    window.removeEventListener('pointerup', handlePointerUp, true);
    window.removeEventListener('pointercancel', handlePointerCancel, true);
  }

  function buildDragGhost(ids) {
    const first = ids?.[0] ?? '';
    const item = first ? api?.getFile(first) : null;
    const type = item?.type === 'folder' ? 'folder' : 'file';
    return {
      count: ids?.length ?? 0,
      name: displayName(first),
      type,
    };
  }

  function handleDragStart(event) {
    if (!api) return;
    const id = transferIdFromElement(event.target);
    if (!isTransferItem(id)) return;
    const ids = selectedDragIds(id);
    event.dataTransfer.setData('application/x-bashes-transfer-ids', JSON.stringify(ids));
    event.dataTransfer.effectAllowed = 'copyMove';
    status = `Dragging ${ids.length} item${ids.length === 1 ? '' : 's'}`;
  }

  function handleDragEnter(event) {
    if (!hasDroppablePayload(event)) return;
    dragDepth += 1;
    dragging = true;
  }

  function handleDragLeave(event) {
    if (!hasDroppablePayload(event)) return;
    dragDepth = Math.max(0, dragDepth - 1);
    dragging = dragDepth > 0;
  }

  function handleDragOver(event) {
    if (!hasDroppablePayload(event)) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = event.shiftKey ? 'move' : 'copy';
  }

  async function handleDrop(event) {
    if (!hasDroppablePayload(event)) return;
    event.preventDefault();
    event.stopPropagation();
    dragDepth = 0;
    dragging = false;
    if (!session?.sessionId) return;

    const target = dropTarget(event);
    if (!target) return;
    const ids = transferIdsFromData(event.dataTransfer);
    if (ids.length) {
      await runOperation(async () => {
        if (!canTransferToTarget(ids, target)) {
          status = 'Choose a different destination';
          return;
        }
        const parents = unique([...ids.map(parentId), target]);
        const job = await startCopyWithConflictPolicy(ids, target, event.shiftKey);
        if (!job) return;
        trackJob(job, parents);
        status = `${event.shiftKey ? 'Moving' : 'Copying'} ${ids.length} item${ids.length === 1 ? '' : 's'}`;
      });
      return;
    }

    const files = [...(event.dataTransfer.files || [])];
    if (files.length) {
      await runOperation(async () => {
        const paths = await resolveDroppedFilePaths(files);
        const job = await startUploadWithConflictPolicy(paths, target);
        if (!job) return;
        trackJob(job, [target]);
        status = `Uploading ${files.length} file${files.length === 1 ? '' : 's'}`;
      });
    }
  }

  async function refreshAfterTransfer(ids, target, move) {
    const folders = move ? unique([...ids.map(parentId), target]) : [target];
    for (const folder of folders) await provide(folder);
  }

  function hasDroppablePayload(event) {
    const types = [...(event.dataTransfer?.types || [])];
    return types.includes('application/x-bashes-transfer-ids') || types.includes('Files');
  }

  function transferIdsFromData(dataTransfer) {
    try {
      return JSON.parse(dataTransfer.getData('application/x-bashes-transfer-ids') || '[]');
    } catch {
      return [];
    }
  }

  function selectedDragIds(id) {
    const state = api.getState();
    const panel = state.panels.find((item) => item.selected?.includes(id));
    return panel?.selected?.length ? panel.selected : [id];
  }

  function dropTarget(event) {
    return dropTargetFromElement(event.target);
  }

  function dropTargetFromElement(element) {
    const state = api?.getState();
    if (!state) return null;
    const panelElement = element?.closest?.('[data-panel]');
    if (!panelElement) return null;
    const panelIndex = Number(panelElement.dataset.panel);
    const panel = state.panels[panelIndex];
    if (!panel) return null;
    const id = transferIdFromElement(element);
    const item = id ? api.getFile(id) : null;
    return item?.type === 'folder' ? id : panel?.path;
  }

  function canTransferToTarget(ids, target) {
    if (!ids?.length || !target) return false;
    return ids.some((id) => {
      if (!id || id === target) return false;
      if (transferScope(id) === transferScope(target) && parentId(id) === target) return false;
      if (transferScope(id) === transferScope(target) && target.startsWith(`${id}/`)) return false;
      return true;
    });
  }

  function transferScope(id) {
    const parts = String(id || '').split('/');
    return parts.length > 1 ? parts[1] : '';
  }

  function transferIdFromElement(element) {
    const node = element?.closest?.('[data-id], [data-row-id]');
    const raw = node?.dataset?.id || node?.dataset?.rowId;
    if (!raw?.startsWith(':')) return null;
    return raw.slice(1);
  }

  function isTransferItem(id) {
    return id?.startsWith('/local/') || id?.startsWith('/remote/');
  }
</script>

{#if dragGhost}
  <div
    class="transfer-drag-ghost"
    style={`transform: translate3d(${dragGhostX}px, ${dragGhostY}px, 0);`}
    aria-hidden="true"
  >
    <span class={`transfer-drag-ghost-icon ${dragGhost.type}`}></span>
    <span>{dragGhost.name}</span>
    {#if dragGhost.count > 1}<strong>{dragGhost.count}</strong>{/if}
  </div>
{/if}

<div class="transfer-shell" class:busy class:dragging bind:this={transferShell}>
  <div class="transfer-chrome">
    <div class="transfer-status">
      <span>{status}</span>
      <div class="transfer-status-actions">
        {#if session}
          <label class="transfer-hidden-toggle">
            <input
              type="checkbox"
              checked={showHiddenFiles}
              onchange={changeHiddenFileVisibility}
              disabled={busy}
            />
            <span>Show hidden files</span>
          </label>
        {/if}
        {#if busy}<strong>Working...</strong>{/if}
      </div>
    </div>
    {#if error}
      <div class="transfer-error" role="alert">
        <span>{error}</span>
        <button type="button" onclick={() => (error = '')} title="Dismiss error" aria-label="Dismiss error">&#10005;</button>
      </div>
    {/if}
    {#if jobs.length}
      <div class="transfer-jobs" aria-live="polite">
        {#each jobs.slice(0, 3) as job (job.jobId)}
          <article class:active={job.status === 'queued' || job.status === 'running'} class="transfer-job">
            <div class="transfer-job-header">
              <span>{job.status}</span>
              <strong>{progressValue(job)}%</strong>
            </div>
            <div class="transfer-job-current" title={job.current || job.sourceIds?.[0] || job.sourcePaths?.[0] || job.targetId}>
              {displayName(job.current || job.sourceIds?.[0] || job.sourcePaths?.[0] || job.targetId)}
            </div>
            <progress value={progressBarValue(job)} max={progressBarMax(job)}></progress>
            <div class="transfer-job-footer">
              <span>{formatBytes(job.transferredBytes)}{job.totalBytes ? ` / ${formatBytes(job.totalBytes)}` : ''} · {formatSpeed(job)}{#if formatETA(job)} · ETA {formatETA(job)}{/if}</span>
              {#if job.status === 'queued' || job.status === 'running'}
                <button type="button" disabled={cancelingJobIds.has(job.jobId)} onclick={() => cancelTransferJob(job)}>
                  {cancelingJobIds.has(job.jobId) ? 'Canceling...' : 'Cancel'}
                </button>
              {:else}
                {#if job.error}<span class="transfer-job-error" title={job.error}>{job.error}</span>{/if}
                <span class="transfer-job-actions">
                  {#if job.status === 'failed' || job.status === 'canceled'}
                    <button type="button" onclick={() => retryTransferJob(job)}>Retry</button>
                  {/if}
                  <button type="button" onclick={() => dismissJob(job.jobId)}>Close</button>
                </span>
              {/if}
            </div>
          </article>
        {/each}
      </div>
    {/if}
  </div>
  {#if needsPassword && !session}
    <form class="transfer-auth" onsubmit={submitPassword}>
      <label>
        <span>User</span>
        <input value={resource.user} autocomplete="off" autocapitalize="none" autocorrect="off" spellcheck="false" readonly />
      </label>
      <label>
        <span>Password</span>
        <input bind:this={passwordInput} bind:value={password} type="password" autocomplete="current-password" disabled={busy} />
      </label>
      <label class="transfer-auth-check">
        <input bind:checked={savePassword} type="checkbox" disabled={busy} />
        <span>Save password in system keyring</span>
      </label>
      <label class="transfer-auth-check">
        <input bind:checked={trustHostKey} type="checkbox" disabled={busy} />
        <span>Skip host key verification for this transfer (insecure)</span>
      </label>
      <button type="submit" disabled={busy}>{busy ? 'Connecting...' : 'Connect'}</button>
    </form>
  {:else if session}
    <div class="transfer-manager" bind:this={managerElement}>
      <WillowDark fonts={false}>
        <Filemanager
          {data}
          mode="panels"
          preview={false}
          icons={localIcon}
          menuOptions={fileManagerMenuOptions}
          panels={[
            { path: '/local', selected: [] },
            { path: '/remote', selected: [] },
          ]}
          activePanel={0}
          {init}
        />
      </WillowDark>
    </div>
  {:else}
    <div class="transfer-auth transfer-auth-placeholder">
      <p>Opening file transfer...</p>
    </div>
  {/if}
</div>
