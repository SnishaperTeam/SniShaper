export interface ThemeInfo {
  id: string;
  nameKey: string;
}

export const availableThemes: ThemeInfo[] = [
  { id: 'default', nameKey: 'settings.theme.default' },
  { id: 'sniShaper', nameKey: 'settings.theme.sniShaper' },
  { id: 'forest', nameKey: 'settings.theme.forest' },
  { id: 'sunset', nameKey: 'settings.theme.sunset' },
  { id: 'ocean', nameKey: 'settings.theme.ocean' },
  { id: 'graphite', nameKey: 'settings.theme.graphite' },
];

/** The `data-theme` value applied to <html>: the default theme uses HeroUI's
 *  built-in light/dark; every other theme gets `<id>` (light) / `<id>-dark`. */
export const resolveDataTheme = (themeId: string, isDark: boolean): string => {
  if (themeId === 'default' || !isKnownThemeId(themeId)) {
    return isDark ? 'dark' : 'light';
  }
  return isDark ? `${themeId}-dark` : themeId;
};

export const isKnownThemeId = (id: string): boolean =>
  availableThemes.some((theme) => theme.id === id);
