import { LogHighlighter } from './log_highlighter';
import { showToast } from './toast';

export interface LogLineData {
  index: number;
  content: string;
}

export type FetchLinesCallback = (start: number, count: number) => Promise<LogLineData[]>;

export class VirtualScroller {
  private viewport: HTMLElement;
  private contentContainer: HTMLElement;
  // Empty flow element that gives the scroll viewport its (capped) scroll
  // range. The rows themselves live in `contentContainer`, which is pinned to
  // the visible viewport via CSS `position: sticky`, so rows are always
  // positioned at small coordinates (0..viewportHeight) and never hit the
  // browser's per-element pixel cap (which would blur/clip them).
  private scrollSpacer: HTMLElement;
  private lineHeight = 20;
  private totalLines = 0;
  /** Identity of the bound document; change forces full rebuild (tab switch). */
  private dataKey = '';
  private visibleCount = 0;
  private bufferCount = 25;
  private fetchCallback: FetchLinesCallback;

  /** Full text wrap with variable row height (no clipping). */
  private wordWrap = false;
  private heightCache = new Map<number, number>();
  private avgHeight = 20;
  private charWidthPx = 8;

  private scrollSpacerHeight = 0;
  private contentWidthPx = 0;
  private bottomInset = 0;
  private static readonly MAX_SAFE_PIXELS = 15_000_000;
  /** scrollToIndex places the target this fraction of the viewport below the top. */
  private static readonly JUMP_VIEWPORT_FRACTION = 0.35;
  /** Max height-refinement passes a wrap-mode jump may take to converge. */
  private static readonly MAX_JUMP_PASSES = 8;

  private fetchInFlight = false;
  private pendingRender = false;
  /** A forced render waits for a fetch; the follow-up render must also be forced. */
  private pendingForce = false;
  /** Fetched line data by logical index (null = the backend returned no line).
   *  Lets a render build a full frame without an IPC round-trip. */
  private lineCache = new Map<number, LogLineData | null>();
  /** Incremented on every cache invalidation: a fetch started in an older
   *  epoch must not write its lines into the cache of a new document. */
  private cacheEpoch = 0;
  /** Mounted rows whose text may have changed: the last line of a log can
   *  still be written. They stay on screen until their new text is fetched. */
  private staleRows = new Set<number>();
  private static readonly LINE_CACHE_MAX = 4000;

  private renderedNodes = new Map<number, HTMLElement>();
  private poolNodes: HTMLElement[] = [];
  private isRequestPending = false;
  private generation = 0;
  private highlightedLineIndex: number | null = null;
  private currentSearchQuery = '';
  private currentSearchIsRegex = false;
  private onRowClickCallback?: (index: number, sourceIndex: number) => void;
  private onJumpCallback?: (index: number) => void;
  /** Line of the last scrollToIndex while the user has not scrolled since:
   *  a resize (splitter, results-only toggle, window) re-places it at the
   *  jump position instead of keeping the old top line. */
  private jumpTarget: number | null = null;
  private onScrollPauseCallback?: () => void;
  private onScrollPositionCallback?: (anchor: { index: number; fraction: number }) => void;
  /** Pixel scroll to re-apply after layout (derived from pendingAnchor). */
  private pendingScrollTop: number | null = null;
  /** Content anchor to re-apply after setTotalLines / async fetch (wrap-safe). */
  private pendingAnchor: { index: number; fraction: number } | null = null;
  /** Bounded retry state for wrap-mode scrollToIndex: re-apply the anchor until
   *  the target row is mounted/measured (heights for unvisited lines are only
   *  estimated, so the first scroll can land short of the target). */
  private pendingJump: { index: number; passes: number } | null = null;
  /** scrollTop written by the scroller itself. The browser dispatches the
   *  'scroll' event asynchronously (in the next frame), so onScroll compares
   *  the position with this value to tell a programmatic scroll from a user one. */
  private expectedScrollTop: number | null = null;
  /** scrollTop at the last scroll event or write; equal value = horizontal-only scroll. */
  private lastKnownScrollTop = 0;
  /** The view anchor is the bottom of the document: height refinements keep
   *  the last line at the viewport bottom, not the first line at the top. */
  private anchorAtBottom = false;
  /** A caller set the anchor since the last setTotalLines (restore, jump,
   *  follow). A new document without an explicit anchor starts at the top. */
  private anchorExplicit = false;
  /** Wheel delta in px, applied once per frame. */
  private wheelAccum = 0;
  private wheelRaf = 0;
  /** Content px still to scroll by the smooth wheel animation. */
  private smoothRemaining = 0;
  private smoothRaf = 0;
  /** Viewport size, cached: reading clientHeight/clientWidth after a DOM
   *  change forces a synchronous layout. Updated on resize/relayout. */
  private viewH = 0;
  private viewW = 0;
  /** Viewport size at the last onResize. */
  private resizedH = -1;
  private resizedW = -1;
  private resizing = false;
  private resizeSettle: ReturnType<typeof setTimeout> | undefined;
  private static readonly RESIZE_SETTLE_MS = 120;
  /** Row offsets are relative to this index; the container is translated by
   *  the scroll offset, so a scroll within the mounted rows is one write. */
  private rowBase = 0;
  private rowTop = new WeakMap<HTMLElement, number>();
  private rowMinH = new WeakMap<HTMLElement, number>();
  private containerShift = NaN;
  private lineHeightVar = '';
  private static readonly SMOOTH_FACTOR = 0.35;
  private scrollPosRaf = 0;
  private measureWidthRaf = 0;


  private selectionStart: number | null = null;
  private selectionEnd: number | null = null;
  private isSelecting = false;
  private selectionAnchor: number | null = null;
  /** Non-contiguous selection (Ctrl/Cmd+click/drag). When non-empty, takes priority over the range. */
  private selectedLines = new Set<number>();
  /** Ctrl/Cmd drag: base set at mousedown + range being added on top. */
  private ctrlAddBase: Set<number> | null = null;
  private ctrlAddStart: number | null = null;
  private ctrlAddMoved = false;
  /** Plain mousedown on text — native character selection is active (do not steal it). */
  private nativeSelecting = false;
  private nativeSelectStartIdx: number | null = null;
  private nativeSelectEndIdx: number | null = null;
  private selectPendingX: number | null = null;
  /** Line-range drag (gutter / after explicit promote). */
  private selectRaf = 0;
  private selectPendingY: number | null = null;
  private selectScrollDir = 0;
  private selectScrollTimer = 0;

  private rowRawContent = new WeakMap<HTMLElement, string>();
  private rowHighlightKey = new WeakMap<HTMLElement, string>();
  /** Rows rendered before the backend answered with their regex matches. */
  private rowsAwaitingMatches = new WeakSet<HTMLElement>();
  private rowData = new WeakMap<HTMLElement, LogLineData>();

  constructor(viewportId: string, fetchCallback: FetchLinesCallback) {
    this.viewport = document.getElementById(viewportId)!;
    this.fetchCallback = fetchCallback;
    if (this.viewport.tabIndex < 0) this.viewport.tabIndex = 0;

    this.contentContainer = document.createElement('div');
    this.contentContainer.className = 'log-content-container';
    this.viewport.appendChild(this.contentContainer);

    this.scrollSpacer = document.createElement('div');
    this.scrollSpacer.className = 'log-scroll-spacer';
    this.viewport.appendChild(this.scrollSpacer);

    LogHighlighter.onMatchesReady(() => this.onMatchesReady());

    this.viewport.addEventListener('scroll', () => this.onScroll(), { passive: true });
    // Wheel and keys move the view by content pixels (real row heights), not
    // by scrollTop: with a capped spacer or variable wrap heights, one scrollTop
    // pixel is not one content pixel.
    this.viewport.addEventListener('wheel', (e) => this.onWheel(e as WheelEvent), { passive: false });
    this.viewport.addEventListener('keydown', (e) => this.onKeyDown(e as KeyboardEvent));
    window.addEventListener('resize', () => this.onResize());
    // Panel/splitter size changes do not fire window.resize — observe the viewport.
    if (typeof ResizeObserver !== 'undefined') {
      // Runs after layout and before paint: a frame later the rows would be
      // painted once with the heights of the old width.
      const ro = new ResizeObserver(() => {
        // A window resize was already handled by its own event.
        if (this.viewport.clientHeight === this.resizedH && this.viewport.clientWidth === this.resizedW) return;
        this.onResize();
      });
      ro.observe(this.viewport);
    }

    this.measureViewport();
    this.updateLayout();
    this.recalculateVisible();
    this.attachSelectionListeners();
  }

  /** Read the viewport size (layout read). Returns true if it changed. */
  private measureViewport(): { heightChanged: boolean; widthChanged: boolean } {
    const h = this.viewport.clientHeight || 0;
    const w = this.viewport.clientWidth || 0;
    const r = { heightChanged: h !== this.viewH, widthChanged: w !== this.viewW };
    this.viewH = h;
    this.viewW = w;
    return r;
  }

  /** Force layout + soft render after panel becomes visible (tab switch / session restore). */
  public relayout() {
    // Same width/font check as onResize: this call updates the cached size,
    // so a ResizeObserver callback after it no longer sees the change and
    // would leave stale wrapped heights in place.
    const { widthChanged } = this.measureViewport();
    const prevLine = this.lineHeight;
    this.measureLineHeight();
    this.measureCharWidth();
    const rebuild = widthChanged || this.lineHeight !== prevLine;
    if (this.wordWrap && rebuild) this.heightCache.clear();
    this.updateLayout();
    this.recalculateVisible();
    this.applyPendingAnchor();
    this.render(rebuild);
  }

