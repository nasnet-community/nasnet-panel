import type { BrowserContext } from '@playwright/test';
import { test, expect } from './fixtures';

interface Notification {
  id: string;
  title: string;
  message: string;
  createdAt: string;
  read: boolean;
  source?: string;
  sourceName?: string;
  severity?: string;
  code?: string;
  params?: Record<string, string>;
  resolvedAt?: string;
}

async function signIn(context: BrowserContext) {
  await context.addInitScript((routerId: string) => {
    try {
      window.sessionStorage.setItem(
        'nasnet-panel.session-credentials.v1',
        JSON.stringify({ [routerId]: { username: 'admin', password: 'test' } }),
      );
      window.localStorage.setItem(
        'nasnet-panel.router-store.v1',
        JSON.stringify({
          routers: [{ id: routerId, name: 'Bell Router', host: '192.168.88.1' }],
          selectedRouterId: null,
          lastConnectedRouterId: routerId,
        }),
      );
    } catch {
      /* ignore */
    }
  }, 'rtr_bell');
}

// Serves the notification endpoints from an in-memory list and records the mark-read calls.
async function mockNotifications(context: BrowserContext, items: Notification[]) {
  const calls: string[] = [];
  const envelope = (data: unknown) => ({
    status: 200,
    contentType: 'application/json',
    body: JSON.stringify({ status: 200, message: 'OK', data }),
  });
  await context.route('**/api/notifications', (route) => route.fulfill(envelope(items)));
  await context.route('**/api/notifications/read-all', (route) => {
    calls.push('read-all');
    items.forEach((n) => {
      n.read = true;
    });
    return route.fulfill(envelope(null));
  });
  await context.route('**/api/notifications/*/read', (route) => {
    const id = decodeURIComponent(route.request().url().split('/').slice(-2)[0]);
    calls.push(id);
    items.forEach((n) => {
      if (n.id === id) n.read = true;
    });
    return route.fulfill(envelope(null));
  });
  return calls;
}

const minutesAgo = (m: number) => new Date(Date.now() - m * 60_000).toISOString();

