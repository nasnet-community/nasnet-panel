import { cn } from '@nasnet-community/ui';
import { useState } from 'react';
import { createPortal } from 'react-dom';
import { useTranslation } from 'react-i18next';
import { Button, FormError, Input, Label, Select } from '@nasnet/ui';
import type { SchedulerResponse, UpdateSchedulerRequest } from '../../api';
import { useLanguage } from '../../state/LanguageContext';
import {
  DEFAULT_COUNTRY,
  DOMESTIC_COUNTRIES,
  INTERVAL_PRESETS,
  MAX_INTERVAL_DAYS,
  countryFlag,
  countryName,
  intervalDays,
  toTimeInput,
} from './schedule';

const headerActionsClass =
  'flex shrink-0 items-center gap-2 max-[768px]:shrink max-[768px]:flex-wrap';
const scheduleActionsClass =
  'flex gap-2 self-end max-[768px]:flex-[1_1_100%] max-[768px]:justify-end';
const scheduleFieldClass = 'min-w-[160px] flex-[0_1_200px] max-[768px]:flex-[1_1_100%]';

const CUSTOM = 'custom';

/** Only the parts the user changed. */
export interface DomesticSettingsChange {
  schedule?: UpdateSchedulerRequest;
  country?: string;
}

interface Props {
  /** Null when the router has no update scheduler; the schedule fields are then hidden. */
  scheduler: SchedulerResponse | null;
  /** The router's country, or null when the backend cannot report it (then the default). */
  country: string | null;
  disabled?: boolean;
  /** Where Save and Cancel render, e.g. the card header; they stay inside the form when null. */
  actionsContainer?: HTMLElement | null;
  onSubmit: (change: DomesticSettingsChange) => Promise<void>;
}

const FORM_ID = 'domestic-settings-form';

function initialValues(scheduler: SchedulerResponse | null) {
  if (!scheduler) return { choice: '7', customDays: '', time: '12:00' };
  const days = intervalDays(scheduler.interval);
  const preset = days !== null && (INTERVAL_PRESETS as readonly number[]).includes(days);
  return {
    choice: preset ? String(days) : CUSTOM,
    customDays: days !== null && !preset ? String(days) : '',
    // Empty for a start time the input cannot show (e.g. `startup`), which then stays as it is.
    time: toTimeInput(scheduler.startTime),
  };
}

