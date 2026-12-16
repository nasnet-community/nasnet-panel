import React, { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useFormat } from '../../utils/useFormat';

export interface TrafficChartPoint {
  t: number;
  rxKbps: number;
  txKbps: number;
}

export interface TrafficChartColors {
  success: string;
  warning: string;
  border: string;
}

export interface TrafficChartProps {
  data: TrafficChartPoint[];
  colors: TrafficChartColors;
  formatValue?: (kbps: number) => string;
  rxLabel?: string;
  txLabel?: string;
}

const CHART_W = 100;
const CHART_H = 40;
const GRID_ROWS = 4;

export const TrafficChart: React.FC<TrafficChartProps> = ({
  data,
  colors,
  formatValue,
  rxLabel = '↓',
  txLabel = '↑',
}) => {
  const svgRef = useRef<SVGSVGElement | null>(null);
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);
  const { t } = useTranslation('ui');
  const format = useFormat();
  // Grouping off so English output matches the previous `toFixed(2)` text.
  const formatMbps = (kbps: number) =>
    t('trafficChart.mbps', {
      value: format.number(kbps / 1000, {
        minimumFractionDigits: 2,
        maximumFractionDigits: 2,
        useGrouping: false,
      }),
    });
  const fmt = formatValue ?? formatMbps;

  if (data.length === 0) return null;

  const yMax = Math.max(1, ...data.map((p) => Math.max(p.rxKbps, p.txKbps)));
  const stepX = data.length > 1 ? CHART_W / (data.length - 1) : 0;
  const toY = (v: number) => CHART_H - (v / yMax) * CHART_H;

  const rxLine = data
    .map((p, i) => `${i === 0 ? 'M' : 'L'} ${i * stepX} ${toY(p.rxKbps)}`)
    .join(' ');
  const txLine = data
    .map((p, i) => `${i === 0 ? 'M' : 'L'} ${i * stepX} ${toY(p.txKbps)}`)
    .join(' ');
  const rxArea = `${rxLine} L ${CHART_W} ${CHART_H} L 0 ${CHART_H} Z`;
  const txArea = `${txLine} L ${CHART_W} ${CHART_H} L 0 ${CHART_H} Z`;

  const onMove = (e: React.PointerEvent<SVGSVGElement>) => {
    const svg = svgRef.current;
    if (!svg) return;
    const rect = svg.getBoundingClientRect();
    const relX = (e.clientX - rect.left) / rect.width;
    const idx = Math.round(relX * (data.length - 1));
    setHoverIdx(Math.max(0, Math.min(data.length - 1, idx)));
  };

  const hoverPoint = hoverIdx !== null ? data[hoverIdx] : null;
  const hoverX = hoverIdx !== null ? hoverIdx * stepX : 0;
  const tooltipLeftPct = CHART_W > 0 ? (hoverX / CHART_W) * 100 : 0;

  const timeLabel = hoverPoint
    ? format.time(hoverPoint.t, {
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
      })
    : '';

  return (
    <div className="relative min-h-[200px] w-full h-full [direction:ltr]">
      <svg
        ref={svgRef}
        className="block size-full cursor-crosshair overflow-visible"
        viewBox={`0 0 ${CHART_W} ${CHART_H}`}
        preserveAspectRatio="none"
        onPointerMove={onMove}
        onPointerLeave={() => setHoverIdx(null)}
      >
        <defs>
          <linearGradient id="traffic-chart-rx" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={colors.success} stopOpacity={0.55} />
            <stop offset="100%" stopColor={colors.success} stopOpacity={0.03} />
          </linearGradient>
          <linearGradient id="traffic-chart-tx" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={colors.warning} stopOpacity={0.55} />
            <stop offset="100%" stopColor={colors.warning} stopOpacity={0.03} />
          </linearGradient>
        </defs>
        {Array.from({ length: GRID_ROWS + 1 }, (_, i) => {
          const y = (i / GRID_ROWS) * CHART_H;
          return (
            <line
              key={`grid-${y}`}
              x1={0}
              y1={y}
              x2={CHART_W}
              y2={y}
              stroke={colors.border}
              strokeWidth={0.3}
              strokeDasharray="1 1"
              vectorEffect="non-scaling-stroke"
            />
          );
        })}
        <path d={rxArea} fill="url(#traffic-chart-rx)" />
        <path d={txArea} fill="url(#traffic-chart-tx)" />
        <path
          d={rxLine}
          fill="none"
          stroke={colors.success}
          strokeWidth={2}
          vectorEffect="non-scaling-stroke"
        />
        <path
          d={txLine}
          fill="none"
          stroke={colors.warning}
          strokeWidth={2}
          vectorEffect="non-scaling-stroke"
        />
        {hoverIdx !== null ? (
          <line
            x1={hoverX}
            y1={0}
            x2={hoverX}
            y2={CHART_H}
            stroke={colors.border}
            strokeWidth={1}
            strokeDasharray="2 2"
            vectorEffect="non-scaling-stroke"
          />
        ) : null}
      </svg>
      {hoverPoint ? (
        <>
          <span
            className="pointer-events-none absolute size-2 -translate-x-1/2 -translate-y-1/2 rounded-full border border-surface"
            style={{
              left: `${tooltipLeftPct}%`,
              top: `${(toY(hoverPoint.rxKbps) / CHART_H) * 100}%`,
              background: colors.success,
            }}
          />
          <span
            className="pointer-events-none absolute size-2 -translate-x-1/2 -translate-y-1/2 rounded-full border border-surface"
            style={{
              left: `${tooltipLeftPct}%`,
              top: `${(toY(hoverPoint.txKbps) / CHART_H) * 100}%`,
              background: colors.warning,
            }}
          />
        </>
      ) : null}
      {hoverPoint ? (
        <div
          className="pointer-events-none absolute top-2 z-[1] flex min-w-[120px] -translate-x-1/2 flex-col gap-1.5 rounded-md border border-border bg-surface px-3 py-2.5 text-sm/normal text-foreground shadow-sm rtl:[direction:rtl]"
          style={{ left: `${tooltipLeftPct}%` }}
          role="status"
        >
          <div className="text-center text-xs/normal text-muted-foreground tabular-nums">
            {timeLabel}
          </div>
          <div className="inline-flex items-center gap-1.5">
            <span
              className="inline-block size-2.5 rounded-[2px]"
              style={{ background: colors.success }}
            />
            <span>
              {rxLabel} <bdi>{fmt(hoverPoint.rxKbps)}</bdi>
            </span>
          </div>
          <div className="inline-flex items-center gap-1.5">
            <span
              className="inline-block size-2.5 rounded-[2px]"
              style={{ background: colors.warning }}
            />
            <span>
              {txLabel} <bdi>{fmt(hoverPoint.txKbps)}</bdi>
            </span>
          </div>
        </div>
      ) : null}
    </div>
  );
};
