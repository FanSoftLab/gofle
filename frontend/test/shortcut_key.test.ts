import { describe, it, expect } from 'vitest';
import { shortcutKey } from '../src/shortcut_key';

const of = (key: string, code: string, shiftKey = false) =>
  shortcutKey(new KeyboardEvent('keydown', { key, code, shiftKey }));

describe('shortcutKey', () => {
  it('uses the key position with a Ukrainian layout', () => {
    expect(of('щ', 'KeyO')).toBe('o');
    expect(of('Е', 'KeyT', true)).toBe('t');
    expect(of('б', 'Comma')).toBe(',');
    expect(of('х', 'BracketLeft')).toBe('[');
    expect(of('ї', 'BracketRight')).toBe(']');
    expect(of('.', 'Slash')).toBe('/');
    expect(of(',', 'Slash', true)).toBe('?');
  });

  it('keeps the characters of Latin layouts', () => {
    expect(of('O', 'KeyO', true)).toBe('o');
    expect(of('a', 'KeyQ')).toBe('a'); // AZERTY
    expect(of('.', 'KeyE')).toBe('.'); // Dvorak
    expect(of('?', 'Slash', true)).toBe('?');
    expect(of('F3', 'F3')).toBe('F3');
  });
});
