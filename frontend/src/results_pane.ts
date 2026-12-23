// Size and position of the search-results pane next to the log.

export type Orientation = 'horizontal' | 'vertical';
export type Side = 'top' | 'bottom' | 'left' | 'right';

/** Smallest size of either pane on the split axis, px (same as in style.css). */
export const MIN_PANE = { horizontal: 112, vertical: 220 } as const;

/** Below these sizes two panes do not fit and the results become a drawer. */
const NARROW = '(max-width: 800px)';
const SHORT = '(max-height: 560px)';

/** Saved size as a percentage of the split axis; anything else means half. */
export function savedPercent(value: unknown): number {
  const n = Number(value);
  return n >= 1 && n <= 99 ? n : 50;
}

/** Pane size in px to a whole percentage that leaves room for both panes. */
export function panePercent(px: number, container: number, orientation: Orientation): number {
  if (container <= 0) return 50;
  const min = Math.min(MIN_PANE[orientation], container / 2);
  const size = Math.min(Math.max(px, min), container - min);
  return Math.round((size / container) * 100);
}

export class ResultsPane {
  private orientation: Orientation = 'horizontal';
  private side: Side = 'bottom';
  private percent = { horizontal: 50, vertical: 50 };
  private narrow = window.matchMedia(NARROW);
  private short = window.matchMedia(SHORT);

  constructor(private container: HTMLElement, private button: HTMLElement) {
    this.narrow.addEventListener('change', () => this.update());
    this.short.addEventListener('change', () => this.update());
    button.addEventListener('click', () => this.toggleDrawer());
    document.getElementById('panel-top')?.addEventListener('mousedown', () => this.closeDrawer());
    this.update();
  }

  setSizes(horizontal: unknown, vertical: unknown): void {
    this.percent = { horizontal: savedPercent(horizontal), vertical: savedPercent(vertical) };
    this.update();
  }

  setLayout(orientation: Orientation, side: Side): void {
    this.orientation = orientation;
    this.side = side;
    this.update();
  }

  /** Resize the pane to px on the split axis; returns the percentage to save. */
  resize(px: number): number {
    const vertical = this.orientation === 'vertical';
    const total = vertical ? this.container.clientWidth : this.container.clientHeight;
    this.percent[this.orientation] = panePercent(px, total, this.orientation);
    this.update();
    return this.percent[this.orientation];
  }

  isDrawer(): boolean {
    return this.container.classList.contains('drawer') && !this.container.classList.contains('results-only');
  }

  isDrawerOpen(): boolean {
    return this.isDrawer() && this.container.classList.contains('drawer-open');
  }

  openDrawer(): void {
    if (this.isDrawer()) this.setOpen(true);
  }

  closeDrawer(): void {
    this.setOpen(false);
  }

  toggleDrawer(): void {
    this.setOpen(!this.isDrawerOpen());
  }

  private setOpen(open: boolean): void {
    this.container.classList.toggle('drawer-open', open);
    this.button.classList.toggle('active', open);
    this.button.setAttribute('aria-expanded', String(open));
  }

  private update(): void {
    const cl = this.container.classList;
    const drawer = this.narrow.matches || (this.orientation === 'horizontal' && this.short.matches);
    cl.toggle('split-vertical', this.orientation === 'vertical');
    cl.toggle('results-first', this.side === 'top' || this.side === 'left');
    cl.toggle('drawer', drawer);
    if (!drawer) this.setOpen(false);
    this.button.classList.toggle('hidden', !drawer);
    this.container.style.setProperty('--results-size', `${this.percent[this.orientation]}%`);
  }
}
