import { useEffect, useRef, useState } from 'react';
import { ChevronDown } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { LANGUAGES, type LanguageInfo } from '../i18n';
import { useLanguage } from '../state/LanguageContext';
import { cn } from '@nasnet-community/ui';

const Flag = ({ lang }: { lang: LanguageInfo }) => (
  <img
    src={lang.flag}
    alt=""
    aria-hidden
    className="h-[15px] w-[22px] shrink-0 rounded-[2px] object-cover shadow-[0_0_0_1px_var(--border)]"
  />
);

// Dropdown with one entry per supported language, each labelled in its own script.
export function LanguageSwitcher() {
  const { t } = useTranslation('common');
  const { language, setLanguage } = useLanguage();
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const handlePointer = (e: PointerEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false);
    };
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false);
    };
    document.addEventListener('pointerdown', handlePointer);
    document.addEventListener('keydown', handleKey);
    return () => {
      document.removeEventListener('pointerdown', handlePointer);
      document.removeEventListener('keydown', handleKey);
    };
  }, [open]);

  return (
    <div className="relative inline-flex" ref={rootRef}>
      <button
        type="button"
        className="inline-flex h-9 cursor-pointer appearance-none items-center gap-1.5 rounded-md border border-border bg-surface px-2 text-muted-foreground transition-[background-color,border-color] duration-120 ease-out hover:bg-surface-alt focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary aria-expanded:border-primary aria-expanded:bg-surface-alt"
        // "true" means a menu too; it keeps this distinct from the router menu trigger.
        aria-haspopup="true"
        aria-expanded={open}
        aria-label={`${t('language.label')}: ${language.nativeName}`}
        onClick={() => setOpen((v) => !v)}
      >
        <Flag lang={language} />
        <ChevronDown
          size={14}
          aria-hidden
          className={open ? 'rotate-180 transition-transform duration-120 ease-out' : undefined}
        />
      </button>
      {open ? (
        <div
          className="absolute end-0 top-[calc(100%+6px)] z-20 flex min-w-[170px] flex-col gap-0.5 rounded-md border border-border bg-surface p-1 shadow-md"
          role="menu"
          aria-label={t('language.label')}
        >
          {LANGUAGES.map((lang) => (
            <button
              key={lang.code}
              type="button"
              role="menuitemradio"
              aria-checked={lang.code === language.code}
              lang={lang.code}
              className={cn(
                'flex cursor-pointer appearance-none items-center gap-2 rounded-sm border-0 bg-transparent px-3 py-2 text-start text-sm/normal text-foreground transition-colors duration-120 ease-out hover:bg-surface-alt focus-visible:bg-surface-alt focus-visible:outline-none',
                lang.code === language.code && 'bg-surface-alt font-semibold',
              )}
              onClick={() => {
                setLanguage(lang.code);
                setOpen(false);
              }}
            >
              <Flag lang={lang} />
              <span>{lang.nativeName}</span>
            </button>
          ))}
        </div>
      ) : null}
    </div>
  );
}