  private fractionFromScrollTop(scrollTop: number): number {
    const maxScroll = this.scrollSpacerHeight - this.effectiveClientHeight();
    if (maxScroll <= 0) return 0;
    return Math.max(0, Math.min(1, scrollTop / maxScroll));
  }

  private updateLayout() {
    const unit = this.wordWrap ? Math.max(this.lineHeight, this.avgHeight) : this.lineHeight;
    const full = this.totalLines * unit;
    this.scrollSpacerHeight = Math.min(full, VirtualScroller.MAX_SAFE_PIXELS);
    this.scrollSpacer.style.height = `${Math.max(0, this.scrollSpacerHeight - this.effectiveClientHeight())}px`;
    this.contentContainer.style.height = `${this.effectiveClientHeight()}px`;
    this.applyContentWidth();
    this.setLineHeightVar();
    // visibleCount sets maxFirst for the scrollTop <-> index map. A stale value
    // (avgHeight changed) shifts the view on the first user scroll after a jump.
    this.recalculateVisible();
  }

  /** A style write on <html> restyles the document: write only on change. */
  private setLineHeightVar() {
    const v = `${this.lineHeight}px`;
    if (v === this.lineHeightVar) return;
    this.lineHeightVar = v;
    document.documentElement.style.setProperty('--line-height', v);
  }

  private applyContentWidth() {
    if (this.wordWrap) {
      const w = this.viewW;
      this.scrollSpacer.style.width = `${w}px`;
      this.contentContainer.style.minWidth = `${w}px`;
      this.contentContainer.style.width = `${w}px`;
      this.contentContainer.style.maxWidth = `${w}px`;
      return;
    }
    const w = Math.max(this.contentWidthPx, this.viewW);
    this.scrollSpacer.style.width = `${w}px`;
    this.contentContainer.style.minWidth = `${w}px`;
    this.contentContainer.style.width = '';
    this.contentContainer.style.maxWidth = '';
  }

  private resetHorizontalExtent() {
    this.contentWidthPx = 0;
    this.viewport.scrollLeft = 0;
    this.applyContentWidth();
  }

  private scheduleMeasureContentWidth() {
    if (this.measureWidthRaf) return;
    this.measureWidthRaf = requestAnimationFrame(() => {
      this.measureWidthRaf = 0;
      this.measureContentWidth();
    });
  }

  /** Grow the horizontal extent for newly mounted rows only (the extent only
   *  grows until the document changes, so old rows need no re-measure). */
  private pendingWidthNodes: HTMLElement[] = [];
  private scheduleMeasureNewRows(nodes: HTMLElement[]) {
    if (this.wordWrap || nodes.length === 0) return;
    this.pendingWidthNodes.push(...nodes);
    if (this.measureWidthRaf) return;
    this.measureWidthRaf = requestAnimationFrame(() => {
      this.measureWidthRaf = 0;
      const list = this.pendingWidthNodes;
      this.pendingWidthNodes = [];
      let maxW = Math.max(this.contentWidthPx, this.viewW);
      for (const node of list) {
        if (!node.isConnected && node.isConnected !== undefined) continue;
        const sw = node.scrollWidth;
        if (sw > maxW) maxW = sw;
      }
      if (maxW !== this.contentWidthPx) {
        this.contentWidthPx = maxW;
        this.applyContentWidth();
      }
    });
  }

  private measureContentWidth() {
    if (this.wordWrap) {
      this.contentWidthPx = this.viewW;
      this.applyContentWidth();
      return;
    }
    let maxW = this.viewW;
    for (const node of this.renderedNodes.values()) {
      const sw = node.scrollWidth;
      if (sw > maxW) maxW = sw;
    }
    if (maxW !== this.contentWidthPx) {
      this.contentWidthPx = maxW;
      this.applyContentWidth();
    }
  }

  public setBottomInset(px: number) {
    this.bottomInset = Math.max(0, px);
    this.updateLayout();
  }

  private effectiveClientHeight(): number {
    return Math.max(1, this.viewH - this.bottomInset);
  }

  public setWordWrap(enabled: boolean) {
    if (this.wordWrap === enabled) return;
    this.wordWrap = enabled;
    this.heightCache.clear();
    this.avgHeight = this.lineHeight;
    this.contentContainer.classList.toggle('word-wrap', enabled);
    this.contentWidthPx = 0;
    this.applyContentWidth();
    this.updateLayout();
    this.recalculateVisible();
    this.render(true);
  }

  public getWordWrap(): boolean {
    return this.wordWrap;
  }

  public refreshMetrics() {
    this.heightCache.clear();
    this.avgHeight = this.lineHeight;
    this.measureLineHeight();
    this.measureCharWidth();
    this.updateLayout();
    this.recalculateVisible();
    this.render(true);
  }

  private measureCharWidth() {
    const sample = document.createElement('span');
    sample.className = 'log-text';
    sample.style.position = 'absolute';
    sample.style.visibility = 'hidden';
    sample.style.whiteSpace = 'pre';
    sample.textContent = 'MMMMMMMMMM';
    this.contentContainer.appendChild(sample);
    const w = sample.getBoundingClientRect().width;
    sample.remove();
    if (w > 0) this.charWidthPx = w / 10;
  }

  private textWidthPx(): number {
    const gutter = !document.body.classList.contains('hide-line-numbers') ? 78 : 8;
    return Math.max(40, (this.viewW || 800) - gutter);
  }

  private estimateHeight(content: string): number {
    if (!this.wordWrap) return this.lineHeight;
    const cw = Math.max(4, this.charWidthPx);
    const cols = Math.max(1, Math.floor(this.textWidthPx() / cw));
    // Only the clipped part is rendered (plus one row for the marker).
    let text = content || '';
    let lines = 0;
    if (LogHighlighter.isTruncated(text)) {
      text = text.slice(0, LogHighlighter.MAX_RENDER_CHARS);
      lines = 1;
    }
    const parts = text.split('\n');
    for (const p of parts) {
      lines += Math.max(1, Math.ceil(Math.max(1, p.length) / cols));
    }
    return Math.max(this.lineHeight, lines * this.lineHeight);
  }

  private heightOf(index: number): number {
    if (!this.wordWrap) return this.lineHeight;
    return this.heightCache.get(index) ?? this.avgHeight;
  }

  private rememberHeight(index: number, h: number) {
    const prev = this.heightCache.get(index);
    if (prev === h) return false;
    this.heightCache.set(index, h);
    // Recompute average from a bounded sample of cache values.
    let sum = 0;
    let n = 0;
    for (const v of this.heightCache.values()) {
      sum += v;
      n++;
      if (n >= 200) break;
    }
    if (n > 0) this.avgHeight = Math.max(this.lineHeight, Math.round(sum / n));
    return true;
  }

  /**
   * Rows sit at fixed offsets from rowBase; the container is translated by
   * the scroll offset. A scroll inside the mounted rows changes one transform
   * instead of the top of every row. Styles are written only when they change.
   */
  private positionRows(firstVisibleIndex: number, fractional: number) {
    if (this.renderedNodes.size === 0) {
      this.setContainerShift(0);
      return;
    }
    let minIdx = Infinity;
    let maxIdx = -Infinity;
    for (const idx of this.renderedNodes.keys()) {
      if (idx < minIdx) minIdx = idx;
      if (idx > maxIdx) maxIdx = idx;
    }
    // Re-base with hysteresis: offsets stay small and rarely all change.
    if (this.rowBase > minIdx || minIdx - this.rowBase > 1000) {
      this.rowBase = Math.max(0, minIdx - 200);
    }
    const base = this.rowBase;

    if (!this.wordWrap) {
      const lh = this.lineHeight;
      for (const [idx, node] of this.renderedNodes) {
        this.setRowTop(node, (idx - base) * lh);
      }
      this.setContainerShift((firstVisibleIndex - base) * lh + fractional * lh);
      return;
    }

    // Wrap: cumulative heights from base (one pass up to the last row).
    const firstIdx = Math.max(firstVisibleIndex, 0);
    const end = Math.max(maxIdx, firstIdx);
    let cursor = 0;
    let firstTop = 0;
    for (let i = base; i <= end; i++) {
      if (i === firstIdx) firstTop = cursor;
      const h = this.heightOf(i);
      const node = this.renderedNodes.get(i);
      if (node) {
        this.setRowTop(node, cursor);
        if (this.rowMinH.get(node) !== h) {
          this.rowMinH.set(node, h);
          node.style.minHeight = `${h}px`;
        }
      }
      cursor += h;
    }
    if (firstIdx < base) {
      // Anchor above the base (only before the first re-base): walk back.
      let up = 0;
      for (let i = firstIdx; i < base; i++) up += this.heightOf(i);
      firstTop = -up;
    }
    this.setContainerShift(firstTop + fractional * this.heightOf(firstIdx));
  }

  private setRowTop(node: HTMLElement, top: number) {
    if (this.rowTop.get(node) === top) return;
    this.rowTop.set(node, top);
    node.style.top = `${top}px`;
  }

  private setContainerShift(px: number) {
    const y = Math.round(px);
    if (y === this.containerShift) return;
    this.containerShift = y;
    this.contentContainer.style.transform = y === 0 ? '' : `translateY(${-y}px)`;
  }

