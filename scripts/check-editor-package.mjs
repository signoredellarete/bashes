import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

// Exercise the packaged native loader and handshake without a graphical login.
const dir = resolve(process.argv[2]);
const manifest = JSON.parse(readFileSync(resolve(dir, 'manifest.json')));
const platform = { win32: 'windows', linux: 'linux', darwin: 'darwin' }[process.platform];
const arch = { x64: 'amd64', arm64: 'arm64' }[process.arch];
const executable = manifest.executables[platform + '/' + arch];
assert.ok(executable, 'no executable declared for native runner');
const run = spawnSync(resolve(dir, executable), [], {
  cwd: dir, timeout: 10000, encoding: 'utf8',
  input: '{"jsonrpc":"2.0","id":"smoke","method":"hello"}\n',
});
if (run.error) throw run.error;
const reply = JSON.parse(run.stdout.trim());
assert.equal(reply.id, 'smoke');
assert.equal(reply.result.pluginId, manifest.id);
assert.equal(reply.result.version, manifest.version);
assert.deepEqual(reply.result.capabilities, manifest.capabilities);
// EOF in place of "open" must exit without starting an editor window.
assert.equal(run.status, 1, run.stderr);
