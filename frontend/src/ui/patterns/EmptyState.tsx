import React from 'react';

export interface EmptyStateProps {
  title: string;
  description?: string;
  actions?: React.ReactNode;
  icon?: React.ReactNode;
}

export const EmptyState: React.FC<EmptyStateProps> = ({ title, description, actions, icon }) => (
  <div className="flex flex-col items-center gap-3 rounded-lg border border-dashed border-border bg-surface px-6 py-12 text-center">
    {icon}
    <h2 className="text-xl font-semibold">{title}</h2>
    {description ? (
      <p className="max-w-[480px] text-sm text-muted-foreground">{description}</p>
    ) : null}
    {actions ? <div className="mt-3 flex gap-2">{actions}</div> : null}
  </div>
);
