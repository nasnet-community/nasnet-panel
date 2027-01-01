import { useEffect, useRef, useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import {
  CircleAlert,
  CircleCheck,
  CircleHelp,
  CircleMinus,
  Loader2,
  Play,
  RefreshCw,
  Stethoscope,
  Wrench,
} from 'lucide-react';
import {
  Badge,
  Button,
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
  ConfirmDialog,
  Inline,
  Stack,
  useToast,
} from '@nasnet/ui';
import {
  ApiError,
  fetchLastChecks,
  fixFinding,
  isAbortError,
  runRouterChecks,
  type CheckFinding,
  type CheckReport,
  type CheckStatus,
  type FindingCode,
  type SystemCredentials,
} from '../api';
import { useNotifications } from '../state/NotificationsContext';
import { useFormat } from '../utils/useFormat';

const STATUS_ICON = {
  ok: { Icon: CircleCheck, className: 'text-success' },
  problem: { Icon: CircleAlert, className: 'text-destructive' },
  unknown: { Icon: CircleHelp, className: 'text-warning' },
  skipped: { Icon: CircleMinus, className: 'text-muted-foreground' },
} satisfies Record<CheckStatus, unknown>;

// The page where the user can act on a problem the panel can't fix.
const PAGES: Partial<Record<FindingCode, 'config' | 'wan' | 'dns'>> = {
  'router.notConfigured': 'config',
  'wan.disabled': 'wan',
  'wan.wifiDisconnected': 'wan',
  'wan.noAddress': 'wan',
  'vpn.disconnected': 'wan',
  'vpn.noTraffic': 'wan',
  'dns.notAnswering': 'dns',
  'leak.vpnTable': 'config',
};

const findingKey = (finding: CheckFinding) => `${finding.code}/${finding.link ?? ''}`;

type FixNote = { key: string; result: 'started' | 'notFixed' };

// Fallback messages are kept as keys and translated at render, so they follow a language change.
type ChecksError = { key: 'alreadyRunning' | 'failed' | 'fixFailed' } | { message: string };

function toError(err: unknown, key: 'failed' | 'fixFailed'): ChecksError {
  if (err instanceof ApiError && err.status === 409) return { key: 'alreadyRunning' };
  return err instanceof Error && err.message ? { message: err.message } : { key };
}

export function RouterChecksCard({
  creds,
  routerId,
}: {
  creds: SystemCredentials | null;
  routerId?: string;
}) {
  const { t } = useTranslation('tools', { keyPrefix: 'diagnostics.checks' });
  const navigate = useNavigate();
  const location = useLocation();
  const format = useFormat();
  const { refresh: refreshNotifications } = useNotifications();
  const toast = useToast();
  const [report, setReport] = useState<CheckReport | null>(null);
  const [checkedAt, setCheckedAt] = useState<string | null>(null);
  const [checking, setChecking] = useState(false);
  const [fixing, setFixing] = useState<string | null>(null);
  const [note, setNote] = useState<FixNote | null>(null);
  const [error, setError] = useState<ChecksError | null>(null);
  const [confirming, setConfirming] = useState<CheckFinding | null>(null);
  const controllerRef = useRef<AbortController | null>(null);

  useEffect(() => () => controllerRef.current?.abort(), []);

  const busy = checking || fixing !== null;

  const showReport = (next: CheckReport) => {
    setReport(next);
    setCheckedAt(new Date().toISOString());
    // A solved problem leaves the notifications and the Overview banner.
    void refreshNotifications();
  };

  const run = async () => {
    if (!creds || busy) return;
    const controller = new AbortController();
    controllerRef.current = controller;
    setChecking(true);
    setError(null);
    setNote(null);
    try {
      showReport(await runRouterChecks(creds, controller.signal));
    } catch (err) {
      if (isAbortError(err)) return;
      setReport(null);
      setError(toError(err, 'failed'));
    } finally {
      setChecking(false);
    }
  };

  const runRef = useRef(run);
  runRef.current = run;
  // The Overview banner leads here to show its problem, so without a result it starts a check.
  const runWithoutResult = Boolean((location.state as { runChecks?: boolean } | null)?.runChecks);

  useEffect(() => {
    if (!creds) return;
    const controller = new AbortController();
    void (async () => {
      let last = null;
      try {
        last = await fetchLastChecks(creds, controller.signal);
      } catch {
        // Without the latest result the user can still run the checks.
      }
      if (controller.signal.aborted || controllerRef.current) return;
      if (last) {
        setReport(last.report);
        setCheckedAt(last.checkedAt);
      } else if (runWithoutResult) {
        void runRef.current();
      }
    })();
    return () => controller.abort();
  }, [creds, runWithoutResult]);

  const fix = async (finding: CheckFinding) => {
    setConfirming(null);
    if (!creds || busy) return;
    const key = findingKey(finding);
    setFixing(key);
    setError(null);
    setNote(null);
    try {
      const outcome = await fixFinding(creds, finding);
      showReport(outcome.report);
      if (outcome.fixed) {
        toast.notify({ title: t('fixed'), tone: 'success' });
      } else {
        setNote({ key, result: outcome.started ? 'started' : 'notFixed' });
      }
    } catch (err) {
      setError(toError(err, 'fixFailed'));
    } finally {
      setFixing(null);
    }
  };

  const findings = report?.findings ?? [];
  const inconclusive = report?.checks.some((check) => check.status === 'unknown') ?? false;

  const renderFinding = (finding: CheckFinding) => {
    const key = findingKey(finding);
    const values = { link: finding.link ? t(`links.${finding.link}`) : '' };
    const result = note?.key === key ? note.result : null;
    const page = finding.fix ? undefined : PAGES[finding.code];
    const critical = finding.severity === 'critical';
    return (
      <li
        key={key}
        className="flex flex-wrap items-start justify-between gap-3 rounded-md border border-border bg-surface p-3"
      >
        <div className="flex min-w-0 flex-[1_1_280px] flex-col gap-1">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-sm font-semibold text-foreground">
              {t(`findings.${finding.code}.title`, values)}
            </span>
            <Badge tone={critical ? 'danger' : 'warning'}>
              {t(`severity.${finding.severity}`)}
            </Badge>
          </div>
          <p className="m-0 text-sm text-muted-foreground">
            {t(`findings.${finding.code}.description`, values)}
          </p>
          {finding.items?.length ? (
            <div className="flex flex-wrap gap-1">
              {finding.items.map((item) => (
                <Badge key={item} className="normal-case">
                  <bdi className="break-all">{item}</bdi>
                </Badge>
              ))}
            </div>
          ) : null}
          {result ? (
            <p
              className={
                result === 'started'
                  ? 'm-0 text-sm text-foreground'
                  : 'm-0 text-sm text-destructive'
              }
              role="status"
            >
              {t(result)}
            </p>
          ) : null}
        </div>
        {finding.fix && result !== 'started' ? (
          <Button
            variant="success"
            size="sm"
            disabled={busy}
            aria-label={t('fixAria', { problem: t(`findings.${finding.code}.title`, values) })}
            onClick={() => {
              if (finding.fix?.interrupts) setConfirming(finding);
              else void fix(finding);
            }}
          >
            {fixing === key ? (
              <>
                <Loader2 size={14} className="animate-spin" aria-hidden /> {t('fixing')}
              </>
            ) : (
              <>
                <Wrench size={14} aria-hidden /> {t('fix')}
              </>
            )}
          </Button>
        ) : null}
        {page && routerId ? (
          <Button
            variant="secondary"
            size="sm"
            onClick={() => navigate(`/router/${routerId}/${page}`)}
          >
            {t(`pages.${page}`)}
          </Button>
        ) : null}
      </li>
    );
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <Inline>
            <Stethoscope size={16} aria-hidden /> {t('title')}
          </Inline>
        </CardTitle>
        <CardDescription>{t('description')}</CardDescription>
      </CardHeader>
      <Stack>
        <div className="flex flex-wrap items-center gap-3">
          <Button variant={report ? 'primary' : 'success'} onClick={run} disabled={!creds || busy}>
            {checking ? (
              <>
                <Loader2 size={14} className="animate-spin" aria-hidden /> {t('checking')}
              </>
            ) : report ? (
              <>
                <RefreshCw size={14} aria-hidden /> {t('runAgain')}
              </>
            ) : (
              <>
                <Play size={14} aria-hidden /> {t('run')}
              </>
            )}
          </Button>
          {checkedAt && report && !checking ? (
            <span className="text-sm text-muted-foreground">
              {t('checkedAt', {
                time: format.dateTime(checkedAt, { dateStyle: 'medium', timeStyle: 'short' }),
              })}
            </span>
          ) : null}
        </div>
        {checking || fixing ? (
          <p className="m-0 text-sm text-muted-foreground" role="status">
            {t(checking ? 'checkingHint' : 'fixingHint')}
          </p>
        ) : null}
        {error ? (
          <p className="m-0 text-sm text-destructive" role="alert">
            {'message' in error ? error.message : t(error.key)}
          </p>
        ) : null}
        {report && !checking ? (
          <>
            {findings.length === 0 ? (
              <p className="m-0 flex items-center gap-2 text-sm font-semibold" role="status">
                {inconclusive ? (
                  <CircleHelp size={18} className="shrink-0 text-warning" aria-hidden />
                ) : (
                  <CircleCheck size={18} className="shrink-0 text-success" aria-hidden />
                )}
                {t(inconclusive ? 'inconclusive' : 'allGood')}
              </p>
            ) : (
              <>
                <p className="m-0 text-sm font-semibold" role="status">
                  {t('found', { count: findings.length })}
                </p>
                <ol className="m-0 flex list-none flex-col gap-2 p-0">
                  {findings.map(renderFinding)}
                </ol>
              </>
            )}
            <ul
              className="m-0 flex list-none flex-wrap gap-x-4 gap-y-2 p-0"
              aria-label={t('checksLabel')}
            >
              {report.checks.map(({ name, status }) => {
                const { Icon, className } = STATUS_ICON[status];
                return (
                  <li key={name} className="flex items-center gap-1.5 text-sm">
                    <Icon size={14} className={className} aria-hidden />
                    {t(`names.${name}`)}
                    <span className={status === 'ok' ? 'sr-only' : 'text-muted-foreground'}>
                      {t(`statuses.${status}`)}
                    </span>
                  </li>
                );
              })}
            </ul>
          </>
        ) : null}
      </Stack>
      <ConfirmDialog
        open={confirming !== null}
        title={t('confirm.title')}
        description={t('confirm.description')}
        confirmLabel={t('fix')}
        confirmVariant="success"
        onConfirm={() => {
          if (confirming) void fix(confirming);
        }}
        onCancel={() => setConfirming(null)}
      />
    </Card>
  );
}
