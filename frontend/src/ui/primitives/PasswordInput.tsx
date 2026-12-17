import React from 'react';
import { useTranslation } from 'react-i18next';
import { PasswordInput as UIPasswordInput } from '@nasnet-community/ui';

export type PasswordInputProps = Omit<React.InputHTMLAttributes<HTMLInputElement>, 'type'> & {
  showLabel?: string;
  hideLabel?: string;
};

export const PasswordInput = React.forwardRef<HTMLInputElement, PasswordInputProps>(
  function PasswordInput({ showLabel, hideLabel, ...rest }, ref) {
    const { t } = useTranslation('ui');
    return (
      <UIPasswordInput
        ref={ref}
        showLabel={showLabel ?? t('passwordInput.show')}
        hideLabel={hideLabel ?? t('passwordInput.hide')}
        {...rest}
      />
    );
  },
);
