import { test as base } from '@playwright/test';
import type { DnsChangeResult, DnsFamilyResponse, DnsFamilyStatus } from '../../src/api/dns';
import type { Router } from '../../src/mocks/types';

export interface SeedInput extends Partial<Router> {
  id: string;
}

export interface ScanMockDevice {
  ip: string;
  hostname?: string;
  vendor?: string;
  type?: string;
  ports?: number[];
  services?: string[];
}

export interface OverviewBackendInterface {
  id?: string;
  name: string;
  type?: string;
  running?: boolean;
  disabled?: boolean;
  comment?: string;
  rx?: string;
  tx?: string;
  actualMtu?: number;
}

export interface OverviewBackendIpAddress {
  id?: string;
  address: string;
  interface: string;
  dynamic?: boolean;
  disabled?: boolean;
}

export interface OverviewBackendRouter {
  id?: string;
  model?: string;
  version?: string;
  interfaces?: OverviewBackendInterface[];
  addresses?: OverviewBackendIpAddress[];
}

export interface WifiBackendInterface {
  id?: string;
  name?: string;
  ssid?: string;
  band?: string;
  running?: boolean;
  disabled?: boolean;
}

export interface WifiBackendRouter {
  id?: string;
  ssid?: string;
  passphrase?: string;
  interfaceName?: string;
  interfaces?: WifiBackendInterface[];
}

export interface LogsBackendOptions {
  id?: string;
}

export interface DhcpBackendOptions {
  id?: string;
}

export interface DnsBackendOptions {
  id?: string;
  familyStatus?: number;
  initialFamily?: 'on' | 'partial';
  adBlockStatus?: number;
  flushFails?: boolean;
}

export interface DiagBackendOptions {
  id?: string;
  initialProgress?: number;
  cableTestFails?: boolean;
}

export interface EasyConfigBackendInterface {
  id?: string;
  name: string;
  type?: string;
  running?: boolean;
  disabled?: boolean;
  defaultName?: string;
  /** Virtual WiFi interfaces have no default name on RouterOS. */
  virtual?: boolean;
}

export interface EasyConfigBackendWifiInterface {
  id?: string;
  name?: string;
  band: string;
  ssid?: string;
}

export interface EasyConfigBackendScanNetwork {
  ssid: string;
  security?: string;
  signal?: string;
  channel?: string;
}

export interface EasyConfigBackendOptions {
  id: string;
  interfaces?: EasyConfigBackendInterface[];
  wifiInterfaces?: EasyConfigBackendWifiInterface[];
  scanNetworks?: EasyConfigBackendScanNetwork[];
  // progress returned by successive wizard status polls; the last value repeats
  wizardProgress?: number[];
  // management WiFi credentials returned by finalize; pass null to omit them (no WiFi radio)
  managementWifi?: { ssid: string; password: string } | null;
}

export function routerHostOf(request: {
  headers: () => Record<string, string>;
}): string | undefined {
  const header = request.headers().authorization ?? '';
  const prefix = 'Bearer test-jwt-token.';
  return header.startsWith(prefix) ? header.slice(prefix.length) : undefined;
}

export interface TestFixtures {
  resetMocks: () => Promise<void>;
  seedRouter: (input: SeedInput) => Promise<void>;
  seedCredentials: (routerId: string) => Promise<void>;
  mockBackendScan: (devices?: ScanMockDevice[]) => Promise<void>;
  mockOverviewBackend: (router?: OverviewBackendRouter) => Promise<void>;
  mockWifiBackend: (router?: WifiBackendRouter) => Promise<void>;
  mockLogsBackend: (options?: LogsBackendOptions) => Promise<void>;
  mockDhcpBackend: (options?: DhcpBackendOptions) => Promise<void>;
  mockDnsBackend: (options?: DnsBackendOptions) => Promise<void>;
  mockDiagBackend: (options?: DiagBackendOptions) => Promise<void>;
  mockEasyConfigBackend: (options: EasyConfigBackendOptions) => Promise<void>;
}

