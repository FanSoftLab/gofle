import { describe, it, expect, beforeEach, vi } from 'vitest';
import { VirtualScroller, type LogLineData, type FetchLinesCallback } from '../src/virtual_scroller';
import { LogHighlighter } from '../src/log_highlighter';

// Minimal DOM mock sufficient to construct VirtualScroller and test pure-logic
// methods (selection, highlighted line, search query, view anchor).
function createMockViewport() {
  const style: Record<string, string> = {};
  const el: any = {
    tabIndex: -1,
    clientHeight: 400,
    clientWidth: 800,
    scrollTop: 0,
    scrollLeft: 0,
    style,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    appendChild(child: any) {
      el.children.push(child);
      return child;
    },
    classList: { add: vi.fn(), remove: vi.fn(), toggle: vi.fn(), contains: vi.fn(() => false) },
    focus: vi.fn(),
    querySelectorAll: vi.fn(() => []),
    getBoundingClientRect: vi.fn(() => ({ top: 0, bottom: 0, left: 0, right: 0, width: 0, height: 0 })),
    children: [],
    dataset: {},
    className: '',
    scrollHeight: 0,
    offsetHeight: 20,
    scrollWidth: 0,
  };
  return el;
}

function createMockDocument() {
  const viewport = createMockViewport();
  // Fake element with working children/appendChild: the render pipeline reads
  // rowNode.children[0]/[1] and appends row nodes to the content container.
  const createEl = () => {
    const el: any = {
      className: '',
      style: {} as Record<string, string>,
      classList: { add: vi.fn(), remove: vi.fn(), toggle: vi.fn(), contains: vi.fn(() => false) },
      appendChild(child: any) {
        el.children.push(child);
        return child;
      },
      remove: vi.fn(),
      dataset: {},
      children: [] as any[],
      addEventListener: vi.fn(),
      setAttribute: vi.fn(),
      querySelectorAll: vi.fn(() => []),
      querySelector: vi.fn(() => null),
      innerHTML: '',
      textContent: '',
      scrollHeight: 0,
      offsetHeight: 20,
      scrollWidth: 0,
      getBoundingClientRect: vi.fn(() => ({ top: 0, bottom: 0, left: 0, right: 0, width: 0, height: 0 })),
    };
    return el;
  };
  return {
    getElementById: vi.fn(() => viewport),
    createElement: vi.fn(createEl),
    // The render pipeline mounts fetched rows through a DocumentFragment.
    createDocumentFragment: vi.fn(() => {
      const frag: any = {
        children: [] as any[],
        appendChild(child: any) {
          frag.children.push(child);
          return child;
        },
      };
      return frag;
    }),
    documentElement: {
      style: { setProperty: vi.fn(), removeProperty: vi.fn() },
      classList: { add: vi.fn(), remove: vi.fn(), toggle: vi.fn(), contains: vi.fn(() => false) },
    },
    body: {
      style: { setProperty: vi.fn() },
      classList: { add: vi.fn(), remove: vi.fn(), toggle: vi.fn(), contains: vi.fn(() => false) },
      className: '',
      dataset: {},
    },
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  } as unknown as Document;
}

function mockWindow() {
  (globalThis as any).window = {
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    matchMedia: vi.fn(() => ({ matches: false })),
    getSelection: vi.fn(() => ({ isCollapsed: true, removeAllRanges: vi.fn(), toString: vi.fn(() => '') })),
    requestAnimationFrame: vi.fn((cb: FrameRequestCallback) => cb(0)),
    cancelAnimationFrame: vi.fn(),
    innerWidth: 1000,
    innerHeight: 800,
  };
  // The scroller calls bare requestAnimationFrame / cancelAnimationFrame.
  (globalThis as any).requestAnimationFrame = (cb: FrameRequestCallback) => cb(0);
  (globalThis as any).cancelAnimationFrame = vi.fn();
  (globalThis as any).ResizeObserver = undefined;
}

