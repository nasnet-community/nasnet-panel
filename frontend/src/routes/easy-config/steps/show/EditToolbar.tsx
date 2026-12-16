import { Check, Pencil, RotateCcw } from 'lucide-react';
import { useTranslation } from 'react-i18next';

const ACTIONS = 'absolute end-3 top-3 z-[1] flex gap-1';
const ICON_BUTTON =
  'inline-flex size-8 cursor-pointer appearance-none items-center justify-center rounded-sm border border-border bg-transparent p-0 text-muted-foreground transition-[background,color,border-color] duration-120 ease-[ease-out] not-disabled:hover:border-muted-foreground not-disabled:hover:bg-surface-alt not-disabled:hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:cursor-not-allowed disabled:opacity-50';

interface Props {
  editing: boolean;
  edited: boolean;
  applied: boolean;
  onStartEdit: () => void;
  onDone: () => void;
  onReset: () => void;
}

export function EditToolbar({ editing, edited, applied, onStartEdit, onDone, onReset }: Props) {
  const { t } = useTranslation('easyConfig');
  if (!editing) {
    return (
      <div className={ACTIONS}>
        <button
          type="button"
          className={ICON_BUTTON}
          onClick={onStartEdit}
          disabled={applied}
          aria-label={t('review.editScript')}
          title={t('review.editScript')}
        >
          <Pencil size={16} />
        </button>
      </div>
    );
  }
  return (
    <div className={ACTIONS}>
      {edited ? (
        <button
          type="button"
          className={ICON_BUTTON}
          onClick={onReset}
          aria-label={t('review.resetAria')}
          title={t('review.resetTitle')}
        >
          <RotateCcw size={16} />
        </button>
      ) : null}
      <button
        type="button"
        className={ICON_BUTTON}
        onClick={onDone}
        aria-label={t('review.doneEditing')}
        title={t('review.doneEditing')}
      >
        <Check size={16} />
      </button>
    </div>
  );
}
