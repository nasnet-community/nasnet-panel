import React, { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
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
  searchable?: boolean;
  searchPlaceholder?: string;
  /** Max height of the option list in pixels; overrides the 240px default. */
  maxOptionsHeight?: number;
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
  const { t } = useTranslation('ui');
  const {
    options,
    value,
    onChange,
    placeholder = t('select.placeholder'),
    disabled,
    id,
    name,
    className,
    searchable = false,
    searchPlaceholder = t('select.searchPlaceholder'),
    maxOptionsHeight,
    'aria-label': ariaLabel,
    'aria-labelledby': ariaLabelledBy,
    multiple = false,
  } = props;

  const selectedValues: string[] = Array.isArray(value) ? value : value ? [value] : [];

  const emitChange = (nextValues: string[]) => {
    if (multiple) {
      (onChange as (v: string[]) => void)(nextValues);
    } else {
      (onChange as (v: string) => void)(nextValues[0] ?? '');
    }
  };

  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [activeIdx, setActiveIdx] = useState<number>(() =>
    Math.max(
      0,
      options.findIndex((o) => selectedValues.includes(o.value)),
    ),
  );
  const wrapperRef = useRef<HTMLDivElement | null>(null);
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const searchRef = useRef<HTMLInputElement | null>(null);
  const listboxId = useId();
  const triggerId = id ?? `${listboxId}-trigger`;

  const selectedOptions = options.filter((o) => selectedValues.includes(o.value));
  const triggerLabel =
    selectedOptions.length === 0
      ? placeholder
      : multiple && selectedOptions.length > 2
        ? t('select.selectedCount', { count: selectedOptions.length })
        : selectedOptions.map((o) => o.label).join(', ');

  const filteredOptions = useMemo(() => {
    if (!searchable || !query) return options;
    const q = query.toLowerCase();
    return options.filter((o) => o.label.toLowerCase().includes(q));
  }, [options, searchable, query]);

  useEffect(() => {
    if (!open) {
      setQuery('');
      return;
    }
    if (searchable) {
      searchRef.current?.focus();
    }
  }, [open, searchable]);

  useEffect(() => {
    if (activeIdx >= filteredOptions.length) {
      setActiveIdx(filteredOptions.length > 0 ? 0 : -1);
    }
  }, [filteredOptions.length, activeIdx]);

  const close = useCallback(() => {
    setOpen(false);
    triggerRef.current?.focus();
  }, []);

  const selectAt = (idx: number) => {
    const opt = filteredOptions[idx];
    if (!opt || opt.disabled) return;
    if (multiple) {
      const next = selectedValues.includes(opt.value)
        ? selectedValues.filter((v) => v !== opt.value)
        : [...selectedValues, opt.value];
      emitChange(next);
    } else {
      emitChange([opt.value]);
      close();
    }
  };

  const move = (delta: number) => {
    if (filteredOptions.length === 0) return;
    let next = activeIdx < 0 ? 0 : activeIdx;
    for (let i = 0; i < filteredOptions.length; i++) {
      next = (next + delta + filteredOptions.length) % filteredOptions.length;
      if (!filteredOptions[next].disabled) break;
    }
    setActiveIdx(next);
  };

  const handleNavKey = (e: React.KeyboardEvent, allowSpaceToSelect: boolean) => {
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
          setActiveIdx(filteredOptions.findIndex((o) => !o.disabled));
        }
        break;
      case 'End':
        if (open) {
          e.preventDefault();
          for (let i = filteredOptions.length - 1; i >= 0; i--) {
            if (!filteredOptions[i].disabled) {
              setActiveIdx(i);
              break;
            }
          }
        }
        break;
      case 'Enter':
        e.preventDefault();
        if (!open) setOpen(true);
        else selectAt(activeIdx);
        break;
      case ' ':
        if (!allowSpaceToSelect) return;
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

  const onTriggerKeyDown = (e: React.KeyboardEvent) => handleNavKey(e, true);
  const onSearchKeyDown = (e: React.KeyboardEvent) => handleNavKey(e, false);

  return (
    <Popover open={open} onOpenChange={(next) => (next ? setOpen(true) : setOpen(false))}>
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
            onKeyDown={onTriggerKeyDown}
          >
            <span
              className={cn(
                'flex min-w-0 flex-1 items-center gap-2 truncate',
                selectedOptions.length === 0 && 'text-muted-foreground',
              )}
            >
              {!multiple && selectedOptions[0]?.icon ? (
                <span className={OPTION_ICON} aria-hidden>
                  {selectedOptions[0].icon}
                </span>
              ) : null}
              {triggerLabel}
            </span>
            <ChevronDown
              aria-hidden
              className={cn(
                'size-4 shrink-0 text-muted-foreground transition-transform duration-(--dur-fast)',
                open && 'rotate-180',
              )}
            />
          </button>
          {name ? <input type="hidden" name={name} value={selectedValues.join(',')} /> : null}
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
              {searchable ? (
                <input
                  ref={searchRef}
                  type="text"
                  value={query}
                  onChange={(e) => {
                    setQuery(e.target.value);
                    setActiveIdx(0);
                  }}
                  onKeyDown={onSearchKeyDown}
                  placeholder={searchPlaceholder}
                  aria-label={t('select.searchAriaLabel')}
                  aria-controls={listboxId}
                  className={cn(fieldClasses, 'mb-1 h-8 px-2.5')}
                />
              ) : null}
              <ul
                id={listboxId}
                role="listbox"
                aria-labelledby={triggerId}
                className="m-0 max-h-60 list-none overflow-y-auto p-0"
                style={maxOptionsHeight ? { maxHeight: maxOptionsHeight } : undefined}
                tabIndex={-1}
              >
                {filteredOptions.length === 0 ? (
                  <li className="px-2.5 py-2 text-sm text-muted-foreground" role="presentation">
                    {t('select.noMatches')}
                  </li>
                ) : (
                  filteredOptions.map((opt, idx) => {
                    const selectedOpt = selectedValues.includes(opt.value);
                    const active = idx === activeIdx;
                    return (
                      <li
                        key={opt.value}
                        role="option"
                        aria-selected={selectedOpt}
                        aria-disabled={opt.disabled || undefined}
                        className={cn(
                          menuItemClasses,
                          active && 'bg-surface-alt',
                          selectedOpt && 'font-medium',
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
                        {selectedOpt ? (
                          <Check aria-hidden className="ms-auto size-3.5 !text-foreground" />
                        ) : null}
                      </li>
                    );
                  })
                )}
              </ul>
            </PopoverContent>
          ) : null}
        </div>
      </PopoverAnchor>
    </Popover>
  );
};