/** Edits the country, interval and start time in place; the parent remounts it after a save. */
export function DomesticScheduleForm({
  scheduler,
  country,
  disabled,
  actionsContainer,
  onSubmit,
}: Props) {
  const { t } = useTranslation('tools');
  const { intlLocale } = useLanguage();
  const initial = initialValues(scheduler);
  const [choice, setChoice] = useState(initial.choice);
  const [customDays, setCustomDays] = useState(initial.customDays);
  const [time, setTime] = useState(initial.time);
  const [touched, setTouched] = useState(false);
  const [busy, setBusy] = useState(false);
  const savedCountry = country ?? DEFAULT_COUNTRY;
  const [countryValue, setCountryValue] = useState(savedCountry);

  const days = choice === CUSTOM ? Number(customDays) : Number(choice);
  const intervalDirty = choice !== initial.choice || customDays !== initial.customDays;
  const timeDirty = time !== initial.time;
  const daysError =
    !intervalDirty || choice !== CUSTOM
      ? null
      : !/^\d+$/.test(customDays.trim()) || days < 1 || days > MAX_INTERVAL_DAYS
        ? t('settings.domestic.form.daysInvalid', { max: MAX_INTERVAL_DAYS })
        : null;
  const timeError =
    !timeDirty || /^\d{2}:\d{2}$/.test(time) ? null : t('settings.domestic.form.timeInvalid');
  const scheduleDirty = !!scheduler && (intervalDirty || timeDirty);
  const countryDirty = countryValue !== savedCountry;
  const dirty = scheduleDirty || countryDirty;

  // Keep a code the router already uses even when it is not in the list.
  const countryCodes: string[] = [...DOMESTIC_COUNTRIES];
  if (!countryCodes.includes(savedCountry)) countryCodes.push(savedCountry);
  const countryOptions = countryCodes.map((code) => ({
    value: code,
    label: `${countryName(code, intlLocale)} (${code})`,
    // Flags are not mirrored in RTL; keep the hoist side, where Cuba's and China's stars are.
    icon: (
      <img
        src={countryFlag(code)}
        alt=""
        // Iran's emblem sits in the middle, so its flag is cropped around the centre.
        className={cn(
          'h-3.5 w-5 rounded-[2px] object-cover object-left shadow-[0_0_0_1px_var(--border)]',
          code === 'IR' && 'object-center',
        )}
      />
    ),
  }));
  const locked = disabled || busy;

  const options = [
    ...INTERVAL_PRESETS.map((value) => ({
      value: String(value),
      label: t('settings.domestic.every', { count: value }),
    })),
    { value: CUSTOM, label: t('settings.domestic.form.custom') },
  ];

  const reset = () => {
    setCountryValue(savedCountry);
    setChoice(initial.choice);
    setCustomDays(initial.customDays);
    setTime(initial.time);
    setTouched(false);
  };

  const submit = async () => {
    setTouched(true);
    if (scheduleDirty && (daysError || timeError)) return;
    setBusy(true);
    try {
      await onSubmit({
        ...(scheduleDirty
          ? {
              schedule: {
                ...(intervalDirty ? { interval: `${days}d` } : {}),
                ...(timeDirty ? { startTime: `${time}:00` } : {}),
              },
            }
          : {}),
        ...(countryDirty ? { country: countryValue } : {}),
      });
    } catch {
      // The caller shows the error toast and keeps the edits.
    } finally {
      setBusy(false);
    }
  };

  const actions = (
    <div className={actionsContainer ? headerActionsClass : scheduleActionsClass}>
      {dirty ? (
        <Button
          type="button"
          size={actionsContainer ? 'sm' : undefined}
          variant="ghost"
          onClick={reset}
          disabled={busy}
        >
          {t('common.cancel')}
        </Button>
      ) : null}
      <Button
        type="submit"
        form={FORM_ID}
        size={actionsContainer ? 'sm' : undefined}
        variant="success"
        disabled={locked || !dirty}
      >
        {busy ? t('settings.domestic.form.saving') : t('settings.domestic.form.save')}
      </Button>
    </div>
  );

  return (
    <form
      id={FORM_ID}
      className="flex flex-wrap items-start gap-3"
      data-testid="domestic-schedule-form"
      onSubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
    >
      <Label as="div" className={scheduleFieldClass}>
        <span>{t('settings.domestic.country')}</span>
        <Select
          aria-label={t('settings.domestic.country')}
          value={countryValue}
          onChange={setCountryValue}
          options={countryOptions}
          disabled={locked}
        />
      </Label>
      {scheduler ? (
        <>
          <Label as="div" className={scheduleFieldClass}>
            <span>{t('settings.domestic.interval')}</span>
            <Select
              aria-label={t('settings.domestic.interval')}
              value={choice}
              onChange={setChoice}
              options={options}
              disabled={locked}
            />
          </Label>
          {choice === CUSTOM ? (
            <Label className={scheduleFieldClass}>
              <span>{t('settings.domestic.form.days')}</span>
              <Input
                type="number"
                inputMode="numeric"
                min={1}
                max={MAX_INTERVAL_DAYS}
                value={customDays}
                onChange={(e) => setCustomDays(e.target.value)}
                onBlur={() => setTouched(true)}
                dir="ltr"
                disabled={locked}
                aria-invalid={touched && !!daysError}
              />
              {touched && daysError ? <FormError>{daysError}</FormError> : null}
            </Label>
          ) : null}
          <Label className={scheduleFieldClass}>
            <span>{t('settings.domestic.startTime')}</span>
            <Input
              type="time"
              value={time}
              onChange={(e) => setTime(e.target.value)}
              dir="ltr"
              disabled={locked}
              aria-invalid={touched && !!timeError}
            />
            {touched && timeError ? <FormError>{timeError}</FormError> : null}
          </Label>
        </>
      ) : null}
      {actionsContainer ? createPortal(actions, actionsContainer) : actions}
    </form>
  );
}
