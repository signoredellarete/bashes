import test from 'node:test';
import assert from 'node:assert/strict';
import { updateCheck } from './update-check.js';

test('only checks on use, shares concurrent invocations, retries after offline', async () => {
  const notices = [];
  let calls = 0, release;
  const check = updateCheck(async () => {
    calls++;
    if (calls === 1) throw Error('offline');
    if (calls === 2) await new Promise(resolve => { release = resolve; });
    return calls === 4 ? '0.2.5' : '0.2.4';
  }, version => notices.push(version));
  assert.equal(calls, 0);
  await check();
  const second = check();
  await check();
  assert.equal(calls, 2);
  release();
  await second;
  await check();
  await check();
  assert.deepEqual(notices, ['0.2.4', '0.2.5']);
});
