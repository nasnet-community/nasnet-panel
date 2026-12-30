import type { Locator, Page, Route } from '@playwright/test';
import { test, expect } from './fixtures';

const ROUTER_ID = 'rtr_services';

const envelope = <T>(data: T, status = 200) => JSON.stringify({ status, message: 'OK', data });

interface Service {
  id: string;
  name: string;
  port: number;
  address?: string;
  connection?: boolean;
  local?: string;
  remote?: string;
  disabled: boolean;
  dynamic: boolean;
  invalid: boolean;
  editable: boolean;
}

interface Call {
  method: string;
  path: string;
  body: unknown;
}

const PRIVATE = '192.168.0.0/16,172.16.0.0/12,10.0.0.0/8';

const service = (id: string, name: string, port: number, extra: Partial<Service> = {}) => ({
  id,
  name,
  port,
  disabled: false,
  dynamic: false,
  invalid: false,
  editable: true,
  ...extra,
});

const connection = (id: string, name: string, port: number, remote: string) =>
  service(id, name, port, {
    connection: true,
    local: `10.10.50.2:${port}`,
    remote,
    dynamic: true,
    editable: false,
  });

const SERVICES: Service[] = [
  service('*1', 'telnet', 23, { address: PRIVATE, disabled: true }),
  service('*2', 'ftp', 21, { address: PRIVATE, disabled: true }),
  service('*3', 'www', 80, { address: PRIVATE }),
  service('*4', 'ssh', 22, { address: PRIVATE }),
  service('*5', 'www-ssl', 443, { address: PRIVATE, disabled: true, invalid: true }),
  service('*6', 'api', 8728, { address: PRIVATE, editable: false }),
  service('*7', 'winbox', 8291),
  service('*8', 'api-ssl', 8729, { address: PRIVATE, disabled: true }),
  connection('*9', 'winbox', 8291, '192.168.88.20:50211'),
  connection('*A', 'api', 8728, '172.17.0.2:41022'),
];

interface MockOptions {
  listError?: string;
  updateError?: { status: number; message: string; error: string };
}

async function mockServices(page: Page, options: MockOptions = {}) {
  const services = SERVICES.map((s) => ({ ...s }));
  const calls: Call[] = [];

  const fail = (route: Route, status: number, message: string, error = '') =>
    route.fulfill({
      status,
      contentType: 'application/json',
      body: JSON.stringify({ status, message, error }),
    });

  await page.route('**/api/system/services', async (route) => {
    if (options.listError) {
      await fail(route, 500, 'Failed to list IP services', options.listError);
      return;
    }
    await route.fulfill({ contentType: 'application/json', body: envelope(services) });
  });

  await page.route('**/api/system/service/*', async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const body = request.postDataJSON() as { port?: number; address?: string; disabled?: boolean };
    calls.push({ method: request.method(), path, body });
    if (options.updateError) {
      const { status, message, error } = options.updateError;
      await fail(route, status, message, error);
      return;
    }
    const nameOrId = decodeURIComponent(path.split('/').pop() ?? '');
    const target = services.find((s) => !s.dynamic && (s.id === nameOrId || s.name === nameOrId));
    if (!target) {
      await fail(route, 404, 'IP service not found');
      return;
    }
    if (!target.editable) {
      await fail(route, 403, `IP service ${target.name} is not editable`);
      return;
    }
    if (body.port !== undefined) target.port = body.port;
    if (body.disabled !== undefined) target.disabled = body.disabled;
    if (body.address !== undefined) {
      if (body.address) target.address = body.address;
      else delete target.address;
    }
    await route.fulfill({ contentType: 'application/json', body: envelope(target) });
  });

  return calls;
}

async function openServices(page: Page): Promise<Locator> {
  await page.goto(`/router/${ROUTER_ID}/settings?tab=services`);
  const card = page.getByTestId('ip-services');
  await expect(card.getByRole('switch', { name: 'Enable winbox', exact: true })).toBeVisible();
  return card;
}

const toggle = (card: Locator, name: string) =>
  card.getByRole('switch', { name: `Enable ${name}`, exact: true });

const editButton = (card: Locator, name: string) =>
  card.getByRole('button', { name: `Edit ${name}`, exact: true });

