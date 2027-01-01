import { readFile } from 'node:fs/promises';
import type { Page } from '@playwright/test';
import { test, expect } from './fixtures';

const exportFile = (changes: Record<string, unknown> = {}) => ({
  type: 'nasnet-panel-export',
  version: 1,
  exportedAt: '2027-01-01T10:00:00.000Z',
  routers: [
    { name: 'Home Copy', host: '10.0.0.70' },
    { name: 'Office', host: '10.0.0.71', hostname: 'office-gw' },
    { name: 'Office Again', host: '10.0.0.71' },
  ],
  preferences: { theme: 'light', language: 'en' },
  ...changes,
});

const pick = (page: Page, content: string, name = 'routers.json') =>
  page.getByTestId('router-list-file-input').setInputFiles({
    name,
    mimeType: 'application/json',
    buffer: Buffer.from(content),
  });

const storedRouters = (page: Page) =>
  page.evaluate(() => {
    const raw = window.localStorage.getItem('nasnet-panel.router-store.v1');
    return (JSON.parse(raw ?? '{}') as { routers?: { id: string; name: string; host: string }[] })
      .routers;
  });

test.describe('Router list export and import', () => {
  test.beforeEach(async ({ page, resetMocks, seedRouter, seedCredentials }) => {
    await resetMocks();
    await seedRouter({ id: 'rtr_home', name: 'Home', host: '10.0.0.70' });
    await seedCredentials('rtr_home');
    await page.addInitScript(() => window.localStorage.setItem('nasnet:splashSeen', '1'));
    await page.goto('/');
    await expect(page.getByText('Home', { exact: true })).toBeVisible();
  });

  test('exports the routers and preferences without any login', async ({ page }) => {
    const downloading = page.waitForEvent('download');
    await page.getByRole('button', { name: 'Export' }).click();
    const download = await downloading;
    expect(download.suggestedFilename()).toMatch(/^nasnet-panel-routers-\d{4}-\d\d-\d\d\.json$/);

    const text = await readFile(await download.path(), 'utf8');
    const data = JSON.parse(text) as ReturnType<typeof exportFile>;
    expect(data.routers).toHaveLength(1);
    expect(data.routers[0]).toMatchObject({ name: 'Home', host: '10.0.0.70' });
    expect(data.preferences.language).toBe('en');
    expect(text).not.toMatch(/password|username|rtr_home/i);

    // What was exported can be imported.
    await pick(page, text);
    await expect(page.getByText('All routers in the file are already in the list.')).toBeVisible();
  });

  test('adds only the routers that are not in the list', async ({ page }) => {
    await pick(page, JSON.stringify(exportFile()));
    await expect(page.getByText('1 router was added.', { exact: false })).toBeVisible();
    await expect(page.getByText('Office', { exact: true })).toBeVisible();
    await expect(page.getByText('Home Copy')).toHaveCount(0);
    await expect(page.getByText('Office Again')).toHaveCount(0);
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');

    const stored = await storedRouters(page);
    expect(stored?.map((r) => r.host).sort()).toEqual(['10.0.0.70', '10.0.0.71']);
    expect(stored?.find((r) => r.host === '10.0.0.70')).toMatchObject({
      id: 'rtr_home',
      name: 'Home',
    });
  });

  test('applies the language of the file', async ({ page }) => {
    await pick(
      page,
      JSON.stringify(exportFile({ preferences: { theme: 'dark', language: 'fa' } })),
    );
    await expect(page.locator('html')).toHaveAttribute('dir', 'rtl');
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
    await expect(page.getByRole('button', { name: 'خروجی گرفتن' })).toBeVisible();
  });

  test('refuses a file that is not a valid export and changes nothing', async ({ page }) => {
    const before = await storedRouters(page);
    const theme = await page.locator('html').getAttribute('data-theme');
    const other = theme === 'light' ? 'dark' : 'light';
    const preferences = { theme: other, language: 'fa' };
    const files = [
      'not json',
      '[]',
      JSON.stringify({ routers: [] }),
      JSON.stringify(exportFile({ version: 2, preferences })),
      JSON.stringify(exportFile({ preferences: { theme: other, language: 'xx' } })),
      JSON.stringify(
        exportFile({
          preferences,
          routers: [
            { name: 'Good', host: '10.0.0.80' },
            { name: 'Bad', host: '10.0.0.81/../x?y' },
          ],
        }),
      ),
      JSON.stringify(exportFile({ preferences, padding: 'x'.repeat(1024 * 1024) })),
    ];
    for (const content of files) {
      // Identical toasts are merged, so each file needs a page without one.
      await page.reload();
      await pick(page, content);
      await expect(page.getByText('This file cannot be imported')).toBeVisible();
    }
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme ?? '');
    await expect(page.locator('html')).toHaveAttribute('dir', 'ltr');
    const after = await storedRouters(page);
    expect(after?.map((r) => [r.id, r.name, r.host])).toEqual(
      before?.map((r) => [r.id, r.name, r.host]),
    );
  });
});
