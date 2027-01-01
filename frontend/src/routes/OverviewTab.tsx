import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router-dom';
import {
  Activity,
  Cpu,
  Network as NetworkIcon,
  Pencil,
  Router as RouterIcon,
  Shield,
  Timer,
} from 'lucide-react';
import {
  Badge,
  Button,
  Card,
  CardHeader,
  CardTitle,
  CircularProgress,
  ConfirmDialog,
  Dialog,
  Input,
  SectionGrid,
  SectionHeading,
  Select,
  Skeleton,
  Stack,
  StatusDot,
  TrafficChart,
  useToast,
} from '@nasnet/ui';
import { cn } from '@nasnet-community/ui';
import {
  ApiError,
  fetchDHCPLeases,
  fetchDhcpClients,
  fetchDynamicOverview,
  fetchEthernetInterfaces,
  fetchInterfaceGraph,
  fetchInterfaces,
  fetchSystemOverview,
  fetchVPNClients,
  rebootSystem,
  setSystemIdentity,
  shutdownSystem,
  type DhcpClient,
  type DHCPLeaseResponse,
  type EthernetInterfaceResponse,
  type InterfaceGraphSample,
  type InterfaceResponse,
  type IpAddressResponse,
  type SystemOverview,
  type TrafficSample,
  type VPNActiveClient,
} from '../api';
import { useRouter, useRouterStore } from '../state/RouterStoreContext';
import { useSession } from '../state/SessionContext';
import { useThemeColors } from '../utils/theme-colors';
import { useFormat } from '../utils/useFormat';
import { matchesWanCategory } from './wan/types';
import { ConnectionHistoryCard } from './overview-panel/ConnectionHistoryCard';
import { ProblemsBanner } from './overview-panel/ProblemsBanner';
import { ConnectivityCard } from './overview-panel/ConnectivityCard';
import { RouterClock } from './overview-panel/RouterClock';
import { RouterPortDiagramCard } from './overview-panel/RouterPortDiagramCard';
import { UplinkIpCard } from './overview-panel/UplinkIpCard';
import { resolveModelStrict } from './overview-panel/resolveModel';
import type { IfaceLink } from './overview-panel/types';
import {
  ADDRESS_ROW,
  ADDRESS_ROW_NAME,
  ICON_CIRCLE,
  ICON_CIRCLE_INFO,
  ICON_CIRCLE_SUCCESS,
  NETWORK_CARD,
  NETWORK_CARD_HEADER,
  NETWORK_CARD_TITLE,
  NETWORK_EMPTY,
  ROW_LIST,
  TRAFFIC_CARD,
} from './overview-panel/cardClasses';

const toneForPct = (pct: number): 'success' | 'warning' | 'danger' =>
  pct >= 85 ? 'danger' : pct >= 65 ? 'warning' : 'success';

const statusBadgeTone = (pct: number): 'success' | 'warning' | 'danger' => toneForPct(pct);

const statusBadgeKey = (pct: number) =>
  pct >= 85 ? 'resources.critical' : pct >= 65 ? 'resources.high' : 'resources.normal';

const MINI_BAR_TONE = {
  success: 'after:bg-success',
  warning: 'after:bg-warning',
  danger: 'after:bg-destructive',
} as const;

// A thin usage bar; its fill is an ::after sized by --bar-pct.
const miniBarClass = (tone: 'success' | 'warning' | 'danger'): string =>
  cn(
    "relative h-1.5 w-full overflow-hidden rounded-pill bg-surface-alt after:absolute after:inset-y-0 after:start-0 after:w-(--bar-pct) after:rounded-[inherit] after:content-['']",
    MINI_BAR_TONE[tone],
  );

const miniBarStyle = (pct: number): React.CSSProperties =>
  ({
    ['--bar-pct' as string]: `${Math.max(0, Math.min(100, pct))}%`,
  }) as React.CSSProperties;

const BANNER_CARD = 'flex flex-col gap-4 px-4 py-3';
const BANNER_HEADER = 'flex flex-row flex-wrap items-start justify-between gap-4';
const BANNER_LEFT = 'flex flex-col gap-1';
const BANNER_STATS =
  'inline-flex flex-wrap items-center gap-4 text-sm/normal text-muted-foreground';
