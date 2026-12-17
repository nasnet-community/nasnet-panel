import React from 'react';
import { Badge as UIBadge } from '@nasnet-community/ui';

type Tone = 'neutral' | 'success' | 'warning' | 'danger' | 'info' | 'primary';

export interface BadgeProps extends React.HTMLAttributes<HTMLSpanElement> {
  tone?: Tone;
}

export const Badge: React.FC<BadgeProps> = ({ tone = 'neutral', ...rest }) => (
  <UIBadge variant={tone === 'danger' ? 'destructive' : tone} {...rest} />
);
