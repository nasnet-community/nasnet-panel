import React, { useCallback, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Check, ChevronDown } from 'lucide-react';
import {
  Popover,
  PopoverAnchor,
  PopoverContent,
  cn,
  fieldClasses,
  menuItemClasses,
} from '@nasnet-community/ui';
import { Combobox } from '@nasnet-community/ui/command';

export interface SelectOption {
  value: string;
  label: string;
  description?: string;
  disabled?: boolean;
  /** Decorative image shown before the label, e.g. a flag. */
  icon?: React.ReactNode;
}

interface BaseSelectProps {
  options: SelectOption[];
  placeholder?: string;
  disabled?: boolean;
  id?: string;
  name?: string;
  className?: string;
  /** Adds a search box; searchable and multiple selects use @nasnet-community/ui's Combobox. */
  searchable?: boolean;
  searchPlaceholder?: string;
  /** Classes for the option list of a searchable select, e.g. a shorter `max-h-32`. */
  listClassName?: string;
  'aria-label'?: string;
  'aria-labelledby'?: string;
}

export interface SingleSelectProps extends BaseSelectProps {
  multiple?: false;
  value: string;
  onChange: (value: string) => void;
}

export interface MultipleSelectProps extends BaseSelectProps {
  multiple: true;
  value: string[];
  onChange: (value: string[]) => void;
}

export type SelectProps = SingleSelectProps | MultipleSelectProps;

const OPTION_ICON = 'inline-flex shrink-0 [&_img]:block [&_svg]:block';

export const Select: React.FC<SelectProps> = (props) => {
  const { searchable, multiple } = props;
  return searchable || multiple ? (
    <SearchableSelect {...props} />
  ) : (
    <ListboxSelect {...(props as ListboxSelectProps)} />
  );
};

const SearchableSelect: React.FC<SelectProps> = ({
  options,
  value,
  onChange,
  multiple,
  placeholder,
  searchPlaceholder,
  disabled,
  className,
  listClassName,
  id,
  name,
  'aria-label': ariaLabel,
  'aria-labelledby': ariaLabelledBy,
}) => {
  const { t } = useTranslation('ui');
  const common = {
    options,
    placeholder: placeholder ?? t('select.placeholder'),
    searchPlaceholder: searchPlaceholder ?? t('select.searchPlaceholder'),
    empty: t('select.noMatches'),
    clearLabel: t('select.clear'),
    disabled,
    className,
    listClassName,
    id,
    name,
    'aria-label': ariaLabel,
    'aria-labelledby': ariaLabelledBy,
  };
  // Destructuring loses the union's narrowing, so the multiple branch casts.
  return multiple ? (
    <Combobox
      {...common}
      multiple
      value={value as string[]}
      onValueChange={onChange as (value: string[]) => void}
      selectedLabel={(count) => t('select.selectedCount', { count })}
    />
  ) : (
    <Combobox
      {...common}
      value={(value as string) || null}
      // Choosing the selected option again keeps it, as the listbox select does.
      onValueChange={(next) => {
        if (next !== null) (onChange as (value: string) => void)(next);
      }}
    />
  );
};

type ListboxSelectProps = Omit<
  SingleSelectProps,
  'multiple' | 'searchable' | 'searchPlaceholder' | 'listClassName'
>;

