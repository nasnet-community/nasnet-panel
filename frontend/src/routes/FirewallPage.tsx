import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useParams } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import { Flame, ShieldOff } from 'lucide-react';
import {
  Badge,
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
  DataTable,
  type DataTableColumn,
  Inline,
  Label,
  Select,
  Skeleton,
  Stack,
} from '@nasnet/ui';
import {
  fetchFirewallRules,
  type DomesticAddressListInfo,
  type FirewallCredentials,
  type FirewallRule,
} from '../api';
import { useSession } from '../state/SessionContext';
import { useRouter } from '../state/RouterStoreContext';
import { useFormat } from '../utils/useFormat';
import { DomesticAddressCard } from './firewall/DomesticAddressCard';
import { DomesticBlockCard } from './firewall/DomesticBlockCard';

const CHAINS = ['input', 'forward', 'output'] as const;

// Chain names come from the router; built-in chains get a translated label and
// user-defined chains keep their own name.
function isBuiltInChain(chain: string): chain is (typeof CHAINS)[number] {
  return (CHAINS as readonly string[]).includes(chain);
}

function chainLabel(t: TFunction<'network'>, chain: string): string {
  return isBuiltInChain(chain) ? t(`firewall.chains.${chain}`) : chain;
}

function actionTone(action: string): 'success' | 'danger' | 'warning' | 'info' {
  const a = action.toLowerCase();
  if (a === 'accept') return 'success';
  if (a === 'drop' || a === 'reject') return 'danger';
  if (a === 'log') return 'warning';
  return 'info';
}

function addrWithPort(address?: string, port?: string): string {
  if (address && port) return `${address}:${port}`;
  return address || port || '';
}

function uniqueValues(list?: string): string[] {
  return list ? [...new Set(list.split(','))] : [];
}

function addressLines(address?: string, port?: string): string[] {
  const addresses = uniqueValues(address);
  const ports = uniqueValues(port);
  if (addresses.length === 1 && ports.length === 1) return [addrWithPort(address, port)];
  if (addresses.length === 0) return ports;
  return [...addresses, ...ports.map((p) => `:${p}`)];
}