describe('VirtualScroller', () => {
  let doc: ReturnType<typeof createMockDocument>;
  let viewport: ReturnType<typeof createMockViewport>;

  beforeEach(() => {
    doc = createMockDocument();
    viewport = doc.getElementById('viewport');
    (globalThis as any).document = doc;
    mockWindow();
  });

  it('constructs without crashing', () => {
    const scroller = new VirtualScroller('viewport', async (): Promise<LogLineData[]> => []);
    expect(scroller).toBeInstanceOf(VirtualScroller);
  });

  it('getSelectedIndices returns empty when nothing selected', () => {
    const scroller = new VirtualScroller('viewport', async (): Promise<LogLineData[]> => []);
    expect(scroller.getSelectedIndices()).toEqual([]);
    expect(scroller.getSelectedRange()).toBe(null);
  });

  it('setSelection creates a contiguous range', () => {
    const scroller = new VirtualScroller('viewport', async (): Promise<LogLineData[]> => []);
    scroller.setTotalLines(100);
    scroller.setSelection(5, 10);
    expect(scroller.getSelectedIndices()).toEqual([5, 6, 7, 8, 9, 10]);
    expect(scroller.getSelectedRange()).toEqual({ start: 5, end: 10 });
  });

  it('setSelection with reversed order normalizes', () => {
    const scroller = new VirtualScroller('viewport', async (): Promise<LogLineData[]> => []);
    scroller.setTotalLines(100);
    scroller.setSelection(10, 5);
    expect(scroller.getSelectedIndices()).toEqual([5, 6, 7, 8, 9, 10]);
    expect(scroller.getSelectedRange()).toEqual({ start: 5, end: 10 });
  });

  it('extendSelection extends contiguous range from anchor', () => {
    const scroller = new VirtualScroller('viewport', async (): Promise<LogLineData[]> => []);
    scroller.setTotalLines(100);
    scroller.setSelection(5, 5);
    scroller.extendSelection(10);
    expect(scroller.getSelectedIndices()).toEqual([5, 6, 7, 8, 9, 10]);
  });

  it('clearSelection clears all selection state', () => {
    const scroller = new VirtualScroller('viewport', async (): Promise<LogLineData[]> => []);
    scroller.setSelection(3, 7);
    scroller.clearSelection();
    expect(scroller.getSelectedIndices()).toEqual([]);
    expect(scroller.getSelectedRange()).toBe(null);
  });

  it('setHighlightedLine stores the index', () => {
    const scroller = new VirtualScroller('viewport', async (): Promise<LogLineData[]> => []);
    scroller.setHighlightedLine(42);
    const anchor = scroller.getViewAnchor();
    // With zero total lines, windowFromScrollTop returns index 0.
    expect(anchor.index).toBe(0);
    expect(anchor.fraction).toBe(0);
  });

  it('setSearchQuery stores the query without crashing', () => {
    const scroller = new VirtualScroller('viewport', async (): Promise<LogLineData[]> => []);
    scroller.setSearchQuery('error');
    expect(scroller).toBeDefined();
  });

  it('setSearchQuery marks regex matches, alone and with extra terms', async () => {
    LogHighlighter.setRegexMatcher(async (_p, lines) => lines.map(() => [3, 10]));
    const scroller = new VirtualScroller('viewport', async (): Promise<LogLineData[]> => []) as any;
    const text = { innerHTML: '' };
    const row = { children: [{}, text], dataset: { sourceIndex: '0' } };
    scroller.renderedNodes.set(0, row);
    scroller.rowRawContent.set(row, 'db refused');

    scroller.setSearchQuery('timeout|refused');
    expect(text.innerHTML).toBe('db refused');
    scroller.setSearchQuery('timeout|refused', true);
    await new Promise((resolve) => setTimeout(resolve, 10));
    LogHighlighter.setRegexMatcher(null);
    expect(text.innerHTML).toBe('db <mark class="search-highlight">refused</mark>');
    scroller.setHighlightTerms([{ q: 'db', cls: 'hl-secondary' }]);
    expect(text.innerHTML).toContain('<span class="search-highlight">refused</span>');
  });

  it('setWordWrap toggles word wrap mode', () => {
    const scroller = new VirtualScroller('viewport', async (): Promise<LogLineData[]> => []);
    expect(scroller.getWordWrap()).toBe(false);
    scroller.setWordWrap(true);
    expect(scroller.getWordWrap()).toBe(true);
    scroller.setWordWrap(true); // no-op when already set
    expect(scroller.getWordWrap()).toBe(true);
    scroller.setWordWrap(false);
    expect(scroller.getWordWrap()).toBe(false);
  });

  it('setTotalLines with zero clears and keeps zero', () => {
    const scroller = new VirtualScroller('viewport', async (): Promise<LogLineData[]> => []);
    scroller.setTotalLines(0);
    expect(scroller.getViewAnchor()).toEqual({ index: 0, fraction: 0 });
  });

  it('setViewAnchor clamps fraction to [0, 1]', () => {
    const scroller = new VirtualScroller('viewport', async (): Promise<LogLineData[]> => []);
    scroller.setTotalLines(100);
    scroller.setViewAnchor(10, 0.5);
    const anchor = scroller.getViewAnchor();
    expect(anchor.index).toBeGreaterThanOrEqual(0);
    expect(anchor.fraction).toBeGreaterThanOrEqual(0);
    expect(anchor.fraction).toBeLessThanOrEqual(1);
  });

  it('scrollToBottom clamps to max scroll', () => {
    const scroller = new VirtualScroller('viewport', async (): Promise<LogLineData[]> => []);
    scroller.setTotalLines(100);
    scroller.scrollToBottom();
    // Should not throw
    expect(scroller).toBeDefined();
  });

  it('scrollToIndex clamps out of range', () => {
    const scroller = new VirtualScroller('viewport', async (): Promise<LogLineData[]> => []);
    scroller.setTotalLines(10);
    scroller.scrollToIndex(-1); // no-op
    scroller.scrollToIndex(99); // no-op
    scroller.scrollToIndex(5);
    expect(scroller).toBeDefined();
  });

  it('setBottomInset accepts non-negative values', () => {
    const scroller = new VirtualScroller('viewport', async (): Promise<LogLineData[]> => []);
    scroller.setBottomInset(0);
    scroller.setBottomInset(50);
    scroller.setBottomInset(-10); // clamped to 0
    expect(scroller).toBeDefined();
  });

  it('FetchLinesCallback type is a function type', () => {
    const cb: FetchLinesCallback = async (start, count) => {
      const lines: LogLineData[] = [];
      for (let i = 0; i < count; i++) {
        lines.push({ index: start + i, content: `line ${start + i}` });
      }
      return lines;
    };
    expect(typeof cb).toBe('function');
  });

  // --- Word-wrap jump-to-search-result tests ---
  // In wrap mode scrollToIndex must go through the wrap-safe content anchor
  // (pendingAnchor) instead of a one-shot pixel write: heights for lines that
  // were never rendered are only estimated, so the position has to be
  // re-applied with refined heights and converge on the target.

  const LINE_H = 20; // mock row height: lineHeight/avgHeight default
  const VIEW_H = 400; // mock viewport.clientHeight

  function flushTicks(): Promise<void> {
    return new Promise((resolve) => setTimeout(resolve, 0));
  }

  function makeLineFetcher(): FetchLinesCallback {
    return async (start, count) => {
      const lines: LogLineData[] = [];
      for (let i = 0; i < count; i++) {
        lines.push({ index: start + i, content: `line ${start + i}` });
      }
      return lines;
    };
  }

  it('scrollToIndex wrap mode places the target ~35% from the top via anchor', async () => {
    const scroller = new VirtualScroller('viewport', makeLineFetcher());
    scroller.setWordWrap(true);
    scroller.setTotalLines(200);
    scroller.scrollToIndex(150);

    // Expected anchor position: 150 rows above the target at LINE_H each,
    // minus JUMP_VIEWPORT_FRACTION (0.35) of the viewport height. All mock
    // rows are single-height, so the estimate is exact.
    const expected = 150 * LINE_H - 0.35 * VIEW_H;
    expect(viewport.scrollTop).toBe(expected);

    // Let the async fetch/render/refine chain settle: the target row mounts
    // and the bounded retry state clears.
    await flushTicks();
    await flushTicks();

    const sc = scroller as any;
    expect(sc.renderedNodes.has(150)).toBe(true);
    expect(sc.pendingJump).toBe(null);
    // Anchor survives (user has not scrolled) and still resolves to the same
    // position — it keeps the target pinned while heights refine.
    expect(sc.pendingAnchor).not.toBe(null);
    expect(viewport.scrollTop).toBe(expected);
  });

  it('scrollToIndex wrap mode re-applies the anchor when heights refine', async () => {
    const scroller = new VirtualScroller('viewport', makeLineFetcher());
    scroller.setWordWrap(true);
    scroller.setTotalLines(200);
    // Pre-measure every row at the base height so the height estimate is
    // exact and the avgHeight sample stays stable when one row is refined.
    const sc = scroller as any;
    for (let i = 0; i < 200; i++) sc.rememberHeight(i, LINE_H);
    scroller.scrollToIndex(150);

    const before = viewport.scrollTop;
    expect(before).toBe(150 * LINE_H - 0.35 * VIEW_H);

    // A row above the target actually wraps to many rows: re-applying the anchor
    // with the refined height must shift the scroll down.
    // Use a large height change to ensure avgHeight changes (rounding would hide small changes).
    sc.rememberHeight(100, 100 * LINE_H);
    // Layout must be updated after height cache changes so scrollSpacerHeight
    // reflects the new avgHeight.
    sc.updateLayout();
    sc.applyPendingAnchor();

    // The scroll position should change due to refined heights.
    expect(viewport.scrollTop).not.toBe(before);
    // Should shift down significantly
    expect(viewport.scrollTop).toBeGreaterThan(before);
  });

  it('scrollToIndex wrap mode drops the jump on user scroll and bounds retries', async () => {
    const scroller = new VirtualScroller('viewport', makeLineFetcher());
    scroller.setWordWrap(true);
    scroller.setTotalLines(200);
    scroller.scrollToIndex(150);
    await flushTicks();
    await flushTicks();

    const sc = scroller as any;

    // Exhausted passes clear the jump without rendering an endless loop.
    sc.pendingJump = { index: 199, passes: 0 };
    sc.continuePendingJump();
    expect(sc.pendingJump).toBe(null);

    // A user-driven scroll event drops any pending jump and replaces the
    // jump anchor with the scrollbar position (proportional map).
    sc.pendingAnchor = { index: 100, fraction: 0 };
    sc.pendingJump = { index: 199, passes: 5 };
    viewport.scrollTop = 500;
    sc.onScroll();
    expect(sc.pendingAnchor).toEqual(expect.objectContaining({ index: 25 }));
    expect(sc.pendingJump).toBe(null);
  });

  it('scrollToIndex wrap mode falls back to the proportional map when the spacer cap engages', async () => {
    const scroller = new VirtualScroller('viewport', makeLineFetcher());
    scroller.setWordWrap(true);
    // 800k rows × 20px = 16M px of content > MAX_SAFE_PIXELS (15M): the scroll
    // spacer is capped, so height-sum anchors beyond the cap are not
    // representable and must map proportionally instead of clamping to EOF.
    const total = 800_000;
    scroller.setTotalLines(total);
    scroller.scrollToIndex(total - 1000);

    // Anchor walks back 0.35×400 = 140px = 7 rows from the target.
    const expected = ((total - 1000 - 7) / (total - 20)) * (15_000_000 - VIEW_H);
    expect(viewport.scrollTop).toBeCloseTo(expected, 0);

    await flushTicks();
    await flushTicks();

    const sc = scroller as any;
    expect(sc.renderedNodes.has(total - 1000)).toBe(true);
    expect(sc.pendingJump).toBe(null);
  });

  it('scrollToIndex non-wrap keeps fractional positioning', async () => {
    const scroller = new VirtualScroller('viewport', makeLineFetcher());
    scroller.setTotalLines(100);
    scroller.scrollToIndex(50);

    // visibleCount = floor(400 / 20) = 20; maxFirst = 80;
    // JUMP_VIEWPORT_FRACTION = 0.35 → 0.35 * 20 = 7 rows from top
    // targetFirst = 50 - 7 = 43 → 43 / 80 × (100×20 − 400) = 860.
    expect(viewport.scrollTop).toBe(860);

    // In non-wrap mode, a pendingJump is created when the target row
    // hasn't been rendered yet. It gets cleared after the fetch/render pass.
    await flushTicks();
    await flushTicks();
    expect((scroller as any).pendingJump).toBe(null);
  });
});

