import React, { useState } from 'react';
import { Button } from '@heroui/react';
import logoUrl from '../assets/logo.svg';
import { SetLanguage } from '../api/bindings';
import { useTranslation } from '../i18n/I18nContext';
import { Languages } from '../lib/icons';

interface WelcomeProps {
  onComplete: (lang: string) => void;
}

const languages = [
  { id: 'zh' as const, label: '简体中文', sub: 'Chinese' },
  { id: 'en' as const, label: 'English', sub: '英语' },
  { id: 'ru' as const, label: 'Русский', sub: '俄语' },
];

const Welcome: React.FC<WelcomeProps> = ({ onComplete }) => {
  const { setLanguage, t } = useTranslation();
  const [selected, setSelected] = useState<'zh' | 'en' | 'ru'>('zh');

  const handleStart = async () => {
    await SetLanguage(selected);
    localStorage.setItem('language', selected);
    setLanguage(selected);
    onComplete(selected);
  };

  return (
    <div className="fixed inset-0 z-[100] flex items-center justify-center bg-background p-6">
      <div
        className="flex w-full max-w-[28rem] flex-col items-center gap-10 text-center"
        style={{ animation: 'ss-fade-in 0.5s ease' }}
      >
        <div className="flex flex-col items-center gap-3">
          <img
            src={logoUrl}
            alt="logo"
            className="mb-6 h-20 w-20"
            style={{
              filter: 'drop-shadow(0 25px 50px rgba(0, 0, 0, 0.25))',
              animation: 'welcome-pulse 2s cubic-bezier(0.4, 0, 0.6, 1) infinite',
            }}
          />
          <h1 className="text-[1.875rem] font-bold tracking-tight text-foreground">
            {t('welcome.title')}
          </h1>
          <p className="text-muted">{t('welcome.subtitle')}</p>
        </div>

        <div className="grid w-full grid-cols-3 gap-3">
          {languages.map((lang) => {
            const active = selected === lang.id;
            return (
              <Button
                key={lang.id}
                variant={active ? 'outline' : 'tertiary'}
                className={
                  active
                    ? 'flex-col border-2 border-accent bg-accent-soft py-4 text-accent-soft-foreground'
                    : 'flex-col border-2 border-separator py-4 text-muted hover:border-accent'
                }
                onPress={() => { setSelected(lang.id); setLanguage(lang.id); }}
              >
                <span className="mb-1 flex items-center gap-1 text-lg font-medium">
                  <Languages size={18} />
                  {lang.label}
                </span>
                <span className="text-xs opacity-60">{lang.sub}</span>
              </Button>
            );
          })}
        </div>

        <style>{`
          @keyframes welcome-pulse {
            0%, 100% { opacity: 1; }
            50% { opacity: 0.5; }
          }
        `}</style>

        <Button fullWidth className="py-3 font-semibold" onPress={handleStart}>
          {t('welcome.start')}
        </Button>
      </div>
    </div>
  );
};

export default Welcome;
