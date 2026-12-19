const DEFAULT_PAGE_KEY = 'user-pref:default-page';
const RULES_DEFAULT_GROUP_KEY = 'user-pref:rules-default-group';

export const DEFAULT_PAGE_OPTIONS = [
  { path: '/dashboard', labelKey: 'sidebar.dashboard' },
  { path: '/rules', labelKey: 'sidebar.rules' },
  { path: '/subscriptions', labelKey: 'sidebar.subscriptions' },
  { path: '/dns', labelKey: 'sidebar.dns' },
  { path: '/proxies', labelKey: 'sidebar.proxies' },
  { path: '/routing', labelKey: 'sidebar.routing' },
  { path: '/evolution', labelKey: 'evolution.title' },
  { path: '/logs', labelKey: 'sidebar.logs' },
  { path: '/connections', labelKey: 'sidebar.connections' },
  { path: '/settings', labelKey: 'sidebar.settings' },
  { path: '/about', labelKey: 'sidebar.about' },
] as const;

export const DEFAULT_PAGE = '/dashboard';

export const RULES_DEFAULT_GROUP_OPTIONS = ['all', 'default', 'override', 'user'] as const;
export type RulesDefaultGroup = typeof RULES_DEFAULT_GROUP_OPTIONS[number];
export const RULES_DEFAULT_GROUP = 'all';

export function getDefaultPage(): string {
  try {
    const value = localStorage.getItem(DEFAULT_PAGE_KEY);
    if (value && DEFAULT_PAGE_OPTIONS.some((option) => option.path === value)) {
      return value;
    }
  } catch {
  }
  return DEFAULT_PAGE;
}

export function setDefaultPage(path: string): void {
  try {
    localStorage.setItem(DEFAULT_PAGE_KEY, path);
  } catch {
  }
}

export function getRulesDefaultGroup(): RulesDefaultGroup {
  try {
    const value = localStorage.getItem(RULES_DEFAULT_GROUP_KEY);
    if (value && (RULES_DEFAULT_GROUP_OPTIONS as readonly string[]).includes(value)) {
      return value as RulesDefaultGroup;
    }
  } catch {
  }
  return RULES_DEFAULT_GROUP;
}

export function setRulesDefaultGroup(group: RulesDefaultGroup): void {
  try {
    localStorage.setItem(RULES_DEFAULT_GROUP_KEY, group);
  } catch {
  }
}
