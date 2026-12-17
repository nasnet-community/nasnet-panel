import React from 'react';
import { Card } from '@nasnet/ui';
import { cn } from '@nasnet-community/ui';
import { ICON_TONE, toneClass, type Tone } from './utils';

interface Props {
  icon: React.ReactNode;
  tone: Tone;
  label: string;
  children: React.ReactNode;
}

export function StatCard({ icon, tone, label, children }: Props) {
  return (
    <Card className="flex flex-col gap-2">
      <span className="inline-flex items-center gap-1.5 text-xs/normal font-semibold tracking-[0.08em] text-muted-foreground uppercase">
        <div className={cn(ICON_TONE, toneClass(tone))}>{icon}</div>
        {label}
      </span>
      {children}
    </Card>
  );
}
