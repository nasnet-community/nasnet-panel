import React from 'react';
import {
  Antenna,
  ArrowDown,
  ArrowLeftRight,
  ArrowUp,
  Cable,
  EthernetPort,
  Gauge,
  type LucideIcon,
  Network,
  PlugZap,
  RotateCw,
  Smartphone,
  Usb,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useFormat } from '../../utils/useFormat';
import { Tooltip } from '@nasnet/ui';
import type { ResolvedSlot, SlotKind } from './types';
import { POWER_ACTION, statusLabel } from './mapPorts';
import { cx } from './utils';

const ICONS: Partial<Record<SlotKind, LucideIcon>> = {
  ethernet: EthernetPort,
  usb: Usb,
  power: PlugZap,
  reset: RotateCw,
  sim: Smartphone,
  antenna: Antenna,
};

const SOCKET =
  'inline-flex h-[38px] w-11 items-center justify-center rounded-sm border bg-transparent transition-[color,border-color] duration-(--dur-fast) ease-[ease-out]';
// The socket's colours when its status does not tint it.
const SOCKET_NEUTRAL = 'border-border text-muted-foreground';

const SFP_BOX = 'w-14 text-xs/normal font-semibold tracking-[0.04em]';

// Port tone classes; the hover/focus shades apply when the socket sits in an interactive slot (group).
const UP =
  'border-[color-mix(in_srgb,var(--success)_55%,var(--border))] text-success group-hover:border-[color-mix(in_srgb,var(--success)_55%,#000)] group-hover:text-[color-mix(in_srgb,var(--success)_55%,#000)] group-focus-visible:border-[color-mix(in_srgb,var(--success)_55%,#000)] group-focus-visible:text-[color-mix(in_srgb,var(--success)_55%,#000)]';
const RATE_DEGRADED =
  'border-[color-mix(in_srgb,var(--warning)_55%,var(--border))] text-warning group-hover:border-[color-mix(in_srgb,var(--warning)_55%,#000)] group-hover:text-[color-mix(in_srgb,var(--warning)_55%,#000)] group-focus-visible:border-[color-mix(in_srgb,var(--warning)_55%,#000)] group-focus-visible:text-[color-mix(in_srgb,var(--warning)_55%,#000)]';
const RATE_BAD =
  'border-[color-mix(in_srgb,var(--destructive)_55%,var(--border))] text-destructive group-hover:border-[color-mix(in_srgb,var(--destructive)_55%,#000)] group-hover:text-[color-mix(in_srgb,var(--destructive)_55%,#000)] group-focus-visible:border-[color-mix(in_srgb,var(--destructive)_55%,#000)] group-focus-visible:text-[color-mix(in_srgb,var(--destructive)_55%,#000)]';
const DIMMED = `${SOCKET_NEUTRAL} opacity-75`;
const ABSENT = `${SOCKET_NEUTRAL} border-dashed opacity-40`;

// Hovering any other interactive slot tints its socket border towards the primary colour.
const HOVER_PRIMARY = 'group-hover:border-[color-mix(in_srgb,var(--primary)_60%,var(--border))]';
const ACTION_REBOOT =
  'group-hover:border-warning group-hover:text-warning group-focus-visible:border-warning group-focus-visible:text-warning';
const ACTION_SHUTDOWN =
  'group-hover:border-destructive group-hover:text-destructive group-focus-visible:border-destructive group-focus-visible:text-destructive';

const STATUS_PORT_CLASS = {
  up: UP,
  disabled: DIMMED,
  absent: ABSENT,
  down: DIMMED,
} as const;

const statusClass = (slot: ResolvedSlot): string | undefined => {
  if (slot.kind !== 'ethernet' && slot.kind !== 'sfp') return undefined;
  if (slot.status === 'up') {
    if (slot.rateTone === 'degraded') return RATE_DEGRADED;
    if (slot.rateTone === 'bad') return RATE_BAD;
  }
  return STATUS_PORT_CLASS[slot.status];
};

// The hover/focus look of a socket inside a clickable slot.
const interactiveClass = (slot: ResolvedSlot, status: string | undefined): string | undefined => {
  if (slot.kind === 'reset') return ACTION_REBOOT;
  if (slot.kind === 'power') return ACTION_SHUTDOWN;
  if (status === UP || status === RATE_DEGRADED || status === RATE_BAD) return undefined;
  return HOVER_PRIMARY;
};

const SLOT = 'flex w-12 flex-col items-center gap-1';
const INTERACTIVE =
  'group m-0 cursor-pointer appearance-none border-none bg-transparent p-0 text-inherit [font:inherit] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary';
