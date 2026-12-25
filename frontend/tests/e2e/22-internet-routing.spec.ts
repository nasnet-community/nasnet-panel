import type { BrowserContext } from '@playwright/test';
import { test, expect } from './fixtures';

const ROUTER_ID = 'rtr_net';

const envelope = <T>(data: T) => JSON.stringify({ status: 200, message: 'OK', data });

async function seedCredentials(context: BrowserContext, routerId: string) {
  await context.addInitScript((id) => {
    try {
      const key = 'nasnet-panel.session-credentials.v1';
      const raw = window.sessionStorage.getItem(key);
      const map = (raw ? JSON.parse(raw) : {}) as Record<
        string,
        { username: string; password: string }
      >;
      map[id] = { username: 'admin', password: 'test' };
      window.sessionStorage.setItem(key, JSON.stringify(map));
    } catch {
      /* ignore */
    }
  }, routerId);
}

const wgMaskIface = {
  id: '*5',
  name: 'wg-client-mask',
  type: 'wg',
  protocol: 'wireguard',
  running: true,
  disabled: false,
  comment: 'wg-mask',
};

const defaultInterfaces = [
  {
    id: '*1',
    name: 'ether1',
    type: 'ether',
    running: true,
    disabled: false,
    comment: 'WAN - Foreign Link',
  },
  {
    id: '*2',
    name: 'ether2',
    type: 'ether',
    running: false,
    disabled: false,
    comment: 'WAN - Foreign Link',
  },
  {
    id: '*3',
    name: 'ether3',
    type: 'ether',
    running: true,
    disabled: false,
    comment: 'WAN - Domestic Link',
  },
  { id: '*4', name: 'bridge1', type: 'bridge', running: true, disabled: false },
  wgMaskIface,
];

interface NetStatusEntry {
  host: string;
  status: string;
  since: string;
  type: 'foreign' | 'vpn' | 'domestic' | '';
}

interface TopologyMockOptions {
  interfaces?: Array<(typeof defaultInterfaces)[number]>;
  gateway?: string | null;
  netStatus?: NetStatusEntry[];
}

const netProbe = (type: NetStatusEntry['type'], status: string): NetStatusEntry => ({
  host: type === 'foreign' ? '1.1.1.1' : type === 'vpn' ? '1.0.0.1' : '217.218.127.127',
  status,
  since: '2026-07-22 10:00:00',
  type,
});

async function mockTopologyApi(context: BrowserContext, opts: TopologyMockOptions = {}) {
  await context.route('**/api/net/status', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: envelope(opts.netStatus ?? []),
    });
  });

  const wanComments = ['WAN - Foreign Link', 'WAN - Domestic Link'];
  const wans = (opts.interfaces ?? defaultInterfaces)
    .filter((i) => i.comment && wanComments.includes(i.comment))
    .map((i) => ({
      wanType: i.comment === 'WAN - Domestic Link' ? 'domestic' : 'foreign',
      interface: i.name,
      interfaceType: 'ether',
      status: i.running ? 'link-ok' : 'no-link',
      enabled: !i.disabled,
      comment: i.comment,
    }));
  await context.route('**/api/interface/wans', async (route) => {
    await route.fulfill({ status: 200, contentType: 'application/json', body: envelope(wans) });
  });

  await context.route('**/api/interface/interfaces', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: envelope(opts.interfaces ?? defaultInterfaces),
    });
  });

  const vpnIfaces = (opts.interfaces ?? defaultInterfaces).filter((i) =>
    i.name.includes('-client-'),
  );
  const clients = vpnIfaces.map((i) => ({
    id: i.id,
    name: i.name,
    type: i.type,
    running: i.running,
    disabled: i.disabled,
    comment: i.comment,
    failoverRole: i.name === opts.gateway ? 'primary' : opts.gateway ? 'backup1' : undefined,
  }));
  await context.route('**/api/vpn/clients', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: envelope(clients),
    });
  });
}