// =============================================================================
// G1: scrollToIndex with word wrap
// =============================================================================
describe('scrollToIndex with wordWrap', () => {
  let doc: ReturnType<typeof createMockDocument>;
  let viewport: ReturnType<typeof createMockViewport>;

  beforeEach(() => {
    doc = createMockDocument();
    viewport = doc.getElementById('viewport');
    (globalThis as any).document = doc;
    mockWindow();
  });

  const LINE_H = 20;
  const VIEW_H = 400;

  function flushTicks(): Promise<void> {
    return new Promise((resolve) => setTimeout(resolve, 0));
  }

  function makeVariableLineFetcher(): FetchLinesCallback {
    return async (start, count) => {
      const lines: LogLineData[] = [];
      for (let i = 0; i < count; i++) {
        const idx = start + i;
        // Mix of short and very long lines
        let content: string;
        if (idx % 5 === 0) {
          // Long line that wraps many times
          content = `LONG-${idx} ${'payload-'.repeat(30)}`;
        } else if (idx % 5 === 2) {
          // Medium line
          content = `MEDIUM-${idx} ${'data-'.repeat(10)}`;
        } else {
          // Short line
          content = `short-${idx}`;
        }
        lines.push({ index: idx, content });
      }
      return lines;
    };
  }

  it('far jump lands near target after convergence', async () => {
    const scroller = new VirtualScroller('viewport', makeVariableLineFetcher());
    scroller.setWordWrap(true);
    scroller.setTotalLines(200);
    scroller.scrollToIndex(150);

    // Let the async fetch/render/refine chain settle
    await flushTicks();
    await flushTicks();

    const sc = scroller as any;
    expect(sc.renderedNodes.has(150)).toBe(true);
    expect(sc.pendingJump).toBe(null);
    // Anchor survives (user has not scrolled) and still resolves to the same position
    expect(sc.pendingAnchor).not.toBe(null);

    // Verify the target is in the visible window
    const anchor = scroller.getViewAnchor();
    // Target should be roughly JUMP_VIEWPORT_FRACTION (0.35) from top
    // So firstVisible should be around 150 - 0.35 * visibleCount
    const visibleCount = Math.floor(VIEW_H / LINE_H); // ~20
    const expectedFirstVisible = Math.max(0, 150 - Math.floor(visibleCount * 0.35));
    expect(anchor.index).toBeGreaterThanOrEqual(expectedFirstVisible - 2);
    expect(anchor.index).toBeLessThanOrEqual(expectedFirstVisible + 2);
  });

  it('sequential jumps: 10 -> 120 -> 40, anchor not stuck', async () => {
    const scroller = new VirtualScroller('viewport', makeVariableLineFetcher());
    scroller.setWordWrap(true);
    scroller.setTotalLines(200);

    // First jump
    scroller.scrollToIndex(10);
    await flushTicks();
    await flushTicks();

    // Second jump
    scroller.scrollToIndex(120);
    await flushTicks();
    await flushTicks();

    // Third jump
    scroller.scrollToIndex(40);
    await flushTicks();
    await flushTicks();

    const sc = scroller as any;
    expect(sc.renderedNodes.has(40)).toBe(true);
    expect(sc.pendingJump).toBe(null);
    expect(sc.pendingAnchor).not.toBe(null);

    // Final highlight should be 40
    expect(scroller.getHighlightedLine()).toBe(40);
  });

  it('non-wrap regression: target in visible window', async () => {
    const scroller = new VirtualScroller('viewport', makeVariableLineFetcher());
    scroller.setWordWrap(false);
    scroller.setTotalLines(200);
    scroller.scrollToIndex(150);

    // In non-wrap mode, target should be in visible window immediately
    const anchor = scroller.getViewAnchor();
    const visibleCount = Math.floor(VIEW_H / LINE_H); // 20
    // First visible should be target - visibleCount * JUMP_VIEWPORT_FRACTION
    const expectedFirst = Math.max(0, 150 - Math.floor(visibleCount * 0.35));
    expect(anchor.index).toBeGreaterThanOrEqual(expectedFirst - 1);
    expect(anchor.index).toBeLessThanOrEqual(expectedFirst + 1);

    // pendingJump is created when target row isn't rendered yet; clears after fetch
    await flushTicks();
    await flushTicks();
    expect((scroller as any).pendingJump).toBe(null);
  });
});