  private refineMeasuredHeights(anchorIndex: number, anchorFrac: number, only?: Map<number, HTMLElement>) {
    if (!this.wordWrap) return;
    let changed = false;
    for (const [idx, node] of (only ?? this.renderedNodes)) {
      if (this.renderedNodes.get(idx) !== node) continue;
      // Measure the text, not the row: the row has min-height = the current
      // estimate, so its own height never goes below an overestimate.
      const textEl = node.children[1] as HTMLElement | undefined;
      const measured = textEl?.offsetHeight || node.scrollHeight || node.offsetHeight || this.lineHeight;
      const h = Math.max(this.lineHeight, Math.round(measured));
      if (this.rememberHeight(idx, h)) changed = true;
    }
    if (!changed) return;
    this.updateLayout();
    if (this.pendingAnchor) {
      if (this.anchorAtBottom) this.pendingAnchor = this.bottomAnchor();
      // A jump/restore anchor is active: recompute its exact pixel position
      // from the refined heights instead of the approximate proportional
      // index map, then re-derive the row window from the applied scroll.
      this.applyPendingAnchor();
      anchorIndex = this.pendingAnchor.index;
      anchorFrac = this.pendingAnchor.fraction;
    } else {
      const maxFirst = Math.max(0, this.totalLines - this.visibleCount);
      const exact = Math.min(maxFirst, anchorIndex + anchorFrac);
      const targetFrac = maxFirst <= 0 ? 0 : exact / maxFirst;
      const maxScroll = Math.max(0, this.scrollSpacerHeight - this.effectiveClientHeight());
      const desired = targetFrac * maxScroll;
      if (Math.abs(this.viewport.scrollTop - desired) > 1) {
        this.writeScrollTop(desired);
      }
    }
    this.positionRows(anchorIndex, anchorFrac);
  }

  /**
   * @param total line count for this scroller
   * @param dataKey optional document identity (e.g. tab id). When it changes,
   *   rows are always discarded so a tab switch never reuses another file's DOM.
   *   Omit or pass the same key for live-tail growth to keep the soft path.
   */
  public setTotalLines(total: number, dataKey?: string) {
    const prev = this.totalLines;
    const keyChanged = dataKey !== undefined && dataKey !== this.dataKey;
    const explicitAnchor = this.anchorExplicit;
    this.anchorExplicit = false;
    if (dataKey !== undefined) {
      this.dataKey = dataKey;
    }

    // Same document, same count: soft layout pass only.
    if (!keyChanged && total === prev && total > 0) {
      // The caller refreshes after a backend change (new search with the same
      // count, rotation): drop cached lines; mounted rows stay until replaced.
      this.invalidateLineCache();
      this.staleRows.add(total - 1);
      this.updateLayout();
      this.recalculateVisible();
      this.applyPendingAnchor();
      this.render(false);
      return;
    }

    // Same document grew (live-tail / poll): keep existing row nodes + height cache.
    // Full clear+re-highlight on every 500 ms append was the main UI jank source.
    if (!keyChanged && total > prev && prev > 0) {
      this.invalidateLineCache();
      this.staleRows.add(prev - 1);
      // Paused at the end: keep showing the same lines. Follow mode calls
      // scrollToBottom after this and pins the new end.
      this.anchorAtBottom = false;
      this.totalLines = total;
      this.updateLayout();
      this.recalculateVisible();
      this.render(false);
      return;
    }

    // Tab switch, shrink, reset, or first open: full rebuild.
    this.totalLines = total;
    if (keyChanged) {
      this.jumpTarget = null;
      this.cancelSmooth();
    }
    if (keyChanged && !explicitAnchor) {
      // New document and no saved position: start at the top.
      this.pendingAnchor = { index: 0, fraction: 0 };
      this.anchorAtBottom = false;
      this.pendingJump = null;
    } else if (this.pendingAnchor && this.pendingAnchor.index > Math.max(0, total - 1)) {
      this.pendingAnchor = { index: Math.max(0, total - 1), fraction: 0 };
    }
    this.heightCache.clear();
    this.avgHeight = this.lineHeight;
    this.measureLineHeight();
    this.measureCharWidth();
    this.resetHorizontalExtent();
    this.updateLayout();
    this.recalculateVisible();
    this.clear();
    // Re-map content anchor → pixels after spacer metrics change.
    this.applyPendingAnchor();
    this.render(true);
  }

  private highlightTerms: { q: string; cls: string; isRegex?: boolean }[] = [];

  public setSearchQuery(query: string, isRegex = false) {
    if (this.currentSearchQuery === query && this.currentSearchIsRegex === isRegex
      && this.highlightTerms.length === 0) return;
    this.currentSearchQuery = query;
    this.currentSearchIsRegex = isRegex;
    this.rehighlightVisibleRows();
    this.scheduleMeasureContentWidth();
  }

  /** Extra highlight terms (secondary / nearby / exclude). Empty = primary only. */
  public setHighlightTerms(terms: { q: string; cls: string; isRegex?: boolean }[]) {
    this.highlightTerms = terms || [];
    this.rehighlightVisibleRows();
  }

  private rehighlightVisibleRows() {
    const q = this.currentSearchQuery;
    const isRegex = this.currentSearchIsRegex;
    const terms = this.highlightTerms;
    const termKey = terms.map((t) => t.q + t.cls).join('|');
    for (const [, node] of this.renderedNodes) {
      const raw = this.rowRawContent.get(node);
      if (raw === undefined) continue;
      const textEl = node.children[1] as HTMLElement | undefined;
      if (!textEl) continue;
      const sourceIndex = node.dataset.sourceIndex || '';
      const key = `${sourceIndex}\0${isRegex ? 'r' : 's'}:${q}\0${termKey}`;
      if (this.rowHighlightKey.get(node) === key) continue;
      this.renderRowText(node, textEl, raw);
      this.rowHighlightKey.set(node, key);
    }
  }

  private renderRowText(node: HTMLElement, textEl: HTMLElement, raw: string) {
    const q = this.currentSearchQuery;
    const isRegex = this.currentSearchIsRegex;
    if (this.highlightTerms.length > 0) {
      const all = [{ q, cls: 'search-highlight', isRegex }, ...this.highlightTerms].filter((t) => t.q);
      textEl.innerHTML = LogHighlighter.highlightLineMulti(raw, all);
    } else {
      textEl.innerHTML = LogHighlighter.highlightLine(raw, q, isRegex);
    }
    if (LogHighlighter.pending) this.rowsAwaitingMatches.add(node);
    else this.rowsAwaitingMatches.delete(node);
  }

  /** Only the waiting rows: rewriting a row drops the text selection in it. */
  private onMatchesReady() {
    for (const [, node] of this.renderedNodes) {
      const raw = this.rowRawContent.get(node);
      const textEl = node.children[1] as HTMLElement | undefined;
      if (raw === undefined || !textEl || !this.rowsAwaitingMatches.has(node)) continue;
      this.renderRowText(node, textEl, raw);
    }
  }

  public setHighlightedLine(index: number | null) {
    this.highlightedLineIndex = index;
    this.applyHighlighting();
    this.applySelectionStyle();
  }

  /** Get the currently highlighted line index, or null if none. */
  public getHighlightedLine(): number | null {
    return this.highlightedLineIndex;
  }

  /** Called on every scrollToIndex (user navigation: result click, goto, F3). */
  public setOnJump(cb: (index: number) => void) {
    this.onJumpCallback = cb;
  }

  public setOnRowClick(cb: (index: number, sourceIndex: number) => void) {
    this.onRowClickCallback = cb;
  }

  public setOnScrollPause(cb: () => void) {
    this.onScrollPauseCallback = cb;
  }

  public setAutoScroll(_enabled: boolean) {
    // host-owned
  }

  /** Current first-visible line + fractional progress within that line. */
  public getViewAnchor(): { index: number; fraction: number } {
    const w = this.currentWindow();
    return { index: w.firstVisibleIndex, fraction: w.fractional };
  }

  /**
   * Restore view so `index + fraction` is at the top of the viewport.
   * Survives setTotalLines / word-wrap height changes (re-applied via pendingAnchor).
   */
  public setViewAnchor(index: number, fraction = 0) {
    const frac = Math.max(0, Math.min(1, fraction || 0));
    const idx = Math.max(0, Math.floor(index || 0));
    this.cancelSmooth();
    this.pendingAnchor = { index: idx, fraction: frac };
    this.anchorAtBottom = false;
    this.anchorExplicit = true;
    this.jumpTarget = null;
    this.applyPendingAnchor();
    this.render();
  }

  public setOnScrollPosition(cb: (anchor: { index: number; fraction: number }) => void) {
    this.onScrollPositionCallback = cb;
  }

  /** Map a content anchor to pixel scrollTop for the current spacer metrics.
   *  Always uses the same proportional index map as windowFromScrollTop so
   *  jump/restore and free-scroll stay consistent. Variable wrap heights are
   *  handled by anchorAboveTarget (picks the right first-visible index) and
   *  by pendingAnchor pinning in windowFromScrollTop during jumps. */
  private scrollTopForAnchor(index: number, fraction: number): number {
    const maxScroll = Math.max(0, this.scrollSpacerHeight - this.effectiveClientHeight());
    if (maxScroll <= 0) return 0;
    const maxFirst = Math.max(0, this.totalLines - this.visibleCount);
    if (maxFirst <= 0) return 0;
    const exact = Math.min(maxFirst, Math.max(0, index + fraction));
    return (exact / maxFirst) * maxScroll;
  }

  private applyPendingAnchor() {
    if (!this.pendingAnchor) return;
    const y = this.scrollTopForAnchor(this.pendingAnchor.index, this.pendingAnchor.fraction);
    this.pendingScrollTop = y;
    this.applyPendingScroll();
  }

