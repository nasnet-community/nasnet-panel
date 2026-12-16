import React from 'react';
import { Globe, Laptop, SatelliteDish, Server, Wifi } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { cn } from '@nasnet-community/ui';

const FADE = 'transition-opacity duration-240 ease-[ease] motion-reduce:transition-none';
const EMPHASIZED = cn('opacity-100', FADE);
const DIMMED = cn('opacity-20', FADE);
const TRACK =
  'fill-none stroke-primary/55 stroke-[1.5] [stroke-dasharray:4_4] [stroke-linecap:round]';

interface NodeBadge {
  icon: React.ReactNode;
  label: string;
}

interface NodeProps {
  left: string;
  top: string;
  icon: React.ReactNode;
  label: string;
  sublabel?: string;
  sublabelIcon?: React.ReactNode;
  badge?: NodeBadge;
  selected?: boolean;
  branch?: 'domestic' | 'starlink' | 'common';
  focus?: DualLinkFlowProps['focus'];
}

function emphasisClass(
  branch: NodeProps['branch'],
  focus: DualLinkFlowProps['focus'],
): string | undefined {
  if (!focus || branch === 'common') return undefined;
  return focus === branch ? EMPHASIZED : DIMMED;
}

const Node: React.FC<NodeProps> = ({
  left,
  top,
  icon,
  label,
  sublabel,
  sublabelIcon,
  badge,
  selected,
  branch,
  focus,
}) => (
  <div
    className={cn(
      'pointer-events-none absolute flex -translate-x-1/2 -translate-y-1/2 items-center justify-center',
      emphasisClass(branch, focus),
    )}
    style={{ left, top }}
  >
    <div
      className={cn(
        'flex size-14 items-center justify-center text-muted-foreground transition-colors duration-240 ease-[ease]',
        selected && 'text-success',
      )}
    >
      {icon}
    </div>
    <div className="absolute top-[calc(100%+4px)] left-1/2 flex -translate-x-1/2 flex-col items-center gap-px">
      <div className="text-xs/normal font-semibold tracking-[0.02em] whitespace-nowrap text-foreground">
        {label}
      </div>
      {sublabel ? (
        <div className="mt-px inline-flex items-center gap-1 text-xs/normal tracking-[0.02em] whitespace-nowrap text-muted-foreground">
          (
          {sublabelIcon ? (
            <span className="inline-flex items-center text-muted-foreground">{sublabelIcon}</span>
          ) : null}
          {sublabel})
        </div>
      ) : null}
      {badge ? (
        <div className="mt-0.5 inline-flex items-center gap-1 text-xs/normal font-semibold tracking-[0.04em] whitespace-nowrap text-success uppercase">
          {badge.icon}
          <span>{badge.label}</span>
        </div>
      ) : null}
    </div>
  </div>
);

const dotDelays = [0, 0.9, 1.8];
const DOT_DUR = 2.8;

const Dots: React.FC<{ pathId: string; prefix: string }> = ({ pathId, prefix }) => (
  <>
    {dotDelays.map((d) => (
      <circle
        key={`${prefix}-${d}`}
        r="3"
        opacity="0"
        className="fill-success [filter:drop-shadow(0_0_4px_color-mix(in_srgb,var(--success)_80%,transparent))] motion-reduce:hidden"
      >
        <animate
          attributeName="opacity"
          values="0;1;1;0"
          keyTimes="0;0.1;0.9;1"
          dur={`${DOT_DUR}s`}
          begin={`${d}s`}
          repeatCount="indefinite"
        />
        <animateMotion dur={`${DOT_DUR}s`} repeatCount="indefinite" begin={`${d}s`}>
          <mpath href={`#${pathId}`} />
        </animateMotion>
      </circle>
    ))}
  </>
);

export interface DualLinkFlowProps {
  ariaLabel?: string;
  focus?: 'domestic' | 'starlink';
  starlinkInterface?: string;
  domesticInterface?: string;
  starlinkInterfaceIcon?: React.ReactNode;
  domesticInterfaceIcon?: React.ReactNode;
  starlinkBadge?: NodeBadge;
}

