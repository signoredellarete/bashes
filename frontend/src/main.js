import iconArrowsTransferUp from '@tabler/icons/outline/arrows-transfer-up.svg?raw';
import iconArrowLeft from '@tabler/icons/outline/arrow-left.svg?raw';
import iconCheck from '@tabler/icons/outline/check.svg?raw';
import iconCopy from '@tabler/icons/outline/copy.svg?raw';
import iconChevronLeft from '@tabler/icons/outline/chevron-left.svg?raw';
import iconChevronDown from '@tabler/icons/outline/chevron-down.svg?raw';
import iconEye from '@tabler/icons/outline/eye.svg?raw';
import iconEyeOff from '@tabler/icons/outline/eye-off.svg?raw';
import iconExternalLink from '@tabler/icons/outline/external-link.svg?raw';
import iconFileText from '@tabler/icons/outline/file-text.svg?raw';
import iconFolder from '@tabler/icons/outline/folder.svg?raw';
import iconFolderOpen from '@tabler/icons/outline/folder-open.svg?raw';
import iconKey from '@tabler/icons/outline/key.svg?raw';
import iconMinus from '@tabler/icons/outline/minus.svg?raw';
import iconSettings from '@tabler/icons/outline/settings.svg?raw';
import iconEditor from '@tabler/icons/outline/file-code.svg?raw';
import iconPlugConnectedX from '@tabler/icons/outline/plug-connected-x.svg?raw';
import iconPlus from '@tabler/icons/outline/plus.svg?raw';
import iconRefresh from '@tabler/icons/outline/refresh.svg?raw';
import iconSearch from '@tabler/icons/outline/search.svg?raw';
import iconServer from '@tabler/icons/outline/server-2.svg?raw';
import iconSubtask from '@tabler/icons/outline/subtask.svg?raw';
import iconTag from '@tabler/icons/outline/tag.svg?raw';
import iconTags from '@tabler/icons/outline/tags.svg?raw';
import iconTrash from '@tabler/icons/outline/trash.svg?raw';
import iconWorld from '@tabler/icons/outline/world-www.svg?raw';
import iconX from '@tabler/icons/outline/x.svg?raw';
import iconPlayerPlay from '@tabler/icons/filled/player-play.svg?raw';
import '@xterm/xterm/css/xterm.css';
import bashesLogo from './assets/bashes.png';
import { createPluginToolbar } from './plugin-actions.js';
import { createBackendClient } from './api/backend.js';
import {
  onRuntimeEvent,
  openRuntimeURL,
  readClipboardText as readClipboard,
  RUNTIME_EVENT,
  writeClipboardText as writeClipboard,
} from './api/runtime.js';
import { externalHttpURL } from './external-links.js';
import { createConnectionPanels } from './connections/panel-controller.js';
import { createResourceDeletion } from './resources/delete-controller.js';
import { mountConnectPanel } from './connections/mount.js';
import {
  LOCAL_RESOURCE_ID,
  findWorkspaceResource,
  isLocalResource,
  localResource,
  resourceName,
  resourceTarget,
} from './features/resources/model.js';
import { createAppState } from './state/app-state.js';
import { mountAppOverlays } from './app/overlays/mount.js';
import { mountResourcePanel } from './resources/mount.js';
import { createResourceSaves } from './resources/save-controller.js';
import { resourcePanelData } from './resources/panel-model.js';
import JumpPrompt from './connections/JumpPrompt.svelte';
import { mountSettingsPanel } from './settings/mount.js';
import { createSettingsController } from './settings/controller.js';
import { mount } from 'svelte';
import PluginsPanel from './plugins/PluginsPanel.svelte';
import { createPluginPreferences } from './plugins/preferences.js';
import { mountTagPanel } from './tags/mount.js';
import { mountTagFilters } from './tags/filters-mount.js';
import { createKeyController } from './ssh-keys/controller.js';
import { createTagController } from './tags/controller.js';
import { errorDetail, isAuthError } from './ssh-errors.js';
import { createConnectionPrompts } from './connections/prompts.js';
import { connectErrorMessage } from './connections/messages.js';
import {
  pendingSessionForResource as pendingSessionForResourceFromState,
  realSessionsForResource as realSessionsForResourceFromState,
  orderSessions,
  sessionsForResource as sessionsForResourceFromState,
} from './session-state.js';
import { attachTerminalTab } from './terminal/attach-session.js';
import { createSessionLifecycle } from './terminal/session-lifecycle.js';
import { createQuickConnect } from './terminal/quick-connect.js';
import { createTabNavigation } from './terminal/tab-navigation.js';
import {
  MAX_TERMINAL_FONT_SIZE,
  MIN_TERMINAL_FONT_SIZE,
  TERMINAL_FONT_FAMILY_OPTIONS,
  loadTerminalSettings,
  persistTerminalSettings,
} from './terminal-settings.js';
import { revealSidebarResource, sidebarListInset } from './sidebar-scroll.js';
import { tabTunnel } from './tunnels/model.js';
import { mountTunnelPanel } from './tunnels/mount.js';
import { terminalTabsData, terminalKindLabel } from './terminal-tabs/model.js';
import { mountTerminalTabs } from './terminal-tabs/mount.js';
import { createTerminalTabSorting } from './terminal-tabs/sorting.js';
import { createTerminalController } from './terminal/controller.js';
import { createTerminalOutputBuffer } from './terminal/output-buffer.js';
import {
  mergeTagCatalog,
} from './resource-tags.js';
import { mountSidebarResources } from './sidebar/mount.js';
import { resourceTooltip, sidebarTreeData } from './sidebar/model.js';
import { createSidebarSorting } from './sidebar/sorting.js';
import { mountSSHKeysPanel } from './ssh-keys/mount.js';
import { mountFileTransferShell } from './file-transfer/shell-mount.js';
import { createFileTransferWorkspaceController } from './file-transfer/workspace-controller.js';
import { mountWebAppAuthPanel } from './web-apps/auth-mount.js';
import { createWebAppController } from './web-apps/controller.js';
import { mountWebAppPanel } from './web-apps/panel-mount.js';
import { mountWebAppWorkspace } from './web-apps/workspace-mount.js';
import { webAppWorkspaceData } from './web-apps/workspace-model.js';
import { createDragOutlineController } from './ui/drag-outline.js';
import { createEditContextMenu } from './ui/edit-context-menu.js';
import { createFieldHelpController } from './ui/field-help.js';
import { createEscapeHandler, restoreAfterOverlay } from './ui/overlay-navigation.js';
import { createTooltipController } from './ui/tooltip.js';
import { createMessageCenter } from './messages/controller.js';
import { createUpdateController } from './updates/controller.js';
import { registerRuntimeEvents } from './app/runtime-events.js';
import { createMenuActions } from './app/menu-actions.js';
import { createBusyController } from './app/busy-controller.js';
import './terminal-fonts.css';
import './styles.css';
import './terminal/workspace.css';
import './panels.css';
import './file-transfer/styles.css';
import './ssh-keys/styles.css';
import './terminal/footer.css';
import './responsive.css';
import './app/overlays/overlays.css';
import './tags/filters.css';
import './tags/editor.css';
import './tags/panel.css';
import './web-apps/panel.css';
import './web-apps/workspace.css';

const terminalSettings = loadTerminalSettings(localStorage);

const state = createAppState({ terminalSettings, storage: localStorage });

let searchRenderFrame = 0;
let sidebarRenderFrame = 0;
let sidebarRefreshPending = false;
let suppressTagFilterClickUntil = 0;

