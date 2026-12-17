import React, { useId } from 'react';
import { RadioGroup as UIRadioGroup, RadioGroupItem, cn } from '@nasnet-community/ui';

export interface RadioOption {
  value: string;
  label: string;
  description?: string;
  content?: React.ReactNode;
}

export interface RadioGroupProps {
  name: string;
  value: string;
  options: RadioOption[];
  onChange: (value: string) => void;
  orientation?: 'row' | 'column';
  ariaLabel?: string;
  onOptionHover?: (value: string | null) => void;
}

// Each option is a bordered card: optional preview content on top, then the
// radio with its title and description. The checked card gets a green border.
export const RadioGroup: React.FC<RadioGroupProps> = ({
  name,
  value,
  options,
  onChange,
  orientation = 'row',
  ariaLabel,
  onOptionHover,
}) => {
  const baseId = useId();
  return (
    <UIRadioGroup
      name={name}
      value={value}
      onValueChange={onChange}
      aria-label={ariaLabel}
      className={cn(
        'grid grid-cols-1 gap-3',
        orientation === 'row' && 'grid-cols-[repeat(auto-fit,minmax(220px,1fr))]',
      )}
    >
      {options.map((opt) => {
        const id = `${baseId}-${opt.value}`;
        const checked = opt.value === value;
        return (
          <label
            key={opt.value}
            htmlFor={id}
            className={cn(
              'flex cursor-pointer flex-col gap-2 rounded-md border border-border bg-surface p-3 transition-colors duration-(--dur-fast) hover:border-border-strong',
              checked && 'border-success hover:border-success',
            )}
            onMouseEnter={onOptionHover ? () => onOptionHover(opt.value) : undefined}
            onMouseLeave={onOptionHover ? () => onOptionHover(null) : undefined}
          >
            {opt.content ? (
              <div className="flex min-h-[130px] w-full items-center">{opt.content}</div>
            ) : null}
            <div className="flex items-start gap-2">
              <RadioGroupItem id={id} value={opt.value} className="mt-0.5 size-[18px] border-2" />
              <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="font-medium text-foreground">{opt.label}</span>
                {opt.description ? (
                  <span className="text-sm text-muted-foreground">{opt.description}</span>
                ) : null}
              </div>
            </div>
          </label>
        );
      })}
    </UIRadioGroup>
  );
};
