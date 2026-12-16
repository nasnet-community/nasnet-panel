import { useTranslation } from 'react-i18next';
import { Code, Textarea } from '@nasnet/ui';

interface Props {
  editing: boolean;
  script: string;
  onScriptChange: (value: string) => void;
}

export function ScriptEditor({ editing, script, onScriptChange }: Props) {
  const { t } = useTranslation('easyConfig');
  if (editing) {
    return (
      <Textarea
        data-testid="easy-config-script"
        className="max-h-[480px] min-h-[280px] overflow-auto font-mono text-[12px] leading-[1.55] whitespace-pre"
        value={script}
        onChange={(e) => onScriptChange(e.target.value)}
        spellCheck={false}
        aria-label={t('review.scriptAria')}
      />
    );
  }
  return <Code data-testid="easy-config-script">{script}</Code>;
}