  private applyPendingScroll() {
    if (this.pendingScrollTop === null) return;
    const maxScroll = Math.max(0, this.scrollSpacerHeight - this.effectiveClientHeight());
    const y = Math.max(0, Math.min(maxScroll, this.pendingScrollTop));
    if (Math.abs(this.lastKnownScrollTop - y) > 0.5) {
      this.writeScrollTop(y);
    }
  }

  /** Programmatic scroll: onScroll does not treat it as a user scroll. */
  private writeScrollTop(y: number) {
    // No read-back: reading scrollTop after DOM changes forces a layout. The
    // browser may round the value; onScroll compares with a 1 px tolerance.
    this.viewport.scrollTop = y;
    this.expectedScrollTop = y;
    this.lastKnownScrollTop = y;
  }

  /** @deprecated pixel API — prefer getViewAnchor / setViewAnchor */
  public getScrollTop(): number {
    return this.viewport.scrollTop || 0;
  }

  public setScrollTop(px: number) {
    this.pendingAnchor = null;
    this.anchorAtBottom = false;
    this.pendingScrollTop = Math.max(0, px || 0);
    this.applyPendingScroll();
    const w = this.proportionalWindow(this.viewport.scrollTop || 0);
    this.pendingAnchor = { index: w.firstVisibleIndex, fraction: w.fractional };
    this.render();
  }

  public scrollToBottom() {
    if (this.totalLines <= 0) return;
    this.pendingJump = null;
    this.jumpTarget = null;
    this.cancelSmooth();
    this.pendingAnchor = this.bottomAnchor();
    this.anchorAtBottom = true;
    this.anchorExplicit = true;
    this.applyPendingAnchor();
    this.render(false);
    this.schedulePositionReport();
  }

  /** Anchor that puts the bottom of the last line at the viewport bottom. */
  private bottomAnchor(): { index: number; fraction: number } {
    let idx = this.totalLines;
    let remaining = this.effectiveClientHeight();
    while (idx > 0 && remaining >= this.heightOf(idx - 1)) {
      idx--;
      remaining -= this.heightOf(idx);
    }
    if (idx > 0 && remaining > 0) {
      const h = this.heightOf(idx - 1);
      return { index: idx - 1, fraction: h > 0 ? 1 - remaining / h : 0 };
    }
    return { index: Math.min(idx, Math.max(0, this.totalLines - 1)), fraction: 0 };
  }

  /** Current view position as a content anchor. */
  private currentAnchor(): { index: number; fraction: number } {
    if (this.pendingAnchor) return { ...this.pendingAnchor };
    const w = this.proportionalWindow(this.viewport.scrollTop || 0);
    return { index: w.firstVisibleIndex, fraction: w.fractional };
  }

  /**
   * Move the view by dy content pixels, walking real row heights (measured in
   * wrap mode). Independent of the spacer cap and of the average row height.
   */
  public scrollByPixels(dy: number): boolean {
    if (this.totalLines <= 0 || !dy) return false;
    const a = this.currentAnchor();
    let idx = Math.max(0, Math.min(this.totalLines - 1, a.index));
    let off = a.fraction * this.heightOf(idx) + dy;
    // Eased steps add up with float error (4.9999999 rows instead of 5):
    // snap to a whole pixel when within 1e-4 px, so row boundaries stay exact.
    const whole = Math.round(off);
    if (Math.abs(off - whole) < 1e-4) off = whole;
    while (off < 0 && idx > 0) {
      idx--;
      off += this.heightOf(idx);
    }
    if (off < 0) off = 0;
    while (idx < this.totalLines - 1 && off >= this.heightOf(idx)) {
      off -= this.heightOf(idx);
      idx++;
    }
    let next = { index: idx, fraction: Math.min(1, off / Math.max(1, this.heightOf(idx))) };
    const bottom = this.bottomAnchor();
    let atBottom = false;
    if (next.index > bottom.index || (next.index === bottom.index && next.fraction >= bottom.fraction)) {
      next = bottom;
      atBottom = true;
    }
    const moved = next.index !== a.index || Math.abs(next.fraction - a.fraction) > 1e-6;
    this.pendingJump = null;
    this.jumpTarget = null;
    this.pendingAnchor = next;
    this.anchorAtBottom = atBottom;
    if (!moved) return false;
    this.applyPendingAnchor();
    this.render(false);
    this.schedulePositionReport();
    return true;
  }

  private onWheel(e: WheelEvent) {
    // Ctrl+wheel = zoom, Shift+wheel / horizontal = native horizontal scroll.
    if (e.ctrlKey || e.shiftKey || this.totalLines <= 0) return;
    let dy = e.deltaY;
    if (e.deltaMode === 1) dy *= this.lineHeight;
    else if (e.deltaMode === 2) dy *= this.effectiveClientHeight();
    if (!dy || Math.abs(e.deltaX) > Math.abs(dy)) return;
    e.preventDefault();
    // Mouse wheel notches (line/page mode or a large pixel step) are eased
    // over a few frames like native smooth scrolling. Small pixel deltas
    // (touchpad) are already smooth: apply them on the next frame.
    if (e.deltaMode !== 0 || Math.abs(dy) >= 50 || this.smoothRaf) {
      this.smoothRemaining += dy;
      this.startSmooth();
      return;
    }
    this.wheelAccum += dy;
    if (this.wheelRaf) return;
    this.wheelRaf = requestAnimationFrame(() => {
      this.wheelRaf = 0;
      const d = this.wheelAccum;
      this.wheelAccum = 0;
      this.scrollByPixels(d);
    });
  }

  private startSmooth() {
    if (this.smoothRaf) return;
    const step = () => {
      const rem = this.smoothRemaining;
      let d = rem * VirtualScroller.SMOOTH_FACTOR;
      // Last step: the whole rest, so the total equals the wheel delta.
      if (Math.abs(rem) <= 1) d = rem;
      else if (Math.abs(d) < 1) d = Math.sign(rem);
      this.smoothRemaining = rem - d;
      const moved = this.scrollByPixels(d);
      if (!moved || this.smoothRemaining === 0) {
        this.smoothRemaining = 0;
        this.smoothRaf = 0;
        return;
      }
      this.smoothRaf = requestAnimationFrame(step);
    };
    this.smoothRaf = requestAnimationFrame(step);
  }

  private cancelSmooth() {
    if (this.smoothRaf) cancelAnimationFrame(this.smoothRaf);
    this.smoothRaf = 0;
    this.smoothRemaining = 0;
  }

  private onKeyDown(e: KeyboardEvent) {
    // Only when the viewport itself has focus; Alt/Meta combos are app shortcuts.
    if (e.target !== this.viewport || e.altKey || e.metaKey || this.totalLines <= 0) return;
    const page = Math.max(this.lineHeight, this.effectiveClientHeight() - this.lineHeight);
    switch (e.key) {
      case 'ArrowDown': if (e.ctrlKey) return; this.scrollByPixels(this.lineHeight); break;
      case 'ArrowUp': if (e.ctrlKey) return; this.scrollByPixels(-this.lineHeight); break;
      case 'PageDown': this.scrollByPixels(page); break;
      case 'PageUp': this.scrollByPixels(-page); break;
      case ' ': if (e.ctrlKey) return; this.scrollByPixels(e.shiftKey ? -page : page); break;
      case 'Home':
        this.pendingJump = null;
        this.setViewAnchor(0, 0);
        this.schedulePositionReport();
        break;
      case 'End': this.scrollToBottom(); break;
      default: return;
    }
    e.preventDefault();
  }

  private schedulePositionReport() {
    if (!this.onScrollPositionCallback) return;
    if (this.scrollPosRaf) cancelAnimationFrame(this.scrollPosRaf);
    this.scrollPosRaf = requestAnimationFrame(() => {
      this.scrollPosRaf = 0;
      this.onScrollPositionCallback?.(this.getViewAnchor());
    });
  }

  public scrollToIndex(lineIndex: number) {
    if (lineIndex < 0 || lineIndex >= this.totalLines) return;
    this.onJumpCallback?.(lineIndex);
    this.cancelSmooth();
    this.pendingJump = null;
    this.jumpTarget = lineIndex;
    this.setHighlightedLine(lineIndex);
    // Always use a content anchor so jumps survive spacer caps, zero-height
    // layout passes, and async row fetches. Place the target ~35% from the
    // viewport top. For word-wrap, heights of never-rendered lines are only
    // estimated — pendingJump re-applies the anchor after each fetch/layout
    // pass until the target row is mounted (or passes run out).
    this.pendingAnchor = this.anchorAboveTarget(lineIndex, VirtualScroller.JUMP_VIEWPORT_FRACTION);
    this.anchorAtBottom = false;
    this.anchorExplicit = true;
    if (this.wordWrap && !this.renderedNodes.has(lineIndex)) {
      this.pendingJump = { index: lineIndex, passes: VirtualScroller.MAX_JUMP_PASSES };
    } else if (!this.wordWrap && !this.renderedNodes.has(lineIndex)) {
      // Non-wrap: one refinement pass is enough once the row window is fetched.
      this.pendingJump = { index: lineIndex, passes: 2 };
    }
    this.applyPendingAnchor();
    // Soft render — keep existing rows to avoid flicker
    this.render(false);
  }