test.describe('Notifications', () => {
  test('bell shows unread count, previews the newest five and links to the page', async ({
    page,
    context,
    resetMocks,
  }) => {
    await resetMocks();
    await signIn(context);
    const items: Notification[] = Array.from({ length: 7 }, (_, i) => ({
      id: `n${i + 1}`,
      title: `Notice ${i + 1}`,
      message: `Details for notice ${i + 1}`,
      createdAt: minutesAgo(i * 10),
      read: i >= 3,
    }));
    const calls = await mockNotifications(context, items);

    await page.goto('/updates');
    const bell = page.getByRole('button', { name: /notifications, 3 unread/i });
    await expect(bell).toBeVisible();
    await expect(page.getByTestId('notifications-unread-count')).toHaveText('3');

    await bell.click();
    const panel = page.getByTestId('notifications-panel');
    await expect(panel.getByRole('listitem')).toHaveCount(5);
    await expect(panel.getByRole('listitem').first()).toContainText('Notice 1');
    await expect(panel).not.toContainText('Notice 6');

    await panel.getByRole('link', { name: 'View all' }).click();
    await expect(page).toHaveURL(/\/notifications$/);
    const card = page.getByTestId('notifications-card');
    await expect(card.getByTestId('notification-row')).toHaveCount(7);
    await expect(card.getByTestId('notification-row').first()).toContainText('Notice 1');

    await card
      .getByTestId('notification-row')
      .filter({ hasText: 'Notice 2' })
      .getByRole('button', { name: 'Mark as read' })
      .click();
    await expect(page.getByTestId('notifications-unread-count')).toHaveText('2');
    expect(calls).toContain('n2');

    await page.getByRole('button', { name: 'Mark all as read' }).click();
    await expect(page.getByTestId('notifications-unread-count')).toHaveCount(0);
    await expect(card.getByRole('button', { name: 'Mark as read' })).toHaveCount(0);
    expect(calls).toContain('read-all');
  });

  test('shows severity and source, and translates by code', async ({
    page,
    context,
    resetMocks,
  }) => {
    await resetMocks();
    await signIn(context);
    const base = { message: '', read: true };
    await mockNotifications(context, [
      {
        ...base,
        id: '4',
        title: 'English fallback',
        source: 'panel',
        severity: 'info',
        code: 'plugin.updated',
        params: { plugin: 'NASNET Monitor', version: '1.1.0' },
        createdAt: minutesAgo(1),
      },
      {
        ...base,
        id: '3',
        title: 'Text of a newer panel',
        source: 'panel',
        severity: 'info',
        code: 'plugin.somethingNew',
        createdAt: minutesAgo(2),
      },
      {
        ...base,
        id: '2',
        title: '',
        source: 'remote-nodes',
        sourceName: 'V2ray/Xray',
        severity: 'critical',
        code: 'node-unreachable',
        params: { name: 'Berlin', lng: 'fa' },
        createdAt: minutesAgo(3),
      },
      {
        ...base,
        id: '1',
        title: '',
        source: 'nasnet-monitor',
        sourceName: 'NASNET Monitor',
        code: 'node-unreachable',
        severity: 'critical',
        createdAt: minutesAgo(4),
        resolvedAt: minutesAgo(3),
      },
    ]);

    await page.goto('/notifications');
    const row = (i: number) => page.getByTestId('notification-row').nth(i);
    await expect(row(0)).toContainText('NASNET Monitor updated');
    await expect(row(0)).toContainText('The plugin is now on version 1.1.0.');
    await expect(row(0)).toContainText('NasNet Panel');
    await expect(row(1)).toContainText('Text of a newer panel');
    await expect(row(2)).toContainText('Berlin cannot be reached');
    await expect(row(2)).toContainText('Critical');
    await expect(row(2)).toContainText('V2ray/Xray');
    // a plugin can't use the text of another one
    await expect(row(3)).toContainText('Unrecognized notification');
    await expect(row(3)).toContainText('Code: node-unreachable');
    await expect(row(3)).toContainText('Resolved');
    await expect(row(3)).not.toContainText('Critical');

    await page.evaluate(() => window.localStorage.setItem('nasnet-panel.language', 'fa'));
    await page.reload();
    await expect(row(0)).toContainText('افزونه NASNET Monitor به‌روزرسانی شد');
    await expect(row(2)).toContainText('نود Berlin در دسترس نیست');
    await expect(row(3)).toContainText('اعلان ناشناخته');
    await expect(row(2)).toContainText('بحرانی');
  });

  test('translates the port scan notifications', async ({ page, context, resetMocks }) => {
    await resetMocks();
    await signIn(context);
    const base = { source: 'panel', title: 'English fallback', message: '', read: false };
    await mockNotifications(context, [
      {
        ...base,
        id: '2',
        severity: 'warning',
        code: 'portScan.home',
        params: { device: 'living-room-tv (192.168.10.5)' },
        createdAt: minutesAgo(1),
      },
      {
        ...base,
        id: '1',
        severity: 'info',
        code: 'portScan.internet',
        params: { total: '2', address: '198.51.100.9' },
        createdAt: minutesAgo(2),
      },
    ]);

    await page.goto('/notifications');
    const row = (i: number) => page.getByTestId('notification-row').nth(i);
    await expect(row(0)).toContainText('A device in your home network scanned the router');
    await expect(row(0)).toContainText('living-room-tv (192.168.10.5)');
    await expect(row(0)).toContainText('Warning');
    await expect(row(1)).toContainText('Blocked addresses: 2. Latest: 198.51.100.9.');

    await page.evaluate(() => window.localStorage.setItem('nasnet-panel.language', 'fa'));
    await page.reload();
    await expect(row(0)).toContainText('دستگاهی در شبکه خانگی روتر را اسکن کرد');
    await expect(row(1)).toContainText('اسکن پورت از اینترنت مسدود شد');
  });

  test('a missing endpoint shows an empty state', async ({ page, context, resetMocks }) => {
    await resetMocks();
    await signIn(context);
    await context.route('**/api/notifications', (route) =>
      route.fulfill({
        status: 404,
        contentType: 'application/json',
        body: JSON.stringify({ status: 404, message: 'Not Found' }),
      }),
    );

    await page.goto('/notifications');
    await expect(page.getByText('No notifications')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Mark all as read' })).toBeDisabled();
    await expect(page.getByTestId('notifications-unread-count')).toHaveCount(0);

    await page.getByRole('button', { name: 'Notifications', exact: true }).click();
    await expect(page.getByTestId('notifications-panel')).toContainText('No notifications');
    await expect(page.getByRole('status').filter({ hasText: /failed/i })).toHaveCount(0);
  });
});
