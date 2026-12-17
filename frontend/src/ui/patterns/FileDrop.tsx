import React, { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { cn } from '@nasnet-community/ui';

export interface FileDropProps {
  accept?: string;
  label?: string;
  hint?: string;
  onFile: (file: File, text: string) => void;
}

export const FileDrop: React.FC<FileDropProps> = ({
  accept = '.rsc,text/plain',
  label,
  hint,
  onFile,
}) => {
  const { t } = useTranslation('ui');
  const [dragging, setDragging] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);

  const consume = async (file: File) => {
    const text = await file.text();
    onFile(file, text);
  };

  return (
    <label
      className={cn(
        'flex cursor-pointer flex-col items-center justify-center gap-2 rounded-lg border-2 border-dashed border-border bg-surface p-8 text-center text-muted-foreground transition-colors duration-(--dur-fast) focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-ring',
        dragging && 'border-ring bg-surface-alt',
      )}
      onDragOver={(e) => {
        e.preventDefault();
        setDragging(true);
      }}
      onDragLeave={() => setDragging(false)}
      onDrop={(e) => {
        e.preventDefault();
        setDragging(false);
        const file = e.dataTransfer.files?.[0];
        if (file) void consume(file);
      }}
    >
      <span className="font-medium text-foreground">{label ?? t('fileDrop.label')}</span>
      {hint ? <span className="text-sm">{hint}</span> : null}
      <input
        ref={inputRef}
        type="file"
        className="hidden"
        accept={accept}
        aria-label={t('fileDrop.uploadAriaLabel')}
        onChange={(e) => {
          const file = e.target.files?.[0];
          if (file) void consume(file);
        }}
      />
    </label>
  );
};
