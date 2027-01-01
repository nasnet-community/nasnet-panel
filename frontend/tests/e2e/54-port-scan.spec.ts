import type { Page, Route } from '@playwright/test';
import { test, expect } from './fixtures';

const ROUTER_ID = 'rtr_port_scan';

interface Blocked {
  id: string;
  address: string;
  source: 'internet' | 'home';
  name?: string;
  timeout?: string;
  blockedAt: string;
}

// Serves the port scan endpoints from an in-memory state and records every write.
async function mockPortScan(
  page: Page,
  initial: { enabled?: boolean; partial?: boolean; blocked?: Blocked[]; notSetUp?: boolean } = {},
) {
  const state = {
    enabled: initial.enabled ?? false,
    partial: initial.partial ?? false,
    blocked: [...(initial.blocked ?? [])],
  };
  const calls: string[] = [];
  const reply = (route: Route, data: unknown, status = 200) =>
    route.fulfill({
      status,
      contentType: 'application/json',
      body: JSON.stringify({ status, message: 'OK', data }),
    });

  await page.route('**/api/firewall/**', async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path === '/api/firewall/filter') return reply(route, []);
    if (path === '/api/firewall/addresslist/domestic') return reply(route, []);
    if (path === '/api/firewall/addresslist/domestic/country') {
      return reply(route, { country: 'IR' });
    }
    if (path === '/api/firewall/addresslist/domestic/info') {
      return reply(route, { totalEntries: 0, autoEntries: 0, manualEntries: 0 });
    }
    if (path === '/api/firewall/domestic') return reply(route, { block: false, rules: [] });
    if (path === '/api/firewall/port-scan') {
      if (request.method() === 'PUT') {
        const { enabled } = request.postDataJSON() as { enabled: boolean };
        calls.push(`set ${enabled}`);
        if (initial.notSetUp) return reply(route, undefined, 409);
        state.enabled = enabled;
        state.partial = false;
        if (!enabled) state.blocked = [];
      }
      return reply(route, state);
    }
    if (path.startsWith('/api/firewall/port-scan/blocked/')) {
      const id = decodeURIComponent(path.split('/').pop() ?? '');
      calls.push(`unblock ${id}`);
      state.blocked = state.blocked.filter((b) => b.id !== id);
      return reply(route, undefined);
    }
    return route.fallback();
  });
  return calls;
}

const scanners: Blocked[] = [
  { id: '*1', address: '203.0.113.7', source: 'internet', blockedAt: '2026-12-31 10:00:00' },
  { id: '*2', address: '198.51.100.9', source: 'internet', blockedAt: '2026-12-31 11:00:00' },
  {
    id: '*3',
    address: '192.168.10.5',
    source: 'home',
    name: 'living-room-tv',
    blockedAt: '2026-12-31 09:00:00',
  },
];