  /**
   * Content anchor (index, fraction) whose anchored scroll position puts the
   * top of lineIndex ~fractionOfViewport of the viewport below the top, using
   * current height estimates. Returns (lineIndex, 0) when there is not enough
   * content above the target to scroll it down.
   */
  private anchorAboveTarget(lineIndex: number, fractionOfViewport: number): { index: number; fraction: number } {
    let idx = Math.max(0, Math.min(this.totalLines - 1, Math.floor(lineIndex)));
    let remaining = this.effectiveClientHeight() * fractionOfViewport;
    while (idx > 0 && remaining >= this.heightOf(idx - 1)) {
      idx--;
      remaining -= this.heightOf(idx);
    }
    if (idx > 0 && remaining > 0) {
      const h = this.heightOf(idx - 1);
      return { index: idx - 1, fraction: h > 0 ? 1 - remaining / h : 0 };
    }
    return { index: idx, fraction: 0 };
  }

  /**
   * Continue a jump after a fetch/layout pass. When the target row is mounted
   * (and, in wrap mode, measured), recompute the content anchor from refined
   * heights and apply it once more so variable line heights do not leave the
   * match short of the viewport. Otherwise re-apply the current anchor and
   * render the next window toward the target. Cleared when the user scrolls.
   */
  private continuePendingJump() {
    if (!this.pendingJump) return;
    if (!this.pendingAnchor) {
      this.pendingJump = null;
      return;
    }
    const target = this.pendingJump.index;
    if (this.renderedNodes.has(target) || this.pendingJump.passes <= 0) {
      // Final pass with the best height data we have (measured if wrap).
      this.pendingAnchor = this.anchorAboveTarget(target, VirtualScroller.JUMP_VIEWPORT_FRACTION);
      this.applyPendingAnchor();
      const w = this.currentWindow();
      this.positionRows(w.firstVisibleIndex, w.fractional);
      this.pendingJump = null;
      return;
    }
    this.pendingJump.passes--;
    // Heights near the current window may have improved — rebuild the anchor.
    this.pendingAnchor = this.anchorAboveTarget(target, VirtualScroller.JUMP_VIEWPORT_FRACTION);
    this.applyPendingAnchor();
    this.render(false);
  }

  private windowFromScrollTop(scrollTop: number) {
    // During jump/restore the content anchor is authoritative. Variable wrap
    // heights make pure scrollTop→index inversion unreliable until rows near
    // the target are measured; pinning to pendingAnchor keeps the target on
    // screen across refinement passes.
    if (this.pendingAnchor) {
      return {
        firstVisibleIndex: this.pendingAnchor.index,
        fractional: this.pendingAnchor.fraction,
      };
    }
    return this.proportionalWindow(scrollTop);
  }

  /** scrollTop -> anchor by the proportional map (scrollbar position). */
  private proportionalWindow(scrollTop: number) {
    const maxFirst = Math.max(0, this.totalLines - this.visibleCount);
    const exact = this.fractionFromScrollTop(scrollTop) * maxFirst;
    const firstVisibleIndex = Math.floor(exact);
    const fractional = exact - firstVisibleIndex;
    return { firstVisibleIndex, fractional };
  }

  /** Window from the anchor; reads scrollTop only when there is no anchor. */
  private currentWindow() {
    if (this.pendingAnchor) {
      return { firstVisibleIndex: this.pendingAnchor.index, fractional: this.pendingAnchor.fraction };
    }
    return this.proportionalWindow(this.viewport.scrollTop || 0);
  }

  /** Last row index that is (partly) on screen for this window. */
  private visibleEnd(firstVisibleIndex: number, fractional: number): number {
    const vh = this.effectiveClientHeight();
    if (!this.wordWrap) {
      return Math.min(this.totalLines - 1, firstVisibleIndex + Math.ceil(vh / this.lineHeight + fractional));
    }
    let covered = -fractional * this.heightOf(firstVisibleIndex);
    let i = firstVisibleIndex;
    while (i < this.totalLines - 1 && covered + this.heightOf(i) < vh) {
      covered += this.heightOf(i);
      i++;
    }
    return i;
  }

  /** Mount enough rows to cover the viewport in pixels (wrap-aware). */
  private indexWindow(firstVisibleIndex: number, fractional: number): { startIdx: number; endIdx: number } {
    const vh = this.effectiveClientHeight();
    const bufPx = this.wordWrap ? (this.resizing ? 100 : Math.max(vh, 400)) : this.bufferCount * this.lineHeight;

    if (!this.wordWrap) {
      return {
        startIdx: Math.max(0, firstVisibleIndex - this.bufferCount),
        endIdx: Math.min(this.totalLines - 1, firstVisibleIndex + this.visibleCount + this.bufferCount * 2),
      };
    }

    let covered = -fractional * this.heightOf(firstVisibleIndex);
    let end = firstVisibleIndex;
    while (end < this.totalLines && covered < vh + bufPx) {
      covered += this.heightOf(end);
      end++;
    }

    let start = firstVisibleIndex;
    let up = fractional * this.heightOf(firstVisibleIndex);
    while (start > 0 && up < bufPx) {
      start--;
      up += this.heightOf(start);
    }

    const maxMount = Math.max(120, this.visibleCount + this.bufferCount * 6);
    if (end - start > maxMount) {
      end = Math.min(this.totalLines, start + maxMount);
    }
    return {
      startIdx: Math.max(0, start),
      endIdx: Math.min(this.totalLines - 1, Math.max(start, end - 1)),
    };
  }

  public render(force = false) {
    if (this.totalLines === 0) {
      this.clear();
      return;
    }

    this.recalculateVisible();
    // Resize / wrap toggle / new metrics change the bottom anchor.
    if (this.anchorAtBottom) {
      this.pendingAnchor = this.bottomAnchor();
      this.applyPendingAnchor();
    }
    const { firstVisibleIndex, fractional } = this.currentWindow();
    const { startIdx, endIdx } = this.indexWindow(firstVisibleIndex, fractional);
    const visEnd = this.visibleEnd(firstVisibleIndex, fractional);

    // A forced rebuild (resize, wrap toggle, metrics) does not change line
    // content: keep the data of mounted rows so the rebuild needs no fetch.
    if (force) {
      for (const [idx, node] of this.renderedNodes) {
        const data = this.rowData.get(node);
        if (data) this.cacheLine(idx, data);
      }
    }

    let missingFirst = -1;
    let missingLast = -1;
    let visibleMissing = false;
    for (let i = startIdx; i <= endIdx; i++) {
      if (!force && this.renderedNodes.has(i) && !this.staleRows.has(i)) continue;
      if (this.lineCache.has(i)) continue;
      if (missingFirst < 0) missingFirst = i;
      missingLast = i;
      if (i >= firstVisibleIndex && i <= visEnd) visibleMissing = true;
    }

    if (!visibleMissing) {
      // Every visible row is available: show the frame now. Missing buffer
      // rows (off screen) are fetched in the background below.
      this.buildFrame(startIdx, endIdx, force);
      if (missingFirst < 0) return;
    } else if (force) {
      // Data for visible rows is not loaded yet. Do not touch the DOM: the
      // previous frame stays on screen until the fetch completes (removing
      // rows first shows an empty viewport for one IPC round-trip).
      this.pendingForce = true;
    }

    if (this.fetchInFlight) {
      this.pendingRender = true;
      return;
    }

    // Fetch ahead: a fast wheel/drag then mostly hits the cache.
    const extra = Math.max(this.bufferCount * 4, this.visibleCount * 3);
    const fetchStart = Math.max(0, missingFirst - extra);
    const fetchEnd = Math.min(this.totalLines - 1, missingLast + extra);
    const fetchCount = fetchEnd - fetchStart + 1;
    const epoch = this.cacheEpoch;

    this.fetchInFlight = true;
    let failed = false;
    this.fetchCallback(fetchStart, fetchCount).then((lines) => {
      // The document changed while the fetch ran (tab switch, new search).
      if (epoch !== this.cacheEpoch) return;
      for (let i = 0; i < fetchCount; i++) {
        // A missing entry is cached as null: without it, a short reply
        // would make every next render fetch the same range again.
        this.cacheLine(fetchStart + i, lines[i] ?? null);
      }
    }).catch((err) => {
      failed = true;
      if (epoch === this.cacheEpoch) {
        console.error('Failed to fetch log lines for virtual render:', err);
        showToast(String((err as any)?.message ?? err), 'error');
      }
    }).finally(() => {
      this.fetchInFlight = false;
      const again = this.pendingRender || !failed;
      this.pendingRender = false;
      if (!again) return;
      const f = this.pendingForce;
      this.pendingForce = false;
      // Re-derive the window from the current scroll position: the user can
      // scroll while the fetch runs. Rows in the cache now render at once.
      this.render(f);
    });
  }

