import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useParams } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { Globe, Pencil, RefreshCw, RotateCcw, SearchX } from 'lucide-react';
import {
  Badge,
  Button,
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
  ConfirmDialog,
  DataTable,
  Divider,
  Inline,
  Skeleton,
  Stack,
  Switch,
  useToast,
  type DataTableColumn,
} from '@nasnet/ui';
import { DNSChangeDialog, dnsTypeLabel } from './DNSChangeDialog';
import { StaticDnsCard } from './dns/StaticDnsCard';
import {
  ApiError,
  fetchDnsForwarders,
  fetchFamilyDns,
  flushDnsCache,
  resetDns,
  setDnsAdBlock,
  setFamilyDns,
  type DnsCredentials,
  type DnsFamilyStatus,
  type DnsForwarderListItem,
} from '../api';
import { useSession } from '../state/SessionContext';
import { useRouter } from '../state/RouterStoreContext';

const settingRowClass = 'flex items-center justify-between gap-3';
const settingTitleClass = 'inline-flex items-center gap-2 text-base font-medium text-foreground';

const TYPE_TONES: Record<string, 'info' | 'primary' | 'success'> = {
  Domestic: 'info',
  Foreign: 'primary',
  'VPN-Primary': 'success',
  'VPN-Backup1': 'success',
  'VPN-Backup2': 'success',
};

const ADBLOCK_STORAGE_PREFIX = 'nasnet-panel.dns-adblock.';

function readStoredAdBlock(routerId: string | undefined): boolean {
  if (!routerId || typeof window === 'undefined') return false;
  try {
    return window.localStorage.getItem(`${ADBLOCK_STORAGE_PREFIX}${routerId}`) === 'on';
  } catch {
    return false;
  }
}

function storeAdBlock(routerId: string | undefined, enabled: boolean): void {
  if (!routerId || typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(`${ADBLOCK_STORAGE_PREFIX}${routerId}`, enabled ? 'on' : 'off');
  } catch {
    /* ignore */
  }
}

const FLUSH_MIN_DURATION_MS = 1000;