test.describe('Port scan protection', () => {
  test.beforeEach(async ({ context, resetMocks, seedRouter, mockOverviewBackend }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'Scan Router', host: '10.0.0.21', model: 'hAP ax3' });
    await mockOverviewBackend({ id: ROUTER_ID, model: 'hAP ax3' });
    await context.addInitScript((routerId) => {
      window.sessionStorage.setItem(
        'nasnet-panel.session-credentials.v1',
        JSON.stringify({ [routerId]: { username: 'admin', password: 'test' } }),
      );
    }, ROUTER_ID);
  });

  test('turns on after confirming, and off', async ({ page }) => {
    const calls = await mockPortScan(page);
    await page.goto(`/router/${ROUTER_ID}/settings`);
    await page
      .getByRole('tablist', { name: 'Settings sections' })
      .getByRole('tab', { name: 'Security' })
      .click();

    const card = page.getByTestId('port-scan-card');
    const toggle = card.getByRole('switch', { name: 'Port scan protection' });
    await expect(toggle).not.toBeChecked();

    await toggle.click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toContainText('blocked for 1 hour');
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(toggle).not.toBeChecked();
    expect(calls).toEqual([]);

    await toggle.click();
    await page.getByRole('dialog').getByRole('button', { name: 'Turn on' }).click();
    await expect(toggle).toBeChecked();
    await expect(card.getByRole('table')).toHaveCount(0);

    await toggle.click();
    await expect(toggle).not.toBeChecked();
    expect(calls).toEqual(['set true', 'set false']);
  });

  test('lists blocked addresses with home devices first, and unblocks one', async ({ page }) => {
    const calls = await mockPortScan(page, { enabled: true, blocked: scanners });
    await page.goto(`/router/${ROUTER_ID}/firewall`);

    const card = page.getByTestId('port-scan-blocked');
    const rows = card.locator('tbody tr');
    await expect(rows).toHaveCount(3);
    await expect(rows.nth(0)).toContainText('living-room-tv');
    await expect(rows.nth(0)).toContainText('Home network');
    await expect(rows.nth(1)).toContainText('198.51.100.9');
    await expect(rows.nth(1)).toContainText('Internet');

    const unblock = card.getByRole('button', { name: 'Unblock 192.168.10.5' });
    await unblock.hover();
    await expect(page.getByRole('tooltip')).toHaveText('Unblock');
    await unblock.click();
    await expect(rows).toHaveCount(2);
    await expect(card).not.toContainText('living-room-tv');
    expect(calls).toEqual(['unblock *3']);
  });

  test('sorts the time left by its length', async ({ page }) => {
    const timeouts = ['2h', '59m10s', '23h5m'];
    await mockPortScan(page, {
      enabled: true,
      blocked: scanners.map((entry, i) => ({ ...entry, timeout: timeouts[i] })),
    });
    await page.goto(`/router/${ROUTER_ID}/firewall`);

    const card = page.getByTestId('port-scan-blocked');
    await card.getByRole('columnheader', { name: 'Time left' }).getByRole('button').click();
    await expect(card.locator('tbody tr td:nth-child(4)')).toHaveText(['59m10s', '2h', '23h5m']);
  });

  test('says on the Security page when protection is off', async ({ page }) => {
    await mockPortScan(page);
    await page.goto(`/router/${ROUTER_ID}/firewall`);
    await expect(page.getByTestId('port-scan-blocked')).toContainText(
      'Port scan protection is off.',
    );

    await page
      .getByTestId('port-scan-blocked')
      .getByRole('button', { name: 'Security settings' })
      .click();
    await expect(page.getByTestId('port-scan-card')).toBeVisible();
  });

  test('explains missing rules and a router that is not set up', async ({ page }) => {
    await mockPortScan(page, { partial: true, notSetUp: true });
    await page.goto(`/router/${ROUTER_ID}/settings?tab=security`);

    const card = page.getByTestId('port-scan-card');
    await expect(card).toContainText('Only some of the protection rules are active');
    await card.getByRole('switch').click();
    await page.getByRole('dialog').getByRole('button', { name: 'Turn on' }).click();
    await expect(page.getByText('Complete the router setup first')).toBeVisible();
    await expect(card.getByRole('switch')).not.toBeChecked();
  });

  test('shows what is on the router after a change that failed', async ({ page }) => {
    await mockPortScan(page, { enabled: true });
    let failed = false;
    await page.route('**/api/firewall/port-scan', async (route) => {
      if (route.request().method() === 'PUT') {
        failed = true;
        return route.fulfill({
          status: 500,
          contentType: 'application/json',
          body: JSON.stringify({ status: 500, message: 'Failed to change port scan detection' }),
        });
      }
      if (!failed) return route.fallback();
      return route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          status: 200,
          message: 'OK',
          data: { enabled: false, partial: false, blocked: [] },
        }),
      });
    });
    await page.goto(`/router/${ROUTER_ID}/settings?tab=security`);

    const toggle = page
      .getByTestId('port-scan-card')
      .getByRole('switch', { name: 'Port scan protection' });
    await expect(toggle).toBeChecked();
    await toggle.click();
    await expect(toggle).not.toBeChecked();
    await expect(toggle).toBeEnabled();
  });
});
