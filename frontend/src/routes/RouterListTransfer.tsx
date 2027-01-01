import { useRef, type ChangeEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Download, Upload } from 'lucide-react';
import { Button, useToast } from '@nasnet/ui';
import { useLanguage } from '../state/LanguageContext';
import { useRouterStore } from '../state/RouterStoreContext';
import { useAppTheme } from '../state/ThemeContext';
import {
  MAX_EXPORT_BYTES,
  newRoutersFrom,
  parsePanelExport,
  serializePanelExport,
} from '../state/panelExport';
import { saveBlob } from '../utils/saveBlob';

export function RouterListTransfer() {
  const { t } = useTranslation('routerList');
  const toast = useToast();
  const { routers, upsertRouter } = useRouterStore();
  const { preference, setPreference } = useAppTheme();
  const { language, setLanguage } = useLanguage();
  const fileInputRef = useRef<HTMLInputElement>(null);

  const exportList = () => {
    const text = serializePanelExport(routers, { theme: preference, language: language.code });
    const date = new Date().toISOString().slice(0, 10);
    saveBlob(`nasnet-panel-routers-${date}.json`, new Blob([text], { type: 'application/json' }));
    toast.notify({
      title: t('transfer.exported'),
      description: t('transfer.exportedHint'),
      tone: 'success',
    });
  };

  const importFile = async (event: ChangeEvent<HTMLInputElement>) => {
    const input = event.target;
    const file = input.files?.[0];
    if (!file) return;
    const text = file.size <= MAX_EXPORT_BYTES ? await file.text().catch(() => '') : '';
    // Clear the input so picking the same file again still fires a change event.
    input.value = '';

    const data = parsePanelExport(text);
    if (!data) {
      toast.notify({
        title: t('transfer.invalid'),
        description: t('transfer.invalidHint'),
        tone: 'danger',
      });
      return;
    }

    const added = newRoutersFrom(data, routers);
    added.forEach(upsertRouter);
    toast.notify({
      title: t('transfer.imported'),
      description:
        added.length > 0
          ? t('transfer.importedCount', { count: added.length })
          : t('transfer.importedNone'),
      tone: 'success',
    });
    setPreference(data.preferences.theme);
    setLanguage(data.preferences.language);
  };

  return (
    <div className="flex shrink-0 items-center gap-2">
      <Button size="sm" variant="secondary" onClick={() => fileInputRef.current?.click()}>
        <Upload size={14} aria-hidden /> {t('transfer.import')}
      </Button>
      <input
        ref={fileInputRef}
        type="file"
        accept=".json,application/json"
        hidden
        data-testid="router-list-file-input"
        onChange={(event) => {
          void importFile(event);
        }}
      />
      <Button size="sm" variant="secondary" disabled={routers.length === 0} onClick={exportList}>
        <Download size={14} aria-hidden /> {t('transfer.export')}
      </Button>
    </div>
  );
}
