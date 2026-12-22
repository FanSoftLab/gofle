interface SearchSegment {
  text: string;
  isMatch: boolean;
}

/**
 * LogHighlighter — HTML for one log line: escaped text with search matches
 * marked. Log text itself is not coloured.
 *
 * Results are cached by (text + search key), bounded (LRU-ish via Map
 * insertion order) so scrolling huge files does not grow it without limit.
 */
export class LogHighlighter {
  /** Rows show at most this many chars; the rest is replaced by a marker.
   *  A wrapped multi-MB line makes WebKit layout freeze the window. */
  public static readonly MAX_RENDER_CHARS = 64 * 1024;

  /** Bounded HTML cache: key = text + '\\0' + queryKey → highlighted HTML. */
  private static readonly htmlCache = new Map<string, string>();
  private static readonly HTML_CACHE_MAX = 4000;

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

  private static cacheGet(key: string): string | undefined {
    const v = this.htmlCache.get(key);
    if (v === undefined) return undefined;
    // Refresh insertion order for crude LRU.
    this.htmlCache.delete(key);
    this.htmlCache.set(key, v);
    return v;
  }

  private static cacheSet(key: string, html: string): void {
    if (this.htmlCache.has(key)) this.htmlCache.delete(key);
    this.htmlCache.set(key, html);
    while (this.htmlCache.size > this.HTML_CACHE_MAX) {
      const first = this.htmlCache.keys().next().value;
      if (first === undefined) break;
      this.htmlCache.delete(first);
    }
  }

  /** Drop cached HTML (e.g. after theme / rule changes). */
  public static clearCache(): void {
    this.htmlCache.clear();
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
    const cached = this.cacheGet(cacheKey);
    if (cached !== undefined) return cached;

    let html = this.renderTerms(text, terms);
    html += clipped.tail;
    this.cacheSet(cacheKey, html);
    return html;
  }

  /** Match terms on the raw text: on escaped HTML a term like "amp" or "span"
   *  would match the markup itself. Where terms overlap, the later one wins. */
  private static renderTerms(text: string, terms: { q: string; cls: string; isRegex?: boolean }[]): string {
    let marks: { start: number; end: number; cls: string }[] = [];
    for (const term of terms) {
      if (!term.q) continue;
      let re: RegExp;
      try {
        re = new RegExp(term.isRegex ? term.q : term.q.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'gi');
      } catch {
        continue; // invalid user regex
      }
      const own: typeof marks = [];
      for (const m of text.matchAll(re)) {
        if (m[0]) own.push({ start: m.index!, end: m.index! + m[0].length, cls: term.cls });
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
    const cached = this.cacheGet(cacheKey);
    if (cached !== undefined) return cached;

    let html = this.renderText(text, this.buildSearchRegex(searchQuery, isRegex));
    html += clipped.tail;
    this.cacheSet(cacheKey, html);
    return html;
  }

  private static buildSearchRegex(searchQuery?: string, isRegex?: boolean): RegExp | null {
    if (!searchQuery || searchQuery.trim() === '') return null;
    try {
      const pattern = isRegex ? searchQuery : searchQuery.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
      return new RegExp(`(${pattern})`, 'gi');
    } catch {
      return null;
    }
  }

  private static splitSearch(value: string, searchRe: RegExp): SearchSegment[] {
    const segments: SearchSegment[] = [];
    let last = 0;
    let match: RegExpExecArray | null;
    searchRe.lastIndex = 0;
    while ((match = searchRe.exec(value)) !== null) {
      if (match.index > last) {
        segments.push({ text: value.slice(last, match.index), isMatch: false });
      }
      segments.push({ text: match[0], isMatch: true });
      last = match.index + match[0].length;
      if (match[0].length === 0) {
        searchRe.lastIndex++;
      }
    }
    if (last < value.length) {
      segments.push({ text: value.slice(last), isMatch: false });
    }
    return segments;
  }

  private static renderText(value: string, searchRe: RegExp | null): string {
    if (!searchRe) {
      return this.escapeHtml(value);
    }
    const segments = this.splitSearch(value, searchRe);
    let out = '';
    for (const seg of segments) {
      const escaped = this.escapeHtml(seg.text);
      out += seg.isMatch ? `<mark class="search-highlight">${escaped}</mark>` : escaped;
    }
    return out;
  }
}