const FILE_TRANSFER_ENABLED = true;
const backend = createBackendClient({
  demoMode: import.meta.env.DEV && globalThis.__BASHES_DEMO__ === true,
  getSessionTerminal: (sessionID) => state.sessions.get(sessionID)?.terminal,
  getWebAppRuntime: (webAppID) => state.webAppRuntimes.get(webAppID),
  listWebAppRuntimes: () => state.webAppRuntimes.values(),
});
const {
  checkForUpdate: apiCheckForUpdate,
  createTag: apiCreateTag,
  hasSavedPassword: apiHasSavedPassword,
  importFromHostsFile: apiImportFromHostsFile,
  installSSHKey: apiInstallSSHKey,
  launchWebApp: apiLaunchWebApp,
  listSSHTunnels: apiListSSHTunnels,
  listTags: apiListTags,
  listWebAppRuntimes: apiListWebAppRuntimes,
  listWorkspace: apiListWorkspace,
  reorderTopLevel: apiReorderTopLevel,
  resizeSSHSession: apiResizeSSHSession,
  saveWebAppBrowserSettings: apiSaveWebAppBrowserSettings,
  setPluginEnabled: apiSetPluginEnabled,
  startLocalSession: apiStartLocalSession,
  startSSHSession: apiStartSSHSession,
  startSSHTunnel: apiStartSSHTunnel,
  stopSSHSession: apiStopSSHSession,
  stopSSHTunnel: apiStopSSHTunnel,
  supportsLocalShell: apiSupportsLocalShell,
  writeSSHSession: apiWriteSSHSession,
} = backend;
const { submitResource, submitWebApp } = createResourceSaves({
  api: backend, run: withBusy, find: findResource, sessions: sessionsForResource,
  closeHost: closeResourcePanel, closeApp: () => closeWebAppPanel(), refresh: refreshHosts, select: resource => selectResource(resource),
  reveal: id => revealSidebarResource(hostsScroll, id), renderTabs, notify: message => writeNotice(message),
});
const {
  withHostKeyPrompt, startSSHSessionWithHostKeyPrompt, startSSHTunnelWithHostKeyPrompt,
  installSSHKeyWithHostKeyPrompt, launchWebAppWithHostKeyPrompt,
} = createConnectionPrompts({
  confirm: openConfirmModal, startSSH: apiStartSSHSession, startTunnel: apiStartSSHTunnel,
  installKey: apiInstallSSHKey, launchApp: apiLaunchWebApp,
});
const TABLER_ICONS = Object.freeze({
  'arrows-transfer-up': iconArrowsTransferUp,
  'arrow-left': iconArrowLeft,
  check: iconCheck,
  copy: iconCopy,
  'chevron-left': iconChevronLeft,
  'chevron-down': iconChevronDown,
  eye: iconEye,
  'eye-off': iconEyeOff,
  'external-link': iconExternalLink,
  'file-text': iconFileText,
  folder: iconFolder,
  'folder-open': iconFolderOpen,
  key: iconKey,
  minus: iconMinus,
  settings: iconSettings,
  'file-code': iconEditor,
  'player-play-filled': iconPlayerPlay,
  'plug-connected-x': iconPlugConnectedX,
  plus: iconPlus,
  refresh: iconRefresh,
  search: iconSearch,
  'server-2': iconServer,
  subtask: iconSubtask,
  tag: iconTag,
  tags: iconTags,
  trash: iconTrash,
  'world-www': iconWorld,
  x: iconX,
});
const iconElement = (icon, className = '') => {
  const template = document.createElement('template');
  template.innerHTML = TABLER_ICONS[icon].trim();
  const element = template.content.firstElementChild;
  element.classList.add('ti', `ti-${icon}`, ...className.split(/\s+/).filter(Boolean));
  element.setAttribute('aria-hidden', 'true');
  element.setAttribute('focusable', 'false');
  return element;
};
const iconMarkup = (icon, className = '') => iconElement(icon, className).outerHTML;

const app = document.querySelector('#app');

app.innerHTML = `
  <aside class="sidebar">
    <header class="brand">
      <img src="${bashesLogo}" alt="" />
      <div>
        <h1>Bashes</h1>
        <span>Remote sessions</span>
      </div>
      <button id="toggle-sidebar" class="sidebar-toggle" type="button" title="Compact sidebar" aria-label="Compact sidebar">
        ${iconMarkup('chevron-left')}
      </button>
    </header>

    <div class="toolbar">
      <label class="search-control" aria-label="Search connections">
        ${iconMarkup('search')}
        <input id="search" type="search" placeholder="Search hosts, users, tags" autocomplete="off" autocapitalize="none" autocorrect="off" spellcheck="false" />
      </label>
      <button id="open-add-menu" class="toolbar-icon-button" type="button" title="Add" aria-label="Add host or Web App" aria-expanded="false">
        ${iconMarkup('plus')}
      </button>
      <div id="add-resource-menu" class="add-resource-menu" hidden>
        <button type="button" data-add-resource="host">${iconMarkup('server-2')}<span>Host</span></button>
        <button type="button" data-add-resource="webapp">${iconMarkup('world-www')}<span>Web App</span></button>
      </div>
      <button id="open-tag-manager" class="toolbar-icon-button secondary" type="button" title="Tags" aria-label="Tags">
        ${iconMarkup('tags')}
      </button>
    </div>

    <div id="tag-filters-root"></div>

    <div id="hosts-scroll" class="hosts-scroll">
      <section id="hosts" class="hosts" aria-label="Hosts"></section>
    </div>
    <div id="tag-remove-zone" class="tag-remove-zone" aria-hidden="true">
      ${iconMarkup('trash')}
      <span>Remove tag</span>
    </div>
  </aside>

  <main class="workspace">
    <section class="session-header">
      <h2 id="session-title">No session selected</h2>
      <div class="session-actions" aria-label="Connection actions">
        <div class="session-action-toolbar">
          <div class="session-action-group">
            <button id="edit-resource" class="secondary icon-action" type="button" title="Host settings" aria-label="Host settings" disabled>${iconMarkup('settings')}</button>
            <button id="header-add-subsystem" class="secondary icon-action" type="button" title="Add subsystem" aria-label="Add subsystem" disabled>${iconMarkup('subtask')}</button>
          </div>
          <div class="session-action-group">
            <button id="open-keys-panel" class="secondary icon-action" type="button" title="SSH keys" aria-label="SSH keys" disabled>${iconMarkup('key')}</button>
            <button id="open-file-transfer" class="secondary icon-action" type="button" title="Files" aria-label="Files" disabled>${iconMarkup('folder')}</button>
            <span id="plugin-tools" style="display:contents"></span>
            <button id="open-tunnel-panel" class="secondary icon-action" type="button" title="SSH tunnel" aria-label="SSH tunnel" disabled>${iconMarkup('arrows-transfer-up')}</button>
          </div>
          <div class="session-action-group">
            <button id="disconnect" class="secondary icon-action danger-icon" type="button" title="Disconnect" aria-label="Disconnect" disabled>${iconMarkup('plug-connected-x')}</button>
            <button id="delete-resource" class="secondary icon-action danger-icon" type="button" title="Delete connection" aria-label="Delete connection" disabled>${iconMarkup('trash')}</button>
          </div>
        </div>
        <button id="connect" class="connect-action" type="button" disabled><span class="connect-action-icon">${iconMarkup('player-play-filled')}</span><span class="connect-action-label">Connect</span></button>
      </div>
    </section>

    <section class="workbench">
      <section class="terminal-shell" aria-label="Terminal sessions">
        <div id="session-tabs" class="session-tabs" hidden></div>
        <div id="terminal-stack" class="terminal-stack">
          <div id="empty-terminal" class="empty-terminal">No active terminal session</div>
          <section id="webapp-workspace" class="webapp-workspace" hidden></section>
        </div>
      </section>
    </section>

    <footer class="workspace-footer">
      <p id="app-status" class="app-status" aria-live="polite"></p>
      <button id="message-log-button" class="status-log-button" type="button" title="Show message log">${iconMarkup('file-text')}<span>Log</span></button>
      <div class="terminal-font-controls" aria-label="Terminal font size">
        <button id="decrease-terminal-font" type="button" title="Decrease terminal font size" aria-label="Decrease terminal font size">${iconMarkup('minus')}</button>
        <span aria-hidden="true">A</span>
        <button id="increase-terminal-font" type="button" title="Increase terminal font size" aria-label="Increase terminal font size">${iconMarkup('plus')}</button>
      </div>
    </footer>
  </main>

  <div id="resource-panel-root" class="overlay-root"></div>

  <div id="webapp-panel-root" class="overlay-root"></div>

  <div id="webapp-auth-panel-root" class="overlay-root"></div>

  <div id="connect-panel-root" class="overlay-root"></div>

  <div id="tunnel-panel-root" class="overlay-root"></div>

  <div id="settings-root" class="overlay-root"></div>
  <div id="plugins-root" class="overlay-root"></div>
  <div id="app-overlays-root" class="app-overlays-root"></div>

  <div id="file-transfer-shell-root" class="overlay-root"></div>

  <div id="ssh-keys-panel-root" class="overlay-root"></div>

  <div id="tag-panel-root" class="overlay-root"></div>

  <div id="app-tooltip" class="app-tooltip" role="tooltip" hidden></div>
  <div id="edit-context-menu" class="edit-context-menu" hidden>
    <button type="button" data-edit-command="cut">Cut</button>
    <button type="button" data-edit-command="copy">Copy</button>
    <button type="button" data-edit-command="paste">Paste</button>
  </div>
`;

