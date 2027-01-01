import type { Page } from '@playwright/test';
import type { CheckFinding, CheckReport, CheckStatus, FixOutcome } from '../../src/api';
import { test, expect } from './fixtures';

const NAMES = [
  'cable',
  'address',
  'internet',
  'vpn',
  'dns',
  'clock',
  'domesticList',
  'leakGuards',
] as const;

function report(
  findings: CheckFinding[] = [],
  statuses: Partial<Record<(typeof NAMES)[number], CheckStatus>> = {},
): CheckReport {
  return {
    checks: NAMES.map((name) => ({
      name,
      status: findings.some((finding) => finding.check === name)
        ? 'problem'
        : (statuses[name] ?? 'ok'),
    })),
    findings,
  };
}

const unplugged: CheckFinding = {
  code: 'wan.noLink',
  check: 'cable',
  severity: 'critical',
  link: 'domestic',
};
const wrongClock: CheckFinding = {
  code: 'clock.wrong',
  check: 'clock',
  severity: 'warning',
  fix: { interrupts: false },
};
const oldGateway: CheckFinding = {
  code: 'wan.oldGateway',
  check: 'internet',
  severity: 'warning',
  link: 'foreign',
  fix: { interrupts: true },
};

const envelope = (data: unknown) => ({ json: { status: 200, message: 'OK', data } });

async function mockChecks(page: Page, result: CheckReport, outcome?: FixOutcome) {
  const fixes: unknown[] = [];
  await page.route('**/api/diag/checks', (route) =>
    route.fulfill(envelope(route.request().method() === 'POST' ? result : undefined)),
  );
  await page.route('**/api/diag/checks/fix', (route) => {
    fixes.push(route.request().postDataJSON());
    return route.fulfill(envelope(outcome));
  });
  return fixes;
}

test.describe('Router checks', () => {
  test.beforeEach(async ({ page, resetMocks, seedRouter, mockDiagBackend }) => {
    await resetMocks();
    await seedRouter({ id: 'rtr_checks', name: 'Checks Router', host: '10.10.30.2' });
    await mockDiagBackend({ id: 'rtr_checks' });
    await page.goto('/router/rtr_checks/diagnostics');
  });

  test('says clearly that everything is fine', async ({ page }) => {
    await mockChecks(page, report());
    await page.getByRole('button', { name: 'Run checks' }).click();

    await expect(page.getByText('No problems found', { exact: true })).toBeVisible();
    await expect(page.getByRole('list', { name: 'Check results' }).getByText('OK')).toHaveCount(8);
  });

  test('does not call an unclear result fine', async ({ page }) => {
    await mockChecks(page, report([], { internet: 'unknown' }));
    await page.getByRole('button', { name: 'Run checks' }).click();

    await expect(page.getByText(/some checks gave no clear result/i)).toBeVisible();
    await expect(page.getByText('No problems found', { exact: true })).toHaveCount(0);
  });

  test('shows the root cause first and what to do about it', async ({ page }) => {
    await mockChecks(page, report([unplugged, wrongClock], { address: 'skipped' }));
    await page.getByRole('button', { name: 'Run checks' }).click();

    await expect(page.getByText('2 problems found. Start with the first one.')).toBeVisible();
    const first = page
      .getByRole('listitem')
      .filter({ hasText: 'The Domestic link is not connected' });
    await expect(first).toContainText('Check that the cable is plugged in');
    await expect(first).toContainText('Critical');
    await expect(first.getByRole('button')).toHaveCount(0);
    const titles = page.getByText(/The Domestic link is not connected|The router's clock is wrong/);
    await expect(titles).toHaveText([/Domestic link/, /clock/]);
  });

  test('links to the page where the user can solve the problem', async ({ page }) => {
    await mockChecks(
      page,
      report([
        {
          code: 'vpn.disconnected',
          check: 'vpn',
          severity: 'critical',
          link: 'vpn',
          items: ['wg-client-1'],
        },
      ]),
    );
    await page.getByRole('button', { name: 'Run checks' }).click();

    await expect(page.getByText('wg-client-1')).toHaveCSS('text-transform', 'none');
    await page.getByRole('button', { name: 'Go to WAN page' }).click();
    await expect(page).toHaveURL(/\/router\/rtr_checks\/wan$/);
  });

  test('runs a safe fix with one click and shows that the problem is gone', async ({ page }) => {
    const fixes = await mockChecks(page, report([wrongClock]), {
      fixed: true,
      started: false,
      report: report(),
    });
    await page.getByRole('button', { name: 'Run checks' }).click();
    await expect(page.getByText('1 problem found')).toBeVisible();
    expect(fixes).toEqual([]);

    await page.getByRole('button', { name: /^Fix:/ }).click();
    await expect(page.getByText('Problem solved')).toBeVisible();
    await expect(page.getByText('No problems found', { exact: true })).toBeVisible();
    expect(fixes).toEqual([{ code: 'clock.wrong' }]);
  });

  test('asks before a fix that interrupts the connection', async ({ page }) => {
    const fixes = await mockChecks(page, report([oldGateway]), {
      fixed: false,
      started: false,
      report: report([oldGateway]),
    });
    await page.getByRole('button', { name: 'Run checks' }).click();

    const fix = page.getByRole('button', { name: /^Fix:/ });
    await fix.click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toContainText('The connection drops for a moment');
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(dialog).toHaveCount(0);
    expect(fixes).toEqual([]);

    await fix.click();
    await dialog.getByRole('button', { name: 'Fix' }).click();
    await expect(page.getByText('The fix did not solve this problem.')).toBeVisible();
    await expect(fix).toBeEnabled();
    expect(fixes).toEqual([{ code: 'wan.oldGateway', link: 'foreign' }]);
  });

  test('tells when a fix keeps running on the router', async ({ page }) => {
    const emptyList: CheckFinding = {
      code: 'domesticList.empty',
      check: 'domesticList',
      severity: 'warning',
      link: 'domestic',
      fix: { interrupts: false },
    };
    await mockChecks(page, report([emptyList]), {
      fixed: false,
      started: true,
      report: report([emptyList]),
    });
    await page.getByRole('button', { name: 'Run checks' }).click();
    await page.getByRole('button', { name: /^Fix:/ }).click();

    await expect(page.getByText(/the fix is running on the router/i)).toBeVisible();
    await expect(page.getByRole('button', { name: /^Fix:/ })).toHaveCount(0);
  });

  test('explains that another check is running', async ({ page }) => {
    await page.route('**/api/diag/checks', (route) =>
      route.fulfill({ status: 409, json: { status: 409, message: 'Busy', error: 'busy' } }),
    );
    await page.getByRole('button', { name: 'Run checks' }).click();

    await expect(page.getByRole('alert')).toHaveText(/a check is already running/i);
    await expect(page.getByRole('button', { name: 'Run checks' })).toBeEnabled();
  });

  test('fits a phone in Persian, right to left', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 800 });
    await page.evaluate(() => window.localStorage.setItem('nasnet-panel.language', 'fa'));
    await page.reload();
    await mockChecks(page, report([oldGateway, unplugged, wrongClock]));
    await page.getByRole('button', { name: 'اجرای بررسی' }).click();

    await expect(page.locator('html')).toHaveAttribute('dir', 'rtl');
    await expect(page.getByText('۳ مشکل پیدا شد. از مورد نخست شروع کنید.')).toBeVisible();
    await expect(page.getByText('لینک داخلی متصل نیست')).toBeVisible();
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(0);
  });
});
