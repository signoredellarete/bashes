import {
  installInputForKey,
  keyChoice,
  keyChoiceLabel,
  keyChoiceValue,
  keySource,
  sshKeysPanelData,
} from './model.js';
import { isLocalResource } from '../features/resources/model.js';
import { isWebAppResource } from '../web-apps/model.js';
import { keyInstallErrorMessage } from '../connections/messages.js';
import { authValues } from '../connections/auth-model.js';

export function createKeyController({ state, api, sshKeysPanel, findResource, withBusy, writeNotice, refreshHosts, installSSHKeyWithHostKeyPrompt, openConfirmModal, writeClipboard, restoreTerminalFocusAfterOverlay }) {
  let selectionRevision = 0;
  async function loadKeys({ opening = false } = {}) {
    const inventory = await api.getSSHKeyInventory();
    state.keys = inventory.keys ?? [];
    state.keySources = inventory.sources ?? [];
    const data = keysPanelData(opening);
    state.selectedKeyValue = data.selectedValue;
    if (opening) sshKeysPanel.open(data);
    else sshKeysPanel.update(data);
    await renderSelectedKey();
  }

  async function loadKeySettings() {
    state.keySettings = await api.getSSHKeySettings();
    renderKeysPanel();
  }

  async function submitGenerateKey(input) {
    await withBusy(async () => {
      const key = await api.generateSSHKey(input);
      state.selectedKeyValue = keyChoiceValue({ ...key, source: 'bashes' });
      await loadKeys();
      sshKeysPanel.resetAddForms();
      sshKeysPanel.show('main');
      showKeyActionStatus(`Generated ${key.name}. The new key is selected.`, 'success');
      sshKeysPanel.highlight(state.selectedKeyValue);
    });
  }

  async function submitImportKeyPair(input) {
    setKeyImportStatus('Validating and importing key pair ...', 'pending');
    await withBusy(async () => {
      try {
        const key = await api.importSSHKeyPair(input);
        state.selectedKeyValue = keyChoiceValue(key);
        await loadKeys();
        sshKeysPanel.resetAddForms();
        sshKeysPanel.show('main');
        showKeyActionStatus(`Imported ${key.name}. The new key is selected.`, 'success');
        sshKeysPanel.highlight(state.selectedKeyValue);
      } catch (error) {
        const message = `Could not import SSH key pair: ${error?.message ?? error}`;
        setKeyImportStatus(message, 'error');
        writeNotice(message);
      }
    });
  }

  async function submitKeyDirectory(directory) {
    await withBusy(async () => {
      try {
        state.keySettings = await api.saveSSHKeySettings({ customDirectory: directory });
        await loadKeys();
        const customCount = state.keys.filter((key) => keySource(key) === 'custom').length;
        if (state.keySettings.customDirectory && customCount === 0) {
          setKeyDirectoryStatus('Saved, but no SSH keys were found in that directory.', 'pending');
        } else if (state.keySettings.customDirectory) {
          setKeyDirectoryStatus(`Saved. Found ${customCount} custom key${customCount === 1 ? '' : 's'}.`, 'success');
        } else {
          setKeyDirectoryStatus('Custom keys directory cleared.', 'success');
        }
      } catch (error) {
        const message = `Could not save custom keys directory: ${error?.message ?? error}`;
        setKeyDirectoryStatus(message, 'error');
        writeNotice(message);
        sshKeysPanel.focus('directory');
      }
    });
  }

  async function submitInstallKey(input) {
    const selected = findResource(state.selectedId)?.resource;
    const selectedKey = keyChoice(state.keys, input.selectedValue);
    if (!selected || isLocalResource(selected)) {
      setKeyInstallStatus('Select a host or subsystem before installing a key.', 'error');
      writeNotice('Select a host or subsystem before installing a key.');
      return;
    }
    if (!selectedKey) {
      setKeyInstallStatus('Select or generate an SSH key before installing it.', 'error');
      writeNotice('Select or generate an SSH key before installing it.');
      return;
    }

    const keyLabel = keyChoiceLabel(selectedKey);
    setKeyInstallStatus(`Installing key ${keyLabel} on ${selected.hostname} ...`, 'pending');
    await withBusy(async () => {
      try {
        await installSSHKeyWithHostKeyPrompt({
          resourceId: selected.id,
          ...installInputForKey(selectedKey),
          password: input.password,
          trustHostKey: input.trustHostKey,
        }, selected);
        sshKeysPanel.resetInstall(false);
        await refreshHosts();
        setKeyInstallStatus(`Installed key ${keyLabel} on ${selected.hostname}.`, 'success');
        writeNotice(`Installed key ${keyLabel} on ${selected.hostname}.`);
      } catch (error) {
        const message = keyInstallErrorMessage(error, selected);
        setKeyInstallStatus(message, 'error');
        writeNotice(message);
        sshKeysPanel.focus('install-password');
      }
    });
  }

  async function openKeysPanel({ allowInstall = true } = {}) {
    state.keyInstallEnabled = allowInstall;

    await loadKeySettings();
    await loadKeys({ opening: true });
  }

  function closeKeysPanel() {
    selectionRevision++;
    sshKeysPanel.close();
    state.keyInstallEnabled = true;
    restoreTerminalFocusAfterOverlay();
  }

  function keysPanelData(opening = false) {
    const selected = findResource(state.selectedId)?.resource;
    const installTarget = selected && !isLocalResource(selected) && !isWebAppResource(selected) ? selected : null;
    return sshKeysPanelData({
      keys: state.keys,
      sources: state.keySources,
      settings: state.keySettings,
      selectedValue: opening && installTarget && state.keyInstallEnabled
        ? authValues(installTarget, state.keys).keyChoice
        : state.selectedKeyValue,
      installTarget,
      installEnabled: state.keyInstallEnabled,
    });
  }

  function renderKeysPanel() {
    const data = keysPanelData();
    state.selectedKeyValue = data.selectedValue;
    sshKeysPanel.update(data);
  }

  async function selectSSHKey(value) {
    state.selectedKeyValue = value;
    renderKeysPanel();
    await renderSelectedKey();
  }

  async function browseKeyDirectory() {
    try {
      const directory = await api.chooseSSHKeyDirectory();
      if (directory) sshKeysPanel.setDirectory(directory);
    } catch (error) {
      const message = `Could not choose SSH keys directory: ${error?.message ?? error}`;
      setKeyDirectoryStatus(message, 'error');
      writeNotice(message);
    }
  }

  async function rescanKeySources(announce = true) {
    if (announce) setKeyDirectoryStatus('Scanning key sources ...', 'pending');
    try {
      await loadKeys();
      if (announce) setKeyDirectoryStatus('Key sources rescanned.', 'success');
    } catch (error) {
      const message = `Could not rescan key sources: ${error?.message ?? error}`;
      setKeyDirectoryStatus(message, 'error');
      writeNotice(message);
    }
  }

  async function renderSelectedKey() {
    const revision = ++selectionRevision;
    sshKeysPanel.hidePrivate();
    setKeyViewStatus('', '');
    const selectedKey = keyChoice(state.keys, state.selectedKeyValue);
    if (!selectedKey) {
      sshKeysPanel.setPublicKey('');
      return;
    }
    try {
      const publicKey = keySource(selectedKey) !== 'bashes'
        ? await api.readSSHPublicKeyPath(selectedKey.publicKey || selectedKey.privateKey)
        : await api.readSSHPublicKey(selectedKey.name);
      if (revision === selectionRevision) sshKeysPanel.setPublicKey(publicKey);
    } catch (error) {
      if (revision !== selectionRevision) return;
      sshKeysPanel.setPublicKey('');
      const message = `Could not read SSH key ${keyChoiceLabel(selectedKey)}: ${error?.message ?? error}`;
      setKeyViewStatus(message, 'error');
      writeNotice(message);
    }
  }

  async function showSelectedPrivateKey(value) {
    const revision = selectionRevision;
    const selectedKey = keyChoice(state.keys, value);
    if (!selectedKey) {
      setKeyViewStatus('Select an SSH key first.', 'error');
      return;
    }

    setKeyViewStatus('Reading private key ...', 'pending');
    try {
      const privateKey = keySource(selectedKey) === 'bashes'
        ? await api.readSSHPrivateKey(selectedKey.name)
        : await api.readSSHPrivateKeyPath(selectedKey.privateKey);
      if (revision !== selectionRevision || state.selectedKeyValue !== value) return;
      sshKeysPanel.setPrivateKey(privateKey);
      setKeyViewStatus('', '');
    } catch (error) {
      if (revision !== selectionRevision || state.selectedKeyValue !== value) return;
      sshKeysPanel.hidePrivate();
      const message = `Could not read private key ${keyChoiceLabel(selectedKey)}: ${error?.message ?? error}`;
      setKeyViewStatus(message, 'error');
      writeNotice(message);
    }
  }

  async function copySelectedPublicKey(publicKey) {
    const value = String(publicKey ?? '').trim();
    if (!value) {
      setKeyViewStatus('No public key is available to copy.', 'error');
      return;
    }
    try {
      await writeClipboard(value);
      setKeyViewStatus('Public key copied.', 'success');
    } catch (error) {
      const message = `Could not copy public key: ${error?.message ?? error}`;
      setKeyViewStatus(message, 'error');
      writeNotice(message);
    }
  }

  function resourcesUsingManagedKey(name) {
    const resources = [];
    const visit = (resource) => {
      if (resource?.auth?.method === 'key' && resource.auth.keyName === name) {
        resources.push(resource.hostname);
      }
      for (const child of resource?.subsystems ?? []) visit(child);
    };
    for (const host of state.hosts) visit(host);
    return resources;
  }

  async function deleteSelectedManagedKey(value) {
    const selectedKey = keyChoice(state.keys, value);
    if (!selectedKey || keySource(selectedKey) !== 'bashes') return;
    const usages = resourcesUsingManagedKey(selectedKey.name);
    const usageMessage = usages.length > 0
      ? `\n\nUsed by: ${usages.join(', ')}. Update those connections after deletion.`
      : '';
    const confirmed = await openConfirmModal({
      kicker: 'SSH Keys',
      title: `Delete ${selectedKey.name}?`,
      message: `The local public and private key files will be removed. Keys already installed on remote systems are not removed.${usageMessage}`,
      confirmLabel: 'Delete key',
    });
    if (!confirmed) return;

    await withBusy(async () => {
      try {
        await api.deleteSSHKey(selectedKey.name);
        await loadKeys();
        showKeyActionStatus(`Deleted ${selectedKey.name}.`, 'success');
      } catch (error) {
        const message = `Could not delete SSH key: ${error?.message ?? error}`;
        setKeyViewStatus(message, 'error');
        writeNotice(message);
      }
    });
  }

  function showKeyActionStatus(message, kind) {
    sshKeysPanel.setStatus('action', message, kind);
  }

  function setKeyDirectoryStatus(message, kind) {
    sshKeysPanel.setStatus('directory', message, kind);
  }

  function setKeyImportStatus(message, kind) {
    sshKeysPanel.setStatus('import', message, kind);
  }

  function setKeyViewStatus(message, kind) {
    sshKeysPanel.setStatus('view', message, kind);
  }

  function setKeyInstallStatus(message, kind) {
    sshKeysPanel.setStatus('install', message, kind);
  }

  return { loadKeys, loadKeySettings, openKeysPanel, closeKeysPanel, renderKeysPanel, selectSSHKey, submitGenerateKey, submitImportKeyPair, submitKeyDirectory, submitInstallKey, showSelectedPrivateKey, copySelectedPublicKey, deleteSelectedManagedKey, browseKeyDirectory, rescanKeySources };
}