export function DNSPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter(id);
  const { getCredentials } = useSession();
  const toast = useToast();
  const { t } = useTranslation('network');

  const [forwarders, setForwarders] = useState<DnsForwarderListItem[]>([]);
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);
  const [editing, setEditing] = useState<DnsForwarderListItem | null>(null);
  const [confirmingReset, setConfirmingReset] = useState(false);
  const [resetting, setResetting] = useState(false);
  const [adBlockEnabled, setAdBlockEnabled] = useState(false);
  const [adBlockBusy, setAdBlockBusy] = useState(false);
  const activeRouterRef = useRef(id);
  const [flushing, setFlushing] = useState(false);
  const [confirmingFamily, setConfirmingFamily] = useState<'enable' | 'disable' | null>(null);
  const [applyingFamily, setApplyingFamily] = useState(false);

  const [familyStatus, setFamilyStatus] = useState<DnsFamilyStatus | null>(null);

  const familyEnabled = familyStatus?.enabled ?? false;
  const familyPartial = familyStatus?.partial ?? false;
  const familyStatusLabel = familyEnabled
    ? t('dns.familyStatus.on')
    : familyPartial
      ? t('dns.familyStatus.partial')
      : t('dns.familyStatus.off');

  const creds = useMemo<DnsCredentials | null>(() => {
    if (!id) return null;
    const c = getCredentials(id);
    const host = router?.host;
    if (!c || !host) return null;
    return { host, username: c.username, password: c.password };
  }, [id, router?.host, getCredentials]);

  const reload = useCallback(async () => {
    if (!creds) {
      setLoading(false);
      setError(t('common.missingCredentials'));
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const [data, family] = await Promise.all([
        fetchDnsForwarders(creds),
        fetchFamilyDns(creds).catch(() => null),
      ]);
      setForwarders(data);
      setFamilyStatus(family);
    } catch (err) {
      const message = err instanceof Error ? err.message : t('dns.loadFailed');
      setError(message);
    } finally {
      setLoading(false);
    }
  }, [creds, t]);

  useEffect(() => {
    void reload();
  }, [reload]);

  useEffect(() => {
    activeRouterRef.current = id;
    setAdBlockEnabled(readStoredAdBlock(id));
    setAdBlockBusy(false);
  }, [id]);

  const toggleAdBlock = async (next: boolean) => {
    if (!creds) return;
    const requestId = id;
    setAdBlockBusy(true);
    try {
      await setDnsAdBlock(creds, next);
      storeAdBlock(requestId, next);
      if (activeRouterRef.current !== requestId) return;
      setAdBlockEnabled(next);
      toast.notify({
        title: next ? t('dns.toasts.adBlockEnabled') : t('dns.toasts.adBlockDisabled'),
        tone: 'success',
      });
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        storeAdBlock(requestId, next);
        if (activeRouterRef.current !== requestId) return;
        setAdBlockEnabled(next);
        toast.notify({
          title: next ? t('dns.toasts.adBlockAlreadyOn') : t('dns.toasts.adBlockAlreadyOff'),
          tone: 'info',
        });
        return;
      }
      if (activeRouterRef.current !== requestId) return;
      const message = err instanceof Error ? err.message : t('dns.toasts.adBlockFailedDetail');
      toast.notify({ title: t('dns.toasts.adBlockFailed'), description: message, tone: 'danger' });
    } finally {
      if (activeRouterRef.current === requestId) {
        setAdBlockBusy(false);
      }
    }
  };

  const runReset = async () => {
    if (!creds) return;
    setConfirmingReset(false);
    setResetting(true);
    try {
      await resetDns(creds);
      toast.notify({ title: t('dns.toasts.resetDone'), tone: 'success' });
      await reload();
    } catch (err) {
      const message = err instanceof Error ? err.message : t('dns.toasts.resetFailedDetail');
      toast.notify({ title: t('dns.toasts.resetFailed'), description: message, tone: 'danger' });
    } finally {
      setResetting(false);
    }
  };

  const runFlushCache = async () => {
    if (!creds) return;
    setFlushing(true);
    const startedAt = Date.now();
    let result: Parameters<typeof toast.notify>[0];
    try {
      await flushDnsCache(creds);
      result = { title: t('dns.toasts.cacheCleared'), tone: 'success' };
    } catch (err) {
      const message = err instanceof Error ? err.message : t('dns.toasts.cacheFailedDetail');
      result = { title: t('dns.toasts.cacheFailed'), description: message, tone: 'danger' };
    }
    const elapsed = Date.now() - startedAt;
    if (elapsed < FLUSH_MIN_DURATION_MS) {
      await new Promise((resolve) => setTimeout(resolve, FLUSH_MIN_DURATION_MS - elapsed));
    }
    setFlushing(false);
    toast.notify(result);
  };

  const runFamilyDns = async () => {
    if (!creds) return;
    setConfirmingFamily(null);
    setApplyingFamily(true);
    try {
      await setFamilyDns(creds, true);
      toast.notify({ title: t('dns.toasts.familyEnabled'), tone: 'success' });
    } catch (err) {
      const message = err instanceof Error ? err.message : t('dns.toasts.familyEnableFailedDetail');
      toast.notify({
        title: t('dns.toasts.familyEnableFailed'),
        description: t('dns.toasts.familyPartial', { message }),
        tone: 'danger',
      });
    } finally {
      setApplyingFamily(false);
      await reload();
    }
  };

  const stopFamilyDns = async () => {
    if (!creds) return;
    setConfirmingFamily(null);
    setApplyingFamily(true);
    try {
      await setFamilyDns(creds, false);
      toast.notify({ title: t('dns.toasts.familyDisabled'), tone: 'success' });
    } catch (err) {
      const message =
        err instanceof Error ? err.message : t('dns.toasts.familyDisableFailedDetail');
      toast.notify({
        title: t('dns.toasts.familyDisableFailed'),
        description: t('dns.toasts.familyPartial', { message }),
        tone: 'danger',
      });
    } finally {
      setApplyingFamily(false);
      await reload();
    }
  };

  const familyToggleLabel = familyEnabled ? t('dns.disabling') : t('dns.enabling');

  const columns: DataTableColumn<DnsForwarderListItem>[] = [
    {
      key: 'type',
      header: t('dns.columns.type'),
      width: '140px',
      render: (row) => (
        <Badge tone={TYPE_TONES[row.name] ?? 'neutral'}>{dnsTypeLabel(t, row.name)}</Badge>
      ),
      sortValue: (row) => dnsTypeLabel(t, row.name),
    },
    {
      key: 'ip',
      header: t('dns.columns.servers'),
      render: (row) => (
        <div className="flex flex-col items-start gap-1">
          {row.ip
            .split(',')
            .map((part) => part.trim())
            .filter(Boolean)
            .map((ip) => (
              <span
                key={`${row.name}-${ip}`}
                className="inline-block max-w-full overflow-x-auto overflow-y-hidden whitespace-nowrap break-normal rounded-sm bg-surface-alt px-2.5 py-1 font-mono text-xs text-foreground"
              >
                {ip}
              </span>
            ))}
        </div>
      ),
    },
    {
      key: 'description',
      header: t('dns.columns.provider'),
      render: (row) =>
        row.description ? (
          <span>{row.description}</span>
        ) : (
          <span className="text-muted-foreground">-</span>
        ),
    },
    {
      key: 'actions',
      header: '',
      sortable: false,
      width: '110px',
      render: (row) => (
        <Button
          size="sm"
          variant="secondary"
          onClick={() => setEditing(row)}
          disabled={!creds || resetting || flushing || applyingFamily}
          aria-label={t('dns.editAria', { name: dnsTypeLabel(t, row.name) })}
        >
          <Pencil size={14} aria-hidden /> {t('dns.edit')}
        </Button>
      ),
    },
  ];

  return (
    <Stack>
      <div className="grid grid-cols-[minmax(0,1fr)_300px] items-start gap-4 max-[960px]:grid-cols-[minmax(0,1fr)]">
        <div className="flex min-w-0 flex-col gap-4">
          <Card>
            <CardHeader className="flex-row items-start justify-between gap-3 max-[640px]:flex-col max-[640px]:items-stretch [&>:first-child]:min-w-0">
              <div>
                <CardTitle>
                  <Inline>
                    <Globe size={16} aria-hidden /> DNS
                  </Inline>
                </CardTitle>
                <CardDescription>{t('dns.description')}</CardDescription>
              </div>
              <div className="flex shrink-0 items-center gap-2 max-[640px]:flex-wrap max-[640px]:justify-start">
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={reload}
                  disabled={loading || resetting || flushing}
                >
                  <RefreshCw size={14} aria-hidden /> {t('dns.refresh')}
                </Button>
                <Button
                  size="sm"
                  variant="danger"
                  onClick={() => setConfirmingReset(true)}
                  disabled={loading || resetting || flushing || applyingFamily || !creds}
                >
                  <RotateCcw size={14} aria-hidden />{' '}
                  {resetting ? t('dns.resetting') : t('dns.reset')}
                </Button>
              </div>
            </CardHeader>

            {loading && forwarders.length === 0 ? (
              <div
                className="grid grid-cols-[180px_1fr] gap-x-3 gap-y-2 max-[768px]:grid-cols-[minmax(0,1fr)] max-[768px]:gap-1"
                data-testid="dns-skeleton"
              >
                <Skeleton width={140} height={14} />
                <Skeleton height={36} />
                <Skeleton width={140} height={14} />
                <Skeleton height={36} />
                <Skeleton width={140} height={14} />
                <Skeleton height={36} />
              </div>
            ) : error ? (
              <div className="flex flex-col items-center gap-2 p-6 text-center text-muted-foreground">
                <SearchX size={28} aria-hidden className="text-muted-foreground opacity-70" />
                <p>{error}</p>
              </div>
            ) : (
              <DataTable
                columns={columns}
                rows={forwarders}
                rowKey={(row) => row.name}
                emptyMessage={t('dns.empty')}
              />
            )}
          </Card>

          <StaticDnsCard key={id} creds={creds} />
        </div>

        <aside className="flex min-w-0 flex-col gap-4">
          <Card data-testid="family-dns-card">
            <div className={settingRowClass}>
              <span className={settingTitleClass}>{t('dns.cache')}</span>
              <Button
                size="sm"
                variant="secondary"
                className="transition-[background,border,color] duration-[120ms] hover:not-disabled:border-destructive hover:not-disabled:bg-destructive hover:not-disabled:text-white"
                onClick={runFlushCache}
                loading={flushing}
                disabled={loading || resetting || applyingFamily || !creds}
                aria-label={t('dns.purgeAria')}
                data-testid="dns-flush-cache"
              >
                {flushing ? t('dns.purging') : t('dns.purge')}
              </Button>
            </div>

            <Divider className="my-2" />

            <div className={settingRowClass}>
              <span className={settingTitleClass}>{t('dns.family')}</span>
              <Switch
                aria-label={t('dns.family')}
                checked={familyEnabled}
                onCheckedChange={(checked) => setConfirmingFamily(checked ? 'enable' : 'disable')}
                disabled={loading || resetting || flushing || applyingFamily || !creds}
              />
            </div>
            <p className="mt-2 mb-0 text-sm text-muted-foreground" data-testid="dns-family-status">
              {applyingFamily ? familyToggleLabel : familyStatusLabel}
            </p>
            {familyPartial && !applyingFamily ? (
              <Button
                size="sm"
                variant="secondary"
                onClick={() => setConfirmingFamily('disable')}
                disabled={loading || resetting || flushing || !creds}
                data-testid="dns-family-turn-off"
              >
                {t('dns.familyTurnOff')}
              </Button>
            ) : null}

            <div className={`${settingRowClass} mt-3`} data-testid="dns-adblock">
              <span className={settingTitleClass}>
                <span className="group relative inline-flex">
                  <button
                    type="button"
                    className="cursor-help border-0 bg-transparent p-0 underline decoration-dotted underline-offset-3"
                    aria-describedby="dns-adblock-details"
                  >
                    {t('dns.adBlock')}
                  </button>
                  <span
                    className="pointer-events-none absolute start-0 top-[calc(100%+6px)] z-[100] flex w-[260px] translate-y-1 flex-col gap-2 rounded-sm bg-foreground p-2 text-sm/[1.45] font-normal text-surface opacity-0 shadow-md transition-[opacity,transform] duration-[120ms] group-focus-within:translate-y-0 group-focus-within:opacity-100 group-hover:translate-y-0 group-hover:opacity-100"
                    id="dns-adblock-details"
                    role="note"
                  >
                    <span>{t('dns.adBlockHint')}</span>
                    <span className="text-warning">{t('dns.adBlockWarning')}</span>
                  </span>
                </span>
              </span>
              <Switch
                aria-label={t('dns.adBlock')}
                checked={adBlockEnabled}
                onCheckedChange={(checked) => {
                  void toggleAdBlock(checked);
                }}
                disabled={!creds || adBlockBusy}
                aria-describedby="dns-adblock-details"
              />
            </div>
          </Card>
        </aside>
      </div>

      {editing && creds ? (
        <DNSChangeDialog
          open
          forwarder={editing}
          creds={creds}
          onClose={() => setEditing(null)}
          onChanged={() => {
            void reload();
          }}
        />
      ) : null}

      <ConfirmDialog
        open={confirmingReset}
        title={t('dns.confirmReset.title')}
        description={t('dns.confirmReset.description')}
        confirmLabel={t('dns.reset')}
        destructive
        onConfirm={runReset}
        onCancel={() => setConfirmingReset(false)}
      />

      <ConfirmDialog
        open={confirmingFamily === 'enable'}
        title={t('dns.confirmEnableFamily.title')}
        description={t('dns.confirmEnableFamily.description')}
        confirmLabel={t('dns.confirmEnableFamily.confirm')}
        confirmVariant="success"
        onConfirm={runFamilyDns}
        onCancel={() => setConfirmingFamily(null)}
      />

      <ConfirmDialog
        open={confirmingFamily === 'disable'}
        title={t('dns.confirmDisableFamily.title')}
        description={t('dns.confirmDisableFamily.description')}
        confirmLabel={t('dns.confirmDisableFamily.confirm')}
        onConfirm={stopFamilyDns}
        onCancel={() => setConfirmingFamily(null)}
      />
    </Stack>
  );
}