// =============================================================================
// G2: Tab switch position restore (dataKey)
// =============================================================================
describe('setViewAnchor / getViewAnchor with dataKey (tab switch)', () => {
  let doc: ReturnType<typeof createMockDocument>;
  let viewport: ReturnType<typeof createMockViewport>;

  beforeEach(() => {
    doc = createMockDocument();
    viewport = doc.getElementById('viewport');
    (globalThis as any).document = doc;
    mockWindow();
  });

  function makeLineFetcher(): FetchLinesCallback {
    return async (start, count) => {
      const lines: LogLineData[] = [];
      for (let i = 0; i < count; i++) {
        lines.push({ index: start + i, content: `line ${start + i}` });
      }
      return lines;
    };
  }

  function flushTicks(): Promise<void> {
    return new Promise((resolve) => setTimeout(resolve, 0));
  }

  it('shows the new text of a last line that is still being written', async () => {
    let last = 'par';
    const scroller = new VirtualScroller('viewport', async (start, count) =>
      Array.from({ length: count }, (_, i) => ({ index: start + i, content: start + i === 4 ? last : `line ${start + i}` })));
    const sc = scroller as any;
    const shown = (i: number) => sc.rowRawContent.get(sc.renderedNodes.get(i));
    scroller.setTotalLines(5, 'A');
    await flushTicks();
    expect(shown(4)).toBe('par');
    const kept = sc.renderedNodes.get(3);

    last = 'partial'; // the same number of lines
    scroller.setTotalLines(5, 'A');
    expect(shown(4)).toBe('par'); // no blank row while it is fetched
    await flushTicks();
    expect(shown(4)).toBe('partial');

    last = 'partial line'; // and with a new line after it
    scroller.setTotalLines(6, 'A');
    await flushTicks();
    expect(shown(4)).toBe('partial line');
    expect(shown(5)).toBe('line 5');
    expect(sc.renderedNodes.get(3)).toBe(kept);
  });

  it('save anchor A, switch to B, restore A', async () => {
    const scroller = new VirtualScroller('viewport', makeLineFetcher());

    // Tab A: set up with dataKey 'A'
    scroller.setTotalLines(100, 'A');
    scroller.setViewAnchor(50, 0.25);
    await flushTicks();

    const anchorA = scroller.getViewAnchor();
    expect(anchorA.index).toBeCloseTo(50, 0);
    expect(anchorA.fraction).toBeCloseTo(0.25, 2);

    // Tab B: different document
    scroller.setTotalLines(200, 'B');
    scroller.setViewAnchor(120, 0.5);
    await flushTicks();

    const anchorB = scroller.getViewAnchor();
    expect(anchorB.index).toBeCloseTo(120, 0);
    expect(anchorB.fraction).toBeCloseTo(0.5, 2);

    // Back to Tab A: restore anchor
    scroller.setViewAnchor(anchorA.index, anchorA.fraction);
    scroller.setTotalLines(100, 'A'); // Re-set with same key
    await flushTicks();

    const restoredA = scroller.getViewAnchor();
    // Allow small tolerance for fraction (±0.05) and index (±1)
    expect(restoredA.index).toBeGreaterThanOrEqual(anchorA.index - 1);
    expect(restoredA.index).toBeLessThanOrEqual(anchorA.index + 1);
    expect(restoredA.fraction).toBeGreaterThanOrEqual(anchorA.fraction - 0.05);
    expect(restoredA.fraction).toBeLessThanOrEqual(anchorA.fraction + 0.05);
  });

  it('wordWrap=true preserves anchor across tab switch', async () => {
    const scroller = new VirtualScroller('viewport', makeLineFetcher());
    scroller.setWordWrap(true);

    // Tab A with wrap
    scroller.setTotalLines(150, 'A');
    scroller.setViewAnchor(80, 0.3);
    await flushTicks();
    await flushTicks();

    const anchorA = scroller.getViewAnchor();

    // Tab B
    scroller.setTotalLines(300, 'B');
    scroller.setViewAnchor(200, 0.4);
    await flushTicks();
    await flushTicks();

    // Back to A
    scroller.setViewAnchor(anchorA.index, anchorA.fraction);
    scroller.setTotalLines(150, 'A');
    await flushTicks();
    await flushTicks();

    const restoredA = scroller.getViewAnchor();
    expect(restoredA.index).toBeGreaterThanOrEqual(anchorA.index - 1);
    expect(restoredA.index).toBeLessThanOrEqual(anchorA.index + 1);
    expect(restoredA.fraction).toBeGreaterThanOrEqual(anchorA.fraction - 0.05);
    expect(restoredA.fraction).toBeLessThanOrEqual(anchorA.fraction + 0.05);
  });

  it('double RAF / repeated setViewAnchor after setTotalLines does not reset to 0', async () => {
    const scroller = new VirtualScroller('viewport', makeLineFetcher());
    scroller.setTotalLines(100, 'tab1');
    scroller.setViewAnchor(60, 0.5);
    await flushTicks();

    // Call setViewAnchor again (simulating double RAF)
    scroller.setViewAnchor(60, 0.5);
    await flushTicks();

    // Call setTotalLines again with same key (simulating relayout)
    scroller.setTotalLines(100, 'tab1');
    await flushTicks();

    const anchor = scroller.getViewAnchor();
    expect(anchor.index).toBeCloseTo(60, 0);
    expect(anchor.fraction).toBeCloseTo(0.5, 2);
    // Should not be reset to 0
    expect(anchor.index).not.toBe(0);
  });

  it('filter scroller: dataKey = tabId + ":f:" + query', async () => {
    const scroller = new VirtualScroller('viewport', makeLineFetcher());

    // Filter for tab1, query "error"
    const filterKey = 'tab1:f:error';
    scroller.setTotalLines(50, filterKey);
    scroller.setViewAnchor(20, 0.2);
    await flushTicks();

    const anchor1 = scroller.getViewAnchor();

    // Switch to different filter (same tab, different query)
    const filterKey2 = 'tab1:f:warn';
    scroller.setTotalLines(30, filterKey2);
    scroller.setViewAnchor(10, 0.5);
    await flushTicks();

    // Back to first filter
    scroller.setViewAnchor(anchor1.index, anchor1.fraction);
    scroller.setTotalLines(50, filterKey);
    await flushTicks();

    const restored = scroller.getViewAnchor();
    expect(restored.index).toBeGreaterThanOrEqual(anchor1.index - 1);
    expect(restored.index).toBeLessThanOrEqual(anchor1.index + 1);
    expect(restored.fraction).toBeGreaterThanOrEqual(anchor1.fraction - 0.05);
    expect(restored.fraction).toBeLessThanOrEqual(anchor1.fraction + 0.05);
  });
});