let settingsController;
let busyController;
const settingsPanel = mountSettingsPanel(document.querySelector('#settings-root'), {
  onpreview: (values) => settingsController?.preview(values),
  onsave: (values) => settingsController?.submit(values),
  onrequestclose: () => settingsController?.close(),
});
let fileTransferWorkspaces;
const fileTransferShell = mountFileTransferShell(document.querySelector('#file-transfer-shell-root'), {
  onrequestclose: () => fileTransferWorkspaces?.requestClose(),
  onbackground: () => fileTransferWorkspaces?.background(),
});
const appOverlays = mountAppOverlays(document.querySelector('#app-overlays-root'), {
  onclosed: () => restoreTerminalFocusAfterOverlay(),
});
const messageCenter = createMessageCenter({
  statusElement: document.querySelector('#app-status'),
  notify: (message, level) => appOverlays.notify(message, level),
  showLog: (options) => showAppModal(options),
});
const writeNotice = (message, level = '') => messageCenter.write(message, level);
const menuActions = createMenuActions({
  showModal: (options) => showAppModal(options),
  openRuntimeURL,
  openWindow: (url) => window.open(url, '_blank', 'noopener'),
  importHosts: () => apiImportFromHostsFile(),
  refreshHosts: () => refreshHosts(),
  withBusy: (task) => withBusy(task),
  writeNotice,
  restoreFocus: () => restoreTerminalFocusAfterOverlay(),
});
const updateController = createUpdateController({
  checkForUpdate: () => apiCheckForUpdate(),
  storage: localStorage,
  showModal: (options) => showAppModal(options),
  openURL: (url) => menuActions.openURL(url),
});
const tooltip = createTooltipController({ element: document.querySelector('#app-tooltip') });
const fieldHelp = createFieldHelpController();
const editContextMenu = createEditContextMenu({
  menu: document.querySelector('#edit-context-menu'),
  readClipboard,
  writeClipboard,
});
const dragOutline = createDragOutlineController({ delay: 300 });
fileTransferWorkspaces = createFileTransferWorkspaceController({
  shell: fileTransferShell,
  createElement: (resource) => {
    const element = document.createElement('div');
    element.className = 'file-transfer-workspace';
    element.dataset.resourceId = resource.id;
    return element;
  },
  mountWorkspace: async (element, resource, callbacks) => {
    const { mountFileTransfer } = await import('./file-transfer/mount.js');
    return mountFileTransfer(element, {
      resource,
      onconfirmcancel: callbacks.confirmCancellation,
      onresolveconflict: callbacks.resolveConflict,
    });
  },
  confirmBackground: () => openConfirmModal({
    kicker: 'File Transfer',
    title: 'Transfer in progress',
    message: 'A file transfer is still running. Keep it running in the background?',
    confirmLabel: 'Run in background',
    danger: false,
  }),
  confirmCancellation: (job) => confirmFileTransferCancellation(job),
  resolveConflict: (conflict, index, total) => appOverlays.fileConflict({ ...conflict, index, total }),
  notify: (message) => writeNotice(message),
  restoreFocus: () => restoreTerminalFocusAfterOverlay(),
  onIndicatorChange: () => { renderFileTransferBackgroundIndicator(); renderTabs(); },
});
const tagPanel = mountTagPanel(document.querySelector('#tag-panel-root'), {
  oncreate: (name) => createManagedTag(name),
  onrename: (tag, name) => renameManagedTag(tag, name),
  ondelete: (tag) => deleteManagedTag(tag),
  ontoggle: (tag) => toggleTagPanelTag(tag),
  onclear: () => clearTagPanelSelection(),
  onrequestclose: () => closeTagPanel(),
});
const webAppWorkspace = mountWebAppWorkspace(document.querySelector('#webapp-workspace'), {
  onopen: () => openSelectedWebApp(),
  ontoggletunnel: () => toggleSelectedWebAppTunnel(),
});
const tagFilters = mountTagFilters(document.querySelector('#tag-filters-root'), {
  ontoggle: (tag) => {
    if (Date.now() >= suppressTagFilterClickUntil) toggleTagFilter(tag);
  },
  onclear: () => clearTagFilters(),
  onmode: (mode) => setTagFilterMode(mode),
});
mount(JumpPrompt, { target: document.body, props: { onRuntimeEvent, answer: backend.answerJumpPrompt } });
const resourcePanel = mountResourcePanel(document.querySelector('#resource-panel-root'), {
  onsubmit: (submission) => submitResource(submission),
  oncreatetag: (name) => createResourceTag(name),
  onrequestclose: () => closeResourcePanel(),
});
const webAppPanel = mountWebAppPanel(document.querySelector('#webapp-panel-root'), {
  onsubmit: (submission) => submitWebApp(submission),
  oncreatetag: (name) => createResourceTag(name),
  onrequestclose: () => closeWebAppPanel(),
});
const webAppAuthPanel = mountWebAppAuthPanel(document.querySelector('#webapp-auth-panel-root'), {
  onsubmit: (submission) => submitWebAppAuth(submission),
  onrequestclose: () => closeWebAppAuthPanel(),
});
const connectPanel = mountConnectPanel(document.querySelector('#connect-panel-root'), {
  onsubmit: (submission) => submitConnect(submission),
  onrequestclose: () => closeConnectPanel(),
});
const tunnelPanel = mountTunnelPanel(document.querySelector('#tunnel-panel-root'), {
  onsubmit: (submission) => submitTunnel(submission),
  onstop: (resourceId) => stopResourceTunnel(resourceId),
  onrequestclose: () => closeTunnelPanel(),
});
const sshKeysPanel = mountSSHKeysPanel(document.querySelector('#ssh-keys-panel-root'), {
  onrequestclose: () => closeKeysPanel(),
  onselect: (value) => selectSSHKey(value),
  ongenerate: (input) => submitGenerateKey(input),
  onimport: (input) => submitImportKeyPair(input),
  oninstall: (input) => submitInstallKey(input),
  onreadprivate: (value) => showSelectedPrivateKey(value),
  oncopypublic: (value) => copySelectedPublicKey(value),
  ondelete: (value) => deleteSelectedManagedKey(value),
  onsavedirectory: (directory) => submitKeyDirectory(directory),
  onbrowse: () => browseKeyDirectory(),
  onrescan: (announce) => rescanKeySources(announce),
});
const {
  loadKeys, loadKeySettings, openKeysPanel, closeKeysPanel, renderKeysPanel, selectSSHKey, submitGenerateKey, submitImportKeyPair, submitKeyDirectory, submitInstallKey, showSelectedPrivateKey, copySelectedPublicKey, deleteSelectedManagedKey, browseKeyDirectory, rescanKeySources,
} = createKeyController({
  state, api: backend, sshKeysPanel, findResource, withBusy, writeNotice, refreshHosts,
  installSSHKeyWithHostKeyPrompt, openConfirmModal, writeClipboard, restoreTerminalFocusAfterOverlay,
});
busyController = createBusyController({
  state,
  panels: [tagPanel, resourcePanel, webAppPanel, webAppAuthPanel, connectPanel, tunnelPanel, sshKeysPanel],
  renderSelection: () => renderSelection(),
  writeNotice,
});
const sidebarResources = mountSidebarResources(document.querySelector('#hosts'), {
  onselect: (resourceId) => selectSidebarResource(resourceId),
  onactivate: (resourceId, type) => activateSidebarResource(resourceId, type),
  ontooltip: (anchor, delay) => tooltip.show(anchor, delay),
  onhidetooltip: () => tooltip.hide(),
  ontagpopover: (anchor, resourceId) => toggleTagPopover(anchor, resourceId),
  onrender: (data) => finishSidebarRender(data),
});
const sidebarSorting = createSidebarSorting({
  onReorder: (order) => persistHostOrder(order),
  onTagAssignment: (resourceId, tagName, assigned) => updateResourceTagAssignment(resourceId, tagName, assigned),
  onHideTooltip: () => tooltip.hide(),
  onClearDragOutline: (kind) => dragOutline.clear(kind),
  onClearAllDragOutlines: () => dragOutline.clearAll(),
  onSuppressTagFilter: () => { suppressTagFilterClickUntil = Date.now() + 120; },
});
const terminalTabs = mountTerminalTabs(document.querySelector('#session-tabs'), {
  onselect: (sessionId) => focusSession(sessionId),
  onactivate: (sessionId) => activateTerminalTab(sessionId),
  onclose: (sessionId) => stopSession(sessionId),
  ontooltip: (anchor) => tooltip.show(anchor),
  onhidetooltip: () => tooltip.hide(),
  onrender: (data) => finishTerminalTabsRender(data),
});
const terminalTabSorting = createTerminalTabSorting({
  onRelease: () => {
    if (sidebarRefreshPending) renderHosts(searchInput.value);
  },
  onReorder: (order) => reorderSessionTabs(order),
  onClearDragOutline: () => dragOutline.clear('tabs'),
  onFocus: () => focusActiveTerminal(),
});

