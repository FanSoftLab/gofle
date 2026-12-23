import { beforeEach, describe, expect, it, vi } from 'vitest';
import { panePercent, ResultsPane, savedPercent } from '../src/results_pane';

describe('results pane size', () => {
  it('reads a saved percentage; anything else is half', () => {
    expect(savedPercent(35)).toBe(35);
    expect(savedPercent(0)).toBe(50);
    expect(savedPercent(948)).toBe(50); // pixels from an older version
    expect(savedPercent(undefined)).toBe(50);
  });

  it('keeps room for both panes', () => {
    expect(panePercent(300, 1000, 'vertical')).toBe(30);
    expect(panePercent(10, 1000, 'vertical')).toBe(22);
    expect(panePercent(990, 1000, 'vertical')).toBe(78);
    expect(panePercent(10, 200, 'horizontal')).toBe(50);
  });
});

describe('results drawer', () => {
  let container: HTMLElement;
  let button: HTMLElement;
  let matches: Record<string, boolean>;
  let listeners: (() => void)[];

  beforeEach(() => {
    document.body.innerHTML = '<div id="c"><div id="panel-top"></div></div><button id="b"></button>';
    container = document.getElementById('c')!;
    button = document.getElementById('b')!;
    matches = {};
    listeners = [];
    vi.stubGlobal('matchMedia', (q: string) => ({
      get matches() { return !!matches[q]; },
      addEventListener: (_: string, f: () => void) => listeners.push(f),
    }));
  });

  const setMedia = (q: string, on: boolean) => { matches[q] = on; listeners.forEach((f) => f()); };

  it('is used only in a small window', () => {
    const pane = new ResultsPane(container, button);
    pane.openDrawer();
    expect(pane.isDrawerOpen()).toBe(false);
    expect(button.classList.contains('hidden')).toBe(true);

    setMedia('(max-width: 800px)', true);
    expect(button.classList.contains('hidden')).toBe(false);
    pane.openDrawer();
    expect(pane.isDrawerOpen()).toBe(true);
    document.getElementById('panel-top')!.dispatchEvent(new MouseEvent('mousedown'));
    expect(pane.isDrawerOpen()).toBe(false);

    pane.openDrawer();
    setMedia('(max-width: 800px)', false);
    expect(container.classList.contains('drawer-open')).toBe(false);
  });

  it('replaces stacked panes in a low window, not side-by-side ones', () => {
    const pane = new ResultsPane(container, button);
    setMedia('(max-height: 560px)', true);
    expect(pane.isDrawer()).toBe(true);
    pane.setLayout('vertical', 'right');
    expect(pane.isDrawer()).toBe(false);
  });

  it('keeps a size for each layout', () => {
    const pane = new ResultsPane(container, button);
    pane.setSizes(30, 40);
    expect(container.style.getPropertyValue('--results-size')).toBe('30%');
    pane.setLayout('vertical', 'left');
    expect(container.style.getPropertyValue('--results-size')).toBe('40%');
    expect(container.classList.contains('results-first')).toBe(true);
  });
});
