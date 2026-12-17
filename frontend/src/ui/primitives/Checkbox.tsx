import React, { useId } from 'react';
import { Checkbox as UICheckbox, Switch as UISwitch, cn } from '@nasnet-community/ui';

export interface CheckboxProps {
  checked?: boolean;
  defaultChecked?: boolean;
  onCheckedChange?: (checked: boolean) => void;
  disabled?: boolean;
  label?: React.ReactNode;
  id?: string;
  name?: string;
  className?: string;
  'aria-label'?: string;
  'aria-describedby'?: string;
  'aria-controls'?: string;
  'aria-expanded'?: boolean;
}

const LabelWrap: React.FC<{
  id: string;
  label?: React.ReactNode;
  className?: string;
  disabled?: boolean;
  children: React.ReactNode;
}> = ({ id, label, className, disabled, children }) =>
  label || className ? (
    <div
      className={cn(
        'inline-flex items-center gap-2 text-base text-foreground',
        disabled && 'opacity-60',
        className,
      )}
    >
      {children}
      {label ? (
        <label htmlFor={id} className={cn('cursor-pointer', disabled && 'cursor-not-allowed')}>
          {label}
        </label>
      ) : null}
    </div>
  ) : (
    <>{children}</>
  );

export const Checkbox = React.forwardRef<HTMLButtonElement, CheckboxProps>(function Checkbox(
  { label, className, id, onCheckedChange, ...rest },
  ref,
) {
  const auto = useId();
  const controlId = id ?? auto;
  return (
    <LabelWrap id={controlId} label={label} className={className} disabled={rest.disabled}>
      <UICheckbox
        ref={ref}
        id={controlId}
        onCheckedChange={onCheckedChange ? (v) => onCheckedChange(v === true) : undefined}
        {...rest}
      />
    </LabelWrap>
  );
});

export const Switch = React.forwardRef<HTMLButtonElement, CheckboxProps>(function Switch(
  { label, className, id, ...rest },
  ref,
) {
  const auto = useId();
  const controlId = id ?? auto;
  return (
    <LabelWrap id={controlId} label={label} className={className} disabled={rest.disabled}>
      <UISwitch ref={ref} id={controlId} {...rest} />
    </LabelWrap>
  );
});