const stack = document.querySelector('#terminal-stack');
const hostsScroll = document.querySelector('#hosts-scroll');
const terminalController = createTerminalController({
  stack,
  sessions: () => state.sessions,
  activeSessionId: () => state.activeSessionId,
  settings: () => state,
  writeSession: (sessionId, data) => apiWriteSSHSession(sessionId, data),
  resizeSession: (sessionId, columns, rows) => apiResizeSSHSession(sessionId, columns, rows),
  readClipboard,
  writeClipboard,
  openLink: (event, url) => openTerminalLink(event, url),
  closeSession: (sessionId) => stopSession(sessionId),
  reconnectSession: (sessionId) => reconnectClosedSession(sessionId),
  inputError: (kind, error) => writeNotice(`${terminalKindLabel(kind)} input error: ${error?.message ?? error}`),
});
const {
  renderTagFilters, toggleTagPopover, closeTagPopover, updateResourceTagAssignment, toggleTagFilter, clearTagFilters, setTagFilterMode, openTagPanel, closeTagPanel, createManagedTag, renameManagedTag, deleteManagedTag, toggleTagPanelTag, clearTagPanelSelection,
} = createTagController({
  state, api: backend, tagPanel, tagFilters, findResource, withBusy, refreshHosts, writeNotice, sidebarSorting,
  refreshSelection: () => { renderHosts(searchInput.value); renderSelection(); }, openConfirmModal, restoreTerminalFocusAfterOverlay,
});
const { deleteSelectedResource } = createResourceDeletion({
  state, findResource, openConfirmModal, withBusy, webAppTabForResource: id => webAppTabForResource(id),
  removeSessionFromUI: id => removeSessionFromUI(id), api: backend, writeNotice, refreshHosts,
  blocked: tab => tabBlocked(tab), sessionsForResource, stopSession: (...args) => stopSession(...args), tunnelsForResource, stopTunnel,
});
const startingTunnels = new Set();
const terminalOutput = createTerminalOutputBuffer({ sessions: () => state.sessions });
const {
  blocked: tabBlocked, stop: stopSession, remove: removeSessionFromUI, closed: markSessionClosed,
  failed: markSessionConnectionFailed, clearPending: clearPendingTabs, clearAll: clearAllSessionsFromUI,
} = createSessionLifecycle({
  blockers: tab => {
    const names = pluginToolbar.activeNames(tab);
    if (tunnelForTab(tab) || startingTunnels.has(tab.tabId)) names.push('SSH Tunnel');
    return names;
  },
  state, terminals: terminalController, output: terminalOutput, files: fileTransferWorkspaces,
  stopNative: apiStopSSHSession, notify: writeNotice, refresh: refreshTerminalUI,
  onBlocked: (tab, names) => showAppModal({
    kicker: tab.title, title: 'Tab in use',
    message: `Close or stop these tools before closing this tab: ${names.join(', ')}.`,
  }),
});
const {
  focus: focusSession, pending: createPendingTab, select: selectResource,
  webTab: webAppTabForResource, promoteWebApp: promoteWebAppTab,
} = createTabNavigation({
  state, clearPending: clearPendingTabs, createPane: terminalController.createPendingPane,
  isLocal: isLocalResource, target: resourceTarget, refresh: refreshTerminalUI,
});
const {
  loadWebAppBrowserSettings, openWebAppPanel, closeWebAppPanel, openSelectedWebApp, toggleSelectedWebAppTunnel, launchWebApp, submitWebAppAuth, closeWebAppAuthPanel,
} = createWebAppController({
  state, api: backend, webAppPanel, webAppAuthPanel, openURL: url => menuActions.openURL(url),
  resourceTagCatalog, showAppModal, writeNotice, restoreTerminalFocusAfterOverlay, findResource, withBusy,
  renderSidebar: () => renderHosts(searchInput.value), renderSelection, renderTabs,
  authInputFromPreference, launchWebAppWithHostKeyPrompt, promoteWebAppTab, loadKeys,
});
const { submitConnect, submitTunnel, openConnectPanel, closeConnectPanel, openTunnelPanel, closeTunnelPanel } = createConnectionPanels({
  state, findResource, quickConnect: resource => quickConnect(resource), connectPanel, tunnelPanel, withBusy, writeNotice, startSSHSessionWithHostKeyPrompt,
  attachStartedSession, refreshHosts, scheduleTerminalFit, tunnelForTab, startingTunnels, renderTunnelStatus, startSSHTunnelWithHostKeyPrompt,
  storage: localStorage, renderSidebar: () => { renderHosts(searchInput.value); renderTabs(); }, loadKeys, hasSavedPasswordFor, realSessionsForResource, restoreTerminalFocusAfterOverlay, loadTunnels,
});
const quickConnect = createQuickConnect({
  state, runConnection: withConnectionBusy, isLocal: isLocalResource,
  startLocal: () => apiStartLocalSession({ cols: 120, rows: 32 }),
  startSSH: resource => startSSHSessionWithHostKeyPrompt({
    resourceId: resource.id, ...authInputFromPreference(resource),
    trustHostKey: false, cols: 120, rows: 32,
  }, resource, 'Trust and connect'),
  attach: attachStartedSession, pendingFor: pendingSessionForResource, remove: removeSessionFromUI,
  failed: (id, resource, message) => markSessionConnectionFailed(id, resource.hostname, resourceTarget(resource), message),
  promptAuth: openConnectPanel, refreshHosts, notify: writeNotice, describeError: connectErrorMessage, isAuthError,
});
settingsController = createSettingsController({
  state,
  panel: settingsPanel,
  fontOptions: TERMINAL_FONT_FAMILY_OPTIONS,
  limits: { min: MIN_TERMINAL_FONT_SIZE, max: MAX_TERMINAL_FONT_SIZE },
  loadBrowserSettings: () => loadWebAppBrowserSettings(),
  saveBrowserSettings: (settings) => apiSaveWebAppBrowserSettings(settings),
  persistTerminalSettings: (settings) => persistTerminalSettings(localStorage, settings),
  applyTerminalSettings: (settings, { focus = true } = {}) => {
    terminalController.applySettings(settings);
    scheduleTerminalFit();
    if (focus) focusActiveTerminal();
  },
  restoreFocus: () => restoreTerminalFocusAfterOverlay(),
  notifyError: (message) => writeNotice(message, 'error'),
  notifySuccess: (message) => writeNotice(message),
});

