import React from 'react';
import { Progress as UIProgress } from '@nasnet-community/ui';
import { useFormat } from '../../utils/useFormat';

export type ProgressTone = 'primary' | 'success' | 'warning' | 'danger' | 'info';

export interface ProgressProps {
  value: number;
  max?: number;
  label?: string;
  tone?: ProgressTone;
}

export const Progress: React.FC<ProgressProps> = ({
  value,
  max = 100,
  label,
  tone = 'primary',
}) => {
  const format = useFormat();
  const pct = (value / max) * 100;
  const clamped = Math.min(100, Math.max(0, pct));
  return (
    <div className="flex w-full flex-col gap-1.5">
      {label ? (
        <div className="flex justify-between text-sm text-muted-foreground">
          <span>{label}</span>
          <span>{format.percent(Math.round(pct) / 100)}</span>
        </div>
      ) : null}
      <UIProgress
        value={clamped}
        tone={tone === 'danger' ? 'destructive' : tone}
        aria-valuenow={value}
        aria-valuemax={max}
        aria-label={label}
      />
    </div>
  );
};