test.describe('Internet routing page', () => {
  test('renders topology with active hops and detached WAN', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'Net Router', host: '10.0.0.10' });
    await seedCredentials(context, ROUTER_ID);
    await mockTopologyApi(context);

    await page.goto(`/router/${ROUTER_ID}/internet`);

    await expect(page.getByRole('heading', { name: /internet routing/i })).toBeVisible();
    await expect(page.getByText('Clients', { exact: true }).first()).toBeVisible();
    await expect(page.getByText('WAN - Foreign Link', { exact: true })).toHaveCount(2);
    await expect(page.getByText('WAN - Domestic Link', { exact: true })).toBeVisible();
    await expect(page.getByText('wg-mask', { exact: true })).toBeVisible();

    const svg = page.getByRole('img', { name: 'Routing topology' });
    await expect(svg).toBeVisible();

    await expect(svg.locator('path#edge-h_rtr_ether1')).toHaveCount(1);
    await expect(svg.locator('path#edge-h_rtr_ether2')).toHaveCount(1);
    await expect(svg.locator('path#edge-h_vpn_wg-client-mask')).toHaveCount(1);

    await expect(page.getByText('Internet', { exact: true }).first()).toBeVisible();
    await expect(svg.locator('path#edge-h_internet_vpn_wg-client-mask')).toHaveCount(1);
    await expect(svg.locator('path#edge-h_internet_wan_ether3')).toHaveCount(1);

    const dots = svg.locator('circle animateMotion');
    expect(await dots.count()).toBeGreaterThan(0);
  });

  test('hangs the VPN off the foreign WAN and never off the domestic one', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'Net Router', host: '10.0.0.10' });
    await seedCredentials(context, ROUTER_ID);
    await mockTopologyApi(context);

    await page.goto(`/router/${ROUTER_ID}/internet`);

    const svg = page.getByRole('img', { name: 'Routing topology' });
    await expect(svg).toBeVisible();

    await expect(svg.locator('path#edge-h_vpn_wg-client-mask')).toHaveAttribute(
      'data-from',
      'wan_ether1',
    );
    await expect(svg.locator('path[data-from="wan_ether3"][data-to^="vpn_"]')).toHaveCount(0);
    await expect(svg.locator('path[data-from="wan_ether3"][data-to="internet"]')).toHaveCount(1);
    await expect(svg.locator('path[data-from="wan_ether1"][data-to="internet"]')).toHaveCount(0);
  });

  test('picks the foreign WAN even when a running domestic WAN is listed first', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'Net Router', host: '10.0.0.10' });
    await seedCredentials(context, ROUTER_ID);
    await mockTopologyApi(context, {
      interfaces: [
        {
          id: '*1',
          name: 'ether1',
          type: 'ether',
          running: true,
          disabled: false,
          comment: 'WAN - Domestic Link',
        },
        {
          id: '*2',
          name: 'ether2',
          type: 'ether',
          running: true,
          disabled: false,
          comment: 'WAN - Foreign Link',
        },
        wgMaskIface,
      ],
    });

    await page.goto(`/router/${ROUTER_ID}/internet`);

    const svg = page.getByRole('img', { name: 'Routing topology' });
    await expect(svg).toBeVisible();

    await expect(svg.locator('path#edge-h_vpn_wg-client-mask')).toHaveAttribute(
      'data-from',
      'wan_ether2',
    );
    await expect(svg.locator('path[data-from="wan_ether1"][data-to^="vpn_"]')).toHaveCount(0);
    await expect(svg.locator('path#edge-h_internet_wan_ether1')).toHaveCount(1);
  });

  test('keeps the VPN on an idle foreign WAN instead of a running domestic one', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'Net Router', host: '10.0.0.10' });
    await seedCredentials(context, ROUTER_ID);
    await mockTopologyApi(context, {
      interfaces: defaultInterfaces.filter((i) => i.name !== 'ether1'),
    });

    await page.goto(`/router/${ROUTER_ID}/internet`);

    const svg = page.getByRole('img', { name: 'Routing topology' });
    await expect(svg).toBeVisible();

    await expect(svg.locator('path#edge-h_vpn_wg-client-mask')).toHaveAttribute(
      'data-from',
      'wan_ether2',
    );
    await expect(svg.locator('path[data-from="wan_ether3"][data-to^="vpn_"]')).toHaveCount(0);
  });

  test('renders column headers for each populated column', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'Net Router', host: '10.0.0.10' });
    await seedCredentials(context, ROUTER_ID);
    await mockTopologyApi(context);

    await page.goto(`/router/${ROUTER_ID}/internet`);

    const svg = page.getByRole('img', { name: 'Routing topology' });
    await expect(svg).toBeVisible();
    await expect(svg.getByText('WAN', { exact: true })).toBeVisible();
    await expect(svg.getByText('VPN', { exact: true })).toBeVisible();
    await expect(svg.getByText('Router', { exact: true }).first()).toBeVisible();
  });

  test('styles active and idle edges differently', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'Net Router', host: '10.0.0.10' });
    await seedCredentials(context, ROUTER_ID);
    await mockTopologyApi(context);

    await page.goto(`/router/${ROUTER_ID}/internet`);

    const svg = page.getByRole('img', { name: 'Routing topology' });
    await expect(svg).toBeVisible();

    await expect(svg.locator('path#edge-h_rtr_ether1')).toHaveAttribute('marker-end', /arr-active/);
    await expect(svg.locator('path#edge-h_rtr_ether2')).toHaveAttribute('marker-end', /arr-idle/);

    const d = await svg.locator('path#edge-h_internet_wan_ether3').getAttribute('d');
    expect(d).toMatch(/^M -?[\d.]+ -?[\d.]+(?: L -?[\d.]+ -?[\d.]+)+$/);
  });

  test('marks only the routed VPN path as active', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'Net Router', host: '10.0.0.10' });
    await seedCredentials(context, ROUTER_ID);
    await mockTopologyApi(context, {
      interfaces: [
        ...defaultInterfaces,
        { ...wgMaskIface, id: '*6', name: 'wg-client-alt', comment: 'wg-alt' },
      ],
      gateway: 'wg-client-mask',
    });

    await page.goto(`/router/${ROUTER_ID}/internet`);

    const svg = page.getByRole('img', { name: 'Routing topology' });
    await expect(svg).toBeVisible();

    await expect(svg.locator('path#edge-h_vpn_wg-client-mask')).toHaveAttribute(
      'marker-end',
      /arr-active/,
    );
    await expect(svg.locator('path#edge-h_vpn_wg-client-alt')).toHaveAttribute(
      'marker-end',
      /arr-idle/,
    );
    await expect(svg.locator('path#edge-h_internet_vpn_wg-client-mask')).toHaveAttribute(
      'marker-end',
      /arr-active/,
    );
    await expect(svg.locator('path#edge-h_internet_vpn_wg-client-alt')).toHaveAttribute(
      'marker-end',
      /arr-idle/,
    );
  });

  test('keeps the domestic WAN path always active', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'Net Router', host: '10.0.0.10' });
    await seedCredentials(context, ROUTER_ID);
    await mockTopologyApi(context, {
      interfaces: defaultInterfaces.map((i) =>
        i.name === 'ether3' ? { ...i, running: false } : i,
      ),
    });

    await page.goto(`/router/${ROUTER_ID}/internet`);

    const svg = page.getByRole('img', { name: 'Routing topology' });
    await expect(svg).toBeVisible();

    await expect(svg.locator('path#edge-h_rtr_ether3')).toHaveAttribute('marker-end', /arr-active/);
    await expect(svg.locator('path#edge-h_internet_wan_ether3')).toHaveAttribute(
      'marker-end',
      /arr-active/,
    );
  });

  test('activating a tunnel from the hop dialog points routes at it and leaves others alone', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'Net Router', host: '10.0.0.10' });
    await seedCredentials(context, ROUTER_ID);
    await mockTopologyApi(context, {
      interfaces: [
        ...defaultInterfaces.filter((i) => i.name !== 'wg-client-mask'),
        { ...wgMaskIface, running: false, disabled: true },
        { ...wgMaskIface, id: '*6', name: 'wg-client-alt', comment: 'wg-alt' },
      ],
      gateway: 'wg-client-alt',
    });

    let targetPutBody: { disabled?: boolean; failoverRole?: string } | null = null;
    await context.route('**/api/vpn/clients/wg-client-mask', async (route) => {
      targetPutBody = route.request().postDataJSON() as typeof targetPutBody;
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope({ ...wgMaskIface, disabled: false }),
      });
    });

    let otherPutSeen = false;
    await context.route('**/api/vpn/clients/wg-client-alt', async (route) => {
      if (route.request().method() === 'PUT') {
        otherPutSeen = true;
      }
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: envelope({ ...wgMaskIface, id: '*6', name: 'wg-client-alt', disabled: true }),
      });
    });

    await page.goto(`/router/${ROUTER_ID}/internet`);

    await page.getByRole('button', { name: 'Configure wg-mask' }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('switch', { name: /enabled/i }).click();
    await dialog.getByRole('radio', { name: /^Primary/ }).check();
    await dialog.getByRole('button', { name: 'Save' }).click();

    await expect.poll(() => targetPutBody?.disabled).toBe(false);
    await expect.poll(() => targetPutBody?.failoverRole).toBe('primary');
    await expect(page.getByText('VPN tunnel updated')).toBeVisible();
    expect(otherPutSeen).toBe(false);
  });

  test('marks no VPN path as active when no gateway route exists', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'Net Router', host: '10.0.0.10' });
    await seedCredentials(context, ROUTER_ID);
    await mockTopologyApi(context, { gateway: null });

    await page.goto(`/router/${ROUTER_ID}/internet`);

    const svg = page.getByRole('img', { name: 'Routing topology' });
    await expect(svg).toBeVisible();

    await expect(svg.locator('path#edge-h_vpn_wg-client-mask')).toHaveAttribute(
      'marker-end',
      /arr-idle/,
    );
    await expect(svg.locator('path#edge-h_internet_vpn_wg-client-mask')).toHaveAttribute(
      'marker-end',
      /arr-idle/,
    );
  });

  test('grays the routed VPN path when the vpn probe is down', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'Net Router', host: '10.0.0.10' });
    await seedCredentials(context, ROUTER_ID);
    await mockTopologyApi(context, {
      gateway: 'wg-client-mask',
      netStatus: [netProbe('vpn', 'down'), netProbe('foreign', 'up'), netProbe('domestic', 'up')],
    });

    await page.goto(`/router/${ROUTER_ID}/internet`);

    const svg = page.getByRole('img', { name: 'Routing topology' });
    await expect(svg).toBeVisible();

    await expect(svg.locator('path#edge-h_vpn_wg-client-mask')).toHaveAttribute(
      'marker-end',
      /arr-idle/,
    );
    await expect(svg.locator('path#edge-h_internet_vpn_wg-client-mask')).toHaveAttribute(
      'marker-end',
      /arr-idle/,
    );
    await expect(svg.locator('path#edge-h_rtr_ether1')).toHaveAttribute('marker-end', /arr-active/);
    await expect(svg.locator('path#edge-h_internet_wan_ether3')).toHaveAttribute(
      'marker-end',
      /arr-active/,
    );
  });

  test('grays the domestic path when the domestic probe is down', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'Net Router', host: '10.0.0.10' });
    await seedCredentials(context, ROUTER_ID);
    await mockTopologyApi(context, {
      gateway: 'wg-client-mask',
      netStatus: [netProbe('domestic', 'down'), netProbe('vpn', 'up')],
    });

    await page.goto(`/router/${ROUTER_ID}/internet`);

    const svg = page.getByRole('img', { name: 'Routing topology' });
    await expect(svg).toBeVisible();

    await expect(svg.locator('path#edge-h_rtr_ether3')).toHaveAttribute('marker-end', /arr-idle/);
    await expect(svg.locator('path#edge-h_internet_wan_ether3')).toHaveAttribute(
      'marker-end',
      /arr-idle/,
    );
    await expect(svg.locator('path#edge-h_vpn_wg-client-mask')).toHaveAttribute(
      'marker-end',
      /arr-active/,
    );
  });

  test('grays the foreign WAN link when the foreign probe is down', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'Net Router', host: '10.0.0.10' });
    await seedCredentials(context, ROUTER_ID);
    await mockTopologyApi(context, {
      gateway: 'wg-client-mask',
      netStatus: [netProbe('foreign', 'down'), netProbe('domestic', 'up')],
    });

    await page.goto(`/router/${ROUTER_ID}/internet`);

    const svg = page.getByRole('img', { name: 'Routing topology' });
    await expect(svg).toBeVisible();

    await expect(svg.locator('path#edge-h_rtr_ether1')).toHaveAttribute('marker-end', /arr-idle/);
    await expect(svg.locator('path#edge-h_rtr_ether3')).toHaveAttribute('marker-end', /arr-active/);
    await expect(svg.locator('path#edge-h_internet_wan_ether3')).toHaveAttribute(
      'marker-end',
      /arr-active/,
    );
  });

  test('topology stays scrollable on mobile viewports', async ({
    page,
    context,
    resetMocks,
    seedRouter,
  }) => {
    await resetMocks();
    await seedRouter({ id: ROUTER_ID, name: 'Net Router', host: '10.0.0.10' });
    await seedCredentials(context, ROUTER_ID);
    await mockTopologyApi(context);

    await page.setViewportSize({ width: 375, height: 812 });
    await page.goto(`/router/${ROUTER_ID}/internet`);

    const svg = page.getByRole('img', { name: 'Routing topology' });
    await expect(svg).toBeVisible();
    const box = await svg.boundingBox();
    expect(box).not.toBeNull();
    expect(box?.width ?? 0).toBeGreaterThan(375);
  });

  test('Internet tab is enabled', async ({ page, resetMocks, seedRouter, mockOverviewBackend }) => {
    await resetMocks();
    await seedRouter({ id: 'rtr_tabs', name: 'Tabs Router', host: '10.0.0.9' });
    await mockOverviewBackend({ id: 'rtr_tabs' });
    await page.goto('/router/rtr_tabs');

    const tab = page.getByRole('tab', { name: /internet/i });
    await expect(tab).toBeVisible();
    await expect(tab).toBeEnabled();
    await tab.click();
    await expect(page).toHaveURL(/\/router\/rtr_tabs\/internet$/);
  });
});