const pluginToolbar = createPluginToolbar({
  onChange: renderTabs,
  state, tools: document.querySelector('#plugin-tools'), api: backend,
  selected: () => findResource(state.selectedId), isLocal: isLocalResource,
  icon: name => iconElement(Object.hasOwn(TABLER_ICONS, name) ? name : 'file-text'),
  prompt: withHostKeyPrompt, auth: authInputFromPreference, connect: openConnectPanel, notify: writeNotice,
});
pluginToolbar.refresh().catch(error => writeNotice(errorDetail(error), 'error'));
onRuntimeEvent('plugin:window', pluginToolbar.windowChanged);
const pluginsPanel = mount(PluginsPanel, {
  target: document.querySelector('#plugins-root'),
  props: {
    load: pluginToolbar.refresh,
    catalog: backend.listOnlinePlugins,
    install: backend.installOnlinePlugin,
    uninstall: backend.uninstallPlugin,
    confirmUninstall: (plugin) => openConfirmModal({
      kicker: 'Plugins', title: 'Uninstall ' + plugin.name + '?',
      message: 'Remove the installed plugin files from this computer?',
      confirmLabel: 'Uninstall', danger: true,
    }),
    restoreFocus: restoreTerminalFocusAfterOverlay,
    notifyError: (message) => writeNotice(message, 'error'),
    save: createPluginPreferences({
      setPluginEnabled: async (id, value) => {
        await apiSetPluginEnabled(id, value);
        await pluginToolbar.refresh();
      },
      notifyError: (message) => writeNotice(message, 'error'),
      confirmPluginEnable: (plugins) => {
        const permissions = [...new Set(plugins.flatMap(plugin => plugin.permissions ?? []))];
        return openConfirmModal({
          kicker: 'Plugins',
          title: `Enable ${plugins.map(plugin => plugin.name).join(', ')}?`,
          message: `Plugins are native programs and are not sandboxed.${permissions.length ? ` Requested permissions: ${permissions.join(', ')}.` : ''}`,
          confirmLabel: 'Enable',
          danger: false,
        });
      },
    }),
  },
});

window.addEventListener('resize', () => {
  scheduleTerminalFit();
  fileTransferShell.clampSize();
  syncSidebarScrollbarInset();
});

if (globalThis.ResizeObserver) {
  const terminalResizeObserver = new ResizeObserver(() => scheduleTerminalFit());
  terminalResizeObserver.observe(stack);
  const hostsResizeObserver = new ResizeObserver(() => syncSidebarScrollbarInset());
  hostsResizeObserver.observe(hostsScroll);
}

registerRuntimeEvents({
  on: onRuntimeEvent,
  events: RUNTIME_EVENT,
  state,
  decodeSSHOutput: (event) => terminalOutput.decode(event),
  writeSSHOutput: (sessionID, data) => terminalOutput.write(sessionID, data),
  discardSSHOutput: (sessionID) => terminalOutput.discard(sessionID),
  markSessionClosed,
  renderHosts: () => renderHosts(searchInput.value),
  renderTunnelStatus: () => { renderTunnelStatus(); renderTabs(); },
  renderSelection,
  writeNotice,
  clearSessions: clearAllSessionsFromUI,
  closeFileTransfers: () => fileTransferWorkspaces.closeAll(),
  refreshHosts,
  loadTunnels,
  restoreFocus: restoreTerminalFocusAfterOverlay,
  showHostsFilePreview: (result) => menuActions.showHostsPreview(result),
  openSettings: () => { if (!pluginsPanel.isOpen()) settingsController.open(); },
  openPlugins: () => { if (!settingsPanel.isOpen()) pluginsPanel.open(); },
  openSSHKeys: () => openKeysPanel({ allowInstall: false }),
  showAbout: (info) => menuActions.showAbout(info),
  showUpdate: (info, manual) => updateController.show(info, manual),
  showUpdateError: (message) => updateController.showError(message),
});