export const DualLinkFlow: React.FC<DualLinkFlowProps> = ({
  ariaLabel,
  focus,
  starlinkInterface,
  domesticInterface,
  starlinkInterfaceIcon,
  domesticInterfaceIcon,
  starlinkBadge,
}) => {
  const { t } = useTranslation('ui');
  const domesticEmph = emphasisClass('domestic', focus);
  const starlinkEmph = emphasisClass('starlink', focus);
  // Absolutely positioned diagram drawn left to right in SVG; it does not mirror in RTL.
  const wrapClass = cn(
    'relative aspect-[5/2] max-h-full w-[min(100%,720px)] origin-center transition-[transform,transform-origin] duration-[520ms] ease-[cubic-bezier(0.2,0.8,0.2,1)] [direction:ltr] will-change-[transform,transform-origin] motion-reduce:transition-none',
    focus === 'starlink' && '[transform:scale(1.3)] origin-[75%_24%]',
    focus === 'domestic' && '[transform:scale(1.3)] origin-[75%_76%]',
  );
  return (
    <div className={wrapClass} role="img" aria-label={ariaLabel ?? t('dualLinkFlow.ariaLabel')}>
      <svg
        className="absolute inset-0 size-full overflow-visible"
        viewBox="0 0 500 200"
        preserveAspectRatio="none"
        aria-hidden="true"
      >
        <defs>
          <marker
            id="dual-arrow"
            viewBox="0 0 10 10"
            refX="0"
            refY="5"
            markerWidth="5"
            markerHeight="5"
            orient="auto"
          >
            <path d="M0,0 L10,5 L0,10 z" className="fill-primary/55" />
          </marker>
        </defs>

        <path id="dl-stem" d="M 78 100 L 128 100" className={TRACK} markerEnd="url(#dual-arrow)" />
        <g className={starlinkEmph}>
          <path
            id="dl-top-arm"
            d="M 178 92 L 280 52"
            className={TRACK}
            markerEnd="url(#dual-arrow)"
          />
          <path
            id="dl-top-row"
            d="M 330 48 L 412 48"
            className={TRACK}
            markerEnd="url(#dual-arrow)"
          />
          <Dots pathId="dl-top-arm" prefix="topArm" />
          <Dots pathId="dl-top-row" prefix="topRow" />
        </g>
        <g className={domesticEmph}>
          <path
            id="dl-bottom-arm"
            d="M 178 108 L 280 148"
            className={TRACK}
            markerEnd="url(#dual-arrow)"
          />
          <path
            id="dl-bottom-row"
            d="M 330 152 L 412 152"
            className={TRACK}
            markerEnd="url(#dual-arrow)"
          />
          <Dots pathId="dl-bottom-arm" prefix="bottomArm" />
          <Dots pathId="dl-bottom-row" prefix="bottomRow" />
        </g>
        <Dots pathId="dl-stem" prefix="stem" />
      </svg>

      <Node
        left="10%"
        top="50%"
        icon={<Laptop size={32} strokeWidth={1.75} />}
        label={t('dualLinkFlow.user')}
        branch="common"
        focus={focus}
      />
      <Node
        left="30%"
        top="50%"
        icon={<Wifi size={32} strokeWidth={1.75} />}
        label={t('dualLinkFlow.router')}
        branch="common"
        focus={focus}
      />
      <Node
        left="61%"
        top="24%"
        icon={<SatelliteDish size={32} strokeWidth={1.75} />}
        label={t('dualLinkFlow.starlink')}
        sublabel={starlinkInterface}
        sublabelIcon={starlinkInterfaceIcon}
        badge={starlinkBadge}
        selected={Boolean(starlinkInterface)}
        branch="starlink"
        focus={focus}
      />
      <Node
        left="88%"
        top="24%"
        icon={<Server size={32} strokeWidth={1.75} />}
        label={t('dualLinkFlow.foreignSite')}
        branch="starlink"
        focus={focus}
      />
      <Node
        left="61%"
        top="76%"
        icon={<Globe size={32} strokeWidth={1.75} />}
        label={t('dualLinkFlow.domesticWan')}
        sublabel={domesticInterface}
        sublabelIcon={domesticInterfaceIcon}
        selected={Boolean(domesticInterface)}
        branch="domestic"
        focus={focus}
      />
      <Node
        left="88%"
        top="76%"
        icon={<Server size={32} strokeWidth={1.75} />}
        label={t('dualLinkFlow.domesticSite')}
        branch="domestic"
        focus={focus}
      />
    </div>
  );
};
