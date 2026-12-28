// Regression test: LogHighlighter.highlightLine must never emit live HTML for
// attacker-controlled log content. Every token is escaped via escapeHtml before
// being wrapped in <span>/<mark>, so log lines containing <img onerror>, <script>,
// quotes, etc. cannot inject markup into the rendered DOM (the result is set via
// textEl.innerHTML in virtual_scroller.ts).
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { LogHighlighter } from '../src/log_highlighter';

describe('LogHighlighter XSS escaping', () => {
  it('escapes an img onerror payload with no search query', () => {
    const out = LogHighlighter.highlightLine('<img src=x onerror=alert(1)>');
    // There must be no live <img> tag; the angle brackets are escaped. Any
    // generated markup is a safe <span>/<mark> wrapper, never the raw payload.
    expect(out).not.toContain('<img');
    expect(out).toContain('&lt;img');
    expect(out).toContain('&gt;');
  });

  it('escapes a script tag payload', () => {
    const out = LogHighlighter.highlightLine('</span><script>alert(1)</script>');
    expect(out).not.toContain('<script>');
    expect(out).toContain('&lt;/span&gt;');
    expect(out).toContain('&lt;script&gt;');
  });

  it('escapes quotes and angle brackets in a plain line', () => {
    const out = LogHighlighter.highlightLine('a "b" <c> & d');
    expect(out).toBe('a &quot;b&quot; &lt;c&gt; &amp; d');
  });

  it('escapes content even inside a search highlight match', () => {
    const out = LogHighlighter.highlightLine('payload <b>INJECT</b> here', '<b>INJECT</b>');
    // The match is wrapped in <mark>, but the angle brackets in the literal text
    // are escaped — there must be no raw <b> tag in the output.
    expect(out).not.toContain('<b>');
    expect(out).toContain('<mark class="search-highlight">');
    expect(out).toContain('&lt;b&gt;INJECT&lt;/b&gt;');
  });

  it('never emits an unescaped < that is not part of a generated tag', () => {
    const payloads = [
      '<svg/onload=alert(1)>',
      '<<script>>',
      '<a href="javascript:alert(1)">x</a>',
      '1 < 2 && 3 > 2',
    ];
    for (const p of payloads) {
      const out = LogHighlighter.highlightLine(p);
      // strip our own generated tags, what remains must contain no raw '<'
      const stripped = out.replace(/<\/?span[^>]*>/g, '').replace(/<\/?mark[^>]*>/g, '');
      expect(stripped).not.toContain('<');
    }
  });
});

describe('LogHighlighter huge lines', () => {
  it('clips a multi-MB line and appends a size marker', () => {
    const line = '{"level":"ERROR","msg":"' + 'x'.repeat(3 * 1024 * 1024) + '"}';
    const t0 = Date.now();
    const out = LogHighlighter.highlightLine(line, 'ERROR');
    expect(Date.now() - t0).toBeLessThan(500);
    expect(out).toContain('class="hl-truncated"');
    expect(out).toContain('MB</span>');
    expect(out.length).toBeLessThan(LogHighlighter.MAX_RENDER_CHARS + 1000);
    expect(out).toContain('<mark class="search-highlight">ERROR</mark>');
    expect(LogHighlighter.isTruncated(line)).toBe(true);
  });

  it('clips in the multi-term path too', () => {
    const line = 'warn ' + 'y'.repeat(200 * 1024);
    const out = LogHighlighter.highlightLineMulti(line, [{ q: 'warn', cls: 'hl-a' }]);
    expect(out.startsWith('<span class="hl-a">warn</span>')).toBe(true);
    expect(out).toContain('KB</span>');
  });

  it('does not colour log syntax', () => {
    const out = LogHighlighter.highlightLine('2026-12-18T10:00:00Z ERROR 10.0.0.1 {"key":1} 503 12ms');
    expect(out).not.toContain('<span');
    expect(out).toBe('2026-12-18T10:00:00Z ERROR 10.0.0.1 {&quot;key&quot;:1} 503 12ms');
  });

  it('keeps short lines unchanged', () => {
    expect(LogHighlighter.isTruncated('short')).toBe(false);
    expect(LogHighlighter.highlightLine('plain text')).not.toContain('hl-truncated');
  });
});

describe('LogHighlighter multi-term marks', () => {
  const multi = (text: string, ...terms: [string, string, boolean?][]) =>
    LogHighlighter.highlightLineMulti(text, terms.map(([q, cls, isRegex]) => ({ q, cls, isRegex })));

  it('matches the log text, not the generated markup', () => {
    expect(multi('a & b span', ['a', 'x'], ['span', 'y'], ['amp', 'z'])).toBe(
      '<span class="x">a</span> &amp; b <span class="y">span</span>',
    );
  });

  it('matches characters that are escaped in HTML', () => {
    expect(multi('x <b> y', ['<b>', 'x'])).toBe('x <span class="x">&lt;b&gt;</span> y');
  });

  it('cuts an earlier term where a later one overlaps it', () => {
    expect(multi('abcdef', ['abcdef', 'x'], ['cd', 'y'])).toBe(
      '<span class="x">ab</span><span class="y">cd</span><span class="x">ef</span>',
    );
  });

});

describe('LogHighlighter regexes run in the backend', () => {
  const ready = () => new Promise<void>((resolve) => LogHighlighter.onMatchesReady(resolve));

  beforeEach(() => LogHighlighter.clearCache());
  afterEach(() => LogHighlighter.setRegexMatcher(null));

  it('renders plain text first, then the marks, with one request for all lines', async () => {
    const matcher = vi.fn(async (_p: string, lines: string[]) => lines.map(() => [3, 10]));
    LogHighlighter.setRegexMatcher(matcher);

    expect(LogHighlighter.highlightLine('db refused', 'x|refused', true)).toBe('db refused');
    expect(LogHighlighter.pending).toBe(true);
    LogHighlighter.highlightLine('ab refused', 'x|refused', true);
    await ready();

    expect(matcher.mock.calls).toEqual([['x|refused', ['db refused', 'ab refused']]]);
    expect(LogHighlighter.highlightLine('db refused', 'x|refused', true)).toBe(
      'db <mark class="search-highlight">refused</mark>',
    );
    expect(LogHighlighter.pending).toBe(false);
  });

  it('asks once for an invalid regex', async () => {
    const matcher = vi.fn(async () => { throw new Error('invalid'); });
    LogHighlighter.setRegexMatcher(matcher);

    LogHighlighter.highlightLine('abc', '(', true);
    await ready();

    expect(LogHighlighter.highlightLine('abc', '(', true)).toBe('abc');
    expect(LogHighlighter.pending).toBe(false);
    expect(matcher).toHaveBeenCalledTimes(1);
  });

  it('does not ask for a regex without special characters', () => {
    const matcher = vi.fn(async () => []);
    LogHighlighter.setRegexMatcher(matcher);
    expect(LogHighlighter.highlightLine('db refused', 'refused', true)).toContain('<mark');
    expect(matcher).not.toHaveBeenCalled();
  });
});

describe('LogHighlighter cache', () => {
  it('is bounded by size, not by the number of lines', () => {
    LogHighlighter.clearCache();
    const long = 'x'.repeat(LogHighlighter.MAX_RENDER_CHARS - 10);
    for (let i = 0; i < 300; i++) LogHighlighter.highlightLine(i + long);
    expect(LogHighlighter.cachedChars).toBeGreaterThan(0);
    expect(LogHighlighter.cachedChars).toBeLessThanOrEqual(LogHighlighter.CACHE_MAX_CHARS);
    LogHighlighter.clearCache();
  });
});
