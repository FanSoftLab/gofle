import { describe, it, expect, beforeAll, afterAll, beforeEach, vi } from 'vitest';
import { initModalKeys, topModal } from '../src/modal_keys';
import { showMenuAt } from '../src/menu_position';

const press = (key: string, target: Element = document.activeElement!, init = {}) =>
  target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init }));
const settle = () => new Promise((r) => setTimeout(r));
const el = (id: string) => document.getElementById(id)!;

describe('dialog keys', () => {
  let stop: () => void;
  afterAll(() => stop());
  beforeAll(() => {
    document.body.innerHTML = `
      <button id="opener"></button>
      <div id="menu" class="context-menu hidden"></div>
      <div id="a" class="modal hidden"><button id="a-tab"></button><input id="a-in">
        <button id="a-ok" data-modal-submit></button><button id="a-no" data-modal-cancel></button></div>
      <div id="b" class="modal hidden"><button id="b-yes"></button>
        <button id="b-no" data-modal-cancel data-modal-focus></button></div>`;
    stop = initModalKeys();
    for (const id of ['a', 'b']) el(`${id}-no`).addEventListener('click', () => el(id).classList.add('hidden'));
  });
  beforeEach(async () => {
    el('a').classList.add('hidden');
    el('b').classList.add('hidden');
    await settle();
    el('opener').focus();
  });

  it('moves focus in and back, one dialog at a time', async () => {
    el('a').classList.remove('hidden');
    await settle();
    expect(document.activeElement).toBe(el('a-tab'));
    el('a-in').focus();
    el('b').classList.remove('hidden');
    await settle();
    expect(document.activeElement).toBe(el('b-no'));
    press('Escape');
    await settle();
    expect(topModal()).toBe(el('a'));
    expect(document.activeElement).toBe(el('a-in'));
    press('Escape');
    await settle();
    expect(document.activeElement).toBe(el('opener'));
  });

  it('keeps Escape from the global shortcuts only while something is open', async () => {
    const global = vi.fn();
    window.addEventListener('keydown', global);
    el('a').classList.remove('hidden');
    await settle();
    press('Escape');
    expect(global).not.toHaveBeenCalled();
    el('menu').classList.remove('hidden');
    press('Escape', el('opener'));
    expect(el('menu').classList.contains('hidden')).toBe(true);
    expect(global).not.toHaveBeenCalled();
    press('Escape', el('opener'));
    expect(global).toHaveBeenCalledTimes(1);
    window.removeEventListener('keydown', global);
  });

  it('cycles Tab inside the dialog and submits on Enter in a field', async () => {
    const ok = vi.fn();
    el('a-ok').addEventListener('click', ok);
    el('a').classList.remove('hidden');
    await settle();
    press('Tab', document.activeElement!, { shiftKey: true });
    expect(document.activeElement).toBe(el('a-no'));
    press('Tab');
    expect(document.activeElement).toBe(el('a-tab'));
    press('Enter');
    expect(ok).not.toHaveBeenCalled();
    press('Enter', el('a-in'));
    expect(ok).toHaveBeenCalledTimes(1);
  });

  it('keeps a context menu inside the window', () => {
    const menu = el('menu');
    menu.getBoundingClientRect = () => ({ width: 180, height: 160 }) as DOMRect;
    showMenuAt(menu, { clientX: window.innerWidth - 5, clientY: window.innerHeight - 5 } as MouseEvent);
    expect(menu.style.left).toBe(`${window.innerWidth - 184}px`);
    expect(menu.style.top).toBe(`${window.innerHeight - 164}px`);
    expect(menu.classList.contains('submenu-left')).toBe(true);
    menu.classList.add('hidden');
  });
});
