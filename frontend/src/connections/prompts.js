import { parseUnknownHostKeyError, parseHostKeyMismatchError, parsePublicTunnelBindError } from '../ssh-errors.js';

export function createConnectionPrompts({ confirm, startSSH, startTunnel, installKey, launchApp }) {
  async function run(operation, input, resource, label, tunnel = false) {
    try {
      return await operation(input);
    } catch (error) {
      const bind = tunnel && parsePublicTunnelBindError(error);
      if (bind && !input.allowPublicBind) {
        const warning = input.type === 'socks'
          ? `This exposes an unauthenticated SOCKS proxy on ${bind.host}. Anyone who can reach this address may use the tunnel.`
          : `This exposes the tunnel listener on ${bind.host} instead of loopback.`;
        if (!await confirm({
          kicker: 'Public Tunnel', title: `Bind tunnel to ${bind.host}?`,
          message: `${warning}\n\nContinue only if this network exposure is intentional.`, confirmLabel: 'Bind Publicly',
        })) throw error;
        return run(operation, { ...input, allowPublicBind: true }, resource, label, tunnel);
      }
      if (!resource || input.acceptHostKey || input.replaceHostKey) throw error;
      const retry = await confirmHostKeyChange(confirm, error, resource, label);
      if (!retry) throw error;
      return run(operation, { ...input, ...retry }, resource, label, tunnel);
    }
  }

  return {
    withHostKeyPrompt: (operation, input, resource) => run(operation, input, resource, 'Trust and continue'),
    startSSHSessionWithHostKeyPrompt: (input, resource, label = 'Trust and continue') => run(startSSH, input, resource, label),
    startSSHTunnelWithHostKeyPrompt: (input, resource) => run(startTunnel, input, resource, 'Trust and start tunnel', true),
    installSSHKeyWithHostKeyPrompt: (input, resource) => run(installKey, input, resource, 'Trust and install key'),
    launchWebAppWithHostKeyPrompt: (input, gateway) => run(launchApp, input, gateway, 'Trust and open Web App'),
  };
}

async function confirmHostKeyChange(confirm, error, resource, confirmLabel) {
  const hostKey = parseUnknownHostKeyError(error);
  const target = `${resource.user}@${resource.ip || resource.hostname}:${resource.port}`;
  if (hostKey) {
    const confirmed = await confirm({
      kicker: 'SSH Host Key',
      title: `Trust ${resource.hostname}?`,
      message: `Verify the server fingerprint before continuing.\n\n${target}\nFingerprint: ${hostKey.fingerprint}`,
      confirmLabel,
    });
    return confirmed ? { acceptHostKey: true } : null;
  }

  const mismatch = parseHostKeyMismatchError(error);
  if (!mismatch) return null;
  const confirmed = await confirm({
    kicker: 'SSH Host Key Changed',
    title: `Replace trusted key for ${resource.hostname}?`,
    message: `The server identity changed. Verify the new fingerprint before continuing.\n\n${target}\nTrusted: ${mismatch.expected}\nNew: ${mismatch.actual}`,
    confirmLabel: 'Replace Trusted Key',
  });
  return confirmed ? { replaceHostKey: true } : null;
}
