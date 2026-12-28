/** Finds the matches of a regex in every line: flat [start, end, …] lists. */
export type RegexMatcher = (pattern: string, lines: string[]) => Promise<number[][]>;

/** Map bounded by the total length of its strings; the oldest entry goes first. */
class BoundedCache<V> {
  private readonly map = new Map<string, V>();
  private used = 0;

  constructor(private readonly maxChars: number, private readonly sizeOf: (v: V) => number) {}

  get(key: string): V | undefined {
    const v = this.map.get(key);
    if (v === undefined) return undefined;
    // Refresh insertion order for crude LRU.
    this.map.delete(key);
    this.map.set(key, v);
    return v;
  }

  set(key: string, v: V): void {
    this.remove(key);
    this.map.set(key, v);
    this.used += key.length + this.sizeOf(v);
    for (const oldest of this.map.keys()) {
      if (this.used <= this.maxChars || oldest === key) break;
      this.remove(oldest);
    }
  }

  clear(): void {
    this.map.clear();
    this.used = 0;
  }

  get chars(): number {
    return this.used;
  }

  private remove(key: string): void {
    const v = this.map.get(key);
    if (v === undefined) return;
    this.map.delete(key);
    this.used -= key.length + this.sizeOf(v);
  }
}

/**
 * LogHighlighter — HTML for one log line: escaped text with search matches
 * marked. Log text itself is not coloured.
 *
 * Results are cached by (text + search key), bounded by size so that scrolling
 * huge files does not grow the cache without limit.
 *
 * Regexes run in the Go backend (RE2, linear time): the RegExp of the browser
 * backtracks and can freeze the window. Until the answer comes, a line is
 * rendered without the regex marks and `pending` is true; the listeners of
 * onMatchesReady then render it again.
 */
export class LogHighlighter {
  /** Rows show at most this many chars; the rest is replaced by a marker.
   *  A wrapped multi-MB line makes WebKit layout freeze the window. */
  public static readonly MAX_RENDER_CHARS = 64 * 1024;

  /** Size limit of each cache, in characters. */
  public static readonly CACHE_MAX_CHARS = 16 * 1024 * 1024;
  /** key = text + '\0' + queryKey → highlighted HTML. */
  private static readonly htmlCache = new BoundedCache<string>(this.CACHE_MAX_CHARS, (v) => v.length);
  /** key = pattern + '\0' + text → regex matches. */
  private static readonly matchCache = new BoundedCache<number[]>(this.CACHE_MAX_CHARS, (v) => v.length * 4);

  private static matcher: RegexMatcher | null = null;
  private static readonly readyListeners: (() => void)[] = [];
  /** Lines to ask for in the next request, by pattern. */
  private static readonly wanted = new Map<string, Set<string>>();

  /** True when the last highlight call still waits for regex matches. */
  public static pending = false;

  public static setRegexMatcher(matcher: RegexMatcher | null): void {
    this.matcher = matcher;
  }

  public static onMatchesReady(listener: () => void): void {
    this.readyListeners.push(listener);
  }

  /** Total size of the HTML cache, for tests. */
  public static get cachedChars(): number {
    return this.htmlCache.chars;
  }

  private static escapeHtml(str: string): string {
    return str
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#039;');
  }

  /** Strip C0/C1 controls and bidi/zero-width junk before rendering. */
  private static sanitize(text: string): string {
    if (!text) return text;
    // Keep tab; drop other C0, DEL, C1, ZW*/bidi format chars, U+FFFD.
    return text.replace(
      // eslint-disable-next-line no-control-regex
      /[\u0000-\u0008\u000A-\u001F\u007F-\u009F\u200B-\u200D\u202A-\u202E\u2060\u2066-\u2069\uFEFF\uFE00-\uFE0F\uFFFD]/g,
      '',
    );
  }

  /** Matches of a query in text, or none for now if the backend must be asked. */
  private static matches(text: string, q: string, isRegex?: boolean): number[] {
    // Without special characters a regex means the same as plain text.
    if (!isRegex || !/[.*+?^${}()|[\]\\]/.test(q)) {
      const found: number[] = [];
      const re = new RegExp(q.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'gi');
      for (const m of text.matchAll(re)) found.push(m.index!, m.index! + m[0].length);
      return found;
    }

    const known = this.matchCache.get(q + '\0' + text);
    if (known) return known;
    if (!this.matcher || !text) return [];

    this.pending = true;
    if (this.wanted.size === 0) setTimeout(() => void this.requestMatches(), 0);
    let lines = this.wanted.get(q);
    if (!lines) this.wanted.set(q, (lines = new Set()));
    lines.add(text);
    return [];
  }