  /** Replace the mounted rows with the rows of [startIdx, endIdx] in one pass.
   *  All data for the window must be in renderedNodes or lineCache. */
  private buildFrame(startIdx: number, endIdx: number, force: boolean) {
    const gen = ++this.generation;

    for (const [idx, node] of this.renderedNodes.entries()) {
      if (force || idx < startIdx || idx > endIdx || (this.staleRows.has(idx) && this.lineCache.get(idx))) {
        this.recycleRowNode(idx, node);
      }
    }
    for (const idx of this.staleRows) {
      if (!this.renderedNodes.has(idx)) this.staleRows.delete(idx);
    }

    let keptMin = Infinity;
    let keptMax = -Infinity;
    for (const idx of this.renderedNodes.keys()) {
      if (idx < keptMin) keptMin = idx;
      if (idx > keptMax) keptMax = idx;
    }

    const above = document.createDocumentFragment();
    const below = document.createDocumentFragment();
    const created = new Map<number, HTMLElement>();
    let gapFill = false;
    for (let i = startIdx; i <= endIdx; i++) {
      if (this.renderedNodes.has(i)) continue;
      const line = this.lineCache.get(i);
      if (!line) continue;
      const rowNode = this.createRowNode();
      this.fillRow(rowNode, i, line);
      this.renderedNodes.set(i, rowNode);
      created.set(i, rowNode);
      if (i < keptMin) above.appendChild(rowNode);
      else if (i > keptMax) below.appendChild(rowNode);
      else {
        gapFill = true;
        below.appendChild(rowNode);
      }
    }
    if (created.size > 0) {
      // Keep DOM order = line order (native selection) without moving the
      // rows that are already mounted: new rows go before or after them.
      const first = this.contentContainer.firstChild;
      if (first) this.contentContainer.insertBefore(above, first);
      else this.contentContainer.appendChild(above);
      this.contentContainer.appendChild(below);
      if (gapFill) this.ensureDomOrder();
    }

    this.applyPendingAnchor();
    const w = this.currentWindow();
    this.positionRows(w.firstVisibleIndex, w.fractional);

    // Refine measured row heights (wrap) then continue any jump so both
    // wrap and non-wrap land on the target after the rows are mounted.
    if (created.size > 0 || this.pendingJump) {
      requestAnimationFrame(() => {
        if (gen !== this.generation) return;
        if (this.wordWrap && created.size > 0) {
          this.refineMeasuredHeights(w.firstVisibleIndex, w.fractional, created);
        }
        this.continuePendingJump();
      });
    }

    if (force || created.size > 0) {
      this.applyHighlighting();
      this.applySelectionStyle();
    }
    this.scheduleMeasureNewRows([...created.values()]);
  }

  private fillRow(rowNode: HTMLElement, logicalIndex: number, line: LogLineData) {
    const raw = line.content ?? '';
    const h = this.wordWrap ? this.estimateHeight(raw) : this.lineHeight;
    if (this.wordWrap && !this.heightCache.has(logicalIndex)) this.rememberHeight(logicalIndex, h);

    rowNode.style.height = this.wordWrap ? 'auto' : `${this.lineHeight}px`;
    rowNode.style.minHeight = this.wordWrap ? `${this.heightOf(logicalIndex)}px` : '';
    rowNode.style.overflow = this.wordWrap ? 'visible' : '';
    // Pooled node: forget the offsets written for its previous line.
    this.rowTop.delete(rowNode);
    if (this.wordWrap) this.rowMinH.set(rowNode, this.heightOf(logicalIndex));
    else this.rowMinH.delete(rowNode);

    const numEl = rowNode.children[0] as HTMLElement;
    const textEl = rowNode.children[1] as HTMLElement;
    const sourceIndex = line.index;
    numEl.textContent = String(sourceIndex + 1);
    // Logical index in this scroller (match index in filter pane, line index in main).
    rowNode.dataset.index = String(logicalIndex);
    rowNode.dataset.sourceIndex = String(sourceIndex);
    // Only explicit false marks context neighbors (Go zero-value must not dim main log).
    const isContext = (line as any).is_match === false || (line as any).isMatch === false;
    rowNode.classList.toggle('context-line', isContext);

    this.rowRawContent.set(rowNode, raw);
    this.rowData.set(rowNode, line);
    const hlKey = `${sourceIndex}\0${this.currentSearchIsRegex ? 'r' : 's'}:${this.currentSearchQuery}`;
    this.renderRowText(rowNode, textEl, raw);
    this.rowHighlightKey.set(rowNode, hlKey);

    rowNode.onclick = (e) => {
      // Modifier clicks are handled by attachSelectionListeners (range / toggle).
      if (e.shiftKey || e.ctrlKey || e.metaKey) return;
      this.onRowClickCallback?.(logicalIndex, sourceIndex);
    };
  }

  private cacheLine(index: number, line: LogLineData | null) {
    this.lineCache.delete(index);
    this.lineCache.set(index, line);
    if (this.lineCache.size <= VirtualScroller.LINE_CACHE_MAX) return;
    // Map keeps insertion order: the first keys are the oldest entries.
    let excess = this.lineCache.size - VirtualScroller.LINE_CACHE_MAX;
    for (const key of this.lineCache.keys()) {
      if (excess-- <= 0) break;
      this.lineCache.delete(key);
    }
  }

  /** Discard cached line data. Mounted rows stay until the next fetch replaces them. */
  public invalidateLineCache() {
    this.lineCache.clear();
    this.cacheEpoch++;
  }

  private recalculateVisible() {
    const unit = this.wordWrap ? Math.max(this.lineHeight, this.avgHeight) : this.lineHeight;
    this.visibleCount = Math.max(1, Math.floor(this.effectiveClientHeight() / unit));
  }

  private measureLineHeight() {
    const sample = document.createElement('div');
    sample.className = 'log-row';
    sample.style.position = 'absolute';
    sample.style.visibility = 'hidden';
    sample.style.left = '-9999px';
    sample.style.top = '0';
    sample.style.height = 'auto';
    sample.style.lineHeight = 'normal';
    sample.innerHTML = '<div class="log-num">1</div><div class="log-text">M</div>';
    this.contentContainer.appendChild(sample);
    const height = sample.getBoundingClientRect().height;
    sample.remove();
    if (height > 0) {
      this.lineHeight = Math.round(height);
      this.setLineHeightVar();
    }
  }

  private onResize() {
    const { widthChanged } = this.measureViewport();
    this.resizedH = this.viewH;
    this.resizedW = this.viewW;
    // Text wraps at the new width: other row heights. Without wrap the width
    // changes nothing in the rows, and a height change only shows more or fewer
    // of them. While the size keeps changing, heights of the mounted rows are
    // computed, not measured, and rows far outside the view are not kept.
    if (this.wordWrap && widthChanged) {
      this.heightCache.clear();
      for (const [idx, node] of this.renderedNodes) {
        this.rememberHeight(idx, this.estimateHeight(this.rowRawContent.get(node) ?? ''));
      }
    }
    this.resizing = true;
    clearTimeout(this.resizeSettle);
    this.resizeSettle = setTimeout(() => this.onResizeEnd(), VirtualScroller.RESIZE_SETTLE_MS);
    this.updateLayout();
    this.recalculateVisible();
    if (this.jumpTarget !== null && this.jumpTarget < this.totalLines && !this.anchorAtBottom) {
      // E.g. a result clicked in results-only mode jumped a hidden (zero-height)
      // log pane: place the target at the jump position for the new height.
      this.pendingAnchor = this.anchorAboveTarget(this.jumpTarget, VirtualScroller.JUMP_VIEWPORT_FRACTION);
      if (this.wordWrap) this.pendingJump = { index: this.jumpTarget, passes: VirtualScroller.MAX_JUMP_PASSES };
      this.applyPendingAnchor();
    }
    this.render(false);
  }

  /** The size is final: measure the font (zoom) and rows, mount the full buffer. */
  private onResizeEnd() {
    this.resizing = false;
    const prevLine = this.lineHeight;
    this.measureLineHeight();
    this.measureCharWidth();
    const rebuild = this.lineHeight !== prevLine;
    if (rebuild) {
      this.heightCache.clear();
      this.updateLayout();
    } else if (this.wordWrap && this.totalLines > 0) {
      const w = this.currentWindow();
      this.refineMeasuredHeights(w.firstVisibleIndex, w.fractional);
    }
    this.render(rebuild);
  }

  private onScroll() {
    const maxScroll = Math.max(0, this.scrollSpacerHeight - this.effectiveClientHeight());
    const isAtBottom = maxScroll <= 0 || this.viewport.scrollTop >= maxScroll - 2;
    if (!isAtBottom && this.onScrollPauseCallback) {
      this.onScrollPauseCallback();
    }
    const st = this.viewport.scrollTop || 0;
    const expected = this.expectedScrollTop;
    this.expectedScrollTop = null;
    const programmatic = expected !== null && Math.abs(st - expected) <= 1;
    const verticalMoved = Math.abs(st - this.lastKnownScrollTop) > 0.5;
    this.lastKnownScrollTop = st;
    // A horizontal-only scroll (also scrollLeft = 0 on a document reset)
    // does not change the vertical position: keep the jump/restore anchor.
    if (!programmatic && !verticalMoved) return;
    if (!programmatic) {
      // Native scroll (scrollbar drag, middle-click autoscroll): the
      // scrollbar position maps to the document proportionally. The edges
      // map exactly, so a drag to the end shows the last line in full.
      this.pendingScrollTop = null;
      this.pendingJump = null;
      this.jumpTarget = null;
      this.cancelSmooth();
      const maxScrollTop = Math.max(0, this.scrollSpacerHeight - this.effectiveClientHeight());
      if (st <= 0) {
        this.pendingAnchor = { index: 0, fraction: 0 };
        this.anchorAtBottom = false;
      } else if (st >= maxScrollTop - 1) {
        this.pendingAnchor = this.bottomAnchor();
        this.anchorAtBottom = true;
      } else {
        const w = this.proportionalWindow(st);
        this.pendingAnchor = { index: w.firstVisibleIndex, fraction: w.fractional };
        this.anchorAtBottom = false;
      }
    }
    // Report the anchor for both kinds, so a jump target is saved for the tab.
    this.schedulePositionReport();
    // A programmatic write is always followed by a render from its caller.
    if (programmatic) return;
    if (!this.isRequestPending) {
      this.isRequestPending = true;
      requestAnimationFrame(() => {
        this.render();
        this.isRequestPending = false;
      });
    }
  }

  private createRowNode(): HTMLElement {
    if (this.poolNodes.length > 0) {
      return this.poolNodes.pop()!;
    }
    const row = document.createElement('div');
    row.className = 'log-row';
    const numEl = document.createElement('div');
    numEl.className = 'log-num';
    const textEl = document.createElement('div');
    textEl.className = 'log-text';
    row.appendChild(numEl);
    row.appendChild(textEl);
    return row;
  }

