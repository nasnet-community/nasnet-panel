import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ShieldAlert } from 'lucide-react';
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
  fetchPortScan,
  isAbortError,
  setPortScan,
  type FirewallCredentials,
  type PortScanState,
} from '../../api';

interface Props {
  creds: FirewallCredentials | null;
}

export function PortScanCard({ creds }: Props) {
  const { t } = useTranslation('tools');
  const toast = useToast();
  const [state, setState] = useState<PortScanState | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  // Blocks a second click that lands before `busy` re-renders.
  const busyRef = useRef(false);
  const [confirming, setConfirming] = useState(false);

  useEffect(() => {
    if (!creds) return;
    const controller = new AbortController();
    fetchPortScan(creds, controller.signal)
      .then(setState)
      .catch((err: unknown) => {
        if (isAbortError(err) || controller.signal.aborted) return;
        setError(err instanceof Error ? err.message : t('settings.portScan.loadFailed'));
      });
    return () => controller.abort();
  }, [creds, t]);

  const apply = async (enabled: boolean) => {
    if (!creds || busyRef.current) return;
    busyRef.current = true;
    setConfirming(false);
    setBusy(true);
    try {
      setState(await setPortScan(creds, enabled));
      setError(null);
      toast.notify({
        title: enabled ? t('settings.portScan.toasts.on') : t('settings.portScan.toasts.off'),
        tone: 'success',
      });
    } catch (err) {
      toast.notify({
        title: t('settings.portScan.toasts.changeFailed'),
        description:
          err instanceof ApiError && err.status === 409
            ? t('settings.portScan.notSetUp')
            : err instanceof Error
              ? err.message
              : undefined,
        tone: 'danger',
      });
    } finally {
      busyRef.current = false;
      setBusy(false);
    }
  };

  return (
    <Card data-testid="port-scan-card">
      <CardHeader className="flex-row items-start justify-between gap-3 [&>:first-child]:min-w-0">
        <div>
          <CardTitle>
            <Inline>
              <ShieldAlert size={16} aria-hidden /> {t('settings.portScan.title')}
            </Inline>
          </CardTitle>
          <CardDescription>
            {state?.partial ? t('settings.portScan.partial') : t('settings.portScan.hint')}
          </CardDescription>
        </div>
        <Switch
          aria-label={t('settings.portScan.title')}
          checked={!!state?.enabled}
          disabled={!creds || !state || busy}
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

      <ConfirmDialog
        open={confirming}
        title={t('settings.portScan.confirm.title')}
        description={t('settings.portScan.confirm.description')}
        confirmLabel={t('settings.portScan.confirm.confirm')}
        onConfirm={() => apply(true)}
        onCancel={() => setConfirming(false)}
      />
    </Card>
  );
}
