import React from 'react';
import { useTranslation } from 'react-i18next';
import { Stepper as UIStepper } from '@nasnet-community/ui';

export interface StepperStep {
  id: string;
  title: string;
  description?: string;
}

export interface StepperProps {
  steps: StepperStep[];
  activeIndex: number;
  orientation?: 'horizontal' | 'vertical';
}

export const Stepper: React.FC<StepperProps> = (props) => {
  const { t } = useTranslation('ui');
  return <UIStepper aria-label={t('stepper.ariaLabel')} {...props} />;
};
