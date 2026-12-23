import { resolveTheme } from './i18n';

// --bg-primary of the two themes in style.css; windowBackground in main.go has
// the same values.
const BACKGROUND = { dark: [0x1e, 0x1e, 0x1e], light: [0xff, 0xff, 0xff] } as const;

let followed: string | undefined;
let systemTheme: MediaQueryList | undefined;

/**
 * Applies the theme setting ("dark", "light", "system") to the page and to the
 * window behind it. While the window is being resized, the part the page has
 * not drawn yet shows the window color, which is white by default.
 * With "system" the theme also changes together with the system theme.
 */
export function applyTheme(setting: string | undefined): void {
  followed = setting;
  const theme = resolveTheme(setting);
  if (!systemTheme && setting !== 'dark' && setting !== 'light') {
    systemTheme = window.matchMedia('(prefers-color-scheme: dark)');
    systemTheme.addEventListener('change', () => applyTheme(followed));
  }
  document.body.classList.remove('theme-dark', 'theme-light');
  document.body.classList.add(`theme-${theme}`);
  const [r, g, b] = BACKGROUND[theme];
  document.documentElement.style.backgroundColor = `rgb(${r}, ${g}, ${b})`;
  window.runtime?.WindowSetBackgroundColour?.(r, g, b, 255);
}