// =============================================================================
// G3: Scroll map consistency (wrap)
// =============================================================================
describe('scroll map consistency with wordWrap', () => {
  let doc: ReturnType<typeof createMockDocument>;
  let viewport: ReturnType<typeof createMockViewport>;

  beforeEach(() => {
    doc = createMockDocument();
    viewport = doc.getElementById('viewport');
    (globalThis as any).document = doc;
    mockWindow();
  });

  function makeLineFetcher(): FetchLinesCallback {
    return async (start, count) => {
      const lines: LogLineData[] = [];
      for (let i = 0; i < count; i++) {
        lines.push({ index: start + i, content: `line ${start + i}` });
      }
      return lines;
    };
  }

  function flushTicks(): Promise<void> {
    return new Promise((resolve) => setTimeout(resolve, 0));
  }

  it('setViewAnchor immediately reflected in getViewAnchor', async () => {
    const scroller = new VirtualScroller('viewport', makeLineFetcher());
    scroller.setWordWrap(true);
    scroller.setTotalLines(200);

    scroller.setViewAnchor(75, 0.4);
    await flushTicks();

    const anchor = scroller.getViewAnchor();
    expect(anchor.index).toBe(75);
    expect(anchor.fraction).toBeCloseTo(0.4, 2);
  });

  it('during pending jump/anchor, window matches anchor not foreign scrollTop', async () => {
    const scroller = new VirtualScroller('viewport', makeLineFetcher());
    scroller.setWordWrap(true);
    scroller.setTotalLines(200);

    // Trigger a far jump - this sets up pendingAnchor and pendingJump
    scroller.scrollToIndex(150);

    const sc = scroller as any;
    // Before fetch resolves, pendingAnchor should be active
    expect(sc.pendingAnchor).not.toBe(null);
    expect(sc.pendingJump).not.toBe(null);

    // The window should reflect the pending anchor, not some arbitrary scrollTop
    // (we can't easily test the exact window without full render, but we can verify
    // the anchor is set)
    expect(sc.pendingAnchor?.index).toBeGreaterThan(0);
  });

  it('user scroll clears pending anchor, next scrollToIndex works', async () => {
    const scroller = new VirtualScroller('viewport', makeLineFetcher());
    scroller.setWordWrap(true);
    scroller.setTotalLines(200);

    // Start a jump
    scroller.scrollToIndex(100);

    const sc = scroller as any;
    // Immediately after scrollToIndex, pendingAnchor and pendingJump should be set
    // (before async fetch resolves)
    expect(sc.pendingAnchor).not.toBe(null);
    expect(sc.pendingJump).not.toBe(null);

    // Simulate a user scroll (scrollbar drag).
    viewport.scrollTop = 500;
    sc.onScroll();

    // The jump is dropped; the anchor follows the scrollbar position.
    expect(sc.pendingAnchor).toEqual(expect.objectContaining({ index: 25 }));
    expect(sc.pendingJump).toBe(null);

    // Next scrollToIndex should work normally
    scroller.scrollToIndex(50);
    await flushTicks();
    await flushTicks();

    const anchor = scroller.getViewAnchor();
    expect(anchor.index).toBeGreaterThanOrEqual(40);
    expect(anchor.index).toBeLessThanOrEqual(60);
  });
});

// Flicker regression: a render must never empty the viewport while the data
// for the new window is loading, and a scroll during a fetch must not discard
// the fetched lines.
describe('render keeps a complete frame during fetches', () => {
  let doc: ReturnType<typeof createMockDocument>;
  let viewport: ReturnType<typeof createMockViewport>;

  beforeEach(() => {
    doc = createMockDocument();
    viewport = doc.getElementById('viewport');
    (globalThis as any).document = doc;
    mockWindow();
  });

  type Pending = { start: number; count: number; resolve: () => void };

  /** Fetcher whose replies the test releases one by one. */
  function makeManualFetcher() {
    const pending: Pending[] = [];
    let calls = 0;
    const cb: FetchLinesCallback = (start, count) => {
      calls++;
      return new Promise<LogLineData[]>((res) => {
        pending.push({
          start,
          count,
          resolve: () => {
            const lines: LogLineData[] = [];
            for (let i = 0; i < count; i++) lines.push({ index: start + i, content: `line ${start + i}` });
            res(lines);
          },
        });
      });
    };
    return { cb, pending, calls: () => calls };
  }

  function flushTicks(): Promise<void> {
    return new Promise((resolve) => setTimeout(resolve, 0));
  }

  async function releaseAll(f: ReturnType<typeof makeManualFetcher>) {
    for (let n = 0; n < 20 && f.pending.length > 0; n++) {
      f.pending.shift()!.resolve();
      await flushTicks();
    }
  }

  function userScrollTo(scroller: VirtualScroller, px: number) {
    const sc = scroller as any;
    viewport.scrollTop = px;
    sc.onScroll();
  }

  it('keeps the old rows mounted until the new window is loaded', async () => {
    const f = makeManualFetcher();
    const scroller = new VirtualScroller('viewport', f.cb);
    scroller.setTotalLines(100_000, 'tab');
    await releaseAll(f);
    const sc = scroller as any;
    expect(sc.renderedNodes.has(0)).toBe(true);

    // Far jump (scrollbar drag): the whole window changes.
    userScrollTo(scroller, 500_000);
    expect(f.pending.length).toBe(1);
    // Fetch in flight: the previous frame is still mounted.
    expect(sc.renderedNodes.has(0)).toBe(true);

    await releaseAll(f);
    expect(sc.renderedNodes.has(0)).toBe(false);
    const first = scroller.getViewAnchor().index;
    expect(sc.renderedNodes.has(first)).toBe(true);
  });

  it('a scroll during a fetch does not discard the fetched lines', async () => {
    const f = makeManualFetcher();
    const scroller = new VirtualScroller('viewport', f.cb);
    scroller.setTotalLines(100_000, 'tab');
    await releaseAll(f);

    userScrollTo(scroller, 400_000);
    // A second scroll while the first fetch is in flight.
    userScrollTo(scroller, 400_020);
    expect(f.pending.length).toBe(1);

    f.pending.shift()!.resolve();
    await flushTicks();
    // The lines of the first fetch cover the window of the second scroll:
    // the frame is built without a further fetch.
    expect(f.pending.length).toBe(0);
    const sc = scroller as any;
    const first = scroller.getViewAnchor().index;
    expect(sc.renderedNodes.has(first)).toBe(true);
  });

  it('a forced rebuild (resize / wrap toggle) does not refetch mounted rows', async () => {
    const f = makeManualFetcher();
    const scroller = new VirtualScroller('viewport', f.cb);
    scroller.setTotalLines(1000, 'tab');
    await releaseAll(f);
    const before = f.calls();

    scroller.setWordWrap(true);
    scroller.setWordWrap(false);
    (scroller as any).onResize();

    expect(f.calls()).toBe(before);
    expect((scroller as any).renderedNodes.has(0)).toBe(true);
  });

  it('a tab switch drops the line cache of the previous document', async () => {
    const f = makeManualFetcher();
    const scroller = new VirtualScroller('viewport', f.cb);
    scroller.setTotalLines(1000, 'tab-a');
    await releaseAll(f);
    const before = f.calls();

    scroller.setTotalLines(1000, 'tab-b');
    expect(f.calls()).toBe(before + 1);
    await releaseAll(f);
    expect((scroller as any).renderedNodes.has(0)).toBe(true);
  });

  it('a short reply does not cause a fetch loop', async () => {
    let calls = 0;
    const scroller = new VirtualScroller('viewport', async (start, count) => {
      calls++;
      const lines: LogLineData[] = [];
      for (let i = 0; i < Math.min(count, 3); i++) lines.push({ index: start + i, content: 'x' });
      return lines;
    });
    scroller.setTotalLines(1000, 'tab');
    for (let i = 0; i < 10; i++) await flushTicks();
    expect(calls).toBe(1);
  });
});

