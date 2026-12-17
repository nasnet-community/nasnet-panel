import React from 'react';
import { useTranslation } from 'react-i18next';
import { Toaster, toast } from '@nasnet-community/ui';
import { useAppTheme } from '../../state/ThemeContext';
import { useLanguage } from '../../state/LanguageContext';

export type ToastTone = 'info' | 'success' | 'warning' | 'danger';

interface ToastInput {
  title: string;
  description?: string;
  tone: ToastTone;
  durationMs?: number;
}

const KIND = { info: 'info', success: 'success', warning: 'warning', danger: 'error' } as const;

const notify = ({ title, description, tone, durationMs }: ToastInput) => {
  toast[KIND[tone]](title, { description, duration: durationMs ?? 4500 });
};

/** Mounts the toast area once at the app root. */
export const ToastProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { t } = useTranslation('ui');
  const { resolved } = useAppTheme();
  const { language } = useLanguage();
  return (
    <>
      {children}
      <Toaster theme={resolved} dir={language.dir} containerAriaLabel={t('toast.regionLabel')} />
    </>
  );
};

// One shared object, so callers can list it in effect dependencies.
const api = { notify };

/** Kept for existing callers; `toast` from @nasnet-community/ui works anywhere. */
export const useToast = () => api;