const searchInput = document.querySelector('#search');
document.querySelector('#toggle-sidebar').addEventListener('click', () => toggleSidebar());
searchInput.addEventListener('input', () => scheduleHostRender());
['beforeinput', 'keydown', 'keyup'].forEach((eventName) => {
  searchInput.addEventListener(eventName, (event) => event.stopPropagation());
});
document.querySelector('#open-add-menu').addEventListener('click', () => toggleAddResourceMenu());
document.querySelectorAll('[data-add-resource]').forEach((button) => {
  button.addEventListener('click', () => {
    closeAddResourceMenu();
    if (button.dataset.addResource === 'webapp') openWebAppPanel();
    else openResourcePanel('host');
  });
});
document.querySelector('#open-tag-manager').addEventListener('click', () => openTagPanel());
document.querySelector('#open-keys-panel').addEventListener('click', () => openKeysPanel({ allowInstall: true }));
document.querySelector('#open-tunnel-panel').addEventListener('click', () => {
  const selected = findResource(state.selectedId);
  if (!selected || selected.type === 'webapp' || isLocalResource(selected.resource)) return;
  if (state.sessions.get(state.activeSessionId)?.resourceId !== selected.resource.id) selectResource(selected.resource);
  openTunnelPanel();
});
document.querySelector('#open-file-transfer').addEventListener('click', () => openFileTransferModal());
document.querySelector('#edit-resource').addEventListener('click', () => {
  const selected = findResource(state.selectedId);
  if (selected?.type === 'webapp') openWebAppPanel(selected.resource);
  else openEditPanel();
});
document.querySelector('#header-add-subsystem').addEventListener('click', () => {
  const selected = findResource(state.selectedId);
  if (selected && selected.type !== 'webapp' && !isLocalResource(selected.resource)) openResourcePanel('subsystem', selected.resource.id);
});
document.querySelector('#connect').addEventListener('click', () => {
  const selected = findResource(state.selectedId);
  if (selected?.type === 'webapp') openSelectedWebApp();
  else openConnectPanel();
});
document.querySelector('#disconnect').addEventListener('click', () => disconnectActiveSession());
document.querySelector('#delete-resource').addEventListener('click', () => deleteSelectedResource());
document.querySelector('#message-log-button').addEventListener('click', () => messageCenter.openLog());
document.querySelector('#decrease-terminal-font').addEventListener('click', () => settingsController.adjustFontSize(-1));
document.querySelector('#increase-terminal-font').addEventListener('click', () => settingsController.adjustFontSize(1));
fieldHelp.bind(document.querySelectorAll('.field-help-trigger'));
document.querySelector('#edit-context-menu').addEventListener('click', (event) => editContextMenu.run(event));
document.addEventListener('contextmenu', (event) => editContextMenu.open(event));
document.addEventListener('pointerdown', (event) => {
  if (!event.target.closest?.('#edit-context-menu')) editContextMenu.hide();
  if (!event.target.closest?.('.field-label-with-help')) fieldHelp.close();
  schedulePointerDragOutline(event);
  if (!event.target.closest?.('#open-add-menu, #add-resource-menu')) closeAddResourceMenu();
});
window.addEventListener('pointerup', () => dragOutline.clearAll());
window.addEventListener('pointercancel', () => dragOutline.clearAll());
window.addEventListener('blur', () => dragOutline.clearAll());
window.addEventListener('keydown', createEscapeHandler([
  [appOverlays.isFileConflictOpen, () => appOverlays.resolveFileConflict(null)],
  [appOverlays.isConfirmOpen, () => resolveConfirmModal(false)],
  [appOverlays.isAppOpen, closeAppModal],
  [pluginsPanel.isOpen, () => pluginsPanel.close()],
  [settingsPanel.isOpen, () => settingsController.close()],
  [tagPanel.isOpen, closeTagPanel],
], () => { fieldHelp.close(); editContextMenu.hide(); }));

await loadCapabilities();
await loadHosts();
await loadKeySettings();

await loadKeys();
await loadTunnels();
applySidebarState();
updateController.schedule();
window.setTimeout(() => {
  openInitialLocalSession().catch((error) => {
    writeNotice(`Could not initialize local terminal UI: ${error?.message ?? error}`, 'error');
  });
}, 0);

async function hasSavedPasswordFor(resource) {
  if (resource.auth?.method !== 'password') return false;
  try {
    return await apiHasSavedPassword(resource.id);
  } catch {
    return false;
  }
}

async function loadCapabilities() {
  state.localShellSupported = await apiSupportsLocalShell();
}

async function loadHosts() {
  return await withBusy(async () => {
    await refreshHosts();
  });
}

async function refreshHosts() {
  const [workspace, tags, runtimes] = await Promise.all([apiListWorkspace(), apiListTags(), apiListWebAppRuntimes()]);
  state.hosts = workspace.hosts ?? [];
  state.webApps = workspace.webApps ?? [];
  state.topLevelOrder = workspace.topLevelOrder ?? state.hosts.map((host) => host.id);
  state.tags = tags;
  state.webAppRuntimes = new Map((runtimes ?? []).map((runtime) => [runtime.webAppId, runtime]));
  const activeSession = state.sessions.get(state.activeSessionId);
  if (activeSession && findResource(activeSession.resourceId)) {
    state.selectedId = activeSession.resourceId;
  } else if (state.selectedId && !findResource(state.selectedId)) {
    state.selectedId = null;
  }
  if (!state.selectedId && !activeSession && state.localShellSupported) {
    state.selectedId = LOCAL_RESOURCE_ID;
  } else if (!state.selectedId && !activeSession && state.topLevelOrder.length > 0) {
    state.selectedId = state.topLevelOrder[0];
  }
  renderHosts(searchInput.value);
  renderSelection();
}



async function loadTunnels() {
  const tunnels = await apiListSSHTunnels();
  state.tunnels = new Map(tunnels.map((tunnel) => [tunnel.tunnelId, tunnel]));
  renderTabs();
  renderHosts(searchInput.value);
}


async function createResourceTag(name) {
  const created = await withBusy(() => apiCreateTag(name));
  if (!created) return '';
  state.tags = [...state.tags, created];
  return created;
}


function toggleAddResourceMenu() {
  const menu = document.querySelector('#add-resource-menu');
  const button = document.querySelector('#open-add-menu');
  const open = menu.hidden;
  menu.hidden = !open;
  button.setAttribute('aria-expanded', String(open));
}

function closeAddResourceMenu() {
  document.querySelector('#add-resource-menu').hidden = true;
  document.querySelector('#open-add-menu').setAttribute('aria-expanded', 'false');
}







function openConfirmModal({ kicker = 'Confirm', title, message, confirmLabel = 'Confirm', danger = true }) {
  return appOverlays.confirm({ kicker, title, message, confirmLabel, danger });
}

function resolveConfirmModal(confirmed) {
  appOverlays.resolveConfirm(confirmed);
}

function showAppModal(options) {
  appOverlays.show(options);
}

function closeAppModal() {
  appOverlays.closeApp();
}

async function stopResourceTunnel(resourceId) {
  const tunnel = tunnelForTab(state.sessions.get(state.activeSessionId));
  if (!tunnel || tunnel.resourceId !== resourceId) return;
  await withBusy(async () => {
    await stopTunnel(tunnel.tunnelId);
    renderTunnelStatus();
    writeNotice(`Stopped tunnel on ${tunnel.localAddress}.`);
  });
}

async function stopTunnel(tunnelID) {
  await apiStopSSHTunnel(tunnelID);
  state.tunnels.delete(tunnelID);
  renderTabs();
  renderHosts(searchInput.value);
}

async function disconnectActiveSession() {
  if (!state.activeSessionId) return;
  await stopSession(state.activeSessionId);
}

function refreshTerminalUI(focus = false) {
  renderTabs();
  renderSelection();
  scheduleTerminalFit();
  if (focus) focusActiveTerminal();
}

function resourceTagCatalog() {
  return mergeTagCatalog(state.tags, [...state.hosts, ...state.webApps]);
}

function scheduleHostRender() {
  if (searchRenderFrame) cancelAnimationFrame(searchRenderFrame);
  searchRenderFrame = requestAnimationFrame(() => {
    searchRenderFrame = 0;
    renderHosts(searchInput.value);
    renderSelection();
  });
}

function renderHosts(filter = '') {
  // Destroying any Sortable resets its shared drag state, including the tab mirror.
  if (terminalTabSorting.isDragging()) {
    sidebarRefreshPending = true;
    return;
  }
  sidebarRefreshPending = false;
  closeTagPopover();
  dragOutline.clear('hosts');
  sidebarSorting.destroy();
  renderTagFilters();
  void sidebarResources.update(sidebarTreeData({
    hosts: state.hosts,
    webApps: state.webApps,
    topLevelOrder: state.topLevelOrder,
    query: filter,
    activeTags: state.activeTagFilters,
    tagFilterMode: state.tagFilterMode,
    localShellSupported: state.localShellSupported,
    tunnels: state.tunnels.values(),
    webAppRuntimes: state.webAppRuntimes,
    selectedId: state.selectedId,
    sidebarCollapsed: state.sidebarCollapsed,
  }));
}

