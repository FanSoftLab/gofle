// Characters of a Cyrillic layout that are ASCII but sit on the "/" key.
const SLASH_KEY: Record<string, string> = { '.': '/', ',': '?' };

const PUNCTUATION: Record<string, string> = {
  Comma: ',', Slash: '/', Backslash: '\\', BracketLeft: '[', BracketRight: ']',
};

/**
 * The key of a shortcut, letters in lower case. Latin layouts keep their own
 * characters (AZERTY, Dvorak); with a layout that has no such character
 * (Cyrillic, Greek) the position on a US keyboard decides.
 */
export function shortcutKey(e: KeyboardEvent): string {
  const { key, code } = e;
  if (code === 'Slash' && SLASH_KEY[key]) return SLASH_KEY[key];
  if (key.length !== 1 || key <= '~') return key.length === 1 ? key.toLowerCase() : key;
  if (/^Key[A-Z]$/.test(code)) return code[3].toLowerCase();
  if (code === 'Slash' && e.shiftKey) return '?';
  return PUNCTUATION[code] ?? key;
}
