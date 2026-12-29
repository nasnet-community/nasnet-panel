import React, { useState } from 'react';
import { ArrowDown, ArrowUp, History, Minus } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router-dom';
import { Button, Card, Select } from '@nasnet/ui';
import {
  fetchNetGraph,
  fetchNetStatus,
  type NetGraphEvent,
  type NetStatusEntry,
  type SystemCredentials,
} from '../../api';
import { usePolling } from '../../utils/usePolling';
import { useFormat } from '../../utils/useFormat';
import {
  ICON_CIRCLE,
  NETWORK_CARD_HEADER,
  NETWORK_CARD_TITLE,
  NETWORK_EMPTY,
  TRAFFIC_CARD,
} from './cardClasses';
import {
  buildHistory,
  buildPills,
  uptimePercent,
  type LinkHistory,
  type LinkType,
  type Pill,
} from './connectionHistory';

const HISTORY_REFRESH_MS = 30_000;
const PILL_COUNT = 48;
const MINUTE_MS = 60_000;
const FILTER_SELECT =
  'w-[140px] min-w-0 flex-[0_1_auto] [&_button]:px-2.5 [&_button]:py-1 [&_button]:text-sm';

const TYPE_FILTERS = [
  { value: 'all', label: 'history.all' },
  { value: 'foreign', label: 'connectivity.foreign' },
  { value: 'domestic', label: 'connectivity.domestic' },
  { value: 'vpn', label: 'connectivity.vpn' },
] as const satisfies ReadonlyArray<{ value: LinkType | 'all'; label: string }>;

const RANGES = [
  { value: 60, label: 'history.range1h' },
  { value: 360, label: 'history.range6h' },
  { value: 1440, label: 'history.range24h' },
] as const;

const ROW =
  'grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 sm:grid-cols-[150px_minmax(0,1fr)_56px]';
const PILLS = 'order-last col-span-2 flex gap-px sm:order-none sm:col-span-1 sm:gap-0.5';
const PILL = 'relative h-[22px] min-w-0 flex-1 overflow-hidden rounded-[4px]';
const LEGEND_ITEM = 'inline-flex items-center gap-1.5';
const LEGEND_SWATCH = 'inline-block h-3.5 w-2 rounded-[2px]';

interface HistoryData {
  events: NetGraphEvent[];
  statuses: NetStatusEntry[];
  now: number;
}

interface Hover {
  text: string;
  left: number;
  top: number;
}

export interface ConnectionHistoryCardProps {
  creds: SystemCredentials;
}