const ListboxSelect: React.FC<ListboxSelectProps> = ({
  options,
  value,
  onChange,
  placeholder,
  disabled,
  id,
  name,
  className,
  'aria-label': ariaLabel,
  'aria-labelledby': ariaLabelledBy,
}) => {
  const { t } = useTranslation('ui');
  const [open, setOpen] = useState(false);
  const [activeIdx, setActiveIdx] = useState<number>(() =>
    Math.max(
      0,
      options.findIndex((o) => o.value === value),
    ),
  );
  const wrapperRef = useRef<HTMLDivElement | null>(null);
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const listboxId = useId();
  const triggerId = id ?? `${listboxId}-trigger`;

  const selected = options.find((o) => o.value === value);

  useEffect(() => {
    if (activeIdx >= options.length) {
      setActiveIdx(options.length > 0 ? 0 : -1);
    }
  }, [options.length, activeIdx]);

  const close = useCallback(() => {
    setOpen(false);
    triggerRef.current?.focus();
  }, []);

  const selectAt = (idx: number) => {
    const opt = options[idx];
    if (!opt || opt.disabled) return;
    onChange(opt.value);
    close();
  };

  const move = (delta: number) => {
    if (options.length === 0) return;
    let next = activeIdx < 0 ? 0 : activeIdx;
    for (let i = 0; i < options.length; i++) {
      next = (next + delta + options.length) % options.length;
      if (!options[next].disabled) break;
    }
    setActiveIdx(next);
  };

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (disabled) return;
    switch (e.key) {
      case 'ArrowDown':
        e.preventDefault();
        if (!open) setOpen(true);
        else move(1);
        break;
      case 'ArrowUp':
        e.preventDefault();
        if (!open) setOpen(true);
        else move(-1);
        break;
      case 'Home':
        if (open) {
          e.preventDefault();
          setActiveIdx(options.findIndex((o) => !o.disabled));
        }
        break;
      case 'End':
        if (open) {
          e.preventDefault();
          for (let i = options.length - 1; i >= 0; i--) {
            if (!options[i].disabled) {
              setActiveIdx(i);
              break;
            }
          }
        }
        break;
      case 'Enter':
      case ' ':
        e.preventDefault();
        if (!open) setOpen(true);
        else selectAt(activeIdx);
        break;
      case 'Escape':
        if (open) {
          e.preventDefault();
          close();
        }
        break;
      case 'Tab':
        if (open) setOpen(false);
        break;
    }
  };

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverAnchor asChild>
        <div ref={wrapperRef} className={cn('relative w-full', className)}>
          <button
            ref={triggerRef}
            type="button"
            id={triggerId}
            role="combobox"
            aria-haspopup="listbox"
            aria-expanded={open}
            aria-controls={listboxId}
            aria-label={ariaLabel}
            aria-labelledby={ariaLabelledBy}
            disabled={disabled}
            className={cn(
              fieldClasses,
              'flex h-9 cursor-pointer items-center justify-between gap-2 px-3 text-start',
              open && 'border-ring',
            )}
            onClick={() => !disabled && setOpen((o) => !o)}
            onKeyDown={onKeyDown}
          >
            <span
              className={cn(
                'flex min-w-0 flex-1 items-center gap-2 truncate',
                !selected && 'text-muted-foreground',
              )}
            >
              {selected?.icon ? (
                <span className={OPTION_ICON} aria-hidden>
                  {selected.icon}
                </span>
              ) : null}
              {selected ? selected.label : (placeholder ?? t('select.placeholder'))}
            </span>
            <ChevronDown
              aria-hidden
              className={cn(
                'size-4 shrink-0 text-muted-foreground transition-transform duration-(--dur-fast)',
                open && 'rotate-180',
              )}
            />
          </button>
          {name ? <input type="hidden" name={name} value={value} /> : null}
          {/* A Radix popover, so the menu works inside dialogs: it nests in their
          focus trap and outside-click handling instead of fighting them. */}
          {open ? (
            <PopoverContent
              // The listbox inside carries the semantics; this is no dialog.
              role="presentation"
              align="start"
              sideOffset={4}
              className="w-(--radix-popover-trigger-width) p-1 data-[state=closed]:animate-none"
              onOpenAutoFocus={(e) => e.preventDefault()}
              onCloseAutoFocus={(e) => e.preventDefault()}
              onInteractOutside={(e) => {
                if (wrapperRef.current?.contains(e.target as Node)) e.preventDefault();
              }}
            >
              <ul
                id={listboxId}
                role="listbox"
                aria-labelledby={triggerId}
                className="m-0 max-h-60 list-none overflow-y-auto p-0"
                tabIndex={-1}
              >
                {options.map((opt, idx) => {
                  const isSelected = opt.value === value;
                  return (
                    <li
                      key={opt.value}
                      role="option"
                      aria-selected={isSelected}
                      aria-disabled={opt.disabled || undefined}
                      className={cn(
                        menuItemClasses,
                        idx === activeIdx && 'bg-surface-alt',
                        isSelected && 'font-medium',
                        opt.disabled && 'pointer-events-none opacity-50',
                      )}
                      onMouseEnter={() => !opt.disabled && setActiveIdx(idx)}
                      onMouseDown={(e) => {
                        e.preventDefault();
                        selectAt(idx);
                      }}
                    >
                      {opt.icon ? (
                        <span className={OPTION_ICON} aria-hidden>
                          {opt.icon}
                        </span>
                      ) : null}
                      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                        <span>{opt.label}</span>
                        {opt.description ? (
                          <span className="text-sm text-muted-foreground">{opt.description}</span>
                        ) : null}
                      </span>
                      {isSelected ? (
                        <Check aria-hidden className="ms-auto size-3.5 !text-foreground" />
                      ) : null}
                    </li>
                  );
                })}
              </ul>
            </PopoverContent>
          ) : null}
        </div>
      </PopoverAnchor>
    </Popover>
  );
};
