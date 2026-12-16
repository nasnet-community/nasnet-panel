import React from 'react';
import { Card } from '@nasnet/ui';
import { cn } from '@nasnet-community/ui';

type Tone = 'primary' | 'info' | 'success' | 'warning';

const toneClass = (tone: Tone): string =>
  tone === 'info'
    ? 'bg-[rgba(37,99,235,0.14)] text-info'
    : tone === 'success'
      ? 'bg-[rgba(34,197,94,0.14)] text-success'
      : tone === 'warning'
        ? 'bg-[rgba(234,179,8,0.14)] text-warning'
        : 'bg-[rgba(239,199,41,0.18)] text-primary';

interface Props {
  icon: React.ReactNode;
  tone: Tone;
  label: string;
  children: React.ReactNode;
}

export function StatCard({ icon, tone, label, children }: Props) {
  return (
    <Card className="flex flex-col gap-2">
      <span className="inline-flex items-center gap-1.5 text-sm/normal font-medium text-muted-foreground">
        <div
          className={cn(
            'inline-flex size-7 items-center justify-center rounded-full',
            toneClass(tone),
          )}
        >
          {icon}
        </div>
        {label}
      </span>
      {children}
    </Card>
  );
}