export function FirewallPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter(id);
  const { getCredentials } = useSession();
  const { t } = useTranslation('network');
  const format = useFormat();

  const chainOptions = useMemo(
    () => [
      { value: '', label: t('firewall.allChains') },
      ...CHAINS.map((c) => ({ value: c, label: chainLabel(t, c) })),
    ],
    [t],
  );

  const [rules, setRules] = useState<FirewallRule[]>([]);
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);
  const [chain, setChain] = useState<string>('');
  const [domesticInfo, setDomesticInfo] = useState<DomesticAddressListInfo | null>(null);
  // Drop the previous router's summary as soon as the router changes.
  const [domesticRouter, setDomesticRouter] = useState(id);
  if (domesticRouter !== id) {
    setDomesticRouter(id);
    setDomesticInfo(null);
  }
  const inFlightRef = useRef(false);

  const creds = useMemo<FirewallCredentials | null>(() => {
    if (!id) return null;
    const c = getCredentials(id);
    const host = router?.host;
    if (!c || !host) return null;
    return { host, username: c.username, password: c.password };
  }, [id, router?.host, getCredentials]);

  const reload = useCallback(
    async (silent = false) => {
      if (!creds) {
        setLoading(false);
        setError(t('common.missingCredentials'));
        return;
      }
      if (inFlightRef.current) return;
      inFlightRef.current = true;
      if (!silent) {
        setLoading(true);
        setError(null);
      }
      try {
        const data = await fetchFirewallRules(creds);
        setRules(data);
        if (silent) setError(null);
      } catch (err) {
        const message = err instanceof Error ? err.message : t('firewall.loadFailed');
        setError(message);
        if (!silent) setRules([]);
      } finally {
        inFlightRef.current = false;
        setLoading(false);
      }
    },
    [creds, t],
  );

  const visibleRules = useMemo(
    () => (chain ? rules.filter((r) => r.chain === chain) : rules),
    [rules, chain],
  );

  useEffect(() => {
    void reload();
    const interval = window.setInterval(() => {
      void reload(true);
    }, 3000);
    return () => window.clearInterval(interval);
  }, [reload]);

  const columns: DataTableColumn<FirewallRule>[] = [
    {
      key: 'chain',
      header: t('firewall.columns.chain'),
      render: (r) => <Badge tone="info">{chainLabel(t, r.chain)}</Badge>,
    },
    {
      key: 'action',
      header: t('firewall.columns.action'),
      render: (r) => <Badge tone={actionTone(r.action)}>{r.action}</Badge>,
    },
    {
      key: 'protocol',
      header: t('firewall.columns.proto'),
      render: (r) =>
        r.protocol || <span className="text-muted-foreground">{t('firewall.any')}</span>,
    },
    {
      key: 'src',
      header: t('firewall.columns.source'),
      render: (r) => {
        const lines = addressLines(r.srcAddress, r.srcPort);
        return lines.length > 0 ? (
          <span className="flex flex-col whitespace-nowrap font-mono text-xs/normal">
            {lines.map((line) => (
              <span key={line}>{line}</span>
            ))}
          </span>
        ) : (
          <span className="text-muted-foreground">{t('firewall.any')}</span>
        );
      },
      sortValue: (r) => addrWithPort(r.srcAddress, r.srcPort),
    },
    {
      key: 'dst',
      header: t('firewall.columns.destination'),
      render: (r) => {
        const lines = addressLines(r.dstAddress, r.dstPort);
        return lines.length > 0 ? (
          <span className="flex flex-col whitespace-nowrap font-mono text-xs/normal">
            {lines.map((line) => (
              <span key={line}>{line}</span>
            ))}
          </span>
        ) : (
          <span className="text-muted-foreground">{t('firewall.any')}</span>
        );
      },
      sortValue: (r) => addrWithPort(r.dstAddress, r.dstPort),
    },
    {
      key: 'in',
      header: t('firewall.columns.in'),
      render: (r) =>
        r.inInterface ? (
          <span className="font-mono text-xs/normal">{r.inInterface}</span>
        ) : (
          <span className="text-muted-foreground">—</span>
        ),
      sortValue: (r) => r.inInterface,
    },
    {
      key: 'out',
      header: t('firewall.columns.out'),
      render: (r) =>
        r.outInterface ? (
          <span className="font-mono text-xs/normal">{r.outInterface}</span>
        ) : (
          <span className="text-muted-foreground">—</span>
        ),
      sortValue: (r) => r.outInterface,
    },
    {
      key: 'bytes',
      header: t('firewall.columns.bytes'),
      render: (r) =>
        r.bytes ? (
          <span className="font-mono text-xs/normal">{format.sizeLabel(r.bytes)}</span>
        ) : (
          <span className="text-muted-foreground">0</span>
        ),
      sortValue: (r) => Number(r.bytes ?? 0),
    },
    {
      key: 'packets',
      header: t('firewall.columns.packets'),
      render: (r) =>
        r.packets ? (
          <span className="font-mono text-xs/normal">{r.packets}</span>
        ) : (
          <span className="text-muted-foreground">0</span>
        ),
      sortValue: (r) => Number(r.packets ?? 0),
    },
    {
      key: 'comment',
      header: t('firewall.columns.comment'),
      render: (r) => (r.comment ? r.comment : <span className="text-muted-foreground">—</span>),
    },
    {
      key: 'status',
      header: t('firewall.columns.status'),
      sortValue: (r) => !r.disabled,
      render: (r) => (
        <Inline>
          {r.disabled ? (
            <Badge tone="warning">{t('common.disabled')}</Badge>
          ) : (
            <Badge tone="success">{t('common.enabled')}</Badge>
          )}
          {r.log ? <Badge tone="info">{t('firewall.log')}</Badge> : null}
        </Inline>
      ),
    },
  ];

  const skeletonRows = (
    <div data-testid="firewall-skeleton">
      {['a', 'b', 'c', 'd'].map((k) => (
        <div
          key={`skeleton-${k}`}
          className="grid grid-cols-8 gap-3 border-b border-dashed border-border px-2 py-2.5"
        >
          {Array.from({ length: 8 }, (_, i) => (
            <Skeleton key={`${k}-${i}`} height={14} />
          ))}
        </div>
      ))}
    </div>
  );

  return (
    <Stack>
      <div className="grid grid-cols-[minmax(0,1fr)_300px] items-start gap-4 max-[960px]:grid-cols-[minmax(0,1fr)]">
        <DomesticAddressCard key={id} creds={creds} onInfo={setDomesticInfo} />
        <aside>
          <DomesticBlockCard key={id} creds={creds} info={domesticInfo} />
        </aside>
      </div>

      <Card data-testid="firewall-rules">
        <CardHeader className="flex-row items-start justify-between gap-3 max-[768px]:flex-col max-[768px]:items-stretch [&>:first-child]:min-w-0">
          <div>
            <CardTitle>
              <Inline>
                <Flame size={16} aria-hidden /> {t('firewall.title')}
              </Inline>
            </CardTitle>
            <CardDescription>{t('firewall.description')}</CardDescription>
          </div>
          <div className="flex shrink-0 items-end gap-2 max-[768px]:shrink max-[768px]:flex-wrap max-[768px]:items-stretch">
            <Label className="min-w-[160px] max-[768px]:min-w-0 max-[768px]:flex-[1_1_100%]">
              <span className="text-[11px] text-muted-foreground">{t('firewall.chain')}</span>
              <Select
                aria-label={t('firewall.chainFilterAria')}
                value={chain}
                onChange={setChain}
                options={chainOptions}
              />
            </Label>
          </div>
        </CardHeader>

        {error ? (
          <div className="rounded-sm bg-[rgba(239,68,68,0.08)] px-3 py-2 text-sm/normal text-destructive">
            {error}
          </div>
        ) : null}

        {loading ? (
          skeletonRows
        ) : visibleRules.length === 0 ? (
          <div className="flex flex-col items-center gap-2 p-6 text-center text-sm/normal text-muted-foreground">
            <ShieldOff size={22} aria-hidden className="text-muted-foreground opacity-70" />
            <p>
              {chain
                ? t('firewall.emptyInChain', { chain: chainLabel(t, chain) })
                : t('firewall.empty')}
            </p>
          </div>
        ) : (
          <DataTable columns={columns} rows={visibleRules} rowKey={(r) => r.id} />
        )}
      </Card>
    </Stack>
  );
}
