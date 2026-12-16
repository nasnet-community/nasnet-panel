import React from 'react';
import { useTranslation } from 'react-i18next';
import { cn } from '@nasnet-community/ui';

const DOT =
  'absolute top-1/2 size-1.5 -translate-x-1/2 -translate-y-1/2 animate-ec-flow-dot rounded-full bg-success shadow-[0_0_8px_color-mix(in_srgb,var(--success)_80%,transparent)] motion-reduce:hidden';

export interface FlowNode {
  id: string;
  icon: React.ReactNode;
  label: string;
  sublabel?: string;
  sublabelIcon?: React.ReactNode;
  selected?: boolean;
  badge?: { icon: React.ReactNode; label: string };
}

export interface FlowDiagramProps {
  nodes: FlowNode[];
  ariaLabel?: string;
}

export const FlowDiagram: React.FC<FlowDiagramProps> = ({ nodes, ariaLabel }) => {
  const { t } = useTranslation('ui');
  return (
    <div
      className="flex w-full items-center justify-center gap-1"
      role="img"
      aria-label={ariaLabel ?? t('flowDiagram.ariaLabel')}
    >
      {nodes.map((node, i) => (
        <React.Fragment key={node.id}>
          <div className="flex shrink-0 flex-col items-center gap-1">
            <div
              className={cn(
                'flex size-14 items-center justify-center text-muted-foreground transition-colors duration-240 ease-[ease]',
                node.selected && 'text-success',
              )}
            >
              {node.icon}
            </div>
            <div className="text-xs/normal font-semibold tracking-[0.02em] text-foreground">
              {node.label}
            </div>
            {node.sublabel ? (
              <div className="mt-0.5 inline-flex items-center gap-1 text-xs/normal tracking-[0.02em] text-muted-foreground">
                (
                {node.sublabelIcon ? (
                  <span className="inline-flex items-center text-muted-foreground">
                    {node.sublabelIcon}
                  </span>
                ) : null}
                {node.sublabel})
              </div>
            ) : null}
            {node.badge ? (
              <div className="mt-0.5 inline-flex items-center gap-1 text-xs/normal font-semibold tracking-[0.04em] whitespace-nowrap text-success uppercase">
                {node.badge.icon}
                <span>{node.badge.label}</span>
              </div>
            ) : null}
          </div>
          {i < nodes.length - 1 ? (
            // Nodes reverse in RTL, so mirror the arrow and dots to keep them pointing at the next node.
            <div
              className="relative mb-[15px] h-3.5 flex-[0_0_130px] rtl:-scale-x-100"
              aria-hidden="true"
            >
              <div className="absolute top-1/2 right-3 left-0 h-0.5 -translate-y-1/2 bg-[linear-gradient(to_right,var(--primary)_0_6px,transparent_6px_12px)] bg-[length:12px_2px] bg-repeat-x opacity-55" />
              <div className="absolute top-1/2 right-0 size-0 -translate-y-1/2 border-y-4 border-l-[7px] border-y-transparent border-l-primary/55" />
              <span className={DOT} />
              <span className={cn(DOT, '[animation-delay:0.9s]')} />
              <span className={cn(DOT, '[animation-delay:1.8s]')} />
            </div>
          ) : null}
        </React.Fragment>
      ))}
    </div>
  );
};
