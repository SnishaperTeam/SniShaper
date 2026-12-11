import React, { createContext, useCallback, useContext, useEffect, useState } from 'react';
import { GetAppearanceMode } from '../api/bindings';
import { resolveDataTheme } from './index';

export type AppearanceMode = 'light' | 'dark' | 'system';

const STORAGE_KEY = 'appearance-mode';
const LEGACY_STORAGE_KEY = 'mui-mode';

interface ThemeModeValue {
  /** Selected appearance mode ('light' | 'dark' | 'system'). */
  mode: AppearanceMode;
  /** Resolved darkness (system mode tracks the OS preference live). */
  isDark: boolean;
  /** Live switch; persists to localStorage (backend persistence is the
   *  caller's job via SetAppearanceMode, same as before). */
  setMode: (mode: AppearanceMode) => void;
}

const ThemeModeContext = createContext<ThemeModeValue | undefined>(undefined);

export const useThemeMode = (): ThemeModeValue => {
  const ctx = useContext(ThemeModeContext);
  if (!ctx) throw new Error('useThemeMode must be used within a ThemeController');
  return ctx;
};

const readStoredMode = (): AppearanceMode => {
  try {
    const stored = localStorage.getItem(STORAGE_KEY) || localStorage.getItem(LEGACY_STORAGE_KEY);
    if (stored === 'light' || stored === 'dark' || stored === 'system') return stored;
  } catch { /* storage may be unavailable */ }
  return 'dark';
};

/**
 * Owns appearance mode (light/dark/system) and applies the composed
 * theme to <html>: `data-theme` from themeId + darkness, plus the
 * `dark`/`light` classes Tailwind and HeroUI react to. The theme ID
 * itself stays in App state (it is passed down to the Settings page).
 */
export const ThemeController: React.FC<{ themeId: string; children: React.ReactNode }> = ({ themeId, children }) => {
  const [mode, setModeState] = useState<AppearanceMode>(readStoredMode);
  const [systemDark, setSystemDark] = useState<boolean>(
    () => window.matchMedia('(prefers-color-scheme: dark)').matches
  );

  // Live OS tracking for 'system' mode.
  useEffect(() => {
    const mq = window.matchMedia('(prefers-color-scheme: dark)');
    const onChange = (e: MediaQueryListEvent) => setSystemDark(e.matches);
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);

  // settings.json is authoritative: restore locally first (above) to avoid a
  // flash, then let the backend override once it answers.
  useEffect(() => {
    GetAppearanceMode().then((m) => {
      if (m === 'light' || m === 'dark' || m === 'system') setModeState(m);
    }).catch(() => { /* Android stub or missing setting: keep local choice */ });
  }, []);

  const isDark = mode === 'system' ? systemDark : mode === 'dark';

  useEffect(() => {
    const root = document.documentElement;
    root.setAttribute('data-theme', resolveDataTheme(themeId, isDark));
    root.classList.toggle('dark', isDark);
    root.classList.toggle('light', !isDark);
  }, [themeId, isDark]);

  const setMode = useCallback((next: AppearanceMode) => {
    setModeState(next);
    try { localStorage.setItem(STORAGE_KEY, next); } catch { /* ignore */ }
  }, []);

  return (
    <ThemeModeContext.Provider value={{ mode, isDark, setMode }}>
      {children}
    </ThemeModeContext.Provider>
  );
};
