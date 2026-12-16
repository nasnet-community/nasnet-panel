import React, { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Dialog as UIDialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@nasnet-community/ui';
import { Button } from '../primitives/Button';

export interface DialogProps {
  open: boolean;
  onClose: () => void;
  title?: string;
  description?: string;
  children?: React.ReactNode;
  footer?: React.ReactNode;
  size?: 'sm' | 'md' | 'lg';
  labelledBy?: string;
}

export const Dialog: React.FC<DialogProps> = ({
  open,
  onClose,
  title,
  description,
  children,
  footer,
  size = 'md',
  labelledBy,
}) => (
  <UIDialog open={open} onOpenChange={(next) => (next ? undefined : onClose())}>
    <DialogContent
      size={size}
      showCloseButton={false}
      // Closed dialogs leave at once, so the next dialog is the only one on screen.
      // Block layout as before: the header and footer keep their own margins and
      // the body's child margins collapse, with no gap added between children.
      className="block data-[state=closed]:animate-none"
      // Without a title, an element elsewhere in the dialog names it.
      {...(!title && labelledBy ? { 'aria-labelledby': labelledBy } : {})}
      {...(!description ? { 'aria-describedby': undefined } : {})}
    >
      {title || description ? (
        <DialogHeader className="mb-4 pe-0">
          {title ? <DialogTitle id={labelledBy}>{title}</DialogTitle> : null}
          {description ? <DialogDescription>{description}</DialogDescription> : null}
        </DialogHeader>
      ) : null}
      {children}
      {footer ? <DialogFooter className="mt-6 flex-row justify-end">{footer}</DialogFooter> : null}
    </DialogContent>
  </UIDialog>
);

export interface ConfirmDialogProps {
  open: boolean;
  title: string;
  description?: string;
  confirmLabel?: string;
  cancelLabel?: string;
  destructive?: boolean;
  confirmVariant?: React.ComponentProps<typeof Button>['variant'];
  children?: React.ReactNode;
  /** When this returns a promise, both buttons stay disabled until it settles. */
  onConfirm: () => void | Promise<unknown>;
  onCancel: () => void;
}

export const ConfirmDialog: React.FC<ConfirmDialogProps> = ({
  open,
  title,
  description,
  confirmLabel,
  cancelLabel,
  destructive,
  confirmVariant,
  children,
  onConfirm,
  onCancel,
}) => {
  const { t } = useTranslation('ui');
  // The ref blocks a second click that lands before the pending state re-renders.
  const pendingRef = useRef(false);
  const [pending, setPending] = useState(false);

  const confirm = () => {
    if (pendingRef.current) return;
    const result = onConfirm();
    if (!(result instanceof Promise)) return;
    pendingRef.current = true;
    setPending(true);
    const settle = () => {
      pendingRef.current = false;
      setPending(false);
    };
    result.then(settle, settle);
  };

  return (
    <Dialog
      open={open}
      onClose={() => (pendingRef.current ? undefined : onCancel())}
      title={title}
      description={description}
      size="sm"
      footer={
        <>
          <Button variant="ghost" onClick={onCancel} disabled={pending}>
            {cancelLabel ?? t('dialog.cancel')}
          </Button>
          <Button
            variant={confirmVariant ?? (destructive ? 'danger' : 'primary')}
            onClick={confirm}
            loading={pending}
          >
            {confirmLabel ?? t('dialog.confirm')}
          </Button>
        </>
      }
    >
      {children}
    </Dialog>
  );
};
