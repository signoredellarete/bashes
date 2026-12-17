import { expect, it, vi } from 'vitest';
import { createWebAppController } from './controller.js';

it('opens a direct Web App without gateway credentials or a trust override', async () => {
  const launch = vi.fn().mockResolvedValue({ browser: 'Firefox' });
  const deps = { state: { webAppRuntimes: new Map() }, launchWebAppWithHostKeyPrompt: launch,
    promoteWebAppTab: vi.fn(), writeNotice: vi.fn(), withBusy: task => task(), renderSidebar: vi.fn(), renderTabs: vi.fn(), renderSelection: vi.fn() };
  const app = { id: 'app', name: 'Docs', connectionMode: 'direct' };
  expect(await createWebAppController(deps).launchWebApp(app)).toBe(true);
  expect(launch).toHaveBeenCalledWith({ webAppId: 'app', trustHostKey: false }, null);
  expect(deps.state.webAppRuntimes.get('app')).toEqual({ browser: 'Firefox' });
});
