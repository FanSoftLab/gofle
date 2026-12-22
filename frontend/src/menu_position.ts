/** Shows a context menu at the pointer, moved so that it stays inside the window. */
export function showMenuAt(menu: HTMLElement, e: MouseEvent): void {
  menu.classList.remove('hidden');
  const rect = menu.getBoundingClientRect();
  const left = Math.max(0, Math.min(e.clientX, window.innerWidth - rect.width - 4));
  const top = Math.max(0, Math.min(e.clientY, window.innerHeight - rect.height - 4));
  menu.style.left = `${left}px`;
  menu.style.top = `${top}px`;
  // Submenus are about as wide as the menu; open them to the left near the edge.
  menu.classList.toggle('submenu-left', left + rect.width * 2 > window.innerWidth);
}