const SLOT_LABEL = 'text-xs/normal whitespace-nowrap text-muted-foreground';
const HOVER_ROW = 'inline-flex items-center gap-1.5';

const testId = (slot: ResolvedSlot): string => {
  const action = POWER_ACTION[slot.kind];
  if (action) return `diagram-${action}`;
  return `port-${slot.ifaceName ?? slot.id}`;
};

export interface PortSlotProps {
  slot: ResolvedSlot;
  onActivate?: (slot: ResolvedSlot) => void;
}

export const PortSlot: React.FC<PortSlotProps> = ({ slot, onActivate }) => {
  const { t } = useTranslation('overview');
  const format = useFormat();
  // The reset button's printed label is prose; the other non-port labels (DC, USB, SIM, LTE) are not.
  const fixedLabel = slot.kind === 'reset' ? t('ports.rebootLabel') : (slot.label ?? slot.kind);
  const Icon = ICONS[slot.kind] ?? Cable;
  const isSfp = slot.kind === 'sfp';
  const isPort = slot.kind === 'ethernet' || slot.kind === 'sfp';

  const status = statusClass(slot);
  const clickable = isPort || slot.interactive;
  const socket = (
    <span
      className={cx(
        SOCKET,
        isSfp && SFP_BOX,
        status ?? SOCKET_NEUTRAL,
        clickable && interactiveClass(slot, status),
      )}
      aria-hidden
    >
      {isSfp ? (slot.label ?? 'SFP') : <Icon size={20} />}
    </span>
  );

  if (isPort) {
    return (
      <span className="group/wrap relative inline-flex">
        <button
          type="button"
          className={cx(SLOT, INTERACTIVE, slot.badge === 'poe' && 'relative')}
          data-testid={testId(slot)}
          data-status={slot.status}
          aria-label={slot.tooltip}
          onClick={() => onActivate?.(slot)}
        >
          {socket}
          <span className={SLOT_LABEL}>{slot.label ?? slot.ifaceName}</span>
        </button>
        <span
          className="pointer-events-none absolute top-[calc(100%+8px)] left-1/2 z-[100] flex -translate-x-1/2 -translate-y-1 flex-col gap-1 rounded-md border border-border bg-surface px-3 py-2 text-xs/normal whitespace-nowrap text-foreground opacity-0 shadow-md transition-[opacity,translate] duration-(--dur-fast) ease-[ease-out] group-focus-within/wrap:translate-y-0 group-focus-within/wrap:opacity-100 group-hover/wrap:translate-y-0 group-hover/wrap:opacity-100"
          aria-hidden
        >
          <span className={cx(HOVER_ROW, '[&_svg]:text-muted-foreground')}>
            <Network size={13} aria-hidden />
            {slot.ifaceName ?? slot.id}
          </span>
          <span className={cx(HOVER_ROW, '[&_svg]:text-muted-foreground')}>
            <Gauge size={13} aria-hidden />
            {statusLabel(slot.status, t)}
            {slot.mtu ? ` · ${slot.mtu} MTU` : ''}
          </span>
          {slot.linkSpeed ? (
            <span className={cx(HOVER_ROW, '[&_svg]:text-muted-foreground')}>
              <ArrowLeftRight size={13} aria-hidden />
              {slot.linkSpeed}
            </span>
          ) : null}
          {slot.rxLabel ? (
            <span className={cx(HOVER_ROW, '[&_svg]:text-success')}>
              <ArrowDown size={13} aria-hidden />
              {format.sizeLabel(slot.rxLabel)}
            </span>
          ) : null}
          {slot.txLabel ? (
            <span className={cx(HOVER_ROW, '[&_svg]:text-destructive')}>
              <ArrowUp size={13} aria-hidden />
              {format.sizeLabel(slot.txLabel)}
            </span>
          ) : null}
        </span>
      </span>
    );
  }

  if (slot.interactive) {
    return (
      <Tooltip label={slot.tooltip} placement="bottom">
        <button
          type="button"
          className={cx(SLOT, INTERACTIVE)}
          data-testid={testId(slot)}
          data-status={slot.status}
          aria-label={slot.tooltip}
          onClick={() => onActivate?.(slot)}
        >
          {socket}
          <span className={SLOT_LABEL}>{fixedLabel}</span>
        </button>
      </Tooltip>
    );
  }

  return (
    <span className={SLOT}>
      {socket}
      <span className={SLOT_LABEL}>{fixedLabel}</span>
    </span>
  );
};
