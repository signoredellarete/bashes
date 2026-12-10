import { expect, it, vi } from 'vitest';
import { createConnectionPrompts } from './prompts.js';
import { connectErrorMessage, keyInstallErrorMessage } from './messages.js';

const resource = { hostname: 'server', user: 'alice', port: 22 };
const unknown = Error('BASHES_HOST_KEY_UNKNOWN resource=h host=server fingerprint=SHA256:first');
const changed = Error('BASHES_HOST_KEY_MISMATCH resource=h host=server expected=SHA256:first actual=SHA256:other');
const bind = Error('BASHES_PUBLIC_TUNNEL_BIND host=0.0.0.0 type=socks');
function fixture() {
  const operation = vi.fn(), confirm = vi.fn();
  return { operation, confirm, ...createConnectionPrompts({
    confirm, startSSH: operation, startTunnel: operation, installKey: operation, launchApp: operation,
  }) };
}

it.each(['startSSHSessionWithHostKeyPrompt', 'installSSHKeyWithHostKeyPrompt', 'launchWebAppWithHostKeyPrompt', 'startSSHTunnelWithHostKeyPrompt'])(
  '%s only retries after confirmation and preserves the original input', async method => {
    const f = fixture();
    const input = Object.freeze({ resourceId: 'h' });
    f.operation.mockRejectedValueOnce(unknown).mockResolvedValueOnce('ok');
    f.confirm.mockResolvedValueOnce(true);
    expect(await f[method](input, resource)).toBe('ok');
    expect(f.confirm.mock.calls[0][0].message).toContain('SHA256:first');
    expect(f.operation.mock.calls).toEqual([[input], [{ ...input, acceptHostKey: true }]]);
  });

it('does not retry or grant trust on rejection or unrelated failures', async () => {
  const f = fixture();
  f.operation.mockRejectedValueOnce(changed).mockRejectedValueOnce(Error('timeout'));
  f.confirm.mockResolvedValue(false);
  await expect(f.startSSHSessionWithHostKeyPrompt({}, resource)).rejects.toBe(changed);
  expect(f.confirm.mock.calls[0][0].message).toContain('New: SHA256:other');
  await expect(f.installSSHKeyWithHostKeyPrompt({}, resource)).rejects.toThrow('timeout');
  expect(f.confirm).toHaveBeenCalledOnce();
  expect(f.operation).toHaveBeenCalledTimes(2);
});

it.each([[bind, changed], [changed, bind]])('requires separate consent for public bind and replacement', async (first, second) => {
  const f = fixture();
  f.operation.mockRejectedValueOnce(first).mockRejectedValueOnce(second).mockRejectedValueOnce(changed);
  f.confirm.mockResolvedValue(true);
  await expect(f.startSSHTunnelWithHostKeyPrompt({ type: 'socks' }, resource)).rejects.toBe(changed);
  expect(f.operation).toHaveBeenLastCalledWith({ type: 'socks', allowPublicBind: true, replaceHostKey: true });
  expect(f.confirm).toHaveBeenCalledTimes(2);
});

it('does not offer gateway trust for a direct Web App', async () => {
  const f = fixture();
  f.operation.mockRejectedValueOnce(unknown);
  await expect(f.launchWebAppWithHostKeyPrompt({}, null)).rejects.toBe(unknown);
  expect(f.confirm).not.toHaveBeenCalled();
});

it('distinguishes trust, authentication and network failures in user messages', () => {
  expect(connectErrorMessage(changed, resource)).toContain('Expected SHA256:first, got SHA256:other');
  expect(connectErrorMessage(Error('deadline exceeded'), resource)).toContain('connection timed out');
  expect(keyInstallErrorMessage(Error('unable to authenticate'), resource)).toContain('Enter the remote password');
  expect(keyInstallErrorMessage(unknown, resource)).toBe(connectErrorMessage(unknown, resource));
});