const BANNER_HOST =
  'inline-flex items-center gap-1.5 text-sm/normal text-muted-foreground tabular-nums [&_svg]:text-muted-foreground';
const RESOURCE_CARD = 'flex flex-col gap-2 p-4';
const RESOURCE_HEADER = 'flex items-center justify-between';
const RESOURCE_TITLE = 'm-0 text-base/normal font-semibold';
const RESOURCE_BODY = 'grid place-items-center py-2';
const RESOURCE_FOOTER = 'text-center text-sm/normal text-muted-foreground';
const TRAFFIC_COLUMN = 'flex flex-col';
const TRAFFIC_LABEL = 'inline-flex items-center gap-1.5 text-xs/normal text-muted-foreground';
const TRAFFIC_VALUE = 'text-xl/normal font-semibold tabular-nums';
const LEGEND_ITEM = 'inline-flex items-center gap-1.5';
const LEGEND_SWATCH = 'inline-block size-2.5 rounded-[2px]';
const INFO_ROW =
  'grid grid-cols-[1fr_auto] border-b border-dashed border-border py-2.5 text-sm/normal last:border-b-0';
const INFO_KEY = 'text-muted-foreground';
const INFO_VAL = 'text-end font-medium text-foreground';
const VPN_DOT = 'flex-none animate-vpn-dot-pulse motion-reduce:animate-none';
const ROW_ADDRESS =
  'flex-[0_0_100%] ps-4 text-sm/normal text-muted-foreground [overflow-wrap:anywhere]';

function vpnDotStatus(client: VPNActiveClient): 'online' | 'offline' | 'unknown' {
  if (client.disabled) return 'unknown';
  return client.running ? 'online' : 'offline';
}

const OVERVIEW_REFRESH_MS = 3000;
const GRAPH_REFRESH_MS = 10_000;
const DEFAULT_TRAFFIC_INTERFACE = 'ether1';

// The fallback messages are translated at render so they follow a language change.
type GraphError = { key: 'traffic.noData' | 'traffic.loadFailed' } | { message: string };

const toTrafficSamples = (data: InterfaceGraphSample[]): TrafficSample[] => {
  const samples: TrafficSample[] = [];
  for (let i = 1; i < data.length; i += 1) {
    const prev = data[i - 1];
    const curr = data[i];
    const t = new Date(curr.timestamp).getTime();
    const dtSec = (t - new Date(prev.timestamp).getTime()) / 1000;
    if (dtSec <= 0) continue;
    samples.push({
      t,
      rxKbps: Math.max(0, ((curr.rxBytes - prev.rxBytes) * 8) / dtSec / 1000),
      txKbps: Math.max(0, ((curr.txBytes - prev.txBytes) * 8) / dtSec / 1000),
    });
  }
  return samples;
};

