import React from 'react';
import { cn } from '@nasnet-community/ui';

export { Input, Textarea } from '@nasnet-community/ui';

interface LabelProps extends React.LabelHTMLAttributes<HTMLLabelElement> {
  as?: 'label' | 'div' | 'span';
}

// The panel's label wraps its field: caption on top, control below.
export const Label: React.FC<LabelProps> = ({ as = 'label', className, children, ...rest }) => {
  const Tag = as as 'label';
  return (
    <Tag
      className={cn('flex flex-col gap-1 text-sm font-medium text-muted-foreground', className)}
      {...rest}
    >
      {children}
    </Tag>
  );
};

export const FieldRow: React.FC<React.HTMLAttributes<HTMLDivElement>> = ({
  className,
  ...rest
}) => (
  <div
    className={cn('grid grid-cols-[repeat(auto-fit,minmax(240px,1fr))] gap-4', className)}
    {...rest}
  />
);

export const FieldStack: React.FC<React.HTMLAttributes<HTMLDivElement>> = ({
  className,
  ...rest
}) => <div className={cn('flex flex-col gap-3', className)} {...rest} />;

export const FormError: React.FC<React.HTMLAttributes<HTMLSpanElement>> = ({
  className,
  ...rest
}) => <span className={cn('text-sm text-destructive', className)} {...rest} />;
