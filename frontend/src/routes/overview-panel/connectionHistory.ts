import type { NetGraphEvent, NetHostType, NetLink, NetStatusEntry } from '../../api';

export type LinkType = Exclude<NetHostType, ''>;

export interface Interval {
  start: number;
  end: number;
}

export interface LinkHistory {
  link: NetLink;
  type: LinkType;
  knownFrom: number | null;
  down: Interval[];
  isDown: boolean | null;
}

export interface Pill {
  start: number;
  end: number;
  unknownShare: number;
  downMs: number;
  slices: { offset: number; width: number }[];
}

export const LINKS: ReadonlyArray<{ link: NetLink; type: LinkType }> = [
  { link: 'wan-foreign', type: 'foreign' },
  { link: 'wan-domestic', type: 'domestic' },
  { link: 'dns-foreign', type: 'foreign' },
  { link: 'dns-domestic', type: 'domestic' },
  { link: 'dns-domestic-alt', type: 'domestic' },
  { link: 'dns-vpn-primary', type: 'vpn' },
  { link: 'dns-vpn-backup1', type: 'vpn' },
  { link: 'dns-vpn-backup2', type: 'vpn' },
];

// Netwatch reports "up" for every probe when it starts, which is not a recovery from an outage.
const STARTUP_WINDOW_MS = 60_000;

export function buildHistory(
  events: NetGraphEvent[],
  statuses: NetStatusEntry[],
  now: number,
): LinkHistory[] {
  const timed = events
    .map((event) => ({ ...event, at: Date.parse(event.time) }))
    .filter((event) => !Number.isNaN(event.at))
    .sort((a, b) => a.at - b.at);
  const dataStart = timed.length > 0 ? timed[0].at : null;

  return LINKS.flatMap(({ link, type }): LinkHistory[] => {
    const own = timed.filter((event) => event.link === link);
    const status = statuses.find((entry) => entry.type === type)?.status;

    if (own.length === 0) {
      if (!status) return [];
      const settled = status === 'up' || status === 'down' ? status : null;
      const knownFrom = settled ? dataStart : null;
      return [
        {
          link,
          type,
          knownFrom,
          down: settled === 'down' && knownFrom !== null ? [{ start: knownFrom, end: now }] : [],
          isDown: settled ? settled === 'down' : null,
        },
      ];
    }

    const first = own[0];
    const start = dataStart ?? first.at;
    let isDown = first.state === 'up' && first.at - start >= STARTUP_WINDOW_MS;
    let since = start;
    const down: Interval[] = [];
    for (const event of own) {
      const nextDown = event.state === 'down';
      if (nextDown === isDown) continue;
      if (isDown) down.push({ start: since, end: event.at });
      isDown = nextDown;
      since = event.at;
    }
    if (isDown) down.push({ start: since, end: now });
    return [{ link, type, knownFrom: start, down, isDown }];
  });
}

export function buildPills(history: LinkHistory, from: number, now: number, count: number): Pill[] {
  const step = (now - from) / count;
  const knownFrom = history.knownFrom ?? now;
  return Array.from({ length: count }, (_, i) => {
    const start = from + i * step;
    const end = start + step;
    let downMs = 0;
    const slices: Pill['slices'] = [];
    for (const interval of history.down) {
      const sliceStart = Math.max(interval.start, start, knownFrom);
      const length = Math.min(interval.end, end) - sliceStart;
      if (length <= 0) continue;
      downMs += length;
      slices.push({ offset: (sliceStart - start) / step, width: length / step });
    }
    const unknownShare = Math.max(0, Math.min(1, (knownFrom - start) / step));
    return { start, end, unknownShare, downMs, slices };
  });
}

export function uptimePercent(history: LinkHistory, from: number, now: number): number | null {
  if (history.knownFrom === null) return null;
  const start = Math.max(from, history.knownFrom);
  if (now <= start) return null;
  const downMs = history.down.reduce(
    (total, interval) =>
      total + Math.max(0, Math.min(interval.end, now) - Math.max(interval.start, start)),
    0,
  );
  return 100 - (downMs / (now - start)) * 100;
}