export function OverviewTab() {
  const { t } = useTranslation('overview');
  const fmt = useFormat();
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const router = useRouter(id);
  const { getCredentials } = useSession();
  const [overview, setOverview] = useState<SystemOverview | null>(null);
  const [traffic, setTraffic] = useState<TrafficSample[]>([]);
  const [vpnClients, setVpnClients] = useState<VPNActiveClient[]>([]);
  const [dhcpLeaseList, setDhcpLeaseList] = useState<DHCPLeaseResponse[]>([]);
  const [interfaces, setInterfaces] = useState<InterfaceResponse[]>([]);
  const [ethernetRates, setEthernetRates] = useState<Record<string, IfaceLink>>({});
  const [dhcpClients, setDhcpClients] = useState<DhcpClient[]>([]);
  const [selectedIface, setSelectedIface] = useState<string>(DEFAULT_TRAFFIC_INTERFACE);
  const ifaceDefaultApplied = useRef(false);
  const [graphLoading, setGraphLoading] = useState(false);
  const [graphError, setGraphError] = useState<GraphError | null>(null);
  const [powerAction, setPowerAction] = useState<'reboot' | 'shutdown' | null>(null);
  const [renameOpen, setRenameOpen] = useState(false);
  const [renameInput, setRenameInput] = useState('');
  const [renaming, setRenaming] = useState(false);
  const colors = useThemeColors();
  const formatMbps = useCallback(
    (kbps: number) =>
      t('traffic.mbps', {
        value: fmt.number(kbps / 1000, {
          minimumFractionDigits: 2,
          maximumFractionDigits: 2,
          useGrouping: false,
        }),
      }),
    [t, fmt],
  );
  const toast = useToast();
  const { upsertRouter } = useRouterStore();

  const netCreds = useMemo(() => {
    const host = router?.host;
    if (!id || !host) return null;
    const creds = getCredentials(id);
    return creds ? { host, ...creds } : null;
  }, [id, router?.host, getCredentials]);

  const openRename = () => {
    setRenameInput(router?.name ?? '');
    setRenameOpen(true);
  };

  const saveRename = async () => {
    if (!id || !router) return;
    const newName = renameInput.trim();
    if (!newName || newName === router.name) {
      setRenameOpen(false);
      return;
    }
    const creds = getCredentials(id);
    if (!creds) return;
    setRenaming(true);
    try {
      await setSystemIdentity({ host: router.host, ...creds }, newName);
      upsertRouter({ ...router, name: newName, hostname: newName });
      toast.notify({ title: t('rename.success'), tone: 'success' });
      setRenameOpen(false);
    } catch (err) {
      toast.notify({
        title: t('rename.failed'),
        description: err instanceof Error ? err.message : undefined,
        tone: 'danger',
      });
    } finally {
      setRenaming(false);
    }
  };

  const runPowerAction = async (action: 'reboot' | 'shutdown') => {
    setPowerAction(null);
    if (!id) return;
    const creds = getCredentials(id);
    const host = router?.host;
    if (!creds || !host) return;
    try {
      if (action === 'reboot') {
        await rebootSystem({ host, ...creds });
        toast.notify({ title: t('power.rebootInitiated'), tone: 'warning' });
      } else {
        await shutdownSystem({ host, ...creds });
        toast.notify({ title: t('power.shutdownInitiated'), tone: 'warning' });
      }
      navigate('/');
    } catch (err) {
      toast.notify({
        title: t(action === 'reboot' ? 'power.rebootFailed' : 'power.shutdownFailed'),
        description: err instanceof Error ? err.message : undefined,
        tone: 'danger',
      });
    }
  };

  useEffect(() => {
    if (!id) return;
    const creds = getCredentials(id);
    const host = router?.host;
    if (!creds || !host) return;
    let cancelled = false;

    const loadInitial = async () => {
      try {
        const [ov, list, clients, ethernets] = await Promise.all([
          fetchSystemOverview(id, { host, ...creds }),
          fetchInterfaces({ host, ...creds }).catch(() => [] as InterfaceResponse[]),
          fetchDhcpClients({ host, ...creds }).catch(() => [] as DhcpClient[]),
          fetchEthernetInterfaces({ host, ...creds }).catch(
            () => [] as EthernetInterfaceResponse[],
          ),
        ]);
        if (cancelled) return;
        setOverview(ov);
        setInterfaces(list);
        setDhcpClients(clients);
        setEthernetRates(
          Object.fromEntries(
            ethernets.flatMap((e) =>
              e.name && e.rate
                ? [[e.name.toLowerCase(), { rate: e.rate, fullDuplex: e.fullDuplex }] as const]
                : [],
            ),
          ),
        );
        if (list.length > 0) {
          setSelectedIface((prev) => {
            if (!ifaceDefaultApplied.current) {
              ifaceDefaultApplied.current = true;
              const foreign = list.find((i) => matchesWanCategory(i.comment, 'foreign'));
              if (foreign) return foreign.name;
            }
            if (list.some((i) => i.name === prev)) return prev;
            const preferred = list.find((i) => i.running && i.type === 'ether') ?? list[0];
            return preferred.name;
          });
        }
      } catch {
        // keep loading state visible; errors surface via network tab
      }
    };

    const pollDynamic = async () => {
      try {
        const [dynamic, vpnList, leases] = await Promise.all([
          fetchDynamicOverview({ host, ...creds }),
          fetchVPNClients({ host, ...creds }).catch(() => [] as VPNActiveClient[]),
          fetchDHCPLeases({ host, ...creds }).catch(() => [] as DHCPLeaseResponse[]),
        ]);
        if (cancelled) return;
        setOverview((prev) => (prev ? { ...prev, ...dynamic } : prev));
        setDhcpLeaseList(leases.filter((l) => l.status === 'bound'));
        setVpnClients(vpnList);
      } catch {
        // keep previous values on transient failures
      }
    };

    void loadInitial().then(() => {
      if (cancelled) return;
      void pollDynamic();
    });
    const interval = window.setInterval(() => {
      void pollDynamic();
    }, OVERVIEW_REFRESH_MS);
    return () => {
      cancelled = true;
      window.clearInterval(interval);
    };
  }, [id, router?.host, getCredentials]);

  useEffect(() => {
    setTraffic([]);
    setGraphError(null);
    if (!id || !selectedIface) return;
    const creds = getCredentials(id);
    const host = router?.host;
    if (!creds || !host) return;
    let cancelled = false;
    let timer: number | undefined;
    setGraphLoading(true);

    const poll = async () => {
      try {
        const res = await fetchInterfaceGraph({ host, ...creds }, selectedIface);
        if (cancelled) return;
        setTraffic(toTrafficSamples(res.trafficData ?? []));
        setGraphError(null);
      } catch (err) {
        if (cancelled) return;
        if (err instanceof ApiError && err.status === 404) {
          setGraphError({ key: 'traffic.noData' });
        } else {
          setGraphError(
            err instanceof Error ? { message: err.message } : { key: 'traffic.loadFailed' },
          );
        }
      } finally {
        if (!cancelled) {
          setGraphLoading(false);
          timer = window.setTimeout(() => {
            void poll();
          }, GRAPH_REFRESH_MS);
        }
      }
    };

    void poll();
    return () => {
      cancelled = true;
      if (timer !== undefined) window.clearTimeout(timer);
    };
  }, [id, router?.host, getCredentials, selectedIface]);

  const ipAddresses = useMemo<IpAddressResponse[]>(
    () =>
      dhcpClients
        .filter((c) => c.address)
        .map((c) => ({
          id: c.id,
          address: c.address,
          interface: c.interface,
          dynamic: true,
          disabled: c.disabled,
        })),
    [dhcpClients],
  );

  const memoryPct = useMemo(() => {
    if (!overview || !overview.memoryTotalBytes) return 0;
    return Math.round((overview.memoryUsedBytes / overview.memoryTotalBytes) * 100);
  }, [overview]);

  const diskPct = useMemo(() => {
    if (!overview || !overview.hddTotalBytes) return 0;
    return Math.round((overview.hddUsedBytes / overview.hddTotalBytes) * 100);
  }, [overview]);

  const latest = traffic[traffic.length - 1];
  const downloadKbps = latest?.rxKbps ?? 0;
  const uploadKbps = latest?.txKbps ?? 0;
  const windowSec =
    traffic.length > 1 ? Math.round((traffic[traffic.length - 1].t - traffic[0].t) / 1000) : 0;
  const windowLabel =
    windowSec >= 60
      ? t('traffic.windowMinutes', { value: fmt.number(Math.round(windowSec / 60)) })
      : windowSec > 0
        ? t('traffic.windowSeconds', { value: fmt.number(windowSec) })
        : '';
  const graphErrorText = graphError
    ? 'message' in graphError
      ? graphError.message
      : t(graphError.key)
    : null;

  if (!id || !overview) {
    return <OverviewSkeleton />;
  }

  return (
    <Stack>
      <ProblemsBanner routerId={id} />
      <Card className={BANNER_CARD}>
        <div className={BANNER_HEADER}>
          <div className={BANNER_LEFT}>
            <h1 className="m-0 inline-flex items-center gap-2.5 text-[22px] font-bold tracking-[-0.01em]">
              <RouterIcon size={18} aria-hidden />
              {router?.name ?? t('banner.routerFallback')}
              <Button
                variant="secondary"
                size="sm"
                onClick={openRename}
                aria-label={t('banner.renameAria')}
                data-testid="rename-router"
              >
                <Pencil size={14} aria-hidden />
              </Button>
            </h1>
            <span className={BANNER_HOST} data-testid="banner-model">
              <Cpu size={14} aria-hidden /> {resolveModelStrict(overview.model).displayName}
            </span>
            <span className={BANNER_HOST}>
              <NetworkIcon size={14} aria-hidden /> {router?.host}
            </span>
            <span className="inline-flex items-center gap-1.5 [&_svg]:text-muted-foreground">
              <Timer size={14} aria-hidden />{' '}
              <span className="font-semibold text-foreground" data-testid="overview-uptime">
                {overview.uptime}
              </span>{' '}
              <span>{t('banner.uptime')}</span>
            </span>
            {netCreds ? <RouterClock key={id} creds={netCreds} /> : null}
          </div>
          <div className="flex min-w-0 max-w-full flex-col items-end gap-2">
            <RouterPortDiagramCard
              model={overview.model}
              interfaces={interfaces}
              ifaceRates={ethernetRates}
              onPower={setPowerAction}
            />
          </div>
        </div>
      </Card>

      <Card className={TRAFFIC_CARD}>
        <div className={NETWORK_CARD_HEADER}>
          <div className={NETWORK_CARD_TITLE}>
            <div className={ICON_CIRCLE} aria-hidden>
              <Activity size={16} />
            </div>
            {t('traffic.title')}
          </div>
          {interfaces.length > 0 ? (
            <Select
              className="w-[min(220px,100%)] min-w-0 flex-[0_1_auto] [&_button]:px-2.5 [&_button]:py-1 [&_button]:text-sm"
              aria-label={t('traffic.selectIfaceAria')}
              value={selectedIface}
              onChange={setSelectedIface}
              options={interfaces.map((i) => ({
                value: i.name,
                label: i.name,
              }))}
            />
          ) : null}
        </div>
        <div className="flex gap-6">
          <div className={TRAFFIC_COLUMN}>
            <span className={TRAFFIC_LABEL}>
              <span style={{ color: colors.success }}>↓</span> {t('traffic.download')}
            </span>
            <span className={TRAFFIC_VALUE} dir="auto">
              {formatMbps(downloadKbps)}
            </span>
          </div>
          <div className={TRAFFIC_COLUMN}>
            <span className={TRAFFIC_LABEL}>
              <span style={{ color: colors.warning }}>↑</span> {t('traffic.upload')}
            </span>
            <span className={TRAFFIC_VALUE} dir="auto">
              {formatMbps(uploadKbps)}
            </span>
          </div>
        </div>
        <div className="relative h-[200px] [direction:ltr]">
          {traffic.length > 0 ? (
            <TrafficChart data={traffic} colors={colors} formatValue={formatMbps} />
          ) : (
            <div className={NETWORK_EMPTY}>
              <span>
                {graphLoading ? t('traffic.loading') : (graphErrorText ?? t('traffic.noData'))}
              </span>
            </div>
          )}
        </div>
        <div className="flex justify-between text-xs/normal text-muted-foreground tabular-nums [direction:ltr]">
          {/* The axis is pinned left to right; each label keeps its own text direction. */}
          <span dir="auto">{windowLabel}</span>
          <span dir="auto">{t('traffic.now')}</span>
        </div>
        <div className="inline-flex justify-center gap-[18px] text-xs/normal text-muted-foreground">
          <span className={LEGEND_ITEM}>
            <span className={LEGEND_SWATCH} style={{ background: colors.success }} />
            {t('traffic.download')}
          </span>
          <span className={LEGEND_ITEM}>
            <span className={LEGEND_SWATCH} style={{ background: colors.warning }} />
            {t('traffic.upload')}
          </span>
        </div>
      </Card>

      {netCreds ? <ConnectionHistoryCard key={id} creds={netCreds} /> : null}

      <div>
        <SectionHeading>{t('resources.heading')}</SectionHeading>
        <SectionGrid>
          <Card className={RESOURCE_CARD}>
            <div className={RESOURCE_HEADER}>
              <h4 className={RESOURCE_TITLE}>{t('resources.cpu')}</h4>
              <Badge tone={statusBadgeTone(overview.cpuLoad)}>
                {t(statusBadgeKey(overview.cpuLoad))}
              </Badge>
            </div>
            <div className={RESOURCE_BODY}>
              <CircularProgress
                value={overview.cpuLoad}
                size={96}
                strokeWidth={8}
                tone={toneForPct(overview.cpuLoad)}
                ariaLabel={t('resources.cpuAria', {
                  value: fmt.percent(overview.cpuLoad / 100, 2),
                })}
              />
            </div>
            <div
              className={miniBarClass(toneForPct(overview.cpuLoad))}
              style={miniBarStyle(overview.cpuLoad)}
            />
            <div className={RESOURCE_FOOTER} data-testid="overview-cpu">
              {t('resources.cores', {
                count: overview.cpuCount,
                value: fmt.number(overview.cpuCount),
              })}
            </div>
          </Card>

          <Card className={RESOURCE_CARD}>
            <div className={RESOURCE_HEADER}>
              <h4 className={RESOURCE_TITLE}>{t('resources.memory')}</h4>
              <Badge tone={statusBadgeTone(memoryPct)}>{t(statusBadgeKey(memoryPct))}</Badge>
            </div>
            <div className={RESOURCE_BODY}>
              <CircularProgress
                value={memoryPct}
                size={96}
                strokeWidth={8}
                tone={toneForPct(memoryPct)}
                ariaLabel={t('resources.memoryAria', { value: fmt.percent(memoryPct / 100) })}
              />
            </div>
            <div className={miniBarClass(toneForPct(memoryPct))} style={miniBarStyle(memoryPct)} />
            <div className={RESOURCE_FOOTER}>
              {fmt.sizeLabel(overview.memoryUsedLabel)} / {fmt.sizeLabel(overview.memoryTotalLabel)}
            </div>
          </Card>

          <Card className={RESOURCE_CARD}>
            <div className={RESOURCE_HEADER}>
              <h4 className={RESOURCE_TITLE}>{t('resources.disk')}</h4>
              <Badge tone={statusBadgeTone(diskPct)}>{t(statusBadgeKey(diskPct))}</Badge>
            </div>
            <div className={RESOURCE_BODY}>
              <CircularProgress
                value={diskPct}
                size={96}
                strokeWidth={8}
                tone={toneForPct(diskPct)}
                ariaLabel={t('resources.diskAria', { value: fmt.percent(diskPct / 100) })}
              />
            </div>
            <div className={miniBarClass(toneForPct(diskPct))} style={miniBarStyle(diskPct)} />
            <div className={RESOURCE_FOOTER}>
              {fmt.sizeLabel(overview.hddUsedLabel)} / {fmt.sizeLabel(overview.hddTotalLabel)}
            </div>
          </Card>
        </SectionGrid>
      </div>

      <div>
        <SectionHeading>{t('network.heading')}</SectionHeading>
        <SectionGrid>
          <Card className={NETWORK_CARD}>
            <div className={NETWORK_CARD_HEADER}>
              <div className={NETWORK_CARD_TITLE}>
                <div className={ICON_CIRCLE_INFO} aria-hidden>
                  <NetworkIcon size={16} />
                </div>
                {t('network.dhcpTitle')}
              </div>
              <Button variant="secondary" size="sm" onClick={() => navigate(`/router/${id}/lan`)}>
                {t('network.view')}
              </Button>
            </div>
            {dhcpLeaseList.length === 0 ? (
              <div className={NETWORK_EMPTY}>
                <div className={ICON_CIRCLE_INFO} aria-hidden>
                  <NetworkIcon size={16} />
                </div>
                <span>{t('network.noLeases')}</span>
              </div>
            ) : (
              <div className={ROW_LIST}>
                {dhcpLeaseList.map((l) => (
                  <div key={l.id} className={ADDRESS_ROW}>
                    <StatusDot $status="online" className={VPN_DOT} aria-hidden />
                    <span className={ADDRESS_ROW_NAME} title={l.hostName || l.macAddress}>
                      {l.hostName || l.macAddress}
                    </span>
                    <Badge tone="neutral">
                      {l.dynamic ? t('network.dynamic') : t('network.static')}
                    </Badge>
                    <span className={ROW_ADDRESS} title={l.address}>
                      {l.address}
                    </span>
                  </div>
                ))}
              </div>
            )}
          </Card>

          <UplinkIpCard interfaces={interfaces} addresses={ipAddresses} />

          <ConnectivityCard creds={netCreds} />

          <Card className={NETWORK_CARD}>
            <div className={NETWORK_CARD_HEADER}>
              <div className={NETWORK_CARD_TITLE}>
                <div className={ICON_CIRCLE_SUCCESS} aria-hidden>
                  <Shield size={16} />
                </div>
                {t('network.vpnTitle')}
              </div>
              <Button variant="secondary" size="sm" onClick={() => navigate(`/router/${id}/wan`)}>
                {t('network.view')}
              </Button>
            </div>
            {vpnClients.length === 0 ? (
              <div className={NETWORK_EMPTY}>
                <div className={ICON_CIRCLE_SUCCESS} aria-hidden>
                  <Shield size={16} />
                </div>
                <span>{t('network.noVpnClients')}</span>
              </div>
            ) : (
              <div className={ROW_LIST}>
                {vpnClients.map((c) => (
                  <div key={`${c.protocol}-${c.id}`} className={ADDRESS_ROW}>
                    <StatusDot
                      $status={vpnDotStatus(c)}
                      className={vpnDotStatus(c) === 'online' ? VPN_DOT : 'flex-none'}
                      data-status={vpnDotStatus(c)}
                      aria-hidden
                    />
                    <span className="sr-only">{t(`network.vpnStatus.${vpnDotStatus(c)}`)}</span>
                    <span className={ADDRESS_ROW_NAME} title={c.name}>
                      {c.name}
                    </span>
                    <Badge tone="neutral">{c.protocol}</Badge>
                    {c.address ? (
                      <span className={ROW_ADDRESS} title={c.address}>
                        {c.address}
                      </span>
                    ) : null}
                  </div>
                ))}
              </div>
            )}
          </Card>
        </SectionGrid>
      </div>

      <div>
        <SectionHeading>{t('system.heading')}</SectionHeading>
        <SectionGrid>
          <Card>
            <CardHeader>
              <CardTitle>{t('system.infoTitle')}</CardTitle>
            </CardHeader>
            <div className={INFO_ROW}>
              <span className={INFO_KEY}>{t('system.hostname')}</span>
              <span className={INFO_VAL} data-testid="overview-hostname">
                {router?.hostname ?? '—'}
              </span>
            </div>
            <div className={INFO_ROW}>
              <span className={INFO_KEY}>{t('system.model')}</span>
              <span className={INFO_VAL} data-testid="overview-model">
                {overview.model}
              </span>
            </div>
            <div className={INFO_ROW}>
              <span className={INFO_KEY}>RouterOS</span>
              <span className={INFO_VAL}>{overview.version}</span>
            </div>
            <div className={INFO_ROW}>
              <span className={INFO_KEY}>{t('system.buildTime')}</span>
              <span className={INFO_VAL} data-testid="overview-build-time">
                {overview.buildTime || '—'}
              </span>
            </div>
            <div className={INFO_ROW}>
              <span className={INFO_KEY}>{t('system.architecture')}</span>
              <span className={INFO_VAL}>arm64</span>
            </div>
          </Card>
          <Card>
            <CardHeader>
              <CardTitle>{t('system.hardwareTitle')}</CardTitle>
            </CardHeader>
            <div className={INFO_ROW}>
              <span className={INFO_KEY}>{t('system.identity')}</span>
              <span className={INFO_VAL}>{overview.identity || '—'}</span>
            </div>
            <div className={INFO_ROW}>
              <span className={INFO_KEY}>{t('system.board')}</span>
              <span className={INFO_VAL}>{overview.model}</span>
            </div>
            <div className={INFO_ROW}>
              <span className={INFO_KEY}>{t('system.updateChannel')}</span>
              <span className={INFO_VAL}>{overview.updateChannel || '—'}</span>
            </div>
            <div className={INFO_ROW}>
              <span className={INFO_KEY}>{t('system.license')}</span>
              <span className={INFO_VAL}>{overview.license || '—'}</span>
            </div>
            <div className={INFO_ROW}>
              <span className={INFO_KEY}>{t('system.serial')}</span>
              <span className={INFO_VAL}>{overview.serial || '—'}</span>
            </div>
          </Card>
        </SectionGrid>
      </div>

      <Dialog
        open={renameOpen}
        onClose={() => {
          if (!renaming) setRenameOpen(false);
        }}
        title={t('rename.title')}
        description={t('rename.description')}
        size="sm"
        footer={
          <>
            <Button variant="secondary" onClick={() => setRenameOpen(false)} disabled={renaming}>
              {t('rename.cancel')}
            </Button>
            <Button
              onClick={() => {
                void saveRename();
              }}
              disabled={renaming || !renameInput.trim()}
            >
              {t('rename.save')}
            </Button>
          </>
        }
      >
        <Input
          value={renameInput}
          onChange={(e) => setRenameInput(e.target.value)}
          placeholder={t('rename.placeholder')}
          autoFocus
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !renaming) {
              e.preventDefault();
              void saveRename();
            }
          }}
        />
      </Dialog>

      <ConfirmDialog
        open={powerAction !== null}
        title={powerAction === 'shutdown' ? t('power.shutdownTitle') : t('power.rebootTitle')}
        description={
          powerAction === 'shutdown' ? t('power.shutdownDescription') : t('power.rebootDescription')
        }
        destructive
        confirmLabel={powerAction === 'shutdown' ? t('power.shutdown') : t('power.reboot')}
        onConfirm={() => {
          if (powerAction) {
            void runPowerAction(powerAction);
          }
        }}
        onCancel={() => setPowerAction(null)}
      />
    </Stack>
  );
}

