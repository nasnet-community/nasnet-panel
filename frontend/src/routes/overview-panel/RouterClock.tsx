import React, { useEffect, useRef, useState } from 'react';
import { Clock, RefreshCw } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Button, useToast } from '@nasnet/ui';
import { fetchSystemTime, syncSystemTime, type SystemCredentials } from '../../api';
import { usePolling } from '../../utils/usePolling';
import { useFormat } from '../../utils/useFormat';

const SYNC_INTERVAL_MS = 3000;
const TICK_MS = 250;
const MAX_DRIFT_MS = 1000;
const SYNC_TIMEOUT_MS = 3 * 60_000;

// The router's wall clock, read as UTC so that the browser's time zone does not shift it.
function parseWallClock(date: string, time: string): number {
  return Date.parse(`${date}T${time}Z`);
}

type Format = ReturnType<typeof useFormat>;

// DD/MM/YYYY in the calendar of the router, with the digits of the active language.
function formatDate(wallClock: number, fmt: Format): string {
  const date = new Date(wallClock);
  const digits = (value: number, minimumIntegerDigits: number) =>
    fmt.number(value, { minimumIntegerDigits, useGrouping: false });
  return [
    digits(date.getUTCDate(), 2),
    digits(date.getUTCMonth() + 1, 2),
    digits(date.getUTCFullYear(), 4),
  ].join('/');
}

export interface RouterClockProps {
  creds: SystemCredentials;
}

export const RouterClock: React.FC<RouterClockProps> = ({ creds }) => {
  const { t } = useTranslation('overview');
  const fmt = useFormat();
  const toast = useToast();
  // How far the router's clock is ahead of the page's monotonic timer.
  const offsetRef = useRef<number | null>(null);
  const [now, setNow] = useState<number | null>(null);
  const [timeZone, setTimeZone] = useState('');
  const [needSync, setNeedSync] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const syncTimeoutRef = useRef<number | undefined>(undefined);

  const stopSyncing = () => {
    window.clearTimeout(syncTimeoutRef.current);
    setSyncing(false);
  };

  useEffect(() => {
    if (!needSync) stopSyncing();
  }, [needSync]);

  useEffect(() => () => window.clearTimeout(syncTimeoutRef.current), []);

  const tick = () => {
    if (offsetRef.current === null) return;
    setNow(Math.floor((performance.now() + offsetRef.current) / 1000) * 1000);
  };

  usePolling(async () => {
    try {
      const res = await fetchSystemTime(creds);
      const wallClock = parseWallClock(res.date, res.time);
      if (Number.isNaN(wallClock)) return;
      const offset = wallClock - performance.now();
      // The router reports whole seconds, so small differences would only make the clock stutter.
      if (offsetRef.current === null || Math.abs(offset - offsetRef.current) > MAX_DRIFT_MS) {
        offsetRef.current = offset;
      }
      setTimeZone(res.timeZone);
      setNeedSync(res.needSync);
      tick();
    } catch {
      // keep the clock running on transient failures
    }
  }, SYNC_INTERVAL_MS);

  useEffect(() => {
    const interval = window.setInterval(tick, TICK_MS);
    return () => window.clearInterval(interval);
  }, []);

  const sync = async () => {
    setSyncing(true);
    syncTimeoutRef.current = window.setTimeout(() => {
      setSyncing(false);
      toast.notify({ title: t('clock.syncTimeout'), tone: 'danger' });
    }, SYNC_TIMEOUT_MS);
    try {
      await syncSystemTime(creds);
      toast.notify({ title: t('clock.syncStarted'), tone: 'success' });
    } catch (err) {
      stopSyncing();
      toast.notify({
        title: t('clock.syncFailed'),
        description: err instanceof Error ? err.message : undefined,
        tone: 'danger',
      });
    }
  };

  if (now === null) return null;

  return (
    <span className="inline-flex flex-wrap items-center gap-1.5">
      <Clock size={14} aria-hidden className="text-muted-foreground" />
      <span
        className="font-semibold text-foreground tabular-nums"
        dir="ltr"
        data-testid="overview-clock"
      >
        {formatDate(now, fmt)} {fmt.time(now, { timeZone: 'UTC' })}
      </span>
      <span>{timeZone}</span>
      {!needSync ? null : syncing ? (
        <Button variant="primary" size="sm" loading data-testid="sync-time">
          {t('clock.syncing')}
        </Button>
      ) : (
        <Button variant="primary" size="sm" onClick={sync} data-testid="sync-time">
          <RefreshCw size={14} aria-hidden /> {t('clock.sync')}
        </Button>
      )}
    </span>
  );
};
