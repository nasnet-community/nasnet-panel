import type { BrowserContext, Page } from '@playwright/test';
import { test, expect } from './fixtures';

const ROUTER_ID = 'rtr_vpn';

const envelope = <T>(data: T) => JSON.stringify({ status: 200, message: 'OK', data });

const baseClient = {
  id: '*1',
  name: 'home-l2tp',
  type: 'l2tp-out',
  protocol: 'l2tp',
  running: false,
  disabled: true,
  mtu: 1450,
  macAddress: '',
  rxByte: 0,
  txByte: 0,
  rxPacket: 0,
  txPacket: 0,
  lastLinkUp: '',
  lastLinkDown: '',
  linkDowns: 0,
};

const sstpClient = {
  ...baseClient,
  id: '*7',
  name: 'office-sstp-client',
  type: 'sstp-out',
  protocol: 'sstp',
};

const WG_KEY = 'yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk=';

const wgCreated = {
  id: '*9',
  name: 'office-wg-client',
  mtu: 1420,
  listenPort: 13231,
  interfacePrivateKey: WG_KEY,
  interfacePublicKey: 'HIgo9xNzJMWLKASShiTqIybxZ0U3wGLiUeJ1PKf8ykw=',
  interfaceLocalAddress: '10.0.0.2/24',
  disabled: false,
  peerName: 'peer1',
  peerPublicKey: 'xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=',
  peerPrivateKey: '',
  endpointIP: 'vpn.example.com',
  endpointPort: 51820,
  allowedAddress: '0.0.0.0/0',
};

type WgPostBody = Record<string, unknown>;

// Opens the WireGuard "create" form with every required field filled in, and
// records each POST to the create-client endpoint in the returned array.
async function openWireguardCreateForm(page: Page, context: BrowserContext) {
  await context.addInitScript((routerId) => {
    try {
      const key = 'nasnet-panel.session-credentials.v1';
      const raw = window.sessionStorage.getItem(key);
      const map = (raw ? JSON.parse(raw) : {}) as Record<
        string,
        { username: string; password: string }
      >;
      map[routerId] = { username: 'admin', password: 'test' };
      window.sessionStorage.setItem(key, JSON.stringify(map));
    } catch {
      /* ignore */
    }
  }, ROUTER_ID);

  await context.route('**/api/vpn/clients', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: envelope([]),
    });
  });
  await context.route('**/api/interface/interfaces', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: envelope([]),
    });
  });

  const posts: WgPostBody[] = [];
  await context.route('**/api/vpn/wireguard/client', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    posts.push(route.request().postDataJSON() as WgPostBody);
    await route.fulfill({
      status: 201,
      contentType: 'application/json',
      body: envelope(wgCreated),
    });
  });

  await page.goto(`/router/${ROUTER_ID}/wan`);
  await page.getByRole('button', { name: 'New' }).click();
  const dialog = page.getByRole('dialog');
  await dialog
    .getByRole('radiogroup', { name: 'VPN client type' })
    .getByRole('radio', { name: 'WireGuard' })
    .click();
  await dialog.getByRole('switch', { name: 'Import existing config' }).uncheck();

  await dialog.getByLabel('Interface local address').fill('10.0.0.2/24');
  await dialog.getByLabel('Allowed address').fill('0.0.0.0/0');
  await dialog.getByLabel('Endpoint host').fill('vpn.example.com');
  await dialog.getByLabel('Peer public key').fill(wgCreated.peerPublicKey);

  return { dialog, posts };
}

