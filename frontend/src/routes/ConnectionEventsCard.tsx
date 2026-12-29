import { useEffect, useRef, useState } from 'react';
import { useLocation } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { ArrowDown, ArrowUp, History } from 'lucide-react';
import {
  Badge,
  Card,
  CardHeader,
  CardTitle,
  DataTable,
  Inline,
  Select,
  Stack,
  type DataTableColumn,
} from '@nasnet/ui';
import { fetchNetGraph, type NetGraphEvent, type SystemCredentials } from '../api';
import { usePolling } from '../utils/usePolling';
import { useFormat } from '../utils/useFormat';
import { LINKS } from './overview-panel/connectionHistory';

const EVENTS_REFRESH_MS = 30_000;
const ANCHOR = 'connection-events';
const FILTER_SELECT = 'w-[180px] max-w-full';

const TYPES = [
  { value: 'foreign', label: 'connectivity.foreign' },
  { value: 'domestic', label: 'connectivity.domestic' },
  { value: 'vpn', label: 'connectivity.vpn' },
] as const;

export interface ConnectionEventsCardProps {
  creds: SystemCredentials;
}

export function ConnectionEventsCard({ creds }: ConnectionEventsCardProps) {
  const { t } = useTranslation('overview');
  const fmt = useFormat();
  const { hash } = useLocation();
  const anchorRef = useRef<HTMLDivElement | null>(null);
  const [events, setEvents] = useState<NetGraphEvent[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [link, setLink] = useState('all');
  const [type, setType] = useState('all');
  const [state, setState] = useState('all');

  usePolling(async () => {
    try {
      setEvents(await fetchNetGraph(creds));
      setFailed(false);
    } catch {
      setFailed(true);
    }
  }, EVENTS_REFRESH_MS);

  const loaded = events !== null || failed;

  useEffect(() => {
    if (loaded && hash === `#${ANCHOR}`) anchorRef.current?.scrollIntoView({ block: 'start' });
  }, [loaded, hash]);

  const formatMoment = (value: string) => {
    const date = new Date(value);
    const digits = (part: number, minimumIntegerDigits: number) =>
      fmt.number(part, { minimumIntegerDigits, useGrouping: false });
    const day = [
      digits(date.getDate(), 2),
      digits(date.getMonth() + 1, 2),
      digits(date.getFullYear(), 4),
    ].join('/');
    return `${day} ${fmt.time(date.getTime())}`;
  };

  const rows = (events ?? [])
    .filter(
      (event) =>
        (link === 'all' || event.link === link) &&
        (type === 'all' || event.type === type) &&
        (state === 'all' || event.state === state),
    )
    .reverse();

  const columns: DataTableColumn<NetGraphEvent>[] = [
    {
      key: 'time',
      header: t('history.events.time'),
      sortValue: (event) => Date.parse(event.time),
      render: (event) => (
        <span className="tabular-nums" dir="ltr">
          {formatMoment(event.time)}
        </span>
      ),
    },
    {
      key: 'link',
      header: t('history.events.link'),
      render: (event) => t(`history.links.${event.link}`),
    },
    {
      key: 'type',
      header: t('history.events.type'),
      render: (event) => t(`connectivity.${event.type}`),
    },
    {
      key: 'state',
      header: t('history.events.state'),
      render: (event) => (
        <Badge tone={event.state === 'up' ? 'success' : 'danger'}>
          {event.state === 'up' ? (
            <ArrowUp size={12} aria-hidden />
          ) : (
            <ArrowDown size={12} aria-hidden />
          )}{' '}
          {t(`history.${event.state}`)}
        </Badge>
      ),
    },
  ];

  return (
    <div ref={anchorRef} id={ANCHOR} data-testid="connection-events">
      <Card>
        <CardHeader>
          <CardTitle>
            <Inline>
              <History size={16} aria-hidden /> {t('history.events.title')}
            </Inline>
          </CardTitle>
        </CardHeader>
        <Stack>
          <div className="flex flex-wrap gap-2">
            <Select
              className={FILTER_SELECT}
              aria-label={t('history.events.linkAria')}
              value={link}
              onChange={setLink}
              options={[
                { value: 'all', label: t('history.events.allLinks') },
                ...LINKS.map((item) => ({
                  value: item.link,
                  label: t(`history.links.${item.link}`),
                })),
              ]}
            />
            <Select
              className={FILTER_SELECT}
              aria-label={t('history.filterAria')}
              value={type}
              onChange={setType}
              options={[
                { value: 'all', label: t('history.events.allTypes') },
                ...TYPES.map((item) => ({ value: item.value, label: t(item.label) })),
              ]}
            />
            <Select
              className={FILTER_SELECT}
              aria-label={t('history.events.stateAria')}
              value={state}
              onChange={setState}
              options={[
                { value: 'all', label: t('history.events.allStates') },
                { value: 'up', label: t('history.up') },
                { value: 'down', label: t('history.down') },
              ]}
            />
          </div>
          <div className="max-h-[420px] overflow-auto">
            <DataTable
              columns={columns}
              rows={rows}
              rowKey={(event) => `${event.link}-${event.state}-${event.time}`}
              emptyMessage={
                failed && events === null
                  ? t('history.loadFailed')
                  : events === null
                    ? t('history.loading')
                    : events.length === 0
                      ? t('history.empty')
                      : t('history.events.none')
              }
            />
          </div>
        </Stack>
      </Card>
    </div>
  );
}
