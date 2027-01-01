import type { Page } from '@playwright/test';
import type { AppNotification, CheckFinding, CheckReport, LastChecks } from '../../src/api';
import { test, expect } from './fixtures';

const ROUTER = 'rtr_hourly';

const unplugged: CheckFinding = {
  code: 'wan.noLink',
  check: 'cable',
  severity: 'critical',
  link: 'domestic',
};
const report = (...findings: CheckFinding[]): CheckReport => ({
  checks: [{ name: 'cable', status: findings.length > 0 ? 'problem' : 'ok' }],
  findings,
});

const problem = (id: string, extra: Partial<AppNotification>): AppNotification => ({
  id,
  source: 'panel',
  title: 'English title from the panel',
  message: 'English message from the panel',
  createdAt: '2027-01-01T10:00:00Z',
  read: true,
  ...extra,
});
const cableProblem = problem('1', {
  code: 'check.wan.noLink',
  severity: 'critical',
  params: { link: 'domestic', check: 'cable', items: '' },
});
const vpnProblem = problem('2', {
  code: 'check.vpn.stuck',
  severity: 'warning',
  params: { link: 'vpn', check: 'vpn', items: 'wg-client-1' },
});

const envelope = (data: unknown) => ({ json: { status: 200, message: 'OK', data } });

// Serves the notifications and checks. A check resolves the notifications when it finds nothing.
async function mockPanel(
  page: Page,
  notifications: AppNotification[],
  { last, next = report() }: { last?: LastChecks; next?: CheckReport } = {},
) {
  const runs: string[] = [];
  await page.route('**/api/notifications', (route) => route.fulfill(envelope(notifications)));
  await page.route('**/api/diag/checks', (route) => {
    if (route.request().method() === 'GET') return route.fulfill(envelope(last));
    runs.push('run');
    if (next.findings.length === 0) {
      notifications.forEach((n) => {
        n.resolvedAt = '2027-01-01T11:00:00Z';
      });
    }
    return route.fulfill(envelope(next));
  });
  return runs;
}

test.describe('Hourly checks', () => {
  test.beforeEach(async ({ resetMocks, seedRouter, mockDiagBackend, mockOverviewBackend }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER, name: 'Hourly Router', host: '10.10.40.2' });
    await mockOverviewBackend({ id: ROUTER });
    await mockDiagBackend({ id: ROUTER });
  });

  test('the Overview banner leads to the finding, and goes away when it is solved', async ({
    page,
  }) => {
    const runs = await mockPanel(
      page,
      [vpnProblem, cableProblem].map((n) => ({ ...n })),
      {
        last: { checkedAt: '2027-01-01T10:00:00Z', report: report(unplugged) },
      },
    );
    await page.goto(`/router/${ROUTER}`);

    const banner = page.getByTestId('problems-banner');
    await expect(banner).toContainText('The Domestic link is not connected and 1 more problem');
    await banner.getByRole('button', { name: 'See details' }).click();

    await expect(page).toHaveURL(/\/diagnostics$/);
    await expect(page.getByText('1 problem found')).toBeVisible();
    await expect(page.getByText(/^Last check: /)).toBeVisible();
    expect(runs).toEqual([]);

    await page.getByRole('button', { name: 'Run again' }).first().click();
    await expect(page.getByText('No problems found', { exact: true })).toBeVisible();
    await page.getByRole('tab', { name: 'Overview' }).click();
    await expect(page.getByTestId('overview-uptime')).toBeVisible();
    await expect(banner).toHaveCount(0);
  });

  test('the banner starts a check when the panel has no result', async ({ page }) => {
    const runs = await mockPanel(page, [{ ...cableProblem }], { next: report(unplugged) });
    await page.goto(`/router/${ROUTER}`);
    await page.getByRole('button', { name: 'See details' }).click();

    await expect(page).toHaveURL(/\/diagnostics$/);
    await expect(page.getByText('1 problem found')).toBeVisible();
    expect(runs).toEqual(['run']);
  });

  test('opening Diagnostics does not start a check by itself', async ({ page }) => {
    const runs = await mockPanel(page, []);
    await page.goto(`/router/${ROUTER}/diagnostics`);

    await expect(page.getByRole('button', { name: 'Run checks' })).toBeEnabled();
    await page.waitForTimeout(500);
    expect(runs).toEqual([]);
  });

  test('solved problems and other notifications show no banner', async ({ page }) => {
    await mockPanel(page, [
      { ...cableProblem, resolvedAt: '2027-01-01T11:00:00Z' },
      problem('3', { code: 'plugin.installFailed', severity: 'critical', params: { plugin: 'X' } }),
    ]);
    await page.goto(`/router/${ROUTER}`);

    await expect(page.getByTestId('overview-uptime')).toBeVisible();
    await expect(page.getByTestId('problems-banner')).toHaveCount(0);
  });

  test('translates the notification and the banner', async ({ page }) => {
    await mockPanel(page, [{ ...vpnProblem }, { ...cableProblem }]);
    await page.addInitScript(() => window.localStorage.setItem('nasnet-panel.language', 'fa'));
    await page.goto(`/router/${ROUTER}`);
    await expect(page.getByTestId('problems-banner')).toContainText(
      'لینک داخلی متصل نیست و ۱ مشکل دیگر',
    );

    await page.getByRole('button', { name: 'اعلان‌ها' }).click();
    const panel = page.getByTestId('notifications-panel');
    await expect(panel).toContainText('لینک داخلی متصل نیست');
    await expect(panel).toContainText('اتصال وی پی ان گیر کرده است');
    await expect(panel).toContainText('wg-client-1');
  });
});
