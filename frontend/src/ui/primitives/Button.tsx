import React from 'react';
import { Button as UIButton, buttonVariants, cn } from '@nasnet-community/ui';

type Variant = 'primary' | 'secondary' | 'ghost' | 'danger' | 'success';
type Size = 'sm' | 'md' | 'lg';

export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: Variant;
  size?: Size;
  loading?: boolean;
}

export interface ButtonLinkProps extends React.AnchorHTMLAttributes<HTMLAnchorElement> {
  variant?: Variant;
  size?: Size;
}

// The panel's variant and size names, mapped onto @nasnet-community/ui's.
const VARIANT = {
  primary: 'default',
  secondary: 'secondary',
  ghost: 'ghost',
  danger: 'destructive',
  success: 'success',
} as const;
const SIZE = { sm: 'sm', md: 'default', lg: 'lg' } as const;

export const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(function Button(
  { variant = 'primary', size = 'md', ...rest },
  ref,
) {
  return <UIButton ref={ref} variant={VARIANT[variant]} size={SIZE[size]} {...rest} />;
});

// An anchor styled as a Button, for actions that navigate rather than act.
export const ButtonLink = React.forwardRef<HTMLAnchorElement, ButtonLinkProps>(function ButtonLink(
  { variant = 'primary', size = 'md', className, children, ...rest },
  ref,
) {
  return (
    <a
      ref={ref}
      className={cn(
        buttonVariants({ variant: VARIANT[variant], size: SIZE[size] }),
        'no-underline hover:no-underline',
        className,
      )}
      {...rest}
    >
      {children}
    </a>
  );
});
