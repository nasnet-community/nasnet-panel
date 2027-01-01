import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import type { AppNotification } from '../api';

const PANEL_SOURCE = 'panel';
// Starts the codes of the problems the router checks found.
const PROBLEM_PREFIX = 'check.';

export const isOpenProblem = (n: AppNotification) =>
  n.source === PANEL_SOURCE && Boolean(n.code?.startsWith(PROBLEM_PREFIX)) && !n.resolvedAt;

// The text to show for a notification, translated by its code. A plugin's codes are looked up under
// its id, so it can't use the text of the panel or of another plugin.
export function useNotificationText() {
  const { t, i18n } = useTranslation('tools');

  return useCallback(
    (n: AppNotification) => {
      const fromPanel = n.source === PANEL_SOURCE;
      const problem =
        fromPanel && n.code?.startsWith(PROBLEM_PREFIX)
          ? `diagnostics.checks.findings.${n.code.slice(PROBLEM_PREFIX.length)}`
          : undefined;
      if (problem && i18n.exists(`${problem}.title`, { ns: 'tools' })) {
        const linkKey = `diagnostics.checks.links.${n.params?.link}`;
        const replace = {
          link: i18n.exists(linkKey, { ns: 'tools' }) ? String(t(linkKey as never)) : '',
        };
        const description = String(t(`${problem}.description` as never, { replace } as never));
        return {
          title: String(t(`${problem}.title` as never, { replace } as never)),
          message: n.params?.items ? `${description}\n${n.params.items}` : description,
          source: t('notifications.fromPanel'),
        };
      }
      const scope = fromPanel
        ? `notifications.messages.${n.code}`
        : `notifications.plugins.${n.source}.${n.code}`;
      const translate = (part: 'title' | 'message') => {
        const key = `${scope}.${part}`;
        if (!n.code || !i18n.exists(key, { ns: 'tools' })) return undefined;
        // `replace` keeps the params apart from i18next's own options.
        return String(t(key as never, { replace: n.params ?? {} } as never));
      };
      const title = translate('title');
      const unknown = !title && !n.title;
      return {
        title: title ?? (n.title || t('notifications.unknown.title')),
        message:
          translate('message') ??
          (unknown ? t('notifications.unknown.message', { code: n.code ?? '' }) : n.message),
        source: fromPanel ? t('notifications.fromPanel') : (n.sourceName ?? n.source),
      };
    },
    [t, i18n],
  );
}