function finishSidebarRender(data) {
  if (sidebarRenderFrame) cancelAnimationFrame(sidebarRenderFrame);
  sidebarRenderFrame = requestAnimationFrame(() => {
    sidebarRenderFrame = 0;
    if (terminalTabSorting.isDragging()) {
      sidebarRefreshPending = true;
      return;
    }
    syncSidebarScrollbarInset();
    sidebarSorting.initialize({ container: document.querySelector('#hosts'), canReorder: data.canReorder });
  });
}

function selectSidebarResource(resourceId) {
  const selected = findResource(resourceId);
  if (selected) selectResource(selected.resource);
}

function activateSidebarResource(resourceId, type) {
  const selected = findResource(resourceId);
  if (!selected) return;
  state.selectedId = resourceId;
  if (type === 'webapp') {
    selectResource(selected.resource);
    launchWebApp(selected.resource);
  } else {
    createPendingTab(selected.resource);
    quickConnect(selected.resource);
  }
}


async function persistHostOrder(order) {
  const previousOrder = state.topLevelOrder;
  if (order.length !== previousOrder.length || order.every((id, index) => id === previousOrder[index])) return;

  await withBusy(async () => {
    await apiReorderTopLevel(order);
    state.topLevelOrder = [...order];
    writeNotice('Connection order updated.');
  });
  renderHosts(searchInput.value);
  renderSelection();
}

function toggleSidebar() {
  state.sidebarCollapsed = !state.sidebarCollapsed;
  localStorage.setItem('bashes.sidebarCollapsed', String(state.sidebarCollapsed));
  applySidebarState();
  scheduleTerminalFit();
  focusActiveTerminal();
}

function applySidebarState() {
  app.classList.toggle('sidebar-collapsed', state.sidebarCollapsed);
  const toggle = document.querySelector('#toggle-sidebar');
  toggle.title = state.sidebarCollapsed ? 'Expand sidebar' : 'Compact sidebar';
  toggle.setAttribute('aria-label', toggle.title);
  toggle.setAttribute('aria-expanded', String(!state.sidebarCollapsed));
  tooltip.hide();
  requestAnimationFrame(syncSidebarScrollbarInset);
}

function syncSidebarScrollbarInset() {
  const inset = sidebarListInset(hostsScroll.offsetWidth, hostsScroll.clientWidth);
  hostsScroll.style.setProperty('--hosts-scroll-inset', `${inset}px`);
  if (state.sidebarCollapsed) {
    app.style.setProperty('--compact-card-width', `${hostsScroll.clientWidth - inset}px`);
  }
}


async function attachStartedSession(sessionID, resource, kind = 'ssh', replaceSessionID = '') {
  try {
    createSession(sessionID, resource, kind, replaceSessionID);
    if (kind === 'ssh') state.retryKeys.delete(resource.id);
  } catch (error) {
    await apiStopSSHSession(sessionID).catch(() => {});
    const attachError = new Error(`Terminal UI initialization failed: ${error?.message ?? error}`);
    attachError.stage = 'terminal-ui';
    throw attachError;
  }
}

function createSession(sessionID, resource, kind, replaceSessionID) {
  const active = attachTerminalTab({
    state, terminals: terminalController, output: terminalOutput,
  }, sessionID, resource, kind, resourceTarget(resource), replaceSessionID);
  renderTabs();
  renderSelection();
  scheduleTerminalFit();
  if (active) focusActiveTerminal();
}

function renderTabs() {
  tooltip.hide();
  const empty = document.querySelector('#empty-terminal');
  const sessions = [...state.sessions.values()];
  empty.hidden = Boolean(state.activeSessionId);
  const resourceTooltips = new Map(sessions.flatMap((session) => {
    const resource = findResource(session.resourceId)?.resource;
    return resource ? [[session.resourceId, resourceTooltip(resource)]] : [];
  }));
  terminalTabs.update(terminalTabsData({
    hasTools: tab => fileTransferWorkspaces.hasTab(tab.tabId) || pluginToolbar.hasTab(tab) || Boolean(tunnelForTab(tab)),
    sessions,
    activeSessionId: state.activeSessionId,
    resourceTooltips,
  }));

  terminalController.showActivePanes();
  renderPendingTools(state.sessions.get(state.activeSessionId));
}

function renderPendingTools(tab) {
  if (!tab?.pending) return;
  const tools = tab.element?.querySelector('.pending-tools');
  if (!tools) return;
  const plugins = tools.querySelector('.pending-plugins');
  tools.replaceChildren(plugins);
  function add(name, icon, open) {
    const button = document.createElement('button');
    button.type = 'button';
    button.append(iconElement(icon), name);
    button.onclick = open;
    tools.append(button);
  }
  if (fileTransferWorkspaces.hasTab(tab.tabId)) add('Files', 'folder', openFileTransferModal);
  if (tunnelForTab(tab)) add('SSH Tunnel', 'arrows-transfer-up', () => openTunnelPanel());
}

function finishTerminalTabsRender(data) {
  terminalTabSorting.initialize(document.querySelector('#session-tabs'), data.tabs.length > 1);
}


function activateTerminalTab(sessionID) {
  const session = state.sessions.get(sessionID);
  if (!session) return;
  if (session.kind === 'webapp' && session.pending) {
    const webApp = findResource(session.resourceId)?.resource;
    if (webApp) launchWebApp(webApp);
  } else if (session.closed) {
    reconnectClosedSession(session.id);
  }
}

function reorderSessionTabs(order) {
  const ids = new Map([...state.sessions.values()].map(tab => [tab.tabId, tab.id]));
  state.sessions = orderSessions(state.sessions, order.map(tabId => ids.get(tabId)));
  renderTabs();
}

function schedulePointerDragOutline(event) {
  if (event.button !== 0) return;
  if (event.target.closest?.('.resource-tag, .tag-filter-chip')) return;
  const tab = event.target.closest?.('.session-tab');
  if (terminalTabSorting.isActive() && tab) {
    dragOutline.schedule('tabs', tab.closest('.session-tab-wrap'));
    return;
  }
  const host = event.target.closest?.('.host-block');
  if (sidebarSorting.hostSortingActive() && host) dragOutline.schedule('hosts', host);
}

function openResourcePanel(mode, hostID = '') {
  resourcePanel.open(resourcePanelData({
    hosts: state.hosts,
    mode,
    parent: mode === 'subsystem' ? findResource(hostID)?.resource : null,
    catalog: resourceTagCatalog(),
  }));
}

function openEditPanel() {
  const selected = findResource(state.selectedId);
  if (!selected) return;
  resourcePanel.open(resourcePanelData({
    mode: 'edit',
    hosts: state.hosts,
    resourceType: selected.type,
    parent: selected.parent,
    resource: selected.resource,
    catalog: resourceTagCatalog(),
  }));
}

function closeResourcePanel() {
  resourcePanel.close();
  restoreTerminalFocusAfterOverlay();
}



async function openFileTransferModal() {
  if (!FILE_TRANSFER_ENABLED) return;
  const selected = findResource(state.selectedId)?.resource;
  if (!selected) return;
  if (isLocalResource(selected)) return;
  try {
    if (state.sessions.get(state.activeSessionId)?.resourceId !== selected.id) createPendingTab(selected);
    await fileTransferWorkspaces.open(selected, state.sessions.get(state.activeSessionId).tabId);
  } catch (error) {
    writeNotice(`Could not open Files: ${errorDetail(error)}`, 'error');
  }
}