export const test = base.extend<TestFixtures>({
  resetMocks: async ({ context }, use) => {
    await context.route('**/api/auth/login', async (route) => {
      const body = route.request().postDataJSON() as { host?: string; username?: string } | null;
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          status: 200,
          message: 'Login successful',
          data: {
            token: `test-jwt-token.${body?.host ?? ''}`,
            tokenType: 'Bearer',
            expiresAt: new Date(Date.now() + 8 * 60 * 60 * 1000).toISOString(),
            host: body?.host ?? '',
            username: body?.username ?? '',
          },
        }),
      });
    });
    // routers default to a completed wizard; gating specs override this route
    await context.route('**/api/config/wizard/status', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          status: 200,
          message: 'OK',
          data: { completed: true, progress: 100 },
        }),
      });
    });
    // endpoints the shell and overview read on every page; an unmocked call reaches the real
    // backend, answers 401 and logs the session out. Specs that test them override these routes.
    for (const endpoint of [
      '**/api/interface/ethernets',
      '**/api/plugin/installed',
      '**/api/net/status',
      '**/api/interface/wans',
      '**/api/vpn/active',
      '**/api/vpn/clients',
      '**/api/wifi/interfaces',
      '**/api/vpn/wireguard/peers/*',
    ]) {
      await context.route(endpoint, async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({ status: 200, message: 'OK', data: [] }),
        });
      });
    }
    // the overview reads the router clock every few seconds; specs that test it override this route
    await context.route('**/api/system/time', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          status: 200,
          message: 'OK',
          data: {
            date: '2026-01-10',
            time: '15:30:00',
            timeZone: 'Asia/Tehran',
            ntpEnabled: true,
            ntpStatus: 'synchronized',
            syncedServer: 'pool.ntp.org',
            systemOffset: '1',
            needSync: false,
          },
        }),
      });
    });
    await context.route('**/api/system/time/sync', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ status: 200, message: 'Time synchronization started' }),
      });
    });
    // reads that pages make on their own; specs that test them override these routes
    const defaults: [string, unknown][] = [
      ['**/api/app/version', { version: 'v1.0.0' }],
      ['**/api/app/update/channel', { channel: 'stable' }],
      ['**/api/app/updates*', []],
      [
        '**/api/system/updates',
        {
          installedVersion: '7.14',
          version: '7.14',
          buildTime: '',
          channel: 'stable',
          updatePolicy: 'none',
          currentTime: '',
          installTime: '',
          scheduledTime: '',
        },
      ],
      [
        '**/api/system/check-for-updates',
        {
          channel: 'stable',
          installedVersion: '7.14',
          latestVersion: '7.14',
          status: 'System is already up to date',
          updateAvailable: false,
        },
      ],
      ['**/api/system/update-status', { phase: 'idle' }],
      [
        '**/api/system/resources',
        {
          uptime: '3d 4h 21m',
          cpuCount: 4,
          cpuLoad: 12,
          cpuFrequency: '1400MHz',
          memoryTotal: '1.00 GB',
          memoryUsed: '256.00 MB',
          memoryFree: '768.00 MB',
          memoryTotalBytes: 1024 ** 3,
          memoryUsedBytes: 256 * 1024 ** 2,
          memoryFreeBytes: 768 * 1024 ** 2,
          hddTotal: '128.00 MB',
          hddFree: '96.00 MB',
          hddTotalBytes: 128 * 1024 ** 2,
          hddFreeBytes: 96 * 1024 ** 2,
          badBlocks: '0',
          version: '7.14',
          architecture: 'arm64',
          boardName: 'hAP ax3',
        },
      ],
      ['**/api/interface/interfaces', []],
      ['**/api/interface/graph/*', { interfaceName: 'ether1', trafficData: [] }],
      ['**/api/net/graph', []],
      ['**/api/dhcp/leases', []],
      ['**/api/dhcp/clients', []],
      ['**/api/vpn/users', []],
    ];
    for (const [endpoint, data] of defaults) {
      await context.route(endpoint, async (route) => {
        if (route.request().method() !== 'GET') return route.fallback();
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({ status: 200, message: 'OK', data }),
        });
      });
    }
    await context.route('**/api/scan/verify', async (route) => {
      const body = route.request().postDataJSON() as { ip?: string } | null;
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          status: 200,
          message: 'OK',
          data: { ip: body?.ip ?? '', isOnline: true, isMikroTik: true },
        }),
      });
    });
    // the top bar polls notifications on every page; specs that test them override this route
    await context.route('**/api/notifications', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ status: 200, message: 'OK', data: [] }),
      });
    });
    await use(async () => {
      await context.addInitScript(() => {
        try {
          if (window.localStorage.getItem('nasnet-panel.test.reset-done') === 'yes') {
            return;
          }
          window.localStorage.removeItem('nasnet-panel.router-store.v1');
          window.sessionStorage.removeItem('nasnet-panel.mock-store.v1');
          window.localStorage.setItem('nasnet-panel.test.reset-done', 'yes');
        } catch {
          /* ignore */
        }
        window.__SEED_EMPTY__ = true;
        window.__PENDING_SEEDS__ = [];
      });
    });
  },
  seedRouter: async ({ context }, use) => {
    await use(async (input) => {
      await context.addInitScript((seed) => {
        window.__PENDING_SEEDS__ = window.__PENDING_SEEDS__ ?? [];
        window.__PENDING_SEEDS__.push(seed);
      }, input);
    });
  },
  seedCredentials: async ({ context }, use) => {
    await use(async (routerId) => {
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
    });
  },
  mockBackendScan: async ({ context }, use) => {
    await use(async (devices = []) => {
      const defaults: Required<ScanMockDevice> = {
        ip: '',
        hostname: undefined as unknown as string,
        vendor: 'MikroTik',
        type: 'router',
        ports: [8728, 8729],
        services: ['api', 'api-ssl'],
      };
      const results = devices.map((d) => ({ ...defaults, ...d }));

      const envelope = <T>(data: T, status = 200) =>
        JSON.stringify({ status, message: 'OK', data });

      await context.route('**/api/scan', async (route) => {
        if (route.request().method() !== 'POST') return route.fallback();
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ task_id: 'test-task', status: 'running' }),
        });
      });
      await context.route('**/api/scan/status**', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({
            taskId: 'test-task',
            subnet: '192.168.1.0/24',
            status: 'completed',
            progress: 100,
            startTime: Date.now(),
            results,
          }),
        });
      });
      await context.route('**/api/scan/verify', async (route) => {
        if (route.request().method() !== 'POST') return route.fallback();
        const body = route.request().postDataJSON() as { ip?: string } | null;
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({
            ip: body?.ip ?? '0.0.0.0',
            hostname: 'test-router',
            isOnline: true,
            isMikroTik: true,
            ports: [8728, 8729],
            services: ['api', 'api-ssl'],
            routerOs: { version: '7.14', boardName: 'RB5009UG+S+IN', confidence: 0.95 },
          }),
        });
      });
      await context.route('**/api/system/info', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({
            model: 'RB5009UG+S+IN',
            version: '7.14',
            cpuLoad: 12,
            uptime: '3d 4h 21m',
          }),
        });
      });
    });
  },
  mockOverviewBackend: async ({ context }, use) => {
    await use(async (router = {}) => {
      const model = router.model ?? 'hAP ax3';
      const version = router.version ?? '7.14';

      if (router.id) {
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
        }, router.id);
      }

      const envelope = <T>(data: T, status = 200) =>
        JSON.stringify({ status, message: 'OK', data });

      const norm = model.toLowerCase().replace(/[^a-z0-9]/g, '');
      const ethCount = norm.includes('rb4011') ? 10 : norm.includes('rb5009') ? 8 : 5;
      const hasSfp = norm.includes('rb4011') || norm.includes('rb5009');
      const defaultInterfaces: OverviewBackendInterface[] = [
        ...Array.from({ length: ethCount }, (_, i) => {
          const n = i + 1;
          const isUp = n !== 5 && n !== 3;
          return {
            id: `*${n}`,
            name: `ether${n}`,
            type: 'ether',
            running: n !== 5,
            disabled: n === 3,
            comment: n === 1 ? 'WAN uplink' : undefined,
            rx: isUp ? '100 MB' : undefined,
            tx: isUp ? '50 MB' : undefined,
            actualMtu: 1500,
          } as OverviewBackendInterface;
        }),
        ...(hasSfp
          ? [
              {
                id: '*20',
                name: 'sfp-sfpplus1',
                type: 'ether',
                running: true,
                disabled: false,
                rx: '1 GB',
                tx: '500 MB',
                actualMtu: 1500,
              } as OverviewBackendInterface,
            ]
          : []),
        { id: '*30', name: 'bridge1', type: 'bridge', running: true, disabled: false },
      ];
      const interfaces = (router.interfaces ?? defaultInterfaces).map((i) => ({
        id: i.id ?? `*${i.name}`,
        name: i.name,
        type: i.type ?? 'ether',
        running: i.running ?? true,
        disabled: i.disabled ?? false,
        comment: i.comment,
        rx: i.rx,
        tx: i.tx,
        actualMtu: i.actualMtu,
      }));
      const addresses = router.addresses ?? [
        { id: '*1', address: '100.64.0.2/24', interface: 'ether1', dynamic: true, disabled: false },
        {
          id: '*2',
          address: '192.168.88.1/24',
          interface: 'bridge1',
          dynamic: false,
          disabled: false,
        },
      ];
      await context.route('**/api/system/info', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({
            model,
            cpuLoad: 12,
            uptime: '3d 4h 21m',
            identity: 'MikroTik',
            architecture: 'arm64',
            boardName: model,
            version,
            buildTime: 'Jan/10/2026 15:30:00',
            license: 'L4',
            updateChannel: 'stable',
          }),
        });
      });

      await context.route('**/api/system/resources', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({
            uptime: '3d 4h 21m',
            cpuCount: 4,
            cpuLoad: 12,
            cpuFrequency: '1400MHz',
            memoryTotal: '1.00 GB',
            memoryUsed: '256.00 MB',
            memoryFree: '768.00 MB',
            memoryTotalBytes: 1024 ** 3,
            memoryUsedBytes: 256 * 1024 ** 2,
            memoryFreeBytes: 768 * 1024 ** 2,
            hddTotal: '128.00 MB',
            hddFree: '96.00 MB',
            hddTotalBytes: 128 * 1024 ** 2,
            hddFreeBytes: 96 * 1024 ** 2,
            badBlocks: '0',
            version,
            architecture: 'arm64',
            boardName: model,
          }),
        });
      });

      await context.route('**/api/dhcp/leases', async (route) => {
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
          body: envelope(interfaces),
        });
      });

      const dhcpClients = addresses.map((a) => ({
        id: a.id ?? `*${a.interface}`,
        interface: a.interface,
        status: 'bound',
        address: a.address,
        usePeerDns: true,
        usePeerNtp: false,
        disabled: a.disabled ?? false,
      }));

      await context.route('**/api/dhcp/clients', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope(dhcpClients),
        });
      });

      const graphStart = Date.now() - 29 * 10_000;
      const trafficData = Array.from({ length: 30 }, (_, i) => ({
        rxBytes: 1_000_000 + i * 1_250_000,
        txBytes: 500_000 + i * 625_000,
        rx: '1.25 MB/s',
        tx: '625.0 kB/s',
        timestamp: new Date(graphStart + i * 10_000).toISOString(),
      }));
      await context.route('**/api/interface/graph/*', async (route) => {
        const url = new URL(route.request().url());
        const interfaceName = decodeURIComponent(url.pathname.split('/').pop() ?? '');
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ interfaceName, trafficData }),
        });
      });

      await context.route('**/api/vpn/clients', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope([]),
        });
      });
    });
  },
  mockWifiBackend: async ({ context }, use) => {
    await use(async (router = {}) => {
      const interfaceName = router.interfaceName ?? 'wifi1';
      const ssid = router.ssid ?? 'Seeded-SSID';
      let passphrase = router.passphrase ?? 'seededpass';

      if (router.id) {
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
        }, router.id);
      }

      const envelope = <T>(data: T, status = 200) =>
        JSON.stringify({ status, message: 'OK', data });

      const ifaces = router.interfaces ?? [
        { id: '*1', name: interfaceName, ssid, band: '5ghz-ac', running: true },
      ];
      const ifacePayload = ifaces.map((i, idx) => ({
        id: i.id ?? `*${idx + 1}`,
        name: i.name ?? `wifi${idx + 1}`,
        interface: i.name ?? `wifi${idx + 1}`,
        ssid: i.ssid ?? ssid,
        frequency: '5180',
        channelWidth: '20/40/80mhz-XXXX',
        macAddress: `AA:BB:CC:DD:EE:0${idx + 1}`,
        disabled: i.disabled ?? false,
        running: i.running ?? true,
        inactive: !(i.running ?? true),
        mode: 'ap',
        band: i.band ?? '',
        securityType: 'wpa2-psk',
        comment: '',
      }));

      await context.route('**/api/wifi/interfaces', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope(ifacePayload),
        });
      });

      await context.route('**/api/wifi/interfaces/*', async (route) => {
        if (route.request().method() === 'PUT') {
          await route.fulfill({
            status: 200,
            contentType: 'application/json',
            body: envelope({ ok: true }),
          });
          return;
        }
        await route.fallback();
      });

      await context.route('**/api/wifi/clients', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope([]),
        });
      });

      await context.route('**/api/wifi/passphrase/*', async (route) => {
        const method = route.request().method();
        if (method === 'PUT') {
          const body = route.request().postDataJSON() as { passphrase?: string } | null;
          if (body?.passphrase) passphrase = body.passphrase;
          await route.fulfill({
            status: 200,
            contentType: 'application/json',
            body: envelope({ ok: true }),
          });
          return;
        }
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ interfaceName, passphrase }),
        });
      });

      await context.route('**/api/wifi/settings/*', async (route) => {
        if (route.request().method() === 'PUT') {
          const body = route.request().postDataJSON() as {
            ssid?: string;
            password?: string;
            securityTypes?: string;
          } | null;
          if (body?.password) passphrase = body.password;
          await route.fulfill({
            status: 200,
            contentType: 'application/json',
            body: envelope({ ok: true }),
          });
          return;
        }
        await route.fallback();
      });
    });
  },
  mockLogsBackend: async ({ context }, use) => {
    await use(async (options = {}) => {
      if (options.id) {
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
        }, options.id);
      }

      const envelope = <T>(data: T, status = 200) =>
        JSON.stringify({ status, message: 'OK', data });

      const entries = [
        {
          id: '0',
          time: 'apr/23 10:00:00',
          topic: 'system,info',
          level: 'info',
          message: 'system started',
        },
        {
          id: '1',
          time: 'apr/23 10:01:00',
          topic: 'pppoe,error',
          level: 'error',
          message: 'pppoe connection failed',
        },
        {
          id: '2',
          time: 'apr/23 10:02:00',
          topic: 'dhcp,warning',
          level: 'warning',
          message: 'lease expired for 192.168.1.50',
        },
      ];

      await context.route('**/api/logs**', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({
            count: entries.length,
            entries,
            availableTopics: ['system', 'info', 'pppoe', 'error', 'dhcp', 'warning'],
            availableLevels: ['debug', 'info', 'warning', 'error', 'critical'],
          }),
        });
      });
    });
  },
  mockEasyConfigBackend: async ({ context }, use) => {
    await use(async (options) => {
      const { id, interfaces, wifiInterfaces, scanNetworks, wizardProgress, managementWifi } =
        options;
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
      }, id);

      const envelope = <T>(data: T, status = 200) =>
        JSON.stringify({ status, message: 'OK', data });

      const ifaces = (
        interfaces ?? [
          { id: '*1', name: 'ether1', type: 'ether', running: true, disabled: false },
          { id: '*2', name: 'ether2', type: 'ether', running: true, disabled: false },
          { id: '*3', name: 'Wifi2.4', type: 'wireless', running: true, disabled: false },
        ]
      ).map((i, idx) => ({
        id: i.id ?? `*${idx + 1}`,
        name: i.name,
        type: i.type ?? 'ether',
        running: i.running ?? true,
        disabled: i.disabled ?? false,
        defaultName: i.virtual ? undefined : (i.defaultName ?? i.name),
      }));

      const wifiIfaces = (
        wifiInterfaces ?? [{ id: '*100', name: 'wifi1', band: '2ghz-ax', ssid: 'TestNet' }]
      ).map((w, idx) => ({
        id: w.id ?? `*${100 + idx}`,
        name: w.name ?? `wifi${idx + 1}`,
        interface: w.name ?? `wifi${idx + 1}`,
        ssid: w.ssid ?? '',
        frequency: '',
        channelWidth: '',
        macAddress: `AA:BB:CC:DD:EE:${(idx + 1).toString().padStart(2, '0')}`,
        disabled: false,
        running: true,
        inactive: false,
        mode: 'ap',
        band: w.band,
        securityType: 'wpa2-psk',
      }));

      const networks = (scanNetworks ?? []).map((n, idx) => ({
        macAddress: `AA:BB:CC:DD:EE:${(idx + 1).toString().padStart(2, '0')}`,
        ssid: n.ssid,
        channel: n.channel ?? '36',
        security: n.security ?? 'wpa2-psk',
        signal: n.signal ?? '-50',
      }));

      await context.route('**/api/interface/interfaces', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope(ifaces),
        });
      });

      await context.route('**/api/wifi/interfaces', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope(wifiIfaces),
        });
      });

      await context.route('**/api/wifi/scan/**', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope(networks),
        });
      });

      const mgmtWifi =
        managementWifi === undefined
          ? { ssid: 'NNC-Rescue-42', password: 'rescue-pass-4242' }
          : managementWifi;
      await context.route('**/api/config/wizard/finalize', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({
            managementWiFiSSID: mgmtWifi?.ssid ?? '',
            managementWiFiPassword: mgmtWifi?.password ?? '',
          }),
        });
      });

      const steps = wizardProgress ?? [100];
      let polls = 0;
      await context.route('**/api/config/wizard/status', async (route) => {
        const progress = steps[Math.min(polls, steps.length - 1)] ?? 100;
        polls += 1;
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ completed: progress >= 100, progress }),
        });
      });
    });
  },
  mockDhcpBackend: async ({ context }, use) => {
    await use(async (options = {}) => {
      if (options.id) {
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
        }, options.id);
      }

      const envelope = <T>(data: T, status = 200) =>
        JSON.stringify({ status, message: 'OK', data });

      const leases = [
        {
          id: '*1',
          address: '192.168.88.101',
          macAddress: 'AA:BB:CC:DD:EE:01',
          hostName: 'laptop-maj',
          serverName: 'default-lan',
          status: 'bound',
          expiresAfter: '9m32s',
          bridgePort: 'ether3',
          dynamic: true,
        },
        {
          id: '*2',
          address: '192.168.88.102',
          macAddress: 'AA:BB:CC:DD:EE:02',
          hostName: 'printer',
          serverName: 'default-lan',
          status: 'bound',
          expiresAfter: '5m10s',
          dynamic: false,
        },
      ];

      const clients = [
        {
          id: '*1',
          interface: 'ether1',
          status: 'bound',
          address: '10.0.0.42',
          gateway: '10.0.0.1',
          primaryDns: '1.1.1.1',
          usePeerDns: true,
          usePeerNtp: false,
          disabled: false,
        },
      ];

      await context.route('**/api/dhcp/leases', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope(leases),
        });
      });
      await context.route('**/api/dhcp/clients', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope(clients),
        });
      });
      await context.route('**/api/dhcp/leases/make-static**', async (route) => {
        if (route.request().method() !== 'POST') return route.fallback();
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ macAddress: 'AA:BB:CC:DD:EE:01', id: '*1', address: '192.168.88.101' }),
        });
      });
      await context.route('**/api/dhcp/leases/*', async (route) => {
        if (route.request().method() !== 'DELETE') return route.fallback();
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ macAddress: 'AA:BB:CC:DD:EE:02', id: '*2', address: '192.168.88.102' }),
        });
      });

      const bridges = [
        { id: '*1', name: 'LANBridgeSplit', disabled: false, comment: 'Split' },
        { id: '*2', name: 'LANBridgeDomestic', disabled: false, comment: 'Domestic' },
        { id: '*3', name: 'LANBridgeForeign', disabled: false, comment: 'Foreign' },
        { id: '*4', name: 'LANBridgeVPN-wg-client', disabled: false, comment: 'VPN-wg-client' },
        { id: '*5', name: 'LANBridgeVPN-L2TP-Client', disabled: true, comment: 'VPN-L2TP-Client' },
      ];

      const bridgePorts = [
        { id: '*1', bridge: 'LANBridgeSplit', interface: 'ether2', disabled: false },
        { id: '*2', bridge: 'LANBridgeDomestic', interface: 'ether4', disabled: false },
      ];

      await context.route('**/api/interface/bridges', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope(bridges),
        });
      });
      await context.route('**/api/interface/bridge/ports', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope(bridgePorts),
        });
      });
      await context.route('**/api/interface/bridge/port', async (route) => {
        if (route.request().method() !== 'PUT') return route.fallback();
        const body = route.request().postDataJSON() as {
          interface?: string;
          bridge?: string;
        } | null;
        const target = bridgePorts.find((row) => row.interface === body?.interface);
        if (target && body?.bridge) target.bridge = body.bridge;
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ interface: body?.interface, bridge: body?.bridge }),
        });
      });
    });
  },
  mockDnsBackend: async ({ context }, use) => {
    await use(async (options = {}) => {
      if (options.id) {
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
        }, options.id);
      }

      const envelope = <T>(data: T, status = 200) =>
        JSON.stringify({ status, message: 'OK', data });

      const providerNames: Record<string, string> = {
        '9.9.9.9': 'Quad9 DNS',
        '149.112.112.112': 'Quad9 DNS',
        '8.8.8.8': 'Google Primary',
        '8.8.4.4': 'Google Secondary',
        '1.1.1.1': 'Cloudflare Primary',
        '1.0.0.1': 'Cloudflare Secondary',
        '217.218.127.127': 'ICT DNS',
        '1.1.1.3': 'Cloudflare Family Primary',
        '1.0.0.3': 'Cloudflare Family Secondary',
        '208.67.222.123': 'OpenDNS FamilyShield Primary',
        '208.67.220.123': 'OpenDNS FamilyShield Secondary',
      };

      const forwarders = [
        { name: 'VPN-Primary', ip: '9.9.9.9' },
        { name: 'VPN-Backup1', ip: '8.8.8.8' },
        { name: 'VPN-Backup2', ip: '8.8.4.4' },
        { name: 'Foreign', ip: '149.112.112.112' },
        { name: 'Domestic', ip: '217.218.127.127' },
      ].map((row) => ({ ...row, description: providerNames[row.ip] ?? '', comment: '' }));

      const familyPlan = [
        { name: 'Foreign', plain: '149.112.112.112', family: '1.1.1.3', key: 'foreign' },
        { name: 'VPN-Primary', plain: '9.9.9.9', family: '1.0.0.3', key: 'vpn' },
        { name: 'VPN-Backup1', plain: '8.8.8.8', family: '208.67.222.123', key: 'backup1' },
        { name: 'VPN-Backup2', plain: '8.8.4.4', family: '208.67.220.123', key: 'backup2' },
      ] as const;

      const setForwarderIp = (name: string, ip: string) => {
        const target = forwarders.find((row) => row.name === name);
        if (!target) return;
        target.ip = ip;
        target.description = providerNames[ip] ?? '';
      };

      if (options.initialFamily) {
        const planned = options.initialFamily === 'partial' ? familyPlan.slice(0, 1) : familyPlan;
        planned.forEach((row) => setForwarderIp(row.name, row.family));
      }

      const changeResult = (oldIp: string, newIp: string): DnsChangeResult => ({
        oldIp,
        newIp,
        servers: [],
        updatedForwarders: [],
        updatedDstAddressRoutes: [],
        updatedGatewayRoutes: [],
        updatedNetwatchProbes: [],
        updatedAddressListItems: [],
        updatedNatRules: [],
        updatedScripts: [],
      });

      await context.route('**/api/dns/list', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope(forwarders),
        });
      });

      await context.route('**/api/dns/static**', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope([]),
        });
      });
      await context.route('**/api/dns/suggest**', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ domestic: [], foreign: [] }),
        });
      });

      await context.route('**/api/dns/change', async (route) => {
        if (route.request().method() !== 'POST') return route.fallback();
        const body = route.request().postDataJSON() as { oldIp?: string; newIp?: string } | null;
        const target = forwarders.find((row) => row.ip === body?.oldIp);
        if (target && body?.newIp) setForwarderIp(target.name, body.newIp);
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope(null),
        });
      });

      const familyStatus = options.familyStatus ?? 200;
      await context.route('**/api/dns/family', async (route) => {
        const method = route.request().method();
        if (method === 'GET') {
          const rows = familyPlan.map((plan) => {
            const ip = forwarders.find((row) => row.name === plan.name)?.ip ?? '';
            return { name: plan.name, ip, familyIp: plan.family, family: ip === plan.family };
          });
          const count = rows.filter((row) => row.family).length;
          await route.fulfill({
            status: 200,
            contentType: 'application/json',
            body: envelope<DnsFamilyStatus>({
              enabled: count === rows.length,
              partial: count > 0 && count < rows.length,
              forwarders: rows,
            }),
          });
          return;
        }
        if (method !== 'PUT') return route.fallback();
        const requested = (route.request().postDataJSON() as { enabled?: boolean } | null)?.enabled;
        if (typeof requested !== 'boolean') {
          await route.fulfill({
            status: 400,
            contentType: 'application/json',
            body: JSON.stringify({
              status: 400,
              message: 'enabled is required',
              error: 'enabled is required',
            }),
          });
          return;
        }
        if (familyStatus !== 200) {
          await route.fulfill({
            status: familyStatus,
            contentType: 'application/json',
            body: JSON.stringify({
              status: familyStatus,
              message: 'VPN-Primary DNS forwarder not found',
              error: 'VPN-Primary DNS forwarder not found',
            }),
          });
          return;
        }
        const results: Record<string, DnsChangeResult> = {};
        familyPlan.forEach((plan) => {
          const current = forwarders.find((row) => row.name === plan.name)?.ip ?? '';
          const next = requested ? plan.family : current === plan.family ? plan.plain : current;
          results[plan.key] = changeResult(current, next);
          setForwarderIp(plan.name, next);
        });
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ ...results, cacheFlushed: true } as unknown as DnsFamilyResponse),
        });
      });

      const adBlockStatus = options.adBlockStatus ?? 200;
      await context.route('**/api/dns/adblock', async (route) => {
        if (route.request().method() !== 'POST') return route.fallback();
        const body = route.request().postDataJSON() as { enabled?: boolean } | null;
        const enabled = body?.enabled ?? false;
        if (adBlockStatus !== 200) {
          await route.fulfill({
            status: adBlockStatus,
            contentType: 'application/json',
            body: JSON.stringify({
              status: adBlockStatus,
              message: `Ad-block is already ${enabled ? 'enabled' : 'disabled'}`,
            }),
          });
          return;
        }
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ enabled }),
        });
      });

      await context.route('**/api/dns/cache', async (route) => {
        if (route.request().method() !== 'DELETE') return route.fallback();
        if (options.flushFails) {
          return route.fulfill({
            status: 500,
            contentType: 'application/json',
            body: JSON.stringify({
              status: 500,
              message: 'Failed to flush DNS cache',
              error: 'Failed to flush DNS cache',
            }),
          });
        }
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({ status: 200, message: 'DNS cache cleared successfully' }),
        });
      });
    });
  },
  mockDiagBackend: async ({ context }, use) => {
    await use(async (options = {}) => {
      if (options.id) {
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
        }, options.id);
      }

      const envelope = <T>(data: T, status = 200) =>
        JSON.stringify({ status, message: 'OK', data });

      let progress = options.initialProgress ?? 0;
      let started = false;

      await context.route('**/api/diag/checks', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope(undefined),
        });
      });

      await context.route('**/api/diag/generate', async (route) => {
        if (route.request().method() !== 'POST') return route.fallback();
        started = true;
        progress = 0;
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope({ message: 'Diagnostic script executed successfully' }),
        });
      });

      await context.route('**/api/diag/status**', async (route) => {
        if (started && progress < 100) progress = Math.min(100, progress + 45);
        const running = progress > 0 && progress < 100;
        const data: Record<string, unknown> = { progress, running };
        if (progress === 100) {
          data.generateTime = '2026-07-08 01:36:16';
          data.fileSize = '74.15 KB';
        }
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope(data),
        });
      });

      await context.route('**/api/diag/download', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'text/plain',
          headers: {
            'Content-Disposition': 'attachment; filename="nasnet-diagnostic-report.txt"',
          },
          body: 'NasNet Panel Diagnostic Report',
        });
      });

      await context.route('**/api/system/backups', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope([]),
        });
      });

      await context.route('**/api/interface/ethernets', async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope([
            { id: '*1', name: 'ether1', running: true, status: 'link-ok' },
            { id: '*2', name: 'ether2', running: false, status: 'no-link' },
          ]),
        });
      });

      await context.route('**/api/interface/ethernet/cable-test/*', async (route) => {
        if (route.request().method() !== 'POST') return route.fallback();
        const name = decodeURIComponent(route.request().url().split('/').pop() ?? '');
        await new Promise((resolve) => setTimeout(resolve, 800));
        if (options.cableTestFails) {
          await route.fulfill({
            status: 500,
            contentType: 'application/json',
            body: JSON.stringify({
              status: 500,
              message: 'Failed to test ethernet cable',
              error: `failed to test cable for interface ${name}`,
            }),
          });
          return;
        }
        const data =
          name === 'ether2'
            ? { name, status: 'no-link', cablePairs: 'open:3,open:3,normal,normal' }
            : { name, status: 'link-ok' };
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: envelope(data),
        });
      });
    });
  },
});

export const expect = test.expect;
