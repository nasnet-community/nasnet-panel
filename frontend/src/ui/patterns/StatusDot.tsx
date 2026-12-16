import React from 'react';
import { StatusDot as UIStatusDot } from '@nasnet-community/ui';

type Status = 'online' | 'offline' | 'degraded' | 'unknown';

export interface StatusDotProps extends React.HTMLAttributes<HTMLSpanElement> {
  $status: Status;
  $size?: number;
}

export const StatusDot: React.FC<StatusDotProps> = ({ $status, $size, style, ...rest }) => (
  <UIStatusDot
    status={$status}
    style={$size ? { width: `${$size}px`, height: `${$size}px`, ...style } : style}
    {...rest}
  />
);