test.describe('WAN VPN clients section', () => {
  test('lists clients from backend and toggles enable via PUT', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });

    await context.addInitScript((routerId) => {
      try {
        const key = 'nasnet-panel.session-credentials.v1';
        const raw = window.sessionStorage.getItem(key);
        const map = (raw ? JSON.parse(raw) : {}) as Record<
          string,
          { username: string; password: string }
        >;
        map[routerId] = { username: 'admin', password: 'test' };
        window.sessionStorage.setItem(key, JSON.stringify(map));
      } catch {
        /* ignore */
      }
    }, ROUTER_ID);

    await context.route('**/api/vpn/clients', async (route) => {
      if (route.request().method() === 'GET') {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope([baseClient]),
        });
        return;
      }
      await route.fallback();
    });

    await context.route('**/api/interface/interfaces', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });

    let lastPutBody: { disabled?: boolean; comment?: string; failoverRole?: string } | null = null;
    await context.route('**/api/vpn/clients/home-l2tp', async (route) => {
      if (route.request().method() === 'PUT') {
        lastPutBody = route.request().postDataJSON() as typeof lastPutBody;
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ ...baseClient, disabled: false }),
        });
        return;
      }
      await route.fallback();
    });

    await page.goto(`/router/${ROUTER_ID}/wan`);

    const row = page.getByRole('row', { name: /home-l2tp/ });
    await expect(row).toBeVisible();
    await expect(row.getByText('L2TP', { exact: true })).toBeVisible();

    await row.getByRole('switch', { name: /enabled/i }).click();
    await expect.poll(() => lastPutBody?.disabled).toBe(false);
    expect(lastPutBody?.failoverRole).toBeUndefined();

    await row.getByRole('button', { name: /set failover role of home-l2tp/i }).click();
    const dialog = page.getByRole('dialog');
    await expect(dialog.getByRole('button', { name: 'Save' })).toBeDisabled();
    await dialog.getByRole('radio', { name: /^Backup 1/ }).check();
    await dialog.getByRole('button', { name: 'Save' }).click();
    await expect.poll(() => lastPutBody?.failoverRole).toBe('backup1');
    await expect(dialog).toBeHidden();
  });

  test('enabling a client leaves others untouched and the role dialog assigns a failover role', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });

    await context.addInitScript((routerId) => {
      try {
        const key = 'nasnet-panel.session-credentials.v1';
        const raw = window.sessionStorage.getItem(key);
        const map = (raw ? JSON.parse(raw) : {}) as Record<
          string,
          { username: string; password: string }
        >;
        map[routerId] = { username: 'admin', password: 'test' };
        window.sessionStorage.setItem(key, JSON.stringify(map));
      } catch {
        /* ignore */
      }
    }, ROUTER_ID);

    const otherClient = {
      ...baseClient,
      id: '*2',
      name: 'office-wg',
      type: 'wg',
      protocol: 'wireguard',
      running: true,
      disabled: false,
    };

    await context.route('**/api/vpn/clients', async (route) => {
      if (route.request().method() === 'GET') {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope([baseClient, otherClient]),
        });
        return;
      }
      await route.fallback();
    });
    await context.route('**/api/interface/interfaces', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });

    let targetPutBody: { disabled?: boolean; failoverRole?: string } | null = null;
    await context.route('**/api/vpn/clients/home-l2tp', async (route) => {
      if (route.request().method() === 'PUT') {
        targetPutBody = route.request().postDataJSON() as typeof targetPutBody;
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ ...baseClient, disabled: false }),
        });
        return;
      }
      await route.fallback();
    });

    let otherPutBody: { disabled?: boolean } | null = null;
    await context.route('**/api/vpn/clients/office-wg', async (route) => {
      if (route.request().method() === 'PUT') {
        otherPutBody = route.request().postDataJSON() as typeof otherPutBody;
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ ...otherClient, disabled: true }),
        });
        return;
      }
      await route.fallback();
    });

    await page.goto(`/router/${ROUTER_ID}/wan`);

    const targetRow = page.getByRole('row', { name: /home-l2tp/ });
    const otherRow = page.getByRole('row', { name: /office-wg/ });
    await expect(targetRow).toBeVisible();
    await expect(otherRow.getByRole('switch', { name: /enabled/i })).toBeChecked();

    await targetRow.getByRole('switch', { name: /enabled/i }).click();

    await expect.poll(() => targetPutBody?.disabled).toBe(false);
    expect(otherPutBody).toBeNull();
    await expect(otherRow.getByRole('switch', { name: /enabled/i })).toBeChecked();

    await targetRow.getByRole('button', { name: /set failover role of home-l2tp/i }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('radio', { name: /^Primary/ }).check();
    await dialog.getByRole('button', { name: 'Save' }).click();

    await expect.poll(() => targetPutBody?.failoverRole).toBe('primary');
    expect(otherPutBody).toBeNull();
  });

  test('flags fallback VPN clients with a red mark and an alert above the table', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });

    await context.addInitScript((routerId) => {
      try {
        const key = 'nasnet-panel.session-credentials.v1';
        const raw = window.sessionStorage.getItem(key);
        const map = (raw ? JSON.parse(raw) : {}) as Record<
          string,
          { username: string; password: string }
        >;
        map[routerId] = { username: 'admin', password: 'test' };
        window.sessionStorage.setItem(key, JSON.stringify(map));
      } catch {
        /* ignore */
      }
    }, ROUTER_ID);

    await context.route('**/api/vpn/clients', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([
          { ...baseClient, fallback: true, running: true, disabled: false },
          {
            ...baseClient,
            id: '*2',
            name: 'own-wg',
            type: 'wg',
            protocol: 'wireguard',
            fallback: false,
          },
        ]),
      });
    });

    await context.route('**/api/interface/interfaces', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });

    await page.goto(`/router/${ROUTER_ID}/wan`);

    await expect(page.getByRole('alert').filter({ hasText: /fallback VPN/i })).toBeVisible();
    await expect(
      page.getByRole('row', { name: /home-l2tp/ }).getByRole('img', { name: /fallback VPN/i }),
    ).toBeVisible();
    await expect(
      page.getByRole('row', { name: /own-wg/ }).getByRole('img', { name: /fallback VPN/i }),
    ).toHaveCount(0);
  });

  test('validates name and host inputs in add dialog and limits selectable types', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });

    await context.addInitScript((routerId) => {
      try {
        const key = 'nasnet-panel.session-credentials.v1';
        const raw = window.sessionStorage.getItem(key);
        const map = (raw ? JSON.parse(raw) : {}) as Record<
          string,
          { username: string; password: string }
        >;
        map[routerId] = { username: 'admin', password: 'test' };
        window.sessionStorage.setItem(key, JSON.stringify(map));
      } catch {
        /* ignore */
      }
    }, ROUTER_ID);

    await context.route('**/api/vpn/clients', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });
    await context.route('**/api/interface/interfaces', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });

    await page.goto(`/router/${ROUTER_ID}/wan`);

    await page.getByRole('button', { name: 'New' }).click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible();

    const types = dialog.getByRole('radiogroup', { name: 'VPN client type' });
    await expect(types.getByRole('radio', { name: 'L2TP' })).toBeEnabled();
    await expect(types.getByRole('radio', { name: 'WireGuard' })).toBeEnabled();
    await types.getByRole('radio', { name: 'L2TP' }).click();

    const submit = dialog.getByRole('button', { name: 'Add client' });
    await expect(submit).toBeDisabled();

    const connect = dialog.getByLabel('Connect to');
    await connect.fill('not a host');
    await connect.blur();
    await expect(dialog.getByText('Enter a valid IP address or hostname.')).toBeVisible();
    await connect.fill('192.168.1.1');

    await dialog.getByLabel('User').fill('alice');
    await dialog.getByLabel('Password', { exact: true }).fill('s3cret');

    await expect(submit).toBeEnabled();
  });

  test('switches form via type tiles and keeps unsupported types disabled', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });

    await context.addInitScript((routerId) => {
      try {
        const key = 'nasnet-panel.session-credentials.v1';
        const raw = window.sessionStorage.getItem(key);
        const map = (raw ? JSON.parse(raw) : {}) as Record<
          string,
          { username: string; password: string }
        >;
        map[routerId] = { username: 'admin', password: 'test' };
        window.sessionStorage.setItem(key, JSON.stringify(map));
      } catch {
        /* ignore */
      }
    }, ROUTER_ID);

    await context.route('**/api/vpn/clients', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });
    await context.route('**/api/interface/interfaces', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });

    await page.goto(`/router/${ROUTER_ID}/wan`);

    await page.getByRole('button', { name: 'New' }).click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible();

    const types = dialog.getByRole('radiogroup', { name: 'VPN client type' });
    await expect(types.getByRole('radio')).toHaveCount(4);
    await expect(types.getByRole('radio', { name: 'L2TP' })).toBeChecked();
    await expect(dialog.getByLabel('Connect to')).toBeVisible();

    await types.getByRole('radio', { name: 'WireGuard' }).click();
    await expect(types.getByRole('radio', { name: 'WireGuard' })).toBeChecked();
    await expect(types.getByRole('radio', { name: 'L2TP' })).not.toBeChecked();
    await expect(dialog.getByRole('textbox', { name: 'Config' })).toBeVisible();
    await expect(dialog.getByLabel('Connect to')).toHaveCount(0);

    const openvpn = types.getByRole('radio', { name: 'OpenVPN' });
    const sstp = types.getByRole('radio', { name: 'SSTP' });
    await expect(openvpn).toBeDisabled();
    await expect(sstp).toBeEnabled();
    await expect(openvpn).not.toBeChecked();
    await expect(sstp).not.toBeChecked();

    await openvpn.click({ force: true });
    await expect(types.getByRole('radio', { name: 'WireGuard' })).toBeChecked();
    await expect(dialog.getByRole('textbox', { name: 'Config' })).toBeVisible();

    await sstp.click();
    await expect(sstp).toBeChecked();
    await expect(dialog.getByLabel('Connect to')).toBeVisible();
    await expect(dialog.getByLabel('Port')).toHaveValue('443');
    await expect(dialog.getByRole('switch', { name: 'Use IPsec' })).toHaveCount(0);
    await expect(dialog.getByRole('button', { name: 'Claim free VPN' })).toHaveCount(0);
  });

  test('submits SSTP client via POST and refreshes the list', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });

    await context.addInitScript((routerId) => {
      try {
        const key = 'nasnet-panel.session-credentials.v1';
        const raw = window.sessionStorage.getItem(key);
        const map = (raw ? JSON.parse(raw) : {}) as Record<
          string,
          { username: string; password: string }
        >;
        map[routerId] = { username: 'admin', password: 'test' };
        window.sessionStorage.setItem(key, JSON.stringify(map));
      } catch {
        /* ignore */
      }
    }, ROUTER_ID);

    let listCalls = 0;
    await context.route('**/api/vpn/clients', async (route) => {
      listCalls += 1;
      const body = listCalls === 1 ? [] : [{ ...sstpClient, disabled: false }];
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope(body),
      });
    });
    await context.route('**/api/interface/interfaces', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });

    let lastPostBody = null as {
      name?: string;
      comment?: string;
      connectTo?: string;
      port?: number;
      user?: string;
      password?: string;
      disabled?: boolean;
    } | null;
    await context.route('**/api/vpn/sstp/client', async (route) => {
      if (route.request().method() !== 'POST') return route.fallback();
      lastPostBody = route.request().postDataJSON() as typeof lastPostBody;
      await route.fulfill({
        status: 201,
        contentType: 'application/json',
        body: envelope({ ...sstpClient, disabled: false }),
      });
    });

    await page.goto(`/router/${ROUTER_ID}/wan`);

    await page.getByRole('button', { name: 'New' }).click();
    const dialog = page.getByRole('dialog');
    await dialog
      .getByRole('radiogroup', { name: 'VPN client type' })
      .getByRole('radio', { name: 'SSTP' })
      .click();

    const submit = dialog.getByRole('button', { name: 'Add client' });
    await expect(submit).toBeDisabled();

    await dialog.getByLabel('Name', { exact: true }).fill('Office link');
    await dialog.getByLabel('Connect to').fill('sstp.example.com');
    const port = dialog.getByLabel('Port');
    await port.fill('70000');
    await port.blur();
    await expect(dialog.getByText('Port must be 1-65535.')).toBeVisible();
    await port.fill('4443');
    await dialog.getByLabel('User').fill('bob');
    await dialog.getByLabel('Password', { exact: true }).fill('s3cret');
    await expect(submit).toBeEnabled();
    await submit.click();

    await expect.poll(() => lastPostBody?.comment).toBe('Office link');
    expect(lastPostBody?.name).toBeUndefined();
    expect(lastPostBody).toMatchObject({
      comment: 'Office link',
      connectTo: 'sstp.example.com',
      port: 4443,
      user: 'bob',
      password: 's3cret',
      disabled: false,
    });

    await expect(dialog).toBeHidden();
    const row = page.getByRole('row', { name: /office-sstp/ });
    await expect(row).toBeVisible();
    await expect(row.getByText('SSTP', { exact: true })).toBeVisible();
  });

  test('submits L2TP client via POST and refreshes the list', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });

    await context.addInitScript((routerId) => {
      try {
        const key = 'nasnet-panel.session-credentials.v1';
        const raw = window.sessionStorage.getItem(key);
        const map = (raw ? JSON.parse(raw) : {}) as Record<
          string,
          { username: string; password: string }
        >;
        map[routerId] = { username: 'admin', password: 'test' };
        window.sessionStorage.setItem(key, JSON.stringify(map));
      } catch {
        /* ignore */
      }
    }, ROUTER_ID);

    let listCalls = 0;
    await context.route('**/api/vpn/clients', async (route) => {
      listCalls += 1;
      const body = listCalls === 1 ? [] : [{ ...baseClient, disabled: false }];
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope(body),
      });
    });
    await context.route('**/api/interface/interfaces', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });

    // Cast so TS doesn't narrow to null; the route callback assigns it.
    let lastPostBody = null as {
      name?: string;
      comment?: string;
      connectTo?: string;
      user?: string;
      password?: string;
      ipsecSecret?: string;
      disabled?: boolean;
    } | null;
    await context.route('**/api/vpn/l2tp/client', async (route) => {
      if (route.request().method() !== 'POST') return route.fallback();
      lastPostBody = route.request().postDataJSON() as typeof lastPostBody;
      await route.fulfill({
        status: 201,
        contentType: 'application/json',
        body: envelope({ ...baseClient, disabled: false }),
      });
    });

    await page.goto(`/router/${ROUTER_ID}/wan`);

    await page.getByRole('button', { name: 'New' }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByLabel('Name', { exact: true }).fill('Home link');
    await dialog.getByLabel('Connect to').fill('vpn.example.com');
    await dialog.getByLabel('User').fill('alice');
    await dialog.getByLabel('Password', { exact: true }).fill('s3cret');

    const ipsecSecret = dialog.getByLabel('IPsec secret');
    await expect(ipsecSecret).toBeDisabled();
    await dialog.getByRole('switch', { name: 'Use IPsec' }).check();
    await expect(ipsecSecret).toBeEnabled();
    await ipsecSecret.fill('topsecret');
    await dialog.getByRole('button', { name: 'Add client' }).click();

    await expect.poll(() => lastPostBody?.comment).toBe('Home link');
    expect(lastPostBody?.name).toBeUndefined();
    expect(lastPostBody).toMatchObject({
      comment: 'Home link',
      connectTo: 'vpn.example.com',
      user: 'alice',
      password: 's3cret',
      ipsecSecret: 'topsecret',
      disabled: false,
    });

    await expect(dialog).toBeHidden();
    await expect(page.getByRole('row', { name: /home-l2tp/ })).toBeVisible();
  });

  const WG_CONFIG = [
    '[Interface]',
    'PrivateKey = yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk=',
    'Address = 10.71.139.103/32',
    '',
    '[Peer]',
    'PublicKey = Abxw9kZlH8Stt7mWJ2rKeCQjVVdJpLvV6czby23FzmA=',
    'Endpoint = vpn.example.com:51820',
    'AllowedIPs = 0.0.0.0/0',
  ].join('\n');

  const wgImportSetup = async (
    page: import('@playwright/test').Page,
    context: import('@playwright/test').BrowserContext,
    importResponse: Record<string, unknown>,
  ) => {
    await context.addInitScript((routerId) => {
      try {
        const key = 'nasnet-panel.session-credentials.v1';
        const raw = window.sessionStorage.getItem(key);
        const map = (raw ? JSON.parse(raw) : {}) as Record<
          string,
          { username: string; password: string }
        >;
        map[routerId] = { username: 'admin', password: 'test' };
        window.sessionStorage.setItem(key, JSON.stringify(map));
      } catch {
        /* ignore */
      }
    }, ROUTER_ID);

    const state = { listCalls: 0, importBody: null as { config?: string } | null };
    await context.route('**/api/vpn/clients', async (route) => {
      state.listCalls += 1;
      await route.fulfill({ status: 200, contentType: 'application/json', body: envelope([]) });
    });
    await context.route('**/api/interface/interfaces', async (route) => {
      await route.fulfill({ status: 200, contentType: 'application/json', body: envelope([]) });
    });
    await context.route('**/api/vpn/wireguard/import-config', async (route) => {
      if (route.request().method() !== 'POST') return route.fallback();
      state.importBody = route.request().postDataJSON() as typeof state.importBody;
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          status: 200,
          message: 'WireGuard configuration imported successfully',
          data: importResponse,
        }),
      });
    });

    await page.goto(`/router/${ROUTER_ID}/wan`);
    await page.getByRole('button', { name: 'New' }).click();
    const dialog = page.getByRole('dialog');
    await dialog
      .getByRole('radiogroup', { name: 'VPN client type' })
      .getByRole('radio', { name: 'WireGuard' })
      .click();
    await dialog.getByRole('textbox', { name: 'Config' }).fill(WG_CONFIG);
    return { dialog, state };
  };

  test('WireGuard import that reuses an interface and skips every peer explains why nothing changed', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });
    const { dialog, state } = await wgImportSetup(page, context, {
      interfaceName: 'anais-spiegel-wg-client',
      interfaceIP: '10.71.139.103/32',
      peerNames: null,
      importedPeerCount: 0,
      reusedExistingInterface: true,
      skippedDuplicatePeers: ['Abxw9kZlH8Stt7mWJ2rKeCQjVVdJpLvV6czby23FzmA='],
    });

    const listCallsBefore = state.listCalls;
    await dialog.getByRole('button', { name: 'Add client' }).click();

    await expect.poll(() => state.importBody?.config).toBe(WG_CONFIG);
    await expect(dialog).toBeHidden();
    const toast = page.getByRole('status').filter({
      hasText: 'WireGuard client "anais-spiegel-wg-client" is already up to date',
    });
    await expect(toast).toBeVisible();
    await expect(toast).toContainText('so it was reused');
    await expect(toast).toContainText('No new peers were added.');
    await expect(toast).toContainText('Skipped 1 peer already on this interface (Abxw9kZl…)');
    await expect.poll(() => state.listCalls).toBeGreaterThan(listCallsBefore);
  });

  test('WireGuard import that reuses an interface reports added and skipped peers', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });
    const { dialog } = await wgImportSetup(page, context, {
      interfaceName: 'anais-spiegel-wg-client',
      interfaceIP: '10.71.139.103/32',
      peerNames: ['anais-spiegel-wg-client-peer2', 'anais-spiegel-wg-client-peer3'],
      importedPeerCount: 2,
      reusedExistingInterface: true,
      skippedDuplicatePeers: [
        'Abxw9kZlH8Stt7mWJ2rKeCQjVVdJpLvV6czby23FzmA=',
        'Bcxw9kZlH8Stt7mWJ2rKeCQjVVdJpLvV6czby23FzmA=',
        'Cdxw9kZlH8Stt7mWJ2rKeCQjVVdJpLvV6czby23FzmA=',
        'Dexw9kZlH8Stt7mWJ2rKeCQjVVdJpLvV6czby23FzmA=',
      ],
    });

    await dialog.getByRole('button', { name: 'Add client' }).click();

    await expect(dialog).toBeHidden();
    const toast = page.getByRole('status').filter({
      hasText: 'Added 2 peers to existing WireGuard client "anais-spiegel-wg-client"',
    });
    await expect(toast).toBeVisible();
    await expect(toast).toContainText(
      'Skipped 4 peers already on this interface (Abxw9kZl…, Bcxw9kZl…, Cdxw9kZl… and 1 more)',
    );
  });

  test('WireGuard import that creates a new interface reports the peer count', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });
    const { dialog } = await wgImportSetup(page, context, {
      interfaceName: 'swift-fox-wg-client',
      interfaceIP: '10.71.139.103/32',
      peerNames: ['swift-fox-wg-client-peer1'],
      importedPeerCount: 1,
      reusedExistingInterface: false,
      skippedDuplicatePeers: null,
    });

    await dialog.getByRole('button', { name: 'Add client' }).click();

    await expect(dialog).toBeHidden();
    const toast = page
      .getByRole('status')
      .filter({ hasText: 'WireGuard client "swift-fox-wg-client" imported' });
    await expect(toast).toBeVisible();
    await expect(toast).toContainText('Created with 1 peer.');
  });

  test('edits L2TP client via PUT after prefilling from GET endpoint', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });

    await context.addInitScript((routerId) => {
      try {
        const key = 'nasnet-panel.session-credentials.v1';
        const raw = window.sessionStorage.getItem(key);
        const map = (raw ? JSON.parse(raw) : {}) as Record<
          string,
          { username: string; password: string }
        >;
        map[routerId] = { username: 'admin', password: 'test' };
        window.sessionStorage.setItem(key, JSON.stringify(map));
      } catch {
        /* ignore */
      }
    }, ROUTER_ID);

    await context.route('**/api/vpn/clients', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([{ ...baseClient, disabled: false, comment: lastPutBody?.comment }]),
      });
    });
    await context.route('**/api/interface/interfaces', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });

    await context.route('**/api/vpn/l2tp/client/home-l2tp', async (route) => {
      if (route.request().method() === 'GET') {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({
            id: '*1',
            name: 'home-l2tp',
            disabled: false,
            running: false,
            connectTo: 'vpn.old.example.com',
            user: 'alice',
            password: 'oldpass',
            profile: 'default',
            useIPsec: true,
            ipsecSecret: 'oldsecret',
            comment: '',
          }),
        });
        return;
      }
      await route.fallback();
    });

    let lastPutBody: {
      comment?: string;
      connectTo?: string;
      user?: string;
      password?: string;
      disabled?: boolean;
      ipsecSecret?: string;
    } | null = null;
    await context.route('**/api/vpn/l2tp/client/*1', async (route) => {
      if (route.request().method() === 'PUT') {
        lastPutBody = route.request().postDataJSON() as typeof lastPutBody;
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ ...baseClient, disabled: false }),
        });
        return;
      }
      await route.fallback();
    });

    await page.goto(`/router/${ROUTER_ID}/wan`);

    const row = page.getByRole('row', { name: /home-l2tp/ });
    await row.getByRole('button', { name: /edit home-l2tp/i }).click();

    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible();

    await expect(dialog.getByLabel('Name')).toBeEditable();
    await expect(dialog.getByLabel('Name')).toHaveValue('home-l2tp');
    await expect(dialog.getByLabel('Connect to')).toHaveValue('vpn.old.example.com');
    await expect(dialog.getByLabel('User')).toHaveValue('alice');
    await expect(dialog.getByRole('switch', { name: 'Use IPsec' })).toBeChecked();

    await dialog.getByLabel('Name').fill('Home link');
    await dialog.getByLabel('Connect to').fill('vpn.new.example.com');
    await dialog.getByRole('button', { name: /save changes/i }).click();

    await expect.poll(() => lastPutBody?.connectTo).toBe('vpn.new.example.com');
    expect(lastPutBody).toEqual({ comment: 'Home link', connectTo: 'vpn.new.example.com' });
    await expect(dialog).toBeHidden();
    await expect(page.getByRole('row', { name: /Home link/ })).toBeVisible();
  });

  test('clears ipsec secret when toggling Use IPsec off in edit dialog', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });

    await context.addInitScript((routerId) => {
      try {
        const key = 'nasnet-panel.session-credentials.v1';
        const raw = window.sessionStorage.getItem(key);
        const map = (raw ? JSON.parse(raw) : {}) as Record<
          string,
          { username: string; password: string }
        >;
        map[routerId] = { username: 'admin', password: 'test' };
        window.sessionStorage.setItem(key, JSON.stringify(map));
      } catch {
        /* ignore */
      }
    }, ROUTER_ID);

    await context.route('**/api/vpn/clients', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([{ ...baseClient, disabled: false }]),
      });
    });
    await context.route('**/api/interface/interfaces', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });
    await context.route('**/api/vpn/l2tp/client/home-l2tp', async (route) => {
      if (route.request().method() === 'GET') {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({
            id: '*1',
            name: 'home-l2tp',
            disabled: false,
            running: false,
            connectTo: 'vpn.example.com',
            user: 'alice',
            password: 'pw',
            profile: 'default',
            useIPsec: true,
            ipsecSecret: 'oldsecret',
            comment: '',
          }),
        });
        return;
      }
      await route.fallback();
    });

    let lastPutBody: { ipsecSecret?: string } | null = null;
    await context.route('**/api/vpn/l2tp/client/*1', async (route) => {
      if (route.request().method() === 'PUT') {
        lastPutBody = route.request().postDataJSON() as typeof lastPutBody;
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ ...baseClient, disabled: false }),
        });
        return;
      }
      await route.fallback();
    });

    await page.goto(`/router/${ROUTER_ID}/wan`);
    const row = page.getByRole('row', { name: /home-l2tp/ });
    await row.getByRole('button', { name: /edit home-l2tp/i }).click();

    const dialog = page.getByRole('dialog');
    const ipsecSecret = dialog.getByLabel('IPsec secret');
    await expect(ipsecSecret).toHaveValue('oldsecret');

    await dialog.getByRole('switch', { name: 'Use IPsec' }).uncheck();
    await expect(ipsecSecret).toBeDisabled();
    await expect(ipsecSecret).toHaveValue('');

    await dialog.getByRole('button', { name: /save changes/i }).click();
    await expect.poll(() => lastPutBody?.ipsecSecret).toBe('');
  });

  test('deletes L2TP client via DELETE after confirm', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });

    await context.addInitScript((routerId) => {
      try {
        const key = 'nasnet-panel.session-credentials.v1';
        const raw = window.sessionStorage.getItem(key);
        const map = (raw ? JSON.parse(raw) : {}) as Record<
          string,
          { username: string; password: string }
        >;
        map[routerId] = { username: 'admin', password: 'test' };
        window.sessionStorage.setItem(key, JSON.stringify(map));
      } catch {
        /* ignore */
      }
    }, ROUTER_ID);

    let listCalls = 0;
    await context.route('**/api/vpn/clients', async (route) => {
      listCalls += 1;
      const body = listCalls === 1 ? [{ ...baseClient, disabled: false }] : [];
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope(body),
      });
    });
    await context.route('**/api/interface/interfaces', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });

    let deleteCalls = 0;
    await context.route('**/api/vpn/l2tp/client/*1', async (route) => {
      if (route.request().method() === 'DELETE') {
        deleteCalls += 1;
        await route.fulfill({ status: 204, body: '' });
        return;
      }
      await route.fallback();
    });

    await page.goto(`/router/${ROUTER_ID}/wan`);

    const row = page.getByRole('row', { name: /home-l2tp/ });
    await row.getByRole('button', { name: /delete home-l2tp/i }).click();

    const confirm = page.getByRole('dialog');
    await expect(confirm).toBeVisible();
    await confirm.getByRole('button', { name: 'Delete' }).click();

    await expect.poll(() => deleteCalls).toBe(1);
    await expect(page.getByRole('row', { name: /home-l2tp/ })).toBeHidden();
  });

  test('edits SSTP client via PUT after prefilling from GET endpoint', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });

    await context.addInitScript((routerId) => {
      try {
        const key = 'nasnet-panel.session-credentials.v1';
        const raw = window.sessionStorage.getItem(key);
        const map = (raw ? JSON.parse(raw) : {}) as Record<
          string,
          { username: string; password: string }
        >;
        map[routerId] = { username: 'admin', password: 'test' };
        window.sessionStorage.setItem(key, JSON.stringify(map));
      } catch {
        /* ignore */
      }
    }, ROUTER_ID);

    await context.route('**/api/vpn/clients', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([{ ...sstpClient, disabled: false, comment: lastPutBody?.comment }]),
      });
    });
    await context.route('**/api/interface/interfaces', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });

    await context.route('**/api/vpn/sstp/client/office-sstp-client', async (route) => {
      if (route.request().method() === 'GET') {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({
            id: '*7',
            name: 'office-sstp-client',
            disabled: false,
            running: false,
            connectTo: 'sstp.old.example.com',
            port: 443,
            user: 'bob',
            password: 'oldpass',
            profile: 'default',
            keepaliveTimeout: 60,
            tlsVersion: 'any',
            verifyServerCertificate: false,
            verifyServerAddressFromCertificate: false,
            pfs: false,
            ciphers: 'aes256-sha,aes256-gcm-sha384',
            authentication: 'mschap2,mschap1,chap,pap',
            comment: '',
            status: 'disconnected',
            uptime: '',
            encoding: '',
            mtu: 1500,
            localAddress: '',
            remoteAddress: '',
          }),
        });
        return;
      }
      await route.fallback();
    });

    let lastPutBody: {
      comment?: string;
      connectTo?: string;
      port?: number;
      user?: string;
      password?: string;
      disabled?: boolean;
    } | null = null;
    await context.route('**/api/vpn/sstp/client/*7', async (route) => {
      if (route.request().method() === 'PUT') {
        lastPutBody = route.request().postDataJSON() as typeof lastPutBody;
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ ...sstpClient, disabled: false }),
        });
        return;
      }
      await route.fallback();
    });

    await page.goto(`/router/${ROUTER_ID}/wan`);

    const row = page.getByRole('row', { name: /office-sstp-client/ });
    await row.getByRole('button', { name: /edit office-sstp-client/i }).click();

    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible();
    await expect(
      dialog.getByRole('heading', { name: 'Edit SSTP client - office-sstp-client' }),
    ).toBeVisible();

    await expect(dialog.getByLabel('Name')).toHaveValue('office-sstp-client');
    await expect(dialog.getByLabel('Connect to')).toHaveValue('sstp.old.example.com');
    await expect(dialog.getByLabel('Port')).toHaveValue('443');
    await expect(dialog.getByLabel('User')).toHaveValue('bob');
    await expect(dialog.getByRole('switch', { name: 'Use IPsec' })).toHaveCount(0);

    await dialog.getByLabel('Name').fill('Office link');
    await dialog.getByLabel('Connect to').fill('sstp.new.example.com');
    await dialog.getByLabel('Port').fill('8443');
    await dialog.getByRole('button', { name: /save changes/i }).click();

    await expect.poll(() => lastPutBody?.connectTo).toBe('sstp.new.example.com');
    expect(lastPutBody).toEqual({
      comment: 'Office link',
      connectTo: 'sstp.new.example.com',
      port: 8443,
    });
    await expect(dialog).toBeHidden();
    await expect(page.getByRole('row', { name: /Office link/ })).toBeVisible();
  });

  test('deletes SSTP client via DELETE after confirm', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });

    await context.addInitScript((routerId) => {
      try {
        const key = 'nasnet-panel.session-credentials.v1';
        const raw = window.sessionStorage.getItem(key);
        const map = (raw ? JSON.parse(raw) : {}) as Record<
          string,
          { username: string; password: string }
        >;
        map[routerId] = { username: 'admin', password: 'test' };
        window.sessionStorage.setItem(key, JSON.stringify(map));
      } catch {
        /* ignore */
      }
    }, ROUTER_ID);

    let listCalls = 0;
    await context.route('**/api/vpn/clients', async (route) => {
      listCalls += 1;
      const body = listCalls === 1 ? [{ ...sstpClient, disabled: false }] : [];
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope(body),
      });
    });
    await context.route('**/api/interface/interfaces', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });

    let deleteCalls = 0;
    await context.route('**/api/vpn/sstp/client/*7', async (route) => {
      if (route.request().method() === 'DELETE') {
        deleteCalls += 1;
        await route.fulfill({ status: 204, body: '' });
        return;
      }
      await route.fallback();
    });

    await page.goto(`/router/${ROUTER_ID}/wan`);

    const row = page.getByRole('row', { name: /office-sstp-client/ });
    await row.getByRole('button', { name: /delete office-sstp-client/i }).click();

    const confirm = page.getByRole('dialog');
    await expect(confirm).toBeVisible();
    await expect(confirm.getByRole('heading', { name: 'Delete SSTP client' })).toBeVisible();
    await confirm.getByRole('button', { name: 'Delete' }).click();

    await expect.poll(() => deleteCalls).toBe(1);
    await expect(page.getByRole('row', { name: /office-sstp-client/ })).toBeHidden();
  });

  test('resets client traffic via DELETE after confirm', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });

    await context.addInitScript((routerId) => {
      try {
        const key = 'nasnet-panel.session-credentials.v1';
        const raw = window.sessionStorage.getItem(key);
        const map = (raw ? JSON.parse(raw) : {}) as Record<
          string,
          { username: string; password: string }
        >;
        map[routerId] = { username: 'admin', password: 'test' };
        window.sessionStorage.setItem(key, JSON.stringify(map));
      } catch {
        /* ignore */
      }
    }, ROUTER_ID);

    let resetCalls = 0;
    await context.route('**/api/vpn/clients', async (route) => {
      const traffic = resetCalls ? 0 : 5 * 1024 * 1024;
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([{ ...sstpClient, disabled: false, rxByte: traffic, txByte: traffic }]),
      });
    });
    await context.route('**/api/interface/interfaces', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });
    await context.route('**/api/interface/traffic-counter/office-sstp-client', async (route) => {
      if (route.request().method() === 'DELETE') {
        resetCalls += 1;
        // Slow enough that a second click lands while the first reset is pending.
        await new Promise((resolve) => setTimeout(resolve, 500));
        await route.fulfill({ status: 204, body: '' });
        return;
      }
      await route.fallback();
    });

    await page.goto(`/router/${ROUTER_ID}/wan`);

    const row = page.getByRole('row', { name: /office-sstp-client/ });
    await expect(row.getByText('5.00 MB').first()).toBeVisible();
    await row.getByRole('button', { name: /reset traffic of office-sstp-client/i }).click();

    const confirm = page.getByRole('dialog');
    await expect(confirm.getByRole('heading', { name: 'Reset traffic counter' })).toBeVisible();
    await confirm.getByRole('button', { name: 'Reset' }).dblclick();

    await expect(confirm).toBeHidden();
    expect(resetCalls).toBe(1);
    await expect(row).toContainText(/0 B\s*0 B/);
  });

  test('renders empty-state icon when no clients are configured', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });

    await context.addInitScript((routerId) => {
      try {
        const key = 'nasnet-panel.session-credentials.v1';
        const raw = window.sessionStorage.getItem(key);
        const map = (raw ? JSON.parse(raw) : {}) as Record<
          string,
          { username: string; password: string }
        >;
        map[routerId] = { username: 'admin', password: 'test' };
        window.sessionStorage.setItem(key, JSON.stringify(map));
      } catch {
        /* ignore */
      }
    }, ROUTER_ID);

    await context.route('**/api/vpn/clients', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });
    await context.route('**/api/interface/interfaces', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope([]),
      });
    });
    await context.route('**/api/vpn/servers', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope({
          ovpnServers: [],
          wireguards: [],
          pptp: null,
          l2tp: null,
          sstp: null,
        }),
      });
    });

    await page.goto(`/router/${ROUTER_ID}/wan`);

    await expect(page.getByText('No VPN clients yet.')).toBeVisible();

    await page.goto(`/router/${ROUTER_ID}/vpn`);

    await expect(page.getByText('No VPN servers configured.')).toBeVisible();
  });
  test('creates WireGuard client with trimmed interface private key', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });
    const { dialog, posts } = await openWireguardCreateForm(page, context);

    await dialog.getByLabel('Interface private key', { exact: true }).fill(`  ${WG_KEY}  `);
    await dialog.getByRole('button', { name: 'Add client' }).click();

    await expect.poll(() => posts.length).toBe(1);
    expect(posts[0]).toMatchObject({
      interfacePrivateKey: WG_KEY,
      interfaceLocalAddress: '10.0.0.2/24',
      endpointIP: 'vpn.example.com',
      endpointPort: 51820,
      allowedAddress: '0.0.0.0/0',
      peerPublicKey: wgCreated.peerPublicKey,
      disabled: false,
    });
    await expect(dialog).toBeHidden();
  });

  test('omits interface private key from WireGuard POST when left empty', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });
    const { dialog, posts } = await openWireguardCreateForm(page, context);

    await expect(dialog.getByLabel('Interface private key', { exact: true })).toHaveValue('');
    await dialog.getByRole('button', { name: 'Add client' }).click();

    await expect.poll(() => posts.length).toBe(1);
    expect(posts[0]).not.toHaveProperty('interfacePrivateKey');
    expect(posts[0]).toMatchObject({ interfaceLocalAddress: '10.0.0.2/24' });
    await expect(dialog).toBeHidden();
  });

  test('rejects an invalid interface private key without sending a POST', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'VPN Router', host: '10.0.0.10' });
    const { dialog, posts } = await openWireguardCreateForm(page, context);

    const keyInput = dialog.getByLabel('Interface private key', { exact: true });
    await keyInput.fill('not-a-wireguard-key');
    await keyInput.blur();

    const message = 'Enter a valid WireGuard key (44-character base64).';
    await expect(dialog.getByText(message)).toBeVisible();
    await expect(keyInput).toHaveAttribute('aria-invalid', 'true');
    const submit = dialog.getByRole('button', { name: 'Add client' });
    await expect(submit).toBeDisabled();
    await submit.click({ force: true });
    await expect(dialog).toBeVisible();
    expect(posts).toHaveLength(0);

    await keyInput.fill(WG_KEY);
    await expect(dialog.getByText(message)).toHaveCount(0);
    await expect(submit).toBeEnabled();
  });
});
