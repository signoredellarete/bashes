// Run with npm run test:tags after installing Playwright Chromium or setting BASHES_TEST_BROWSER=chrome.
import assert from 'node:assert/strict';
import { chromium } from 'playwright';
import { createServer } from 'vite';

const server = await createServer({ server: { host: '127.0.0.1', port: 0 } });
let browser;
try {
  await server.listen();
  browser = await chromium.launch({ channel: process.env.BASHES_TEST_BROWSER });
  const page = await browser.newPage();
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  page.setDefaultTimeout(10000);
  await page.addInitScript(() => { window.__BASHES_DEMO__ = true; });
  await page.goto(server.resolvedUrls.local[0]);
  const host = page.locator('.host-row[data-id="demo-host"]');
  const vm = page.locator('.host-row[data-id="demo-vm"]');
  const chip = page.locator('.tag-filter-chip[data-tag-key="development"]');
  const trash = page.locator('#tag-remove-zone');
  const form = page.locator('#resource-form');

  async function drag(source, target) {
    await source.hover();
    const start = await source.boundingBox();
    await page.mouse.down();
    await page.mouse.move(start.x + 10, start.y + 24, { steps: 5 });
    await target.waitFor({ state: 'visible' });
    const end = await target.boundingBox();
    await page.mouse.move(end.x + end.width / 2, end.y + end.height / 2, { steps: 20 });
    // Sortable polls the pointer before moving the original node into the target.
    await target.locator('[data-tag-name]').waitFor({ state: 'attached' });
    await page.mouse.up();
    await page.waitForSelector('html:not(.sorting-tags)');
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  }

  await chip.waitFor();
  await drag(chip, host.locator('.resource-tag-drop-target'));
  await chip.locator('small').getByText('1').waitFor();
  await drag(chip, host.locator('.resource-tag-drop-target'));
  assert.equal(await host.locator('.resource-tag').count(), 1);
  await drag(chip, vm.locator('.resource-tag-drop-target'));
  await chip.locator('small').getByText('2').waitFor();
  await drag(host.locator('.resource-tag'), trash);
  await chip.locator('small').getByText('1').waitFor();
  assert.equal(await host.locator('.resource-tag').count(), 0);
  assert.equal(await vm.locator('.resource-tag').count(), 1);

  await chip.click();
  await page.locator('.clear-tag-filters').waitFor();
  await drag(vm.locator('.resource-tag'), trash);
  await chip.locator('small').getByText('0').waitFor();
  await vm.waitFor({ state: 'detached' });
  await page.click('.clear-tag-filters');
  await vm.waitFor();
  assert.equal(await vm.locator('.resource-tag').count(), 0);

  await host.locator('.host-select').click();
  await page.click('#edit-resource');
  const query = form.locator('.resource-tag-query');
  await query.waitFor();
  assert.equal(await form.locator('.resource-selected-tag').count(), 0);
  for (const name of ['Two', 'One', 'Three', 'Four']) {
    await query.fill(name);
    await query.press('Enter');
    await form.getByRole('button', { name: 'Remove ' + name }).waitFor();
  }
  await form.locator('[type=submit]').click();
  await host.locator('.overflow').click();
  await page.waitForSelector('.tag-popover-tags .resource-tag');
  assert.deepEqual(await page.locator('.tag-popover-tags .resource-tag').allTextContents(), ['Four', 'One', 'Three', 'Two']);
  await drag(page.locator('.tag-popover-tags [data-tag-key="four"]'), trash);
  await host.locator('[data-tag-key="two"]').waitFor();
  assert.deepEqual(await host.locator('.resource-tag').allTextContents(), ['One', 'Three', 'Two']);
  assert.equal(await host.locator('.overflow').count(), 0);
  await page.click('#edit-resource');
  await query.waitFor();
  assert.deepEqual(await form.locator('.resource-selected-tag > span').allTextContents(), ['One', 'Three', 'Two']);
  assert.deepEqual(errors, []);
} finally {
  await browser?.close();
  await server.close();
}
