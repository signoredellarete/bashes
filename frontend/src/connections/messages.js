import { errorDetail, isAuthError, isCredentialStoreError, parseUnknownHostKeyError, parseHostKeyMismatchError } from '../ssh-errors.js';
import { isLocalResource } from '../features/resources/model.js';

export function connectErrorMessage(error, resource) {
  const detail = errorDetail(error);
  if (error?.stage === 'terminal-ui') {
    return `Could not open the terminal interface for ${resource.hostname}: ${detail}`;
  }
  if (isLocalResource(resource)) {
    return `Could not start local shell: ${detail || 'unknown error'}`;
  }
  const target = `${resource.user}@${resource.ip || resource.hostname}:${resource.port}`;
  const unknownHostKey = parseUnknownHostKeyError(error);
  if (unknownHostKey) {
    return `Could not verify ${target}: SSH host key was not trusted.`;
  }
  const mismatch = parseHostKeyMismatchError(error);
  if (mismatch) {
    return `Could not verify ${target}: SSH host key changed. Expected ${mismatch.expected}, got ${mismatch.actual}.`;
  }
  if (isCredentialStoreError(error)) {
    return `Could not access the system keyring for ${resource.hostname}: ${detail}`;
  }
  if (isAuthError(error)) {
    return `Could not authenticate to ${target}. Enter the remote password or configure a valid SSH key.`;
  }
  if (/host key|knownhosts|known host/i.test(detail)) {
    return `Could not verify ${target}. Use "Skip host key verification" only if you accept the security risk.`;
  }
  if (/timeout|deadline|i\/o timeout|operation timed out|context canceled|context deadline exceeded/i.test(detail)) {
    return `Could not connect to ${target}: connection timed out.`;
  }
  if (/no route to host|network is unreachable|host is down/i.test(detail)) {
    return `Could not connect to ${target}: host is unreachable.`;
  }
  if (/connection refused/i.test(detail)) {
    return `Could not connect to ${target}: connection refused.`;
  }
  return `Could not connect to ${target}: ${detail || 'unknown error'}`;
}

export function isAuthMessage(message) {
  return /authenticate|authentication|password|SSH key|permission denied/i.test(String(message ?? ''));
}

export function keyInstallErrorMessage(error, resource) {
  const detail = errorDetail(error);
  const target = `${resource.user}@${resource.ip || resource.hostname}:${resource.port}`;
  const unknownHostKey = parseUnknownHostKeyError(error);
  if (unknownHostKey) {
    return `Could not verify ${target}: SSH host key was not trusted.`;
  }
  const mismatch = parseHostKeyMismatchError(error);
  if (mismatch) {
    return `Could not verify ${target}: SSH host key changed. Expected ${mismatch.expected}, got ${mismatch.actual}.`;
  }
  if (isAuthError(error)) {
    return `Could not connect to ${target} to install the SSH key. Enter the remote password or configure a valid existing key.`;
  }
  if (/host key|knownhosts|known host/i.test(detail)) {
    return `Could not verify ${target}. Use "Skip host key verification" only if you accept the security risk.`;
  }
  if (/timeout|deadline|i\/o timeout/i.test(detail)) {
    return `Could not reach ${target} to install the SSH key: connection timed out.`;
  }
  if (/connection refused/i.test(detail)) {
    return `Could not reach ${target} to install the SSH key: connection refused.`;
  }
  return `Could not install the SSH key on ${target}: ${detail || 'unknown error'}`;
}
