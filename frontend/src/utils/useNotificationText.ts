import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import type { AppNotification } from '../api';

const PANEL_SOURCE = 'panel';

// The text to show for a notification. The panel's own are translated by their code; a plugin's,
// or one with a code this version doesn't know, keep the text they came with.
export function useNotificationText() {
  const { t, i18n } = useTranslation('tools');

  return useCallback(
    (n: AppNotification) => {
      const translate = (part: 'title' | 'message', fallback: string) => {
        const key = `notifications.messages.${n.code ?? ''}.${part}`;
        if (!n.code || !i18n.exists(key, { ns: 'tools' })) return fallback;
        return String(t(key as never, n.params as never));
      };
      return {
        title: translate('title', n.title),
        message: translate('message', n.message),
        source:
          n.source === PANEL_SOURCE ? t('notifications.fromPanel') : (n.sourceName ?? n.source),
      };
    },
    [t, i18n],
  );
}
