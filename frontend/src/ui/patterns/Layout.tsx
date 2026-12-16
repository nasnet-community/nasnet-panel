import React from 'react';
import { cn } from '@nasnet-community/ui';

type Div = React.HTMLAttributes<HTMLDivElement>;

const makeDiv = (base: string, displayName: string): React.FC<Div> => {
  const Component: React.FC<Div> = ({ className, ...rest }) => (
    <div className={cn(base, className)} {...rest} />
  );
  Component.displayName = displayName;
  return Component;
};

export const PageShell = makeDiv(
  'mx-auto flex w-full max-w-[1280px] flex-col gap-6 p-6',
  'PageShell',
);

export const PageHeader: React.FC<React.HTMLAttributes<HTMLElement>> = ({ className, ...rest }) => (
  <header className={cn('flex flex-wrap items-start justify-between gap-4', className)} {...rest} />
);

export const PageTitle: React.FC<React.HTMLAttributes<HTMLHeadingElement>> = ({
  className,
  children,
  ...rest
}) => (
  <h1 className={cn('text-2xl font-semibold', className)} {...rest}>
    {children}
  </h1>
);

export const PageSubtitle: React.FC<React.HTMLAttributes<HTMLParagraphElement>> = ({
  className,
  ...rest
}) => <p className={cn('mt-1 text-sm text-muted-foreground', className)} {...rest} />;

export const PageActions = makeDiv('flex flex-wrap gap-2', 'PageActions');
export const SectionGrid = makeDiv(
  'grid w-full grid-cols-[repeat(auto-fit,minmax(240px,1fr))] gap-4',
  'SectionGrid',
);

interface StackProps extends Div {
  $gap?: string;
}

export const Stack: React.FC<StackProps> = ({ $gap, className, style, ...rest }) => (
  <div
    className={cn('flex w-full flex-col gap-4', className)}
    style={$gap ? { gap: $gap, ...style } : style}
    {...rest}
  />
);

interface InlineProps extends Div {
  $gap?: string;
  $align?: React.CSSProperties['alignItems'];
  $justify?: React.CSSProperties['justifyContent'];
}

export const Inline: React.FC<InlineProps> = ({
  $gap,
  $align,
  $justify,
  className,
  style,
  ...rest
}) => {
  const dyn: React.CSSProperties = {};
  if ($gap) dyn.gap = $gap;
  if ($align) dyn.alignItems = $align;
  if ($justify) dyn.justifyContent = $justify;
  return (
    <div
      className={cn('flex w-full flex-wrap items-center justify-start gap-2', className)}
      style={{ ...dyn, ...style }}
      {...rest}
    />
  );
};

export const ActionsRow = makeDiv('flex w-full flex-wrap justify-end gap-2', 'ActionsRow');

export const Divider: React.FC<React.HTMLAttributes<HTMLHRElement>> = ({ className, ...rest }) => (
  <hr className={cn('m-0 border-0 border-t border-border', className)} {...rest} />
);

export const SectionHeading: React.FC<React.HTMLAttributes<HTMLHeadingElement>> = ({
  className,
  children,
  ...rest
}) => (
  <h3
    className={cn(
      'mb-3 text-xs font-semibold uppercase tracking-[0.14em] text-muted-foreground',
      className,
    )}
    {...rest}
  >
    {children}
  </h3>
);

export const Code: React.FC<React.HTMLAttributes<HTMLPreElement>> = ({ className, ...rest }) => (
  <pre
    className={cn(
      'max-h-[420px] overflow-auto whitespace-pre-wrap rounded-md border border-border bg-background p-4 font-mono text-xs leading-[1.55] text-foreground',
      className,
    )}
    {...rest}
  />
);
