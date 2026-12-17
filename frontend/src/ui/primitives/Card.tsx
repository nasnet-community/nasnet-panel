import React from 'react';
import { cn } from '@nasnet-community/ui';

export { CardAction, CardContent, CardDescription, CardTitle } from '@nasnet-community/ui';

// @nasnet-community/ui's card look with the panel's original box layout: a
// block body, and a flex-column header and footer spaced by margins. Pages
// override the header's flex direction, so it stays flex rather than grid.
export const Card = React.forwardRef<HTMLElement, React.HTMLAttributes<HTMLElement>>(function Card(
  { className, ...rest },
  ref,
) {
  // A <section>, so a card named with aria-labelledby is a region landmark.
  return (
    <section
      ref={ref}
      data-slot="card"
      className={cn(
        'rounded-lg border border-border bg-card p-6 text-card-foreground shadow-sm',
        className,
      )}
      {...rest}
    />
  );
});

export const CardHeader: React.FC<React.HTMLAttributes<HTMLDivElement>> = ({
  className,
  ...rest
}) => (
  <div data-slot="card-header" className={cn('mb-4 flex flex-col gap-1', className)} {...rest} />
);

export const CardFooter: React.FC<React.HTMLAttributes<HTMLDivElement>> = ({
  className,
  ...rest
}) => <div data-slot="card-footer" className={cn('mt-4 flex gap-2', className)} {...rest} />;
