import { describe, it, expect } from 'vitest';
import texts from '../src/assets/third-party-licenses.txt?raw';
import { LICENSE_ENTRIES } from '../src/help_content';

describe('license table', () => {
  it('lists only components whose license text is included', () => {
    // "wailsapp/go-webview2 (Windows)" -> "wailsapp/go-webview2"
    const names = LICENSE_ENTRIES.flatMap((e) => e.name.replace(/ \(.*\)$/, '').split(', '));
    const missing = names.filter((n) => n !== 'Go' && !texts.includes(n.replace(/^x\//, 'golang.org/x/')));
    expect(missing).toEqual([]);
  });
});