function confirmFileTransferCancellation(job) {
  const pathParts = String(job?.current || job?.sourceIds?.[0] || job?.sourcePaths?.[0] || 'this transfer')
    .split(/[\\/]/)
    .filter(Boolean);
  const name = pathParts[pathParts.length - 1];
  return openConfirmModal({
    kicker: 'File Transfer',
    title: 'Cancel transfer?',
    message: `${name || 'This file'} is still being transferred. The partial destination file may be removed.`,
    confirmLabel: 'Cancel transfer',
  });
}

function renderFileTransferBackgroundIndicator() {
  const { backgrounded, active } = fileTransferWorkspaces.indicator(state.selectedId, state.sessions.get(state.activeSessionId)?.tabId);
  const button = document.querySelector('#open-file-transfer');
  if (!button) return;
  const label = active
    ? 'File transfer running in background'
    : backgrounded ? 'Files in background' : 'Files';

  button.classList.toggle('file-transfer-backgrounded', backgrounded);
  button.classList.toggle('file-transfer-running', active);
  button.title = label;
  button.setAttribute('aria-label', label);
}

function renderSelection() {
  pluginToolbar.render();
  renderFileTransferBackgroundIndicator();
  sidebarResources.setSelection(state.selectedId);

  const selected = findResource(state.selectedId);
  const activeSession = state.sessions.get(state.activeSessionId);
  const title = document.querySelector('#session-title');
  const edit = document.querySelector('#edit-resource');
  const addSubsystem = document.querySelector('#header-add-subsystem');
  const keys = document.querySelector('#open-keys-panel');
  const fileTransfer = document.querySelector('#open-file-transfer');
  const tunnel = document.querySelector('#open-tunnel-panel');
  const connect = document.querySelector('#connect');
  const disconnect = document.querySelector('#disconnect');
  const remove = document.querySelector('#delete-resource');

  const webAppSelected = selected?.type === 'webapp';
  if (activeSession) {
    title.textContent = activeSession.title;
  } else if (selected) {
    title.textContent = resourceName(selected.resource);
  } else {
    title.textContent = 'No session selected';
  }
  renderKeysPanel();
  renderWorkbench(selected);

  if (!selected) {
    edit.disabled = true;
    addSubsystem.disabled = true;
    addSubsystem.hidden = false;
    keys.hidden = false;
    keys.closest('.session-action-group').hidden = false;
    keys.disabled = state.busy;
    fileTransfer.disabled = true;
    fileTransfer.hidden = !FILE_TRANSFER_ENABLED;
    tunnel.classList.remove('tunnel-open');
    tunnel.disabled = true;
    tunnel.hidden = false;
    connect.disabled = true;
    disconnect.disabled = true;
    disconnect.hidden = false;
    remove.disabled = true;
    return;
  }

  const localSelected = isLocalResource(selected.resource);
  const connectionPending = state.connectingResourceIds.has(selected.resource.id);
  addSubsystem.hidden = webAppSelected;
  edit.disabled = state.busy || !selected || localSelected;
  addSubsystem.disabled = state.busy || !selected || localSelected || webAppSelected;
  keys.hidden = webAppSelected;
  keys.closest('.session-action-group').hidden = webAppSelected;
  keys.disabled = state.busy;
  fileTransfer.hidden = webAppSelected || !FILE_TRANSFER_ENABLED;
  fileTransfer.disabled = state.busy || !selected || localSelected || webAppSelected || !FILE_TRANSFER_ENABLED;
  tunnel.hidden = webAppSelected;
  tunnel.disabled = state.busy || !selected || localSelected || webAppSelected;
  disconnect.hidden = webAppSelected;
  const connectLabel = webAppSelected
    ? 'Open'
    : realSessionsForResource(selected.resource.id).length > 0 ? 'New Session' : 'Connect';
  connect.querySelector('.connect-action-icon').replaceChildren(iconElement(webAppSelected ? 'external-link' : 'player-play-filled'));
  connect.querySelector('.connect-action-label').textContent = connectLabel;
  connect.title = connectLabel;
  connect.setAttribute('aria-label', connectLabel);
  connect.disabled = state.busy || !selected || connectionPending;
  disconnect.disabled = state.busy || !activeSession || activeSession.closed || webAppSelected;
  remove.disabled = state.busy || !selected || localSelected;
  renderTunnelStatus();
}

function renderWorkbench(selected) {
  const activeTab = state.sessions.get(state.activeSessionId);
  const webApp = activeTab?.kind === 'webapp' && selected?.type === 'webapp' ? selected.resource : null;
  stack.classList.toggle('webapp-active', Boolean(webApp));
  const gateway = webApp?.connectionMode === 'tunnel' ? findResource(webApp.gatewayResourceId)?.resource : null;
  webAppWorkspace.update(webAppWorkspaceData({
    webApp,
    gateway,
    runtime: webApp ? state.webAppRuntimes.get(webApp.id) : null,
    busy: state.busy,
  }));
}


function authInputFromPreference(resource) {
  const auth = resource?.auth;
  if (!auth) return {};

  if (auth.method === 'key' && auth.keyName) {
    return { keyName: auth.keyName };
  }
  if (auth.method === 'path' && auth.privateKeyPath) {
    return { privateKeyPath: auth.privateKeyPath };
  }
  return {};
}





function renderTunnelStatus() {
  const tunnel = tunnelForTab(state.sessions.get(state.activeSessionId));
  document.querySelector('#open-tunnel-panel').classList.toggle('tunnel-open', Boolean(tunnel));
  tunnelPanel.setTunnel(tunnel);
}

function findResource(id) {
  return findWorkspaceResource(state, id);
}

function sessionsForResource(resourceId) {
	return sessionsForResourceFromState(state.sessions, resourceId);
}

function realSessionsForResource(resourceId) {
	return realSessionsForResourceFromState(state.sessions, resourceId);
}

function pendingSessionForResource(resourceId) {
	return pendingSessionForResourceFromState(state.sessions, resourceId);
}


async function openInitialLocalSession() {
  if (!state.localShellSupported || state.sessions.size > 0) return;
  await quickConnect(localResource());
}

function tunnelForTab(tab) {
  return tabTunnel(state.tunnels, tab);
}

function tunnelsForResource(resourceId) {
  if (resourceId === LOCAL_RESOURCE_ID) return [];
  return [...state.tunnels.values()].filter((tunnel) => tunnel.resourceId === resourceId);
}


async function reconnectClosedSession(sessionID) {
  const session = state.sessions.get(sessionID);
  if (!session?.closed) return;
  const resource = isLocalResource(session.resourceId)
    ? localResource()
    : findResource(session.resourceId)?.resource;
  if (!resource) {
    writeNotice(`Cannot reconnect ${session.title}: resource no longer exists.`);
    return;
  }
  await quickConnect(resource, { failureSessionID: sessionID });
}


async function withBusy(task) {
  return busyController.run(task);
}

async function withConnectionBusy(resourceID, task) {
  return busyController.runConnection(resourceID, task);
}

function focusActiveTerminal() {
  terminalController.focusActive();
}

function restoreTerminalFocusAfterOverlay() {
  restoreAfterOverlay(focusActiveTerminal);
}

function scheduleTerminalFit() {
  terminalController.scheduleFit();
}


function openTerminalLink(event, value) {
  const url = externalHttpURL(value);
  if (!url) {
    writeNotice('Blocked an unsupported terminal link.', 'error');
    return;
  }
  event?.preventDefault?.();
  menuActions.openURL(url);
}
