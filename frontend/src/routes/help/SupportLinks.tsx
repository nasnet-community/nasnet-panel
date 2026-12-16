import type { ReactNode } from 'react';
import { BookOpen, Bug, ExternalLink, Send } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { cn } from '@nasnet-community/ui';
import { useLanguage } from '../../state/LanguageContext';
import { GITHUB_ISSUES_URL, TELEGRAM_SUPPORT_URL, userGuideUrl } from './links';

interface LinkCardProps {
  href: string;
  icon: ReactNode;
  iconClassName: string;
  title: string;
  description: string;
}

function LinkCard({ href, icon, iconClassName, title, description }: LinkCardProps) {
  return (
    <a
      className="flex items-center gap-3 rounded-md border border-border bg-surface px-4 py-3 text-foreground! no-underline transition-[border-color,background-color,translate,box-shadow] duration-150 ease-[ease] hover:-translate-y-px hover:bg-surface-alt hover:shadow-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
      href={href}
      target="_blank"
      rel="noopener noreferrer"
    >
      <span
        className={cn(
          'flex size-9 shrink-0 items-center justify-center rounded-md text-white',
          iconClassName,
        )}
        aria-hidden
      >
        {icon}
      </span>
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="text-sm/normal font-semibold">{title}</span>
        <span className="text-xs/normal text-muted-foreground">{description}</span>
      </span>
      <ExternalLink size={14} aria-hidden className="rtl-flip shrink-0 text-muted-foreground" />
    </a>
  );
}

export function SupportLinks() {
  const { t } = useTranslation('tools');
  const { language } = useLanguage();
  return (
    <div className="grid grid-cols-[repeat(auto-fit,minmax(220px,1fr))] gap-3">
      <LinkCard
        href={`${userGuideUrl(language.code)}/`}
        icon={<BookOpen size={18} />}
        iconClassName="bg-[#0ea5e9]"
        title={t('help.links.knowledgeBase')}
        description={t('help.links.knowledgeBaseDesc')}
      />
      <LinkCard
        href={TELEGRAM_SUPPORT_URL}
        icon={<Send size={18} />}
        iconClassName="bg-[#229ed9]"
        title={t('help.links.telegram')}
        description={t('help.links.telegramDesc')}
      />
      <LinkCard
        href={GITHUB_ISSUES_URL}
        icon={<Bug size={18} />}
        iconClassName="bg-[#1b1f24]"
        title={t('help.links.github')}
        description={t('help.links.githubDesc')}
      />
    </div>
  );
}