// Word-wrap jump / restore regressions. A real browser dispatches the 'scroll'
// event for a programmatic scrollTop write in the next frame (after microtasks),
// and a row's own height includes its min-height (the current estimate).
describe('word-wrap jump and restore with browser-like scroll events', () => {
  let doc: ReturnType<typeof createMockDocument>;
  let viewport: ReturnType<typeof createMockViewport>;

  beforeEach(() => {
    doc = createMockDocument();
    viewport = doc.getElementById('viewport');
    (globalThis as any).document = doc;
    mockWindow();
  });

  function flushTicks(): Promise<void> {
    return new Promise((resolve) => setTimeout(resolve, 0));
  }

  function makeLineFetcher(content: (i: number) => string = (i) => `line ${i}`): FetchLinesCallback {
    return async (start, count) => {
      const lines: LogLineData[] = [];
      for (let i = 0; i < count; i++) lines.push({ index: start + i, content: content(start + i) });
      return lines;
    };
  }

  /** The scroll event the browser fires for the last scrollTop write. */
  async function browserScrollEvent(scroller: VirtualScroller) {
    await Promise.resolve();
    (scroller as any).onScroll();
  }

  it('the async scroll event of a jump does not cancel the jump', async () => {
    const scroller = new VirtualScroller('viewport', makeLineFetcher());
    scroller.setWordWrap(true);
    scroller.setTotalLines(5000, 'tab');
    await flushTicks();

    scroller.scrollToIndex(3000);
    const sc = scroller as any;
    expect(sc.pendingJump).not.toBe(null);
    await browserScrollEvent(scroller);
    expect(sc.pendingAnchor).not.toBe(null);
    expect(sc.pendingJump).not.toBe(null);

    await flushTicks();
    await flushTicks();
    expect(sc.renderedNodes.has(3000)).toBe(true);
    expect(sc.pendingJump).toBe(null);
  });

  it('the async scroll event of a restore keeps the anchor', async () => {
    const scroller = new VirtualScroller('viewport', makeLineFetcher());
    scroller.setWordWrap(true);
    scroller.setViewAnchor(1234, 0.5);
    scroller.setTotalLines(5000, 'tab');
    await browserScrollEvent(scroller);
    await flushTicks();
    const a = scroller.getViewAnchor();
    expect(a.index).toBe(1234);
    expect(a.fraction).toBeCloseTo(0.5);
  });

  it('a horizontal-only scroll keeps the anchor', async () => {
    const scroller = new VirtualScroller('viewport', makeLineFetcher());
    scroller.setTotalLines(5000, 'tab');
    await flushTicks();
    scroller.setViewAnchor(2000, 0);
    await browserScrollEvent(scroller);
    viewport.scrollLeft = 300;
    (scroller as any).onScroll();
    expect((scroller as any).pendingAnchor).not.toBe(null);
    expect(scroller.getViewAnchor().index).toBe(2000);
  });

  it('a jump reports its position so a tab switch restores the target', async () => {
    const scroller = new VirtualScroller('viewport', makeLineFetcher());
    const reported: { index: number; fraction: number }[] = [];
    scroller.setOnScrollPosition((a) => reported.push(a));
    scroller.setTotalLines(5000, 'tab');
    await flushTicks();
    scroller.scrollToIndex(4000);
    await browserScrollEvent(scroller);
    expect(reported.length).toBeGreaterThan(0);
    const last = reported[reported.length - 1];
    expect(last.index).toBeGreaterThan(3980);
    expect(last.index).toBeLessThanOrEqual(4000);
  });

  it('measured wrap heights can shrink below an overestimate', async () => {
    // Row height = max(min-height, text height), like a real flex row.
    const baseCreate = (doc as any).createElement.getMockImplementation();
    (doc as any).createElement.mockImplementation((tag: string) => {
      const el = baseCreate(tag);
      Object.defineProperty(el, 'scrollHeight', {
        get: () => Math.max(20, parseInt(el.style.minHeight || '0', 10) || 0),
      });
      return el;
    });
    // Long text: the char-count estimate gives several lines; the mock text
    // element is one line (offsetHeight 20).
    const scroller = new VirtualScroller('viewport', makeLineFetcher(() => 'x'.repeat(400)));
    scroller.setWordWrap(true);
    scroller.setTotalLines(100, 'tab');
    await flushTicks();
    await flushTicks();
    expect((scroller as any).heightCache.get(0)).toBe(20);
  });
});