const row = (card: Locator, name: string) =>
  card.getByRole('row').filter({
    has: card.page().getByRole('switch', { name: `Enable ${name}`, exact: true }),
  });

const portCell = (card: Locator, name: string) => row(card, name).getByRole('cell').nth(1);

test.describe('Settings page router services', () => {
  test.beforeEach(async ({ resetMocks, seedRouter, seedCredentials }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'Services Router', host: '10.10.50.2' });
    await seedCredentials(ROUTER_ID);
  });

  test('the Services tab lists the configured services', async ({ page }) => {
    await mockServices(page);
    await page.goto(`/router/${ROUTER_ID}/settings`);

    await page.getByRole('tab', { name: 'Services' }).click();
    await expect(page).toHaveURL(new RegExp(`/router/${ROUTER_ID}/settings\\?tab=services$`));
    await expect(page.getByRole('tab', { name: 'Services' })).toHaveAttribute(
      'aria-selected',
      'true',
    );

    const card = page.getByTestId('ip-services');
    await expect(card.getByRole('heading', { name: 'Router services' })).toBeVisible();
    await expect(card.locator('tbody tr')).toHaveCount(8);

    await expect(portCell(card, 'telnet')).toHaveText('23');
    await expect(row(card, 'telnet')).toContainText('192.168.0.0/16, 172.16.0.0/12, 10.0.0.0/8');
    await expect(toggle(card, 'telnet')).not.toBeChecked();
    await expect(toggle(card, 'www')).toBeChecked();
    await expect(row(card, 'winbox')).toContainText('Any address');
    await expect(row(card, 'winbox')).toContainText('1 active connection');
    await expect(row(card, 'www-ssl')).toContainText('Invalid');
    await expect(row(card, 'ssh')).not.toContainText('active connection');
  });

  test('locks the service the panel manages the router through', async ({ page }) => {
    const calls = await mockServices(page);
    const card = await openServices(page);

    await expect(row(card, 'api').getByText('Used by the panel')).toHaveAttribute(
      'title',
      'The panel manages the router through this service, so it cannot be changed here.',
    );
    await expect(row(card, 'api')).toContainText('1 active connection');
    await expect(toggle(card, 'api')).toBeChecked();
    await expect(toggle(card, 'api')).toBeDisabled();
    await expect(editButton(card, 'api')).toBeDisabled();
    await expect(editButton(card, 'api-ssl')).toBeEnabled();
    expect(calls).toEqual([]);
  });

  test('turns a service on without asking', async ({ page }) => {
    const calls = await mockServices(page);
    const card = await openServices(page);

    await toggle(card, 'telnet').click();

    await expect(page.getByText('telnet turned on')).toBeVisible();
    await expect(toggle(card, 'telnet')).toBeChecked();
    await expect(page.getByRole('dialog')).toBeHidden();
    expect(calls).toEqual([
      { method: 'PUT', path: '/api/system/service/*1', body: { disabled: false } },
    ]);
  });

  test('asks before turning a service off', async ({ page }) => {
    const calls = await mockServices(page);
    const card = await openServices(page);

    await toggle(card, 'www').click();
    const dialog = page.getByRole('dialog');
    await expect(dialog.getByRole('heading', { name: 'Turn off www?' })).toBeVisible();
    await expect(dialog).toContainText(
      "WebFig and the router's REST API run on www, so they stop working while it's off.",
    );
    // The open dialog hides the page behind it from the accessibility tree.
    await expect(
      card.getByRole('switch', { name: 'Enable www', exact: true, includeHidden: true }),
    ).toBeChecked();
    expect(calls).toEqual([]);

    await dialog.getByRole('button', { name: 'Turn off' }).click();

    await expect(page.getByText('www turned off')).toBeVisible();
    await expect(toggle(card, 'www')).not.toBeChecked();
    expect(calls).toEqual([
      { method: 'PUT', path: '/api/system/service/*3', body: { disabled: true } },
    ]);
  });

  test('cancelling the turn-off dialog keeps the service on', async ({ page }) => {
    const calls = await mockServices(page);
    const card = await openServices(page);

    await toggle(card, 'winbox').click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toContainText('through winbox on port 8291');
    await expect(dialog).toContainText('1 connection uses it right now.');
    await dialog.getByRole('button', { name: 'Cancel' }).click();

    await expect(dialog).toBeHidden();
    await expect(toggle(card, 'winbox')).toBeChecked();
    expect(calls).toEqual([]);
  });

  test('warns that the panel needs SSH before turning it off', async ({ page }) => {
    await mockServices(page);
    const card = await openServices(page);

    await toggle(card, 'ssh').click();

    const dialog = page.getByRole('dialog');
    await expect(dialog.getByRole('heading', { name: 'Turn off ssh?' })).toBeVisible();
    await expect(dialog).toContainText(
      'With SSH off, the setup wizard, configuration updates and backup download and restore stop working.',
    );
  });

  test('changes the port and the allowed addresses', async ({ page }) => {
    const calls = await mockServices(page);
    const card = await openServices(page);

    await editButton(card, 'winbox').click();
    const dialog = page.getByRole('dialog', { name: 'Edit winbox' });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByLabel('Port')).toHaveValue('8291');
    await expect(dialog.getByLabel('Allowed from')).toHaveValue('');
    await expect(dialog.getByTestId('ssh-service-warning')).toHaveCount(0);

    await dialog.getByLabel('Port').fill('18291');
    await dialog.getByLabel('Allowed from').fill(' 192.168.88.0/24 ,10.0.0.0/8, ');
    await dialog.getByRole('button', { name: 'Save' }).click();

    await expect(dialog).toBeHidden();
    await expect(page.getByText('winbox saved')).toBeVisible();
    await expect(portCell(card, 'winbox')).toHaveText('18291');
    await expect(row(card, 'winbox')).toContainText('192.168.88.0/24, 10.0.0.0/8');
    await expect(row(card, 'winbox')).toContainText('1 active connection');
    expect(calls).toEqual([
      {
        method: 'PUT',
        path: '/api/system/service/*7',
        body: { port: 18291, address: '192.168.88.0/24,10.0.0.0/8' },
      },
    ]);
  });

  test('sends only what changed, and an empty list allows any address', async ({ page }) => {
    const calls = await mockServices(page);
    const card = await openServices(page);

    await editButton(card, 'telnet').click();
    const dialog = page.getByRole('dialog');
    await expect(dialog.getByLabel('Allowed from')).toHaveValue(
      '192.168.0.0/16, 172.16.0.0/12, 10.0.0.0/8',
    );
    await dialog.getByLabel('Allowed from').fill('');
    await dialog.getByRole('button', { name: 'Save' }).click();

    await expect(dialog).toBeHidden();
    await expect(row(card, 'telnet')).toContainText('Any address');

    await editButton(card, 'www').click();
    await dialog.getByRole('button', { name: 'Save' }).click();
    await expect(dialog).toBeHidden();

    expect(calls).toEqual([
      { method: 'PUT', path: '/api/system/service/*1', body: { address: '' } },
    ]);
  });

  test('checks the port and the addresses before sending', async ({ page }) => {
    const calls = await mockServices(page);
    const card = await openServices(page);

    await editButton(card, 'ssh').click();
    const dialog = page.getByRole('dialog');
    await expect(dialog.getByTestId('ssh-service-warning')).toContainText('over SSH on port 22');

    const port = dialog.getByLabel('Port');
    const addresses = dialog.getByLabel('Allowed from');
    const save = dialog.getByRole('button', { name: 'Save' });

    await port.fill('70000');
    await save.click();
    await expect(dialog).toContainText('Enter a port from 1 to 65535.');

    await port.fill('8291');
    await save.click();
    await expect(dialog).toContainText('Port 8291 is already used by winbox.');

    await port.fill('2222');
    await addresses.fill('10.0.0.0/33, example.com');
    await save.click();
    await expect(dialog).toContainText('Enter IP addresses or prefixes such as 192.168.88.0/24');

    for (const invalid of ['192.168.001.1', '192.168.001.0/24']) {
      await addresses.fill('10.0.0.0/8');
      await expect(dialog).not.toContainText('Enter IP addresses or prefixes such as');
      await addresses.fill(invalid);
      await save.click();
      await expect(dialog).toContainText('Enter IP addresses or prefixes such as 192.168.88.0/24');
    }
    expect(calls).toEqual([]);

    await addresses.fill('192.168.88.0/24, fd00::/8, 2001:db8::1');
    await save.click();

    await expect(dialog).toBeHidden();
    await expect(portCell(card, 'ssh')).toHaveText('2222');
    expect(calls).toEqual([
      {
        method: 'PUT',
        path: '/api/system/service/*4',
        body: { port: 2222, address: '192.168.88.0/24,fd00::/8,2001:db8::1' },
      },
    ]);
  });

  test('keeps the dialog open and shows the error when the router refuses', async ({ page }) => {
    const calls = await mockServices(page, {
      updateError: {
        status: 500,
        message: 'Failed to update IP service',
        error: 'failure: port is already in use',
      },
    });
    const card = await openServices(page);

    await editButton(card, 'www').click();
    const dialog = page.getByRole('dialog');
    await dialog.getByLabel('Port').fill('8080');
    await dialog.getByRole('button', { name: 'Save' }).click();

    await expect(page.getByText('Could not update www')).toBeVisible();
    await expect(page.getByText('failure: port is already in use')).toBeVisible();
    await expect(dialog).toBeVisible();
    await expect(dialog.getByLabel('Port')).toHaveValue('8080');

    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(portCell(card, 'www')).toHaveText('80');
    expect(calls).toHaveLength(1);
  });

  test('shows an error when the services cannot be loaded', async ({ page }) => {
    await mockServices(page, { listError: 'connection refused' });
    await page.goto(`/router/${ROUTER_ID}/settings?tab=services`);

    const card = page.getByTestId('ip-services');
    await expect(card).toContainText("Could not load the router's services.");
    await expect(card).toContainText('connection refused');
    await expect(card.getByRole('table')).toHaveCount(0);
  });

  test('a router error that mentions an abort does not leave the list loading', async ({
    page,
  }) => {
    await mockServices(page, { listError: 'upstream connection aborted' });
    await page.goto(`/router/${ROUTER_ID}/settings?tab=services`);

    const card = page.getByTestId('ip-services');
    await expect(card).toContainText('upstream connection aborted');
    await expect(card.getByTestId('ip-services-skeleton')).toHaveCount(0);
    await expect(card.getByRole('button', { name: 'Refresh' })).toBeEnabled();
  });

  test('a refresh that answers after an update does not undo it', async ({ page }) => {
    const calls = await mockServices(page);
    let listRequests = 0;
    const refresh = { release: (): void => undefined };
    const refreshHeld = new Promise<void>((resolve) => {
      refresh.release = () => resolve();
    });
    await page.route('**/api/system/services', async (route) => {
      listRequests += 1;
      if (listRequests === 1) {
        await route.fallback();
        return;
      }
      await refreshHeld;
      await route.fulfill({ contentType: 'application/json', body: envelope(SERVICES) });
    });
    const card = await openServices(page);

    await card.getByRole('button', { name: 'Refresh' }).click();
    await expect(card.getByRole('button', { name: 'Refresh' })).toBeDisabled();
    await toggle(card, 'telnet').click();
    await expect(page.getByText('telnet turned on')).toBeVisible();
    refresh.release();

    await expect(card.getByRole('button', { name: 'Refresh' })).toBeEnabled();
    await expect(toggle(card, 'telnet')).toBeChecked();
    expect(listRequests).toBe(2);
    expect(calls).toEqual([
      { method: 'PUT', path: '/api/system/service/*1', body: { disabled: false } },
    ]);
  });

  test('a service cannot be edited while its toggle is still saving', async ({ page }) => {
    await mockServices(page);
    const update = { release: (): void => undefined };
    const updateHeld = new Promise<void>((resolve) => {
      update.release = () => resolve();
    });
    await page.route('**/api/system/service/*', async (route) => {
      await updateHeld;
      await route.fallback();
    });
    const card = await openServices(page);

    await toggle(card, 'telnet').click();
    await expect(editButton(card, 'telnet')).toBeDisabled();
    await expect(editButton(card, 'winbox')).toBeEnabled();
    update.release();

    await expect(toggle(card, 'telnet')).toBeChecked();
    await expect(editButton(card, 'telnet')).toBeEnabled();
  });
});
