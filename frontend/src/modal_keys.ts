// Keyboard and focus handling shared by all dialogs (elements with class
// "modal"). Markup contract:
//   data-modal-cancel   button that Escape clicks
//   data-modal-submit   button that Enter in a text field clicks
//   data-modal-focus    element focused on opening (default: the first control)

const CONTROLS = 'button, input, select, textarea, a[href], [tabindex="0"]';

/** The open dialog on top, if any. Later dialogs in the document cover earlier ones. */
export function topModal(): HTMLElement | null {
  const open = document.querySelectorAll<HTMLElement>('.modal:not(.hidden)');
  return open.length ? open[open.length - 1] : null;
}

function isShown(el: HTMLElement): boolean {
  for (let e: HTMLElement | null = el; e; e = e.parentElement) {
    if (getComputedStyle(e).display === 'none') return false;
  }
  return true;
}

function controls(modal: HTMLElement): HTMLElement[] {
  return [...modal.querySelectorAll<HTMLElement>(CONTROLS)]
    .filter((el) => !(el as HTMLButtonElement).disabled && isShown(el));
}

/** Installs the handling; the returned function stops watching the dialogs. */
export function initModalKeys(): () => void {
  /** Last focused element per dialog, and under document.body for the main window. */
  const lastFocus = new Map<HTMLElement, HTMLElement>();
  let current: HTMLElement | null = topModal();

  document.addEventListener('focusin', (e) => {
    const el = e.target as HTMLElement;
    lastFocus.set(el.closest<HTMLElement>('.modal') ?? document.body, el);
  });

  const sync = () => {
    const top = topModal();
    if (top === current) return;
    current = top;
    for (const m of lastFocus.keys()) {
      if (m !== document.body && (!m.isConnected || m.classList.contains('hidden'))) lastFocus.delete(m);
    }
    if (top?.contains(document.activeElement)) return;
    if (!top) {
      lastFocus.get(document.body)?.focus();
      return;
    }
    const target = lastFocus.get(top)
      ?? top.querySelector<HTMLElement>('[data-modal-focus]')
      ?? controls(top)[0];
    if (target) {
      target.focus();
    } else {
      // Nothing to focus (progress window): keep keys away from the page below.
      top.tabIndex = -1;
      top.focus();
    }
  };

  const observer = new MutationObserver(sync);
  document.querySelectorAll('.modal').forEach((m) =>
    observer.observe(m, { attributes: true, attributeFilter: ['class'] }));
  observer.observe(document.body, { childList: true }); // showConfirm adds its own dialog

  // Capture phase: runs before the global shortcuts, which would otherwise
  // clear the search under an open dialog.
  window.addEventListener('keydown', (e) => {
    const consume = () => {
      e.preventDefault();
      e.stopPropagation();
    };

    if (e.key === 'Escape') {
      const menus = document.querySelectorAll('.context-menu:not(.hidden), #search-layout-popover:not(.hidden)');
      if (menus.length) {
        menus.forEach((m) => m.classList.add('hidden'));
        consume();
        return;
      }
    }

    const modal = topModal();
    if (!modal) return;

    if (e.key === 'Escape') {
      consume();
      modal.querySelector<HTMLElement>('[data-modal-cancel]')?.click();
    } else if (e.key === 'Enter' && (e.target as HTMLElement).tagName === 'INPUT' && modal.contains(e.target as Node)) {
      const submit = modal.querySelector<HTMLElement>('[data-modal-submit]');
      if (!submit) return;
      consume();
      submit.click();
    } else if (e.key === 'Tab') {
      const list = controls(modal);
      if (!list.length) {
        consume();
        return;
      }
      const at = list.indexOf(document.activeElement as HTMLElement);
      const edge = e.shiftKey ? 0 : list.length - 1;
      if (at === -1 || at === edge) {
        consume();
        list[e.shiftKey ? list.length - 1 : 0].focus();
      }
    }
  }, true);

  return () => observer.disconnect();
}
