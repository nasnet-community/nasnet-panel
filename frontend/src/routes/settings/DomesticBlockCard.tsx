import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Ban } from 'lucide-react';
import {
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
  ConfirmDialog,
  Inline,
  Switch,
  useToast,
} from '@nasnet/ui';
import {
  ApiError,
  fetchDomesticAddressListInfo,
  fetchDomesticBlock,
  setDomesticBlock,
  type DomesticAddressListInfo,
  type DomesticBlockResponse,
  type FirewallCredentials,
} from '../../api';
import { useFormat } from '../../utils/useFormat';

interface Props {
  creds: FirewallCredentials | null;
}

export function DomesticBlockCard({ creds }: Props) {
  const { t } = useTranslation('network');
  const format = useFormat();
  const toast = useToast();
  const [block, setBlock] = useState<DomesticBlockResponse | null>(null);
  const [info, setInfo] = useState<DomesticAddressListInfo | null>(null);
  const [busy, setBusy] = useState(false);
  // Blocks a second confirm click that lands before `busy` re-renders.
  const busyRef = useRef(false);
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!creds) return;
    fetchDomesticBlock(creds)
      .then((state) => {
        setBlock(state);
        setError(null);
      })
      .catch((err: unknown) => {
        setBlock(null);
        setError(err instanceof Error ? err.message : t('firewall.domestic.blockLoadFailed'));
      });
  }, [creds, t]);

  useEffect(() => {
    if (!creds) return;
    const controller = new AbortController();
    fetchDomesticAddressListInfo(creds, controller.signal)
      .then(setInfo)
      .catch(() => {
        // The counts only add detail; the switch works without them.
      });
    return () => controller.abort();
  }, [creds]);

  const apply = async (next: boolean) => {
    if (!creds || busyRef.current) return;
    busyRef.current = true;
    setConfirming(false);
    setBusy(true);
    try {
      setBlock(await setDomesticBlock(creds, next));
      toast.notify({
        title: next
          ? t('firewall.domestic.toasts.blockOn')
          : t('firewall.domestic.toasts.blockOff'),
        tone: 'success',
      });
    } catch (err) {
      // 409 means the rules were already in the requested state.
      if (err instanceof ApiError && err.status === 409) {
        setBlock(await fetchDomesticBlock(creds).catch(() => block));
        return;
      }
      toast.notify({
        title: t('firewall.domestic.toasts.blockFailed'),
        description: err instanceof Error ? err.message : t('common.unknownError'),
        tone: 'danger',
      });
    } finally {
      busyRef.current = false;
      setBusy(false);
    }
  };

  // Only one of the two rules enabled, for example after a manual change on the router.
  const partial = !!block && !block.block && block.rules.some((r) => !r.disabled);

  const summary = info
    ? [
        {
          key: 'total',
          label: t('firewall.domestic.info.total'),
          value: format.number(info.totalEntries),
        },
        {
          key: 'auto',
          label: t('firewall.domestic.info.auto'),
          value: format.number(info.autoEntries),
        },
        {
          key: 'manual',
          label: t('firewall.domestic.info.manual'),
          value: format.number(info.manualEntries),
        },
        {
          key: 'lastUpdate',
          label: t('firewall.domestic.info.lastUpdate'),
          value: info.lastUpdate || '—',
        },
      ]
    : [];

  return (
    <Card data-testid="domestic-block-card">
      <CardHeader className="flex-row items-start justify-between gap-3 [&>:first-child]:min-w-0">
        <div>
          <CardTitle>
            <Inline>
              <Ban size={16} aria-hidden /> {t('firewall.domestic.block')}
            </Inline>
          </CardTitle>
          <CardDescription>
            {partial ? t('firewall.domestic.blockPartial') : t('firewall.domestic.blockHint')}
          </CardDescription>
        </div>
        <Switch
          aria-label={t('firewall.domestic.block')}
          checked={!!block?.block}
          disabled={!creds || !block || busy}
          onCheckedChange={(checked) => {
            if (checked) setConfirming(true);
            else void apply(false);
          }}
        />
      </CardHeader>

      {!creds || error ? (
        <div className="rounded-sm bg-[rgba(239,68,68,0.08)] px-3 py-2 text-sm/normal text-destructive">
          {error ?? t('common.missingCredentials')}
        </div>
      ) : null}

      {summary.length ? (
        <dl className="m-0 grid grid-cols-[repeat(auto-fill,minmax(140px,1fr))] gap-3">
          {summary.map((item) => (
            <div key={item.key} className="flex min-w-0 flex-col gap-1">
              <dt className="text-xs text-muted-foreground">{item.label}</dt>
              <dd className="m-0 text-base font-medium wrap-anywhere text-foreground">
                {item.key === 'lastUpdate' ? <span dir="ltr">{item.value}</span> : item.value}
              </dd>
            </div>
          ))}
        </dl>
      ) : null}

      <ConfirmDialog
        open={confirming}
        title={t('firewall.domestic.confirmBlock.title')}
        description={t('firewall.domestic.confirmBlock.description')}
        confirmLabel={t('firewall.domestic.confirmBlock.confirm')}
        destructive
        onConfirm={() => apply(true)}
        onCancel={() => setConfirming(false)}
      />
    </Card>
  );
}
