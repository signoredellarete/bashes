import assert from 'node:assert/strict';
import { chromium } from 'playwright';
import { createServer } from 'vite';

const server = await createServer({ server: { host: '127.0.0.1', port: 0 } });
let browser;
try {
  await server.listen();
  browser = await chromium.launch({ channel: process.env.BASHES_TEST_BROWSER });
  const page = await browser.newPage();
  page.setDefaultTimeout(6000);
  const errors = [];
  page.on('pageerror', e => errors.push(e.message));
  await page.addInitScript(() => {
    window.__BASHES_DEMO__ = true;
    window.handlers = {};
    window.runtime = { EventsOn(name, fn) { window.handlers[name] = fn; } };
  });
  // Hold the demo connection until the mouse is down, without relying on network timing.
  await page.route('**/src/api/backend.js*', async route => {
    const response = await route.fetch();
    const body = (await response.text())
      .replace('async startSSHSession() {', 'async startSSHSession() { await new Promise(resolve => window.finishSSH = resolve);')
      .replace("directory: 'demo/plugins', plugins: []", `directory: 'demo/plugins', plugins: [{
        id: 'tool', name: 'Test tool', enabled: true, available: true,
        action: { context: 'ssh', connection: 'on-demand', placement: 'session-toolbar', badge: true, icon: 'file-code' }
      }]`)
      .replace('async getPluginInventory()', `async openPluginWindow(plugin, id) {
        window.owner = id;
        window.handlers['plugin:window']({ plugin, id, open: true });
      }, async getPluginInventory()`);
    await route.fulfill({ response, body });
  });
  await page.goto(server.resolvedUrls.local[0]);
  const host = page.locator('[data-id="demo-host"] .host-select');
  const tabs = page.locator('#session-tabs .session-tab-wrap');
  const active = page.locator('#session-tabs .session-tab-wrap.active');
  const tunnel = page.locator('#open-tunnel-panel');
  async function connect() {
    await page.evaluate(() => { window.finishSSH = null; });
    await host.dblclick();
    await page.waitForFunction(() => window.finishSSH != null);
  }
  async function finish() {
    await page.evaluate(() => window.finishSSH());
    await active.locator('.session-tab:not(.pending)').waitFor();
  }
  await host.click();
  await page.click('#open-file-transfer');
  await page.click('#file-transfer-background');
  await checkBlocked(['Files']);
  await page.click('#plugin-tools button');
  await page.waitForSelector('.pending-plugins button');
  async function checkBlocked(names) {
    await active.locator('.tab-close').click();
    await page.waitForSelector('#app-modal-message');
    const message = await page.textContent('#app-modal-message');
    for (const name of names) assert.ok(message.includes(name), message);
    await page.click('#app-modal-primary');
    await page.waitForSelector('#app-modal', { state: 'hidden' });
  }
  await startTunnel('1081');
  const tools = page.locator('.pending-tools');
  assert.equal(await tools.locator('button').count(), 3);
  await checkBlocked(['Files', 'SSH Tunnel', 'Test tool']);
  await tools.getByText('Files').click();
  await page.click('.file-transfer-header-actions .close-panel');
  await tools.getByText('Files').waitFor({ state: 'detached' });
  await tools.getByText('SSH Tunnel').click();
  await page.click('#tunnel-form .close-panel');
  const first = await active.getAttribute('data-tab-id');
  await checkBlocked(['Test tool', 'SSH Tunnel']);
  assert.equal(await tabs.count(), 1);
  await connect();
  await finish();
  assert.equal(await active.getAttribute('data-tab-id'), first);
  await page.waitForSelector('.plugin-window-open');
  await page.evaluate(() => window.handlers['plugin:window']({ plugin: 'tool', id: window.owner, open: false }));

  async function startTunnel(port) {
    await tunnel.click();
    await page.fill('#tunnel-form [name=localPort]', port);
    await page.click('#tunnel-form [type=submit]');
    await page.waitForSelector('#open-tunnel-panel.tunnel-open');
    await page.click('#tunnel-form .close-panel');
  }
  await connect();
  const second = await active.getAttribute('data-tab-id');
  assert.notEqual(first, second);
  assert.equal(await page.locator('.tunnel-open').count(), 0);
  const node = await active.elementHandle();
  await active.locator('.session-tab').hover();
  await page.mouse.down();
  await page.mouse.move(550, 360, { steps: 15 });
  await page.waitForSelector('.tab-drag-mirror');
  await finish();
  assert.ok(await node.evaluate(el => el.isConnected));
  const left = await tabs.first().boundingBox();
  await page.mouse.move(left.x + left.width / 2, left.y + 15, { steps: 16 });
  await page.waitForFunction(id => document.querySelector('#session-tabs .session-tab-wrap').dataset.tabId === id, second);
  await page.mouse.up();
  await page.waitForSelector('.tab-drag-mirror', { state: 'detached' });
  await startTunnel('1082');
  assert.equal(await page.locator('#session-tabs .has-tools').count(), 2);
  await checkBlocked(['SSH Tunnel']);
  assert.equal(await tabs.count(), 2);
  await page.click('[data-tab-id="' + first + '"] .session-tab');
  await tunnel.click();
  await page.waitForSelector('#tunnel-form .tunnel-status');
  assert.equal(await page.inputValue('#tunnel-form [name=localPort]'), '1081');
  await page.locator('#tunnel-form').getByRole('button', { name: 'Stop', exact: true }).click();
  await page.waitForSelector('#open-tunnel-panel.tunnel-open', { state: 'detached' });
  await page.click('#tunnel-form .close-panel');
  assert.equal(await host.locator('.tunnel-chip').count(), 1);
  await active.locator('.tab-close').click();
  await page.waitForSelector('#open-tunnel-panel.tunnel-open');
  assert.equal(await tabs.count(), 1);
  assert.equal(await active.getAttribute('data-tab-id'), second);
  const sessionId = await active.getAttribute('data-session-id');
  await page.evaluate(sessionId => window.handlers['ssh:closed']({ sessionId }), sessionId);
  await active.locator('.closed').waitFor();
  await page.evaluate(() => { window.finishSSH = null; });
  await active.locator('.session-tab').dblclick();
  await page.waitForFunction(() => window.finishSSH != null);
  await finish();
  await active.locator('.closed').waitFor({ state: 'detached' });
  assert.equal(await active.getAttribute('data-tab-id'), second);
  await page.waitForSelector('#open-tunnel-panel.tunnel-open');
  assert.deepEqual(errors, []);
} finally {
  await browser?.close();
  await server.close();
}
