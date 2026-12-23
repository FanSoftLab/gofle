import { describe, it, expect, vi, afterEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { applyTheme } from '../src/theme';

describe('applyTheme', () => {
  afterEach(() => { delete (window as any).runtime; });

  it.each([['dark', '#1e1e1e'], ['light', '#ffffff']])('%s: page and window get the background of style.css', (theme, hex) => {
    const css = readFileSync('src/style.css', 'utf8');
    const block = css.slice(css.indexOf(theme === 'dark' ? ':root {' : 'body.theme-light {'));
    expect(/--bg-primary: (#\w+);/.exec(block)![1]).toBe(hex);

    const setBackground = vi.fn();
    (window as any).runtime = { WindowSetBackgroundColour: setBackground };
    document.body.className = 'theme-dark word-wrap';
    applyTheme(theme);
    expect(document.body.className.split(' ').sort()).toEqual([`theme-${theme}`, 'word-wrap']);
    const rgb = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
    expect(setBackground).toHaveBeenCalledWith(...rgb, 255);
  });

  it('follows the system theme only with the system setting', () => {
    let dark = false;
    let change = () => {};
    vi.stubGlobal('matchMedia', () => ({
      get matches() { return dark; },
      addEventListener: (_: string, f: () => void) => { change = f; },
    }));
    applyTheme('system');
    expect(document.body.classList.contains('theme-light')).toBe(true);
    dark = true;
    change();
    expect(document.body.classList.contains('theme-dark')).toBe(true);

    applyTheme('light');
    change();
    expect(document.body.classList.contains('theme-light')).toBe(true);
    vi.unstubAllGlobals();
  });
});
