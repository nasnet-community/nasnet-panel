import React from 'react';
import { Tooltip as UITooltip, TooltipContent, TooltipTrigger, cn } from '@nasnet-community/ui';

export interface TooltipProps {
  label: string;
  children: React.ReactElement;
  placement?: 'top' | 'bottom';
  className?: string;
}

// The trigger is a wrapping span, so the tooltip still shows over disabled
// buttons, which get no pointer events of their own.
export const Tooltip: React.FC<TooltipProps> = ({
  label,
  children,
  placement = 'top',
  className,
}) => (
  <UITooltip>
    <TooltipTrigger asChild>
      <span className={cn('inline-flex', className)}>{children}</span>
    </TooltipTrigger>
    <TooltipContent side={placement}>{label}</TooltipContent>
  </UITooltip>
);