export const ConnectionHistoryCard: React.FC<ConnectionHistoryCardProps> = ({ creds }) => {
  const { t } = useTranslation('overview');
  const fmt = useFormat();
  const navigate = useNavigate();
  const { id } = useParams<{ id: string }>();
  const [data, setData] = useState<HistoryData | null>(null);
  const [failed, setFailed] = useState(false);
  const [type, setType] = useState<LinkType | 'all'>('all');
  const [range, setRange] = useState<number>(1440);
  const [hover, setHover] = useState<Hover | null>(null);

  usePolling(async () => {
    try {
      const [events, statuses] = await Promise.all([
        fetchNetGraph(creds),
        fetchNetStatus(creds).catch((): NetStatusEntry[] => []),
      ]);
      const latest = events.reduce((max, event) => Math.max(max, Date.parse(event.time) || 0), 0);
      setData({ events, statuses, now: Math.max(Date.now(), latest) });
      setFailed(false);
    } catch {
      setFailed(true);
    }
  }, HISTORY_REFRESH_MS);

  const time = (at: number) => fmt.time(at, { hour: '2-digit', minute: '2-digit' });
  const percent = (value: number | null) =>
    value === null
      ? '–'
      : t('history.uptime', {
          value: fmt.number(value, { minimumFractionDigits: 1, maximumFractionDigits: 1 }),
        });

  const describe = (pill: Pill): string => {
    const span = `${time(pill.start)} – ${time(pill.end)}`;
    if (pill.unknownShare >= 1) return `${span} · ${t('history.unknown')}`;
    if (pill.downMs === 0) return `${span} · ${t('history.up')}`;
    const downText =
      pill.downMs < MINUTE_MS
        ? t('history.downUnderMinute')
        : t('history.downFor', { value: fmt.number(Math.round(pill.downMs / MINUTE_MS)) });
    const drops =
      pill.slices.length > 1
        ? ` · ${t('history.drops', { value: fmt.number(pill.slices.length) })}`
        : '';
    return `${span} · ${downText}${drops}`;
  };

  const showHover = (event: React.PointerEvent<HTMLElement>, pill: Pill) => {
    const card = event.currentTarget.closest('[data-history-body]');
    if (!card) return;
    const bounds = card.getBoundingClientRect();
    const target = event.currentTarget.getBoundingClientRect();
    const center = target.left + target.width / 2 - bounds.left;
    setHover({
      text: describe(pill),
      left: (center / bounds.width) * 100,
      top: target.top - bounds.top,
    });
  };

  const now = data?.now ?? 0;
  const from = now - range * MINUTE_MS;
  const histories = data ? buildHistory(data.events, data.statuses, now) : [];
  const visible = histories.filter((history) => type === 'all' || history.type === type);

  const renderRow = (history: LinkHistory) => {
    const name = t(`history.links.${history.link}`);
    const uptime = percent(uptimePercent(history, from, now));
    const state =
      history.isDown === null
        ? t('history.unknown')
        : history.isDown
          ? t('history.down')
          : t('history.up');
    const Icon = history.isDown === null ? Minus : history.isDown ? ArrowDown : ArrowUp;
    const iconTone =
      history.isDown === null
        ? 'text-muted-foreground'
        : history.isDown
          ? 'text-destructive'
          : 'text-success';
    const pills = buildPills(history, from, now, PILL_COUNT);
    const outages = pills.filter((pill) => pill.downMs > 0);
    return (
      <div
        key={history.link}
        className={ROW}
        role="listitem"
        aria-label={t('history.rowAria', { name, state, uptime })}
        data-testid={`history-${history.link}`}
      >
        <span className="inline-flex min-w-0 items-center gap-1.5 text-sm/normal font-medium">
          <Icon size={14} aria-hidden className={`flex-none ${iconTone}`} />
          <span className="truncate" title={name}>
            {name}
          </span>
        </span>
        <span className={PILLS} aria-hidden>
          {pills.map((pill) => (
            <span
              key={pill.slot}
              className={`${PILL} ${pill.unknownShare >= 1 ? 'bg-surface-alt' : 'bg-success'}`}
              onPointerEnter={(event) => showHover(event, pill)}
              onPointerLeave={() => setHover(null)}
            >
              {pill.unknownShare > 0 && pill.unknownShare < 1 ? (
                <span
                  className="absolute inset-y-0 start-0 bg-surface-alt"
                  style={{ width: `${pill.unknownShare * 100}%` }}
                />
              ) : null}
              {pill.slices.map((slice) => (
                <span
                  key={slice.offset}
                  className="absolute inset-y-0 min-w-0.5 bg-destructive"
                  style={{
                    insetInlineStart: `min(${slice.offset * 100}%, calc(100% - 2px))`,
                    width: `${slice.width * 100}%`,
                  }}
                />
              ))}
            </span>
          ))}
        </span>
        <span className="text-end text-sm/normal text-muted-foreground tabular-nums" dir="auto">
          {uptime}
        </span>
        {outages.length > 0 ? (
          <ul className="sr-only">
            {outages.map((pill) => (
              <li key={pill.slot}>{describe(pill)}</li>
            ))}
          </ul>
        ) : null}
      </div>
    );
  };

  const hasEvents = Boolean(data && data.events.length > 0);

  return (
    <Card className={TRAFFIC_CARD} aria-label={t('history.title')} data-testid="history-card">
      <div className={NETWORK_CARD_HEADER}>
        <div className={NETWORK_CARD_TITLE}>
          <div className={ICON_CIRCLE} aria-hidden>
            <History size={16} />
          </div>
          {t('history.title')}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Select
            className={FILTER_SELECT}
            aria-label={t('history.filterAria')}
            value={type}
            onChange={(value) => setType(value as LinkType | 'all')}
            options={TYPE_FILTERS.map(({ value, label }) => ({ value, label: t(label) }))}
          />
          <Select
            className={FILTER_SELECT}
            aria-label={t('history.rangeAria')}
            value={String(range)}
            onChange={(value) => setRange(Number(value))}
            options={RANGES.map(({ value, label }) => ({ value: String(value), label: t(label) }))}
          />
          <Button
            variant="secondary"
            size="sm"
            onClick={() => navigate(`/router/${id}/diagnostics#connection-events`)}
            data-testid="history-view"
          >
            {t('history.view')}
          </Button>
        </div>
      </div>

      {!hasEvents || visible.length === 0 ? (
        <div className={`${NETWORK_EMPTY} min-h-[120px]`}>
          <span>
            {failed ? t('history.loadFailed') : data ? t('history.empty') : t('history.loading')}
          </span>
        </div>
      ) : (
        <div className="relative flex flex-col gap-3" data-history-body>
          <div className="flex flex-col gap-2" role="list">
            {visible.map(renderRow)}
          </div>
          <div className={ROW} aria-hidden>
            <span className="hidden sm:block" />
            <span className="col-span-2 flex justify-between text-xs/normal text-muted-foreground tabular-nums sm:col-span-1">
              <span dir="auto">{time(from)}</span>
              <span dir="auto">{time(from + (now - from) / 2)}</span>
              <span dir="auto">{t('history.now')}</span>
            </span>
          </div>
          {hover ? (
            <div
              className="pointer-events-none absolute z-[1] w-max max-w-[90%] rounded-md border border-border bg-surface px-3 py-2 text-xs/normal text-foreground tabular-nums shadow-sm"
              style={{
                left: `${hover.left}%`,
                top: hover.top,
                transform: `translate(-${hover.left}%, calc(-100% - 6px))`,
              }}
              role="status"
            >
              {hover.text}
            </div>
          ) : null}
        </div>
      )}

      <div className="inline-flex justify-center gap-[18px] text-xs/normal text-muted-foreground">
        <span className={LEGEND_ITEM}>
          <span className={`${LEGEND_SWATCH} bg-success`} />
          {t('history.up')}
        </span>
        <span className={LEGEND_ITEM}>
          <span className={`${LEGEND_SWATCH} bg-destructive`} />
          {t('history.down')}
        </span>
        <span className={LEGEND_ITEM}>
          <span className={`${LEGEND_SWATCH} border border-border bg-surface-alt`} />
          {t('history.unknown')}
        </span>
      </div>
    </Card>
  );
};
