import { Trans, useTranslation } from 'react-i18next';
import { Button, Dialog, Inline, Progress } from '@nasnet/ui';
import { SuccessCheck } from './SuccessCheck';
import { ErrorCross } from './ErrorCross';

interface Props {
  open: boolean;
  applying: boolean;
  applied: boolean;
  progress: number;
  stage?: string;
  error: string | null;
  managementWifiSsid: string;
  managementWifiPassword: string;
  onClose: () => void;
  onRetry: () => void;
  onDone: () => void;
}

export function ApplyDialog({
  open,
  applying,
  applied,
  progress,
  stage,
  error,
  managementWifiSsid,
  managementWifiPassword,
  onClose,
  onRetry,
  onDone,
}: Props) {
  const { t } = useTranslation('easyConfig');
  const showError = Boolean(error) && !applying && !applied;
  return (
    <Dialog open={open} onClose={onClose} size="sm" labelledBy="apply-dialog-title">
      <div className="flex flex-col items-center gap-3 px-2 py-4 text-center">
        {applying ? (
          <>
            <div
              className="size-[72px] animate-ec-spin rounded-full border-6 border-border border-t-success motion-reduce:animate-none"
              aria-hidden="true"
            />
            <h2 id="apply-dialog-title" className="m-0 text-xl/normal font-semibold">
              {t('apply.applyingTitle')}
            </h2>
            <p className="m-0 text-sm/normal text-muted-foreground" aria-live="polite">
              {stage || t('apply.applyingSubtitle')}
            </p>
            <div className="w-full text-start">
              <Progress value={progress} label={t('apply.progress')} tone="success" />
            </div>
            <div
              className="flex w-full gap-2 rounded-md border border-warning bg-warning/12 px-3 py-2 text-start"
              role="alert"
            >
              <span
                aria-hidden="true"
                className="flex size-5 flex-none items-center justify-center rounded-full bg-warning text-sm/none font-bold text-[#1a1a1a]"
              >
                !
              </span>
              <div className="flex flex-col gap-2">
                <p className="m-0 text-sm/normal">
                  <Trans
                    t={t}
                    i18nKey={managementWifiSsid ? 'apply.emergencyWithWifi' : 'apply.emergency'}
                    values={{ ip: '192.168.200.1', wifiIp: '192.168.210.1' }}
                    components={{ strong: <strong /> }}
                  />
                </p>
                {managementWifiSsid ? (
                  <dl className="m-0 grid grid-cols-[auto_1fr] gap-x-3 gap-y-0.5 [&_dd]:m-0 [&_dd]:font-mono [&_dd]:text-sm/normal [&_dd]:break-all [&_div]:contents [&_dt]:text-sm/normal [&_dt]:text-muted-foreground">
                    <div>
                      <dt>{t('apply.wifiName')}</dt>
                      <dd>{managementWifiSsid}</dd>
                    </div>
                    <div>
                      <dt>{t('apply.password')}</dt>
                      <dd>{managementWifiPassword}</dd>
                    </div>
                  </dl>
                ) : null}
              </div>
            </div>
          </>
        ) : applied ? (
          <>
            <SuccessCheck />
            <h2 id="apply-dialog-title" className="m-0 text-xl/normal font-semibold">
              {t('apply.successTitle')}
            </h2>
            <p className="m-0 text-sm/normal text-muted-foreground">{t('apply.successSubtitle')}</p>
            <Button variant="success" onClick={onDone}>
              {t('apply.ok')}
            </Button>
          </>
        ) : showError ? (
          <>
            <ErrorCross />
            <h2 id="apply-dialog-title" className="m-0 text-xl/normal font-semibold">
              {t('apply.failedTitle')}
            </h2>
            <p className="m-0 text-sm/normal text-muted-foreground">{error}</p>
            <Inline>
              <Button variant="ghost" onClick={onRetry}>
                {t('apply.retry')}
              </Button>
              <Button variant="success" onClick={onDone}>
                {t('apply.ok')}
              </Button>
            </Inline>
          </>
        ) : null}
      </div>
    </Dialog>
  );
}
