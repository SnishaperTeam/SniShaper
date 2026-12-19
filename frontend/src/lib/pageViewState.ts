const PREFIX = 'page-view-state:';

export function loadViewState<T>(path: string, defaults: T): T {
  try {
    const raw = localStorage.getItem(PREFIX + path);
    if (!raw) return defaults;
    return { ...defaults, ...(JSON.parse(raw) as Partial<T>) };
  } catch {
    return defaults;
  }
}

export function saveViewState<T>(path: string, state: T): void {
  try {
    localStorage.setItem(PREFIX + path, JSON.stringify(state));
  } catch {
  }
}

export function clearViewState(path: string): void {
  try {
    localStorage.removeItem(PREFIX + path);
  } catch {
  }
}