  private recycleRowNode(idx: number, node: HTMLElement) {
    // While selecting, keep rows that are part of (or near) the selection span
    // so the browser Range is not destroyed when the user scrolls off-screen.
    if (this.nativeSelecting && this.nativeSelectStartIdx !== null) {
      const end = this.nativeSelectEndIdx ?? this.nativeSelectStartIdx;
      const lo = Math.min(this.nativeSelectStartIdx, end) - 8;
      const hi = Math.max(this.nativeSelectStartIdx, end) + 8;
      if (idx >= lo && idx <= hi) return;
    }
    node.remove();
    this.renderedNodes.delete(idx);
    this.poolNodes.push(node);
  }

  private clear() {
    this.heightCache.clear();
    this.invalidateLineCache();
    for (const [idx, node] of this.renderedNodes) {
      this.recycleRowNode(idx, node);
    }
    this.contentContainer.innerHTML = '';
    this.resetHorizontalExtent();
  }

  private applyHighlighting() {
    for (const [idx, node] of this.renderedNodes) {
      if (this.highlightedLineIndex !== null && idx === this.highlightedLineIndex) {
        node.classList.add('highlighted');
      } else {
        node.classList.remove('highlighted');
      }
    }
  }

  /** Sorted logical indices currently selected (multi-select or contiguous range). */
  public getSelectedIndices(): number[] {
    if (this.selectedLines.size > 0) {
      return Array.from(this.selectedLines).sort((a, b) => a - b);
    }
    if (this.selectionStart === null || this.selectionEnd === null) return [];
    const start = Math.min(this.selectionStart, this.selectionEnd);
    const end = Math.max(this.selectionStart, this.selectionEnd);
    const out: number[] = [];
    for (let i = start; i <= end; i++) out.push(i);
    return out;
  }

  public getSelectedRange(): { start: number; end: number } | null {
    const idxs = this.getSelectedIndices();
    if (idxs.length === 0) return null;
    return { start: idxs[0], end: idxs[idxs.length - 1] };
  }

  public clearSelection() {
    const had =
      this.selectedLines.size > 0 ||
      this.selectionStart !== null ||
      this.selectionEnd !== null;
    this.selectedLines.clear();
    this.selectionStart = null;
    this.selectionEnd = null;
    this.selectionAnchor = null;
    if (had) this.applySelectionStyle();
  }

  /** Move a contiguous range into the multi-select set (clears range fields). */
  private promoteRangeToSet() {
    if (this.selectionStart === null || this.selectionEnd === null) return;
    const lo = Math.min(this.selectionStart, this.selectionEnd);
    const hi = Math.max(this.selectionStart, this.selectionEnd);
    for (let i = lo; i <= hi; i++) this.selectedLines.add(i);
    this.selectionStart = null;
    this.selectionEnd = null;
  }

  /** Replace multi-select with a contiguous range (also used by context menu). */
  private setRangeSelection(start: number, end: number) {
    this.selectedLines.clear();
    this.ctrlAddBase = null;
    this.ctrlAddStart = null;
    this.ctrlAddMoved = false;
    if (this.totalLines <= 0) {
      this.selectionStart = null;
      this.selectionEnd = null;
      return;
    }
    const a = Math.max(0, Math.min(start, this.totalLines - 1));
    const b = Math.max(0, Math.min(end, this.totalLines - 1));
    this.selectionStart = a;
    this.selectionEnd = b;
  }

  /** Snapshot current selection into a Set (range and/or multi). */
  private snapshotSelection(): Set<number> {
    const snap = new Set<number>(this.selectedLines);
    if (this.selectionStart !== null && this.selectionEnd !== null) {
      const lo = Math.min(this.selectionStart, this.selectionEnd);
      const hi = Math.max(this.selectionStart, this.selectionEnd);
      for (let i = lo; i <= hi; i++) snap.add(i);
    }
    return snap;
  }

  /** Add a contiguous range onto a base set → becomes the active multi-select. */
  private applyCtrlAddRange(base: Set<number>, start: number, end: number) {
    const lo = Math.max(0, Math.min(start, end, this.totalLines - 1));
    const hi = Math.min(
      this.totalLines - 1,
      Math.max(0, start, end),
    );
    const next = new Set<number>(base);
    for (let i = lo; i <= hi; i++) next.add(i);
    this.selectedLines = next;
    this.selectionStart = null;
    this.selectionEnd = null;
    this.selectionAnchor = end;
  }

  /** Toggle a single line in the multi-select set (Ctrl+click without drag). */
  private toggleLineInSelection(idx: number) {
    this.promoteRangeToSet();
    if (this.selectedLines.has(idx)) {
      this.selectedLines.delete(idx);
    } else {
      this.selectedLines.add(idx);
    }
    this.selectionAnchor = idx;
    if (this.selectedLines.size === 0) {
      this.selectionAnchor = null;
    }
  }

  private async selectionLineTexts(): Promise<{ texts: string[]; indices: number[] } | null> {
    const indices = this.getSelectedIndices();
    if (indices.length === 0) return null;

    // Fetch contiguous spans to minimize round-trips when the set is sparse.
    const parts = new Map<number, string>();
    let i = 0;
    while (i < indices.length) {
      const spanStart = indices[i];
      let spanEnd = spanStart;
      while (i + 1 < indices.length && indices[i + 1] === spanEnd + 1) {
        i++;
        spanEnd = indices[i];
      }
      const count = spanEnd - spanStart + 1;
      const lines = await this.fetchCallback(spanStart, count);
      for (let j = 0; j < lines.length && j < count; j++) {
        parts.set(spanStart + j, lines[j]?.content ?? '');
      }
      i++;
    }

    // Prefer live DOM text for visible rows (already highlighted/sanitized).
    for (const idx of indices) {
      const node = this.renderedNodes.get(idx);
      if (!node) continue;
      // A clipped row shows only part of the line: copy the fetched full text.
      if (LogHighlighter.isTruncated(this.rowRawContent.get(node) ?? '')) continue;
      const textEl = node.querySelector('.log-text') as HTMLElement | null;
      const domText = textEl?.textContent;
      if (domText != null && domText.length > 0) {
        parts.set(idx, domText);
      }
    }

    return {
      indices,
      texts: indices.map((idx) => parts.get(idx) ?? ''),
    };
  }

  public async copySelection(): Promise<boolean> {
    try {
      const data = await this.selectionLineTexts();
      if (!data) return false;
      const text = data.texts.join('\n');
      if (!text) return false;
      await navigator.clipboard.writeText(text);
      return true;
    } catch (err) {
      console.error('copySelection failed:', err);
      return false;
    }
  }

  public async copySelectionNumbered(): Promise<boolean> {
    try {
      const data = await this.selectionLineTexts();
      if (!data) return false;
      const text = data.texts
        .map((line, i) => `${data.indices[i] + 1}: ${line}`)
        .join('\n');
      if (!text) return false;
      await navigator.clipboard.writeText(text);
      return true;
    } catch (err) {
      console.error('copySelectionNumbered failed:', err);
      return false;
    }
  }

  public setSelection(start: number, end: number) {
    this.setRangeSelection(start, end);
    this.selectionAnchor = Math.min(start, end);
    this.applySelectionStyle();
  }

  public extendSelection(end: number) {
    if (this.selectionAnchor === null && this.selectedLines.size === 0) {
      this.setSelection(end, end);
      return;
    }
    // Contiguous extend from anchor; drop multi-set in favour of a range.
    const anchor = this.selectionAnchor ?? end;
    this.setRangeSelection(anchor, end);
    this.selectionAnchor = anchor;
    this.applySelectionStyle();
  }

  private applySelectionStyle() {
    const selected = new Set(this.getSelectedIndices());
    for (const [idx, node] of this.renderedNodes) {
      if (selected.has(idx)) {
        node.classList.add('selected');
      } else {
        node.classList.remove('selected');
      }
    }
  }

  private indexFromPoint(clientY: number): number | null {
    if (this.totalLines <= 0) return null;
    // Prefer real row boxes — critical for word-wrap (variable heights).
    for (const [idx, node] of this.renderedNodes) {
      const r = node.getBoundingClientRect();
      if (clientY >= r.top && clientY <= r.bottom) return idx;
    }
    let best: number | null = null;
    let bestDist = Infinity;
    for (const [idx, node] of this.renderedNodes) {
      const r = node.getBoundingClientRect();
      const mid = (r.top + r.bottom) / 2;
      const d = Math.abs(clientY - mid);
      if (d < bestDist) {
        bestDist = d;
        best = idx;
      }
    }
    return best;
  }

  /** Keep .log-row children in ascending logical order so native multi-line
   * selection walks the DOM the same way the user sees the lines. */
  private ensureDomOrder() {
    const indices = [...this.renderedNodes.keys()].sort((a, b) => a - b);
    for (const idx of indices) {
      const node = this.renderedNodes.get(idx);
      if (node) this.contentContainer.appendChild(node);
    }
  }

