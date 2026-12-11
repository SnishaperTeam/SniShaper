import React, { useEffect, useMemo, useState } from 'react';
import { NavLink } from 'react-router-dom';
import { Button, Drawer, Tooltip } from '@heroui/react';
import logoUrl from '../assets/logo.svg';
import {
  Activity,
  FileText,
  Link,
  Settings,
  Shield,
  RefreshCcw,
  Globe,
  Antenna,
  Info,
  Bolt,
  Share,
  Sun,
  Moon,
} from '../lib/icons';
import { useTranslation } from '../i18n/I18nContext';
import { SetAppearanceMode } from '../api/bindings';
import { useThemeMode } from '../theme/ThemeController';

const DRAWER_WIDTH = 240;

// Breakpoint (px) matching the previous MUI `md` breakpoint: at/above it the
// sidebar is permanent; below it collapses into a temporary drawer.
const WIDE_QUERY = '(min-width: 900px)';

const useIsWide = () => {
  const [isWide, setIsWide] = useState(() => window.matchMedia(WIDE_QUERY).matches);
  useEffect(() => {
    const mq = window.matchMedia(WIDE_QUERY);
    const onChange = () => setIsWide(mq.matches);
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);
  return isWide;
};

const getNavItems = (t: any) => [
  { path: '/dashboard', label: t('sidebar.dashboard'), icon: Activity },
  { path: '/proxies', label: t('sidebar.proxies'), icon: Globe },
  { path: '/subscriptions', label: t('sidebar.subscriptions'), icon: Share },
  { path: '/rules', label: t('sidebar.rules'), icon: Shield },
  { path: '/routing', label: t('sidebar.routing'), icon: RefreshCcw },
  { path: '/dns', label: t('sidebar.dns'), icon: Antenna },
  { path: '/evolution', label: t('evolution.title'), icon: Bolt },
  { path: '/logs', label: t('sidebar.logs'), icon: FileText },
  { path: '/connections', label: t('sidebar.connections'), icon: Link },
  { path: '/settings', label: t('sidebar.settings'), icon: Settings },
  { path: '/about', label: t('sidebar.about'), icon: Info },
];

const SidebarContent: React.FC<{ onNavigate?: () => void }> = ({ onNavigate }) => {
  const { t } = useTranslation();
  const { mode, setMode } = useThemeMode();
  const navItems = useMemo(() => getNavItems(t), [t]);

  return (
    <div className="flex h-full flex-col">
      <div className="flex items-center gap-3 border-b border-separator p-4">
        <img src={logoUrl} alt="SniShaper" width={32} height={32} style={{ objectFit: 'contain' }} />
        <span className="truncate text-[0.9375rem] font-bold tracking-[0.12em]">SniShaper</span>
      </div>

      <nav
        aria-label={t('sidebar.nav_label')}
        className="flex flex-1 flex-col gap-1 overflow-y-auto px-2 py-2"
      >
        {navItems.map((item) => (
          <NavLink
            key={item.path}
            to={item.path}
            style={{ textDecoration: 'none', color: 'inherit' }}
            onClick={onNavigate}
          >
            {({ isActive }) => (
              <span
                className={[
                  'relative flex items-center gap-3 rounded-lg px-3 py-2 transition-colors',
                  isActive
                    ? 'bg-accent font-bold text-accent-foreground'
                    : 'font-medium text-muted hover:bg-surface-hover hover:text-foreground',
                ].join(' ')}
              >
                {isActive && (
                  <span className="absolute left-0 top-1/2 h-[60%] w-[3px] -translate-y-1/2 rounded-full bg-accent-foreground opacity-85" />
                )}
                <item.icon size={18} aria-hidden />
                <span className="max-w-full truncate text-left text-sm">{item.label}</span>
              </span>
            )}
          </NavLink>
        ))}
      </nav>

      <div className="flex items-center justify-center gap-2 border-t border-separator p-3">
        <Tooltip delay={0}>
          <Button
            isIconOnly
            size="sm"
            variant="tertiary"
            className={mode === 'dark' ? 'text-accent' : ''}
            aria-label={mode === 'light' ? t('sidebar.dark_mode_aria') : t('sidebar.light_mode_aria')}
            onPress={() => {
              const next = mode === 'light' ? 'dark' : 'light';
              setMode(next);
              SetAppearanceMode(next).catch(() => {});
            }}
          >
            {mode === 'light' ? <Sun size={18} /> : <Moon size={18} />}
          </Button>
          <Tooltip.Content>
            <p>{mode === 'light' ? t('sidebar.dark_mode') : t('sidebar.light_mode')}</p>
          </Tooltip.Content>
        </Tooltip>
        <span className="min-w-12 text-center text-xs text-muted">
          {mode === 'dark' ? t('sidebar.dark_mode') : t('sidebar.light_mode')}
        </span>
      </div>
    </div>
  );
};

export interface SidebarProps {
  /** Temporary drawer state (narrow screens only). */
  open?: boolean;
  /** Fired when the user navigates; closes the temporary drawer. */
  onNavigate?: () => void;
}

// Frosted-glass panel style shared by the permanent sidebar and the drawer.
const glassStyle: React.CSSProperties = {
  width: DRAWER_WIDTH,
  background: 'color-mix(in srgb, var(--surface) 78%, transparent)',
  backdropFilter: 'blur(20px) saturate(180%)',
  WebkitBackdropFilter: 'blur(20px) saturate(180%)',
  borderRight: '1px solid var(--separator)',
};

/**
 * Adaptive sidebar.
 *
 * Wide screens (>= 900px): permanent — always visible, 240px.
 * Narrow screens (Android phones): a temporary overlay drawer toggled
 * by the ☰ button in the top toolbar.
 */
const Sidebar: React.FC<SidebarProps> = React.memo(({ open = false, onNavigate }) => {
  const isWide = useIsWide();

  if (isWide) {
    return (
      <aside className="h-full shrink-0" style={glassStyle}>
        <SidebarContent />
      </aside>
    );
  }

  return (
    <Drawer>
      <Drawer.Backdrop
        isOpen={open}
        onOpenChange={(isOpen: boolean) => {
          if (!isOpen) onNavigate?.();
        }}
      >
        <Drawer.Content placement="left">
          <Drawer.Dialog style={glassStyle}>
            <SidebarContent onNavigate={onNavigate} />
          </Drawer.Dialog>
        </Drawer.Content>
      </Drawer.Backdrop>
    </Drawer>
  );
});

export { SidebarContent };
export default Sidebar;
