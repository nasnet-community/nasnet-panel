import { useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { LockOpen, Settings, ShieldAlert } from 'lucide-react';
import {
  Badge,
  Button,
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
  DataTable,
  type DataTableColumn,
  Inline,
  parseRouterOSDuration,
  Tooltip,
  useToast,
} from '@nasnet/ui';
import {
  fetchPortScan,
  isAbortError,
  unblockPortScanAddress,
  type FirewallCredentials,
  type PortScanBlocked,
  type PortScanState,
} from '../../api';
import { usePolling } from '../../utils/usePolling';

const POLL_MS = 30_000;

interface Props {
  creds: FirewallCredentials | null;
  onOpenSettings: () => void;
}

export function PortScanBlockedCard({ creds, onOpenSettings }: Props) {
  const { t } = useTranslation('network');
  const toast = useToast();
  const [state, setState] = useState<PortScanState | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  // Blocks a second click that lands before `busy` re-renders.
  const busyRef = useRef(false);
  const controllerRef = useRef<AbortController | null>(null);

  const load = useCallback(async () => {
    if (!creds || busyRef.current) return;
    controllerRef.current?.abort();
    const controller = new AbortController();
    controllerRef.current = controller;
    try {
      const next = await fetchPortScan(creds, controller.signal);
      if (controller.signal.aborted) return;
      setState(next);
      setError(null);
    } catch (err) {
      if (isAbortError(err) || controller.signal.aborted) return;
      setError(err instanceof Error ? err.message : t('firewall.portScan.loadFailed'));
    }
  }, [creds, t]);

  useEffect(() => () => controllerRef.current?.abort(), []);

  usePolling(load, POLL_MS, Boolean(creds));

  const unblock = async (entry: PortScanBlocked) => {
    if (!creds || busyRef.current) return;
    busyRef.current = true;
    // a load that started before the change would bring the address back
    controllerRef.current?.abort();
    setBusy(true);
    try {
      await unblockPortScanAddress(creds, entry.id);
      setState(
        (prev) => prev && { ...prev, blocked: prev.blocked.filter((b) => b.id !== entry.id) },
      );
      toast.notify({
        title: t('firewall.portScan.toasts.unblocked', { address: entry.address }),
        tone: 'success',
      });
    } catch (err) {
      toast.notify({
        title: t('firewall.portScan.toasts.unblockFailed'),
        description: err instanceof Error ? err.message : t('common.unknownError'),
        tone: 'danger',
      });
    } finally {
      busyRef.current = false;
      setBusy(false);
    }
  };

  // Home devices first, then the newest: the router lists the oldest first.
  const blocked = state
    ? [
        ...state.blocked.filter((b) => b.source === 'home').reverse(),
        ...state.blocked.filter((b) => b.source !== 'home').reverse(),
      ]
    : [];

  const columns: DataTableColumn<PortScanBlocked>[] = [
    {
      key: 'address',
      header: t('firewall.portScan.columns.address'),
      render: (row) => (
        <span className="flex flex-col">
          {row.name ? (
            <span className="font-medium wrap-anywhere text-foreground" dir="auto">
              {row.name}
            </span>
          ) : null}
          <span className="font-mono text-xs/normal">
            <bdi dir="ltr">{row.address}</bdi>
          </span>
        </span>
      ),
      sortValue: (row) => row.address,
    },
    {
      key: 'source',
      header: t('firewall.portScan.columns.source'),
      render: (row) => (
        <Badge tone={row.source === 'home' ? 'warning' : 'info'}>
          {row.source === 'home'
            ? t('firewall.portScan.sources.home')
            : t('firewall.portScan.sources.internet')}
        </Badge>
      ),
      sortValue: (row) => row.source,
    },
    {
      key: 'blockedAt',
      header: t('firewall.portScan.columns.blockedAt'),
      render: (row) => <bdi dir="ltr">{row.blockedAt || '—'}</bdi>,
      sortValue: (row) => row.blockedAt,
    },
    {
      key: 'timeout',
      header: t('firewall.portScan.columns.timeout'),
      render: (row) => <bdi dir="ltr">{row.timeout ?? '—'}</bdi>,
      sortValue: (row) => parseRouterOSDuration(row.timeout) ?? row.timeout,
    },
    {
      key: 'actions',
      header: '',
      width: '64px',
      render: (row) => (
        <Tooltip label={t('firewall.portScan.unblock')}>
          <Button
            size="sm"
            variant="secondary"
            disabled={busy}
            aria-label={t('firewall.portScan.unblockFor', { address: row.address })}
            onClick={() => {
              void unblock(row);
            }}
          >
            <LockOpen size={14} aria-hidden />
          </Button>
        </Tooltip>
      ),
    },
  ];

  return (
    <Card data-testid="port-scan-blocked">
      <CardHeader className="flex-row items-start justify-between gap-3 [&>:first-child]:min-w-0">
        <div>
          <CardTitle>
            <Inline>
              <ShieldAlert size={16} aria-hidden /> {t('firewall.portScan.title')}
            </Inline>
          </CardTitle>
          <CardDescription>{t('firewall.portScan.description')}</CardDescription>
        </div>
        <Button
          size="sm"
          variant="secondary"
          onClick={onOpenSettings}
          aria-label={t('firewall.openSettings')}
          title={t('firewall.openSettings')}
        >
          <Settings size={16} aria-hidden />
        </Button>
      </CardHeader>

      {error ? (
        <div className="rounded-sm bg-[rgba(239,68,68,0.08)] px-3 py-2 text-sm/normal text-destructive">
          {error}
        </div>
      ) : null}

      {state ? (
        <DataTable
          columns={columns}
          rows={blocked}
          rowKey={(row) => row.id}
          emptyMessage={
            state.enabled || state.partial
              ? t('firewall.portScan.none')
              : t('firewall.portScan.off')
          }
        />
      ) : null}
    </Card>
  );
}
