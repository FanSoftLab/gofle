import { resolveTheme } from './i18n';

// --bg-primary of the two themes in style.css; windowBackground in main.go has
// the same values.
const BACKGROUND = { dark: [0x1e, 0x1e, 0x1e], light: [0xff, 0xff, 0xff] } as const;

/**
 * Applies the theme setting ("dark", "light", "system") to the page and to the
 * window behind it. While the window is being resized, the part the page has
 * not drawn yet shows the window color, which is white by default.
 */
export function applyTheme(setting: string | undefined): void {
  const theme = resolveTheme(setting);
  document.body.classList.remove('theme-dark', 'theme-light');
  document.body.classList.add(`theme-${theme}`);
  const [r, g, b] = BACKGROUND[theme];
  document.documentElement.style.backgroundColor = `rgb(${r}, ${g}, ${b})`;
  window.runtime?.WindowSetBackgroundColour?.(r, g, b, 255);
}