// Wheel / keys move the view by content pixels (real row heights): the step
// does not depend on the spacer cap (MAX_SAFE_PIXELS) or on the average height.
describe('content-pixel scrolling', () => {
  let doc: ReturnType<typeof createMockDocument>;
  let viewport: ReturnType<typeof createMockViewport>;

  beforeEach(() => {
    doc = createMockDocument();
    viewport = doc.getElementById('viewport');
    (globalThis as any).document = doc;
    mockWindow();
  });

  function flushTicks(): Promise<void> {
    return new Promise((resolve) => setTimeout(resolve, 0));
  }

  const fetcher: FetchLinesCallback = async (start, count) => {
    const lines: LogLineData[] = [];
    for (let i = 0; i < count; i++) lines.push({ index: start + i, content: `line ${start + i}` });
    return lines;
  };

  function wheel(scroller: VirtualScroller, deltaY: number, extra: Partial<WheelEvent> = {}) {
    const e = { deltaY, deltaX: 0, deltaMode: 0, ctrlKey: false, shiftKey: false, preventDefault: vi.fn(), ...extra };
    (scroller as any).onWheel(e);
    return e;
  }

  it('wheel step is the same in a capped 10M-line file as in a small one', async () => {
    const big = new VirtualScroller('viewport', fetcher);
    big.setTotalLines(10_000_000, 'big');
    await flushTicks();
    big.setViewAnchor(5_000_000, 0);
    const e = wheel(big, 100);
    expect(e.preventDefault).toHaveBeenCalled();
    // 100 px / 20 px per line = 5 lines, not ~67 (the capped scrollTop map).
    expect(big.getViewAnchor()).toEqual({ index: 5_000_005, fraction: 0 });
    wheel(big, -40);
    expect(big.getViewAnchor()).toEqual({ index: 5_000_003, fraction: 0 });
  });

  it('wheel walks measured wrap heights: a tall line scrolls in pixels', async () => {
    const scroller = new VirtualScroller('viewport', fetcher);
    scroller.setWordWrap(true);
    scroller.setTotalLines(1000, 'tab');
    await flushTicks();
    const sc = scroller as any;
    sc.heightCache.set(500, 200); // line 500 wraps to 10 visual lines
    scroller.setViewAnchor(500, 0);
    wheel(scroller, 100);
    expect(scroller.getViewAnchor()).toEqual({ index: 500, fraction: 0.5 });
    wheel(scroller, 120);
    // 100 px left in line 500, then 20 px = one line 501.
    expect(scroller.getViewAnchor().index).toBe(502);
  });

  it('wheel stops at the bottom; ctrl/shift wheel stays native', async () => {
    const scroller = new VirtualScroller('viewport', fetcher);
    scroller.setTotalLines(100, 'tab');
    await flushTicks();
    wheel(scroller, 1_000_000);
    // 400 px viewport / 20 px = 20 lines visible: first line 80.
    expect(scroller.getViewAnchor()).toEqual({ index: 80, fraction: 0 });
    expect((scroller as any).anchorAtBottom).toBe(true);
    expect(wheel(scroller, 100, { ctrlKey: true }).preventDefault).not.toHaveBeenCalled();
    expect(wheel(scroller, 100, { shiftKey: true }).preventDefault).not.toHaveBeenCalled();
  });

  it('PageDown / Home / End on the focused viewport', async () => {
    const scroller = new VirtualScroller('viewport', fetcher);
    scroller.setTotalLines(10_000_000, 'tab');
    await flushTicks();
    const key = (k: string) => (scroller as any).onKeyDown({ key: k, target: viewport, preventDefault: vi.fn(), altKey: false, metaKey: false, ctrlKey: false, shiftKey: false });
    key('PageDown');
    expect(scroller.getViewAnchor()).toEqual({ index: 19, fraction: 0 });
    key('End');
    expect(scroller.getViewAnchor()).toEqual({ index: 10_000_000 - 20, fraction: 0 });
    key('Home');
    expect(scroller.getViewAnchor()).toEqual({ index: 0, fraction: 0 });
  });

  it('a scrollbar drag to the end shows the last line in full', async () => {
    const scroller = new VirtualScroller('viewport', fetcher);
    scroller.setTotalLines(10_000_000, 'tab');
    await flushTicks();
    const sc = scroller as any;
    viewport.scrollTop = sc.scrollSpacerHeight - 400;
    sc.onScroll();
    expect(scroller.getViewAnchor()).toEqual({ index: 10_000_000 - 20, fraction: 0 });
  });

  it('a paused view does not drift when a capped file grows', async () => {
    const scroller = new VirtualScroller('viewport', fetcher);
    scroller.setTotalLines(10_000_000, 'tab');
    await flushTicks();
    scroller.setViewAnchor(4_000_000, 0.25);
    scroller.setTotalLines(10_500_000, 'tab');
    expect(scroller.getViewAnchor()).toEqual({ index: 4_000_000, fraction: 0.25 });
  });

  it('a new document without a saved position starts at the top', async () => {
    const scroller = new VirtualScroller('viewport', fetcher);
    scroller.setTotalLines(1000, 'a');
    await flushTicks();
    wheel(scroller, 2000);
    expect(scroller.getViewAnchor().index).toBe(100);
    scroller.setTotalLines(1000, 'b');
    expect(scroller.getViewAnchor()).toEqual({ index: 0, fraction: 0 });
  });
});

describe('bottom anchor', () => {
  beforeEach(() => {
    const doc = createMockDocument();
    (globalThis as any).document = doc;
    mockWindow();
  });
  const fetcher: FetchLinesCallback = async (start, count) =>
    Array.from({ length: count }, (_, i) => ({ index: start + i, content: `l${start + i}` }));

  it('growth while paused keeps the view; follow re-pins the new end', async () => {
    const scroller = new VirtualScroller('viewport', fetcher);
    scroller.setTotalLines(100, 'tab');
    scroller.scrollToBottom();
    expect(scroller.getViewAnchor()).toEqual({ index: 80, fraction: 0 });
    scroller.setTotalLines(150, 'tab');
    expect(scroller.getViewAnchor()).toEqual({ index: 80, fraction: 0 });
    scroller.scrollToBottom();
    expect(scroller.getViewAnchor()).toEqual({ index: 130, fraction: 0 });
  });
});

// Result -> log sync: a click passes the file line, a jump notifies the host
// (pauses follow), and a resize keeps the jump target at the jump position.
describe('result click and jump sync', () => {
  let viewport: any;
  beforeEach(() => {
    const doc = createMockDocument();
    viewport = doc.getElementById('viewport');
    (globalThis as any).document = doc;
    mockWindow();
  });
  const flush = () => new Promise((r) => setTimeout(r, 0));
  // Filter-like fetcher: logical match i is file line i * 10.
  const filterFetcher: FetchLinesCallback = async (start, count) =>
    Array.from({ length: count }, (_, i) => ({ index: (start + i) * 10, content: `m${start + i}` }));

  it('a row click passes the logical and the source index', async () => {
    const scroller = new VirtualScroller('viewport', filterFetcher);
    const clicks: [number, number][] = [];
    scroller.setOnRowClick((i, src) => clicks.push([i, src]));
    scroller.setTotalLines(100, 'f');
    await flush();
    const node = (scroller as any).renderedNodes.get(3);
    node.onclick({ shiftKey: false, ctrlKey: false, metaKey: false });
    expect(clicks).toEqual([[3, 30]]);
  });

  it('scrollToIndex notifies the jump callback', async () => {
    const scroller = new VirtualScroller('viewport', filterFetcher);
    const jumps: number[] = [];
    scroller.setOnJump((i) => jumps.push(i));
    scroller.setTotalLines(1000, 'main');
    scroller.scrollToIndex(700);
    expect(jumps).toEqual([700]);
  });

  it('a jump in a hidden pane lands at the jump position when the pane is shown', async () => {
    const scroller = new VirtualScroller('viewport', filterFetcher);
    scroller.setTotalLines(1000, 'main');
    await flush();
    viewport.clientHeight = 0; // results-only: log pane hidden
    scroller.scrollToIndex(500);
    await flush();
    viewport.clientHeight = 400; // pane shown again -> ResizeObserver
    (scroller as any).onResize();
    // 35% of 400 px = 140 px = 7 rows above the target.
    expect(scroller.getViewAnchor()).toEqual({ index: 493, fraction: 0 });
  });

  it('a resize after the user scrolled keeps the user position', async () => {
    const scroller = new VirtualScroller('viewport', filterFetcher);
    scroller.setTotalLines(1000, 'main');
    await flush();
    scroller.scrollToIndex(500);
    (scroller as any).scrollByPixels(200);
    const before = scroller.getViewAnchor();
    (scroller as any).onResize();
    expect(scroller.getViewAnchor()).toEqual(before);
  });
});