  private attachSelectionListeners() {
    this.viewport.addEventListener('mousedown', (e) => {
      if (e.button !== 0) return;
      const target = e.target as HTMLElement;
      if (!target.closest('.log-row')) return;

      const inGutter = !!target.closest('.log-num');
      const withShift = e.shiftKey;
      const withCtrl = e.ctrlKey || e.metaKey;
      const idx = this.indexFromPoint(e.clientY);
      if (idx === null) return;

      // Ctrl/Cmd: additive line selection
      if (withCtrl && !withShift) {
        e.preventDefault();
        this.viewport.focus();
        this.endNativeSelecting(false);
        this.ctrlAddBase = this.snapshotSelection();
        this.ctrlAddStart = idx;
        this.ctrlAddMoved = false;
        this.isSelecting = true;
        this.selectionAnchor = idx;
        this.applyCtrlAddRange(this.ctrlAddBase, idx, idx);
        this.applySelectionStyle();
        this.setDragSelecting(true);
        return;
      }

      // Shift: extend line range
      if (withShift) {
        e.preventDefault();
        this.viewport.focus();
        this.endNativeSelecting(false);
        this.ctrlAddBase = null;
        this.ctrlAddStart = null;
        this.isSelecting = false;
        const anchor =
          this.selectionAnchor !== null
            ? this.selectionAnchor
            : this.highlightedLineIndex !== null
              ? this.highlightedLineIndex
              : idx;
        this.setRangeSelection(anchor, idx);
        this.selectionAnchor = anchor;
        this.applySelectionStyle();
        return;
      }

      // Gutter: line-range drag
      if (inGutter) {
        e.preventDefault();
        this.viewport.focus();
        this.endNativeSelecting(false);
        this.ctrlAddBase = null;
        this.ctrlAddStart = null;
        this.isSelecting = true;
        this.setRangeSelection(idx, idx);
        this.selectionAnchor = idx;
        this.applySelectionStyle();
        this.setDragSelecting(true);
        return;
      }

      // ---- Plain text: pure native character selection ----
      // Do NOT focus the viewport (steals caret in WebView).
      // Do NOT promote to line selection on vertical drag — that broke
      // multi-line character selection. Virtualization is frozen while active.
      this.ctrlAddBase = null;
      this.ctrlAddStart = null;
      this.isSelecting = false;
      if (this.selectionStart !== null || this.selectedLines.size > 0) {
        this.clearSelection();
      }
      this.nativeSelecting = true;
      this.nativeSelectStartIdx = idx;
      this.nativeSelectEndIdx = idx;
      this.selectPendingX = e.clientX;
      this.selectPendingY = e.clientY;
    });

    window.addEventListener('mousemove', (e) => {
      // Native character selection: let the browser paint, but auto-scroll when
      // the pointer hits the viewport edge so ranges larger than the screen work.
      if (this.nativeSelecting) {
        this.selectPendingX = e.clientX;
        this.selectPendingY = e.clientY;
        const idx = this.indexFromPoint(e.clientY);
        if (idx !== null) this.nativeSelectEndIdx = idx;
        this.updateSelectScrollDir(e.clientY);
        // Extend the live Selection to the caret under the pointer (helps after scroll).
        if (this.selectRaf) return;
        this.selectRaf = requestAnimationFrame(() => {
          this.selectRaf = 0;
          if (!this.nativeSelecting) return;
          if (this.selectPendingX !== null && this.selectPendingY !== null) {
            this.extendNativeSelectionTo(this.selectPendingX, this.selectPendingY);
          }
        });
        return;
      }

      if (!this.isSelecting) return;
      e.preventDefault();
      this.selectPendingX = e.clientX;
      this.selectPendingY = e.clientY;
      this.updateSelectScrollDir(e.clientY);
      if (this.selectRaf) return;
      this.selectRaf = requestAnimationFrame(() => {
        this.selectRaf = 0;
        const y = this.selectPendingY;
        if (y === null || !this.isSelecting) return;
        this.applyDragSelectionAt(y);
      });
    });

    window.addEventListener('mouseup', (e) => {
      // Ctrl toggle without drag
      if (this.ctrlAddBase !== null && this.ctrlAddStart !== null && !this.ctrlAddMoved) {
        const idx = this.ctrlAddStart;
        const base = this.ctrlAddBase;
        this.selectedLines = new Set(base);
        this.selectionStart = null;
        this.selectionEnd = null;
        if (this.selectedLines.has(idx)) this.selectedLines.delete(idx);
        else this.selectedLines.add(idx);
        this.selectionAnchor = this.selectedLines.size === 0 ? null : idx;
        this.applySelectionStyle();
      }

      if (this.nativeSelecting) {
        const native = window.getSelection();
        const hasNative = !!(native && !native.isCollapsed && (native.toString()?.length ?? 0) > 0);
        const startIdx = this.nativeSelectStartIdx;
        this.endNativeSelecting(true);
        // True click (no character selection) → whole-line selection for Ctrl+C.
        // Partial or multi-line native selection: leave the browser range alone.
        if (!hasNative && startIdx !== null) {
          this.setRangeSelection(startIdx, startIdx);
          this.selectionAnchor = startIdx;
          this.applySelectionStyle();
        }
        this.ctrlAddBase = null;
        this.ctrlAddStart = null;
        this.ctrlAddMoved = false;
        this.isSelecting = false;
        this.setDragSelecting(false);
        this.stopSelectScroll();
        return;
      }

      this.ctrlAddBase = null;
      this.ctrlAddStart = null;
      this.ctrlAddMoved = false;
      this.isSelecting = false;
      this.setDragSelecting(false);
      this.stopSelectScroll();
      this.selectPendingY = null;
      if (this.selectRaf) {
        cancelAnimationFrame(this.selectRaf);
        this.selectRaf = 0;
      }
    });
  }

  private endNativeSelecting(rerender: boolean) {
    const was = this.nativeSelecting;
    this.nativeSelecting = false;
    this.nativeSelectStartIdx = null;
    this.nativeSelectEndIdx = null;
    this.stopSelectScroll();
    if (was && rerender) {
      requestAnimationFrame(() => {
        if (!this.nativeSelecting) this.render(false);
      });
    }
  }

  /**
   * Extend the active native Selection to the document caret at (x, y).
   * Used while edge-scrolling so the range grows with content that just
   * entered the viewport (Selection.extend is supported in Chromium/WebView).
   */
  private extendNativeSelectionTo(clientX: number, clientY: number) {
    const sel = window.getSelection();
    if (!sel || sel.rangeCount === 0) return;

    const rect = this.viewport.getBoundingClientRect();
    // Keep the probe inside the viewport so caret hits a visible .log-text.
    const x = Math.min(Math.max(clientX, rect.left + 8), rect.right - 8);
    const y = Math.min(Math.max(clientY, rect.top + 2), rect.bottom - 2);

    const docAny = document as any;
    try {
      if (typeof docAny.caretRangeFromPoint === 'function') {
        const r = docAny.caretRangeFromPoint(x, y) as Range | null;
        if (r && r.startContainer) {
          sel.extend(r.startContainer, r.startOffset);
          return;
        }
      }
      if (typeof docAny.caretPositionFromPoint === 'function') {
        const pos = docAny.caretPositionFromPoint(x, y);
        if (pos && pos.offsetNode) {
          sel.extend(pos.offsetNode, pos.offset);
        }
      }
    } catch {
      // Cross-node extend can throw if the anchor was recycled; ignore.
    }
  }

  private applyDragSelectionAt(clientY: number) {
    const idx = this.indexFromPoint(clientY);
    if (idx === null) return;
    if (this.ctrlAddBase !== null && this.ctrlAddStart !== null) {
      this.ctrlAddMoved = true;
      this.applyCtrlAddRange(this.ctrlAddBase, this.ctrlAddStart, idx);
      this.applySelectionStyle();
      return;
    }
    const anchor = this.selectionAnchor ?? idx;
    this.setRangeSelection(anchor, idx);
    this.selectionAnchor = anchor;
    this.applySelectionStyle();
  }

  private setDragSelecting(on: boolean) {
    document.body.classList.toggle('gofle-selecting', on);
    this.viewport.classList.toggle('is-selecting', on);
  }

  private updateSelectScrollDir(clientY: number) {
    const rect = this.viewport.getBoundingClientRect();
    const margin = 36;
    let dir = 0;
    if (clientY < rect.top + margin) dir = -1;
    else if (clientY > rect.bottom - margin) dir = 1;
    if (dir === this.selectScrollDir) {
      if (dir !== 0 && !this.selectScrollTimer) this.startSelectScroll();
      return;
    }
    this.selectScrollDir = dir;
    if (dir === 0) this.stopSelectScroll();
    else this.startSelectScroll();
  }

  private startSelectScroll() {
    if (this.selectScrollTimer) return;
    const tick = () => {
      const active = this.isSelecting || this.nativeSelecting;
      if (!active || this.selectScrollDir === 0) {
        this.selectScrollTimer = 0;
        return;
      }
      // Accelerate slightly when held at the edge so long ranges are reachable.
      const unit = Math.max(this.lineHeight, 16);
      const step = unit * this.selectScrollDir * 1.5;
      this.scrollByPixels(step);
      // Force a layout pass for newly visible rows, then grow the Selection.
      if (this.nativeSelecting) {
        this.render(false);
        if (this.selectPendingX !== null && this.selectPendingY !== null) {
          const idx = this.indexFromPoint(this.selectPendingY);
          if (idx !== null) this.nativeSelectEndIdx = idx;
          this.extendNativeSelectionTo(this.selectPendingX, this.selectPendingY);
        }
      } else if (this.selectPendingY !== null) {
        this.applyDragSelectionAt(this.selectPendingY);
      }
      this.selectScrollTimer = window.setTimeout(tick, 16);
    };
    this.selectScrollTimer = window.setTimeout(tick, 16);
  }

  private stopSelectScroll() {
    this.selectScrollDir = 0;
    if (this.selectScrollTimer) {
      clearTimeout(this.selectScrollTimer);
      this.selectScrollTimer = 0;
    }
  }
}