function OverviewSkeleton() {
  const { t } = useTranslation('overview');
  return (
    <Stack aria-busy="true" aria-label={t('skeleton.loadingAria')}>
      <Card className={BANNER_CARD}>
        <div className={BANNER_HEADER}>
          <div className={BANNER_LEFT}>
            <Skeleton width={180} height={22} />
            <Skeleton width={120} height={14} style={{ marginTop: 8 }} />
          </div>
          <div className={BANNER_STATS}>
            <Skeleton width={80} height={14} />
            <Skeleton width={80} height={14} />
            <Skeleton width={80} height={14} />
          </div>
        </div>
        <Skeleton width="100%" height={64} style={{ marginTop: 12 }} />
      </Card>

      <Card className={NETWORK_CARD}>
        <div className={NETWORK_CARD_HEADER}>
          <Skeleton width={160} height={16} />
        </div>
        <Skeleton width="70%" height={14} style={{ marginTop: 12 }} />
      </Card>

      <div>
        <SectionHeading>{t('resources.heading')}</SectionHeading>
        <SectionGrid>
          {[0, 1, 2].map((i) => (
            <Card key={i} className={RESOURCE_CARD}>
              <div className={RESOURCE_HEADER}>
                <Skeleton width={60} height={16} />
                <Skeleton width={56} height={18} radius={999} />
              </div>
              <div className={RESOURCE_BODY}>
                <Skeleton width={96} height={96} radius="50%" />
              </div>
              <Skeleton width="100%" height={4} />
              <div className={RESOURCE_FOOTER}>
                <Skeleton width={100} height={12} />
              </div>
            </Card>
          ))}
        </SectionGrid>
      </div>

      <div>
        <SectionHeading>{t('network.heading')}</SectionHeading>
        <SectionGrid>
          <Card className={NETWORK_CARD}>
            <div className={NETWORK_CARD_HEADER}>
              <Skeleton width={160} height={16} />
              <Skeleton width={48} height={18} radius={999} />
            </div>
            <Skeleton width="60%" height={14} style={{ marginTop: 12 }} />
          </Card>
          <Card className={TRAFFIC_CARD}>
            <div className={NETWORK_CARD_HEADER}>
              <Skeleton width={160} height={16} />
              <Skeleton width={140} height={28} />
            </div>
            <Skeleton width="100%" height={140} style={{ marginTop: 12 }} />
          </Card>
          <Card className={NETWORK_CARD}>
            <div className={NETWORK_CARD_HEADER}>
              <Skeleton width={120} height={16} />
              <Skeleton width={48} height={18} radius={999} />
            </div>
            <Skeleton width="50%" height={14} style={{ marginTop: 12 }} />
          </Card>
        </SectionGrid>
      </div>

      <div>
        <SectionHeading>{t('system.heading')}</SectionHeading>
        <SectionGrid>
          {[0, 1].map((i) => (
            <Card key={i}>
              <CardHeader>
                <Skeleton width={160} height={18} />
              </CardHeader>
              {[0, 1, 2, 3].map((row) => (
                <div key={row} className={INFO_ROW}>
                  <Skeleton width={90} height={14} />
                  <Skeleton width={120} height={14} />
                </div>
              ))}
            </Card>
          ))}
        </SectionGrid>
      </div>
    </Stack>
  );
}