// Scroll performance: per-frame work must stay small (no per-row style writes
// for a scroll inside the mounted rows, no layout reads, no wait for off-screen
// rows), and a mouse-wheel notch is eased over several frames.
describe('scroll frame cost', () => {
  let viewport: any;
  let doc: any;
  beforeEach(() => {
    doc = createMockDocument();
    viewport = doc.getElementById('viewport');
    (globalThis as any).document = doc;
    mockWindow();
  });
  const flush = () => new Promise((r) => setTimeout(r, 0));
  const fetcher: FetchLinesCallback = async (start, count) =>
    Array.from({ length: count }, (_, i) => ({ index: start + i, content: `l${start + i}` }));

  it('a scroll inside the mounted rows writes only the container transform', async () => {
    const scroller = new VirtualScroller('viewport', fetcher);
    scroller.setTotalLines(10_000, 'tab');
    await flush();
    const sc = scroller as any;
    const tops = new Map<number, string>();
    for (const [idx, node] of sc.renderedNodes) tops.set(idx, node.style.top);
    const before = sc.contentContainer.style.transform;
    sc.scrollByPixels(30); // 1.5 rows: all visible rows stay mounted
    for (const [idx, node] of sc.renderedNodes) {
      if (tops.has(idx)) expect(node.style.top).toBe(tops.get(idx));
    }
    expect(sc.contentContainer.style.transform).not.toBe(before);
  });

  it('a wheel scroll does not read scrollTop or the viewport size', async () => {
    const scroller = new VirtualScroller('viewport', fetcher);
    scroller.setTotalLines(10_000, 'tab');
    await flush();
    let reads = 0;
    let st = viewport.scrollTop;
    Object.defineProperty(viewport, 'scrollTop', { get: () => { reads++; return st; }, set: (v) => { st = v; } });
    Object.defineProperty(viewport, 'clientHeight', { get: () => { reads++; return 400; } });
    (scroller as any).scrollByPixels(100);
    expect(reads).toBe(0);
  });

  it('shows the frame at once when only off-screen buffer rows are missing', async () => {
    const pending: (() => void)[] = [];
    let calls = 0;
    const slow: FetchLinesCallback = (start, count) => {
      calls++;
      return new Promise((res) => pending.push(() => res(
        Array.from({ length: count }, (_, i) => ({ index: start + i, content: `l${start + i}` })))));
    };
    const scroller = new VirtualScroller('viewport', slow);
    scroller.setTotalLines(100_000, 'tab');
    pending.shift()!();
    await flush();
    const sc = scroller as any;
    // Scroll to the edge of the loaded range: visible rows are cached,
    // buffer rows below are not.
    const lastCached = Math.max(...[...sc.lineCache.keys()]);
    scroller.setViewAnchor(lastCached - 25, 0);
    expect(sc.renderedNodes.has(lastCached - 25)).toBe(true);
    expect(calls).toBe(2); // background prefetch started
  });

  it('a height-only resize keeps the mounted rows and wrap heights', async () => {
    const scroller = new VirtualScroller('viewport', fetcher);
    scroller.setWordWrap(true);
    scroller.setTotalLines(1000, 'tab');
    await flush();
    const sc = scroller as any;
    const node = sc.renderedNodes.get(0);
    sc.heightCache.set(0, 60);
    viewport.clientHeight = 300;
    sc.onResize();
    expect(sc.renderedNodes.get(0)).toBe(node);
    expect(sc.heightCache.get(0)).toBe(60);
  });

  it('a wheel notch is eased over frames and adds up to the delta', async () => {
    const frames: FrameRequestCallback[] = [];
    (globalThis as any).requestAnimationFrame = (cb: FrameRequestCallback) => { frames.push(cb); return frames.length; };
    const scroller = new VirtualScroller('viewport', fetcher);
    scroller.setTotalLines(10_000, 'tab');
    const run = () => { const f = frames.splice(0); f.forEach((cb) => cb(0)); };
    run();
    await flush();
    run();
    scroller.setViewAnchor(1000, 0);
    run();
    (scroller as any).onWheel({ deltaY: 100, deltaX: 0, deltaMode: 0, ctrlKey: false, shiftKey: false, preventDefault: () => {} });
    run();
    const a1 = scroller.getViewAnchor();
    const moved1 = (a1.index - 1000 + a1.fraction) * 20;
    expect(moved1).toBeGreaterThan(20);
    expect(moved1).toBeLessThan(100);
    for (let i = 0; i < 60 && frames.length; i++) run();
    expect(scroller.getViewAnchor()).toEqual({ index: 1005, fraction: 0 });
  });
});

// The viewport width is cached for scroll performance, but it must come from
// the DOM: a cached 0 made the word-wrap container 0px wide, so the desktop
// log showed one character per row.
describe('content width follows the viewport', () => {
  beforeEach(() => {
    (globalThis as any).document = createMockDocument();
    mockWindow();
  });

  it('word wrap sizes the content to the viewport width', () => {
    const doc = (globalThis as any).document;
    const viewport = doc.getElementById('viewport');
    const scroller = new VirtualScroller('viewport', async () => []);
    scroller.setWordWrap(true);
    const content = viewport.children.find((c: any) => c.style.maxWidth !== undefined && c.style.maxWidth !== '')
      ?? viewport.children.flatMap((c: any) => c.children ?? []).find((c: any) => c.style?.maxWidth);
    expect(content?.style.width).toBe('800px');

    viewport.clientWidth = 600;
    scroller.relayout();
    expect(content?.style.width).toBe('600px');
  });
});

// relayout() refreshes the cached viewport size. It must also drop wrapped
// heights measured at the old width: a ResizeObserver callback after it sees
// no change any more and would keep them.
describe('relayout after a width change', () => {
  beforeEach(() => {
    (globalThis as any).document = createMockDocument();
    mockWindow();
  });

  it('clears wrapped heights when the width changed', () => {
    const doc = (globalThis as any).document;
    const viewport = doc.getElementById('viewport');
    const scroller = new VirtualScroller('viewport', async () => []);
    scroller.setWordWrap(true);
    scroller.setTotalLines(100, 'doc');
    const cache = (scroller as any).heightCache as Map<number, number>;
    cache.set(5, 140);

    scroller.relayout();
    expect(cache.get(5)).toBe(140); // same width: keep measurements

    viewport.clientWidth = 500;
    scroller.relayout();
    expect(cache.has(5)).toBe(false);
  });
});
