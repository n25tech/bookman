export type Theme = 'system' | 'light' | 'dark';
const KEY = 'bookman:theme';

function readStored(): Theme {
  try {
    const t = localStorage.getItem(KEY);
    if (t === 'light' || t === 'dark') return t;
  } catch {}
  return 'system';
}

const mq = typeof matchMedia === 'function' ? matchMedia('(prefers-color-scheme: dark)') : null;

let current = $state<Theme>(readStored());
let systemDark = $state<boolean>(mq?.matches ?? false);

mq?.addEventListener?.('change', (e) => {
  systemDark = e.matches;
});

export const theme = {
  get current(): Theme { return current; },
  get isDark(): boolean { return current === 'dark' || (current === 'system' && systemDark); },
};

export function getTheme(): Theme {
  return current;
}

export function setTheme(t: Theme) {
  current = t;
  try {
    if (t === 'system') localStorage.removeItem(KEY);
    else localStorage.setItem(KEY, t);
  } catch {}
  if (t === 'system') delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = t;
}

export function isDark(): boolean {
  return theme.isDark;
}