  private static async requestMatches(): Promise<void> {
    const batch = [...this.wanted];
    this.wanted.clear();
    await Promise.all(batch.map(async ([q, set]) => {
      const lines = [...set];
      let found: number[][] = [];
      try {
        found = (await this.matcher?.(q, lines)) ?? [];
      } catch {
        // Invalid regex: no marks, and the empty result stops further requests.
      }
      lines.forEach((line, i) => this.matchCache.set(q + '\0' + line, found[i] ?? []));
    }));
    for (const listener of this.readyListeners) listener();
  }

  /** Drop cached HTML (e.g. after theme / rule changes). */
  public static clearCache(): void {
    this.htmlCache.clear();
    this.matchCache.clear();
  }

  public static isTruncated(text: string): boolean {
    return (text?.length ?? 0) > this.MAX_RENDER_CHARS;
  }

  /** Cut text to MAX_RENDER_CHARS; returns the visible part and the marker HTML. */
  private static clip(text: string): { text: string; tail: string } {
    if (!text || text.length <= this.MAX_RENDER_CHARS) return { text, tail: '' };
    const hidden = text.length - this.MAX_RENDER_CHARS;
    const size = hidden >= 1024 * 1024 ? `${(hidden / 1024 / 1024).toFixed(1)} MB` : `${Math.ceil(hidden / 1024)} KB`;
    return {
      text: text.slice(0, this.MAX_RENDER_CHARS),
      tail: `<span class="hl-truncated">… +${size}</span>`,
    };
  }

  public static highlightLineMulti(
    text: string,
    terms: { q: string; cls: string; isRegex?: boolean }[],
  ): string {
    const clipped = this.clip(text);
    text = this.sanitize(clipped.text);
    const termKey = terms.map((t) => `${t.cls}:${t.isRegex ? 'r' : 's'}:${t.q}`).join('|');
    const cacheKey = text + '\0m\0' + termKey + clipped.tail;
    this.pending = false;
    const cached = this.htmlCache.get(cacheKey);
    if (cached !== undefined) return cached;

    let html = this.renderTerms(text, terms);
    html += clipped.tail;
    if (!this.pending) this.htmlCache.set(cacheKey, html);
    return html;
  }

  /** Match terms on the raw text: on escaped HTML a term like "amp" or "span"
   *  would match the markup itself. Where terms overlap, the later one wins. */
  private static renderTerms(text: string, terms: { q: string; cls: string; isRegex?: boolean }[]): string {
    let marks: { start: number; end: number; cls: string }[] = [];
    for (const term of terms) {
      if (!term.q) continue;
      const found = this.matches(text, term.q, term.isRegex);
      const own: typeof marks = [];
      for (let i = 0; i < found.length; i += 2) {
        own.push({ start: found[i], end: found[i + 1], cls: term.cls });
      }
      if (own.length) marks = this.overlay(marks, own);
    }

    let html = '';
    let pos = 0;
    for (const m of marks) {
      html += this.escapeHtml(text.slice(pos, m.start));
      html += `<span class="${m.cls}">${this.escapeHtml(text.slice(m.start, m.end))}</span>`;
      pos = m.end;
    }
    return html + this.escapeHtml(text.slice(pos));
  }

  /** Put `top` over `base` (both sorted, disjoint) and cut base where covered. */
  private static overlay<T extends { start: number; end: number }>(base: T[], top: T[]): T[] {
    const out = [...top];
    let first = 0;
    for (const b of base) {
      while (first < top.length && top[first].end <= b.start) first++;
      let pos = b.start;
      for (let i = first; i < top.length && top[i].start < b.end; i++) {
        if (top[i].start > pos) out.push({ ...b, start: pos, end: top[i].start });
        pos = Math.max(pos, top[i].end);
      }
      if (pos < b.end) out.push({ ...b, start: pos });
    }
    return out.sort((x, y) => x.start - y.start);
  }

  public static highlightLine(text: string, searchQuery?: string, isRegex?: boolean): string {
    const clipped = this.clip(text);
    text = this.sanitize(clipped.text);
    const q = searchQuery ?? '';
    const cacheKey = text + '\0s\0' + (isRegex ? 'r:' : 's:') + q + clipped.tail;
    this.pending = false;
    const cached = this.htmlCache.get(cacheKey);
    if (cached !== undefined) return cached;

    let html = this.renderText(text, q.trim() ? this.matches(text, q, isRegex) : []);
    html += clipped.tail;
    if (!this.pending) this.htmlCache.set(cacheKey, html);
    return html;
  }

  private static renderText(text: string, found: number[]): string {
    let out = '';
    let pos = 0;
    for (let i = 0; i < found.length; i += 2) {
      out += this.escapeHtml(text.slice(pos, found[i]));
      out += `<mark class="search-highlight">${this.escapeHtml(text.slice(found[i], found[i + 1]))}</mark>`;
      pos = found[i + 1];
    }
    return out + this.escapeHtml(text.slice(pos));
  }
}
