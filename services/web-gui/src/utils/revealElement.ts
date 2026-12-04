/** How long the reveal glow stays on the target, in ms (matches `reveal-flash` in theme.css). */
const FLASH_MS = 6000;
/** How long to wait for the target to render before giving up, in ms. */
const WAIT_MS = 1500;

/**
 * Scrolls to the element with `id` once it has rendered and makes it glow for a moment,
 * so the Creator sees which item a "Mở …" or "Áp dụng gợi ý" button landed on
 * (docs/ux-ui-design-rules.md rule 12).
 *
 * The glow is a short-lived style rule keyed by the id rather than a class on the node,
 * because opening a section often re-renders or remounts the item and a class added
 * from outside React would be lost.
 */
export function revealElement(id: string, block: ScrollLogicalPosition = "start", delayMs = 50): void {
  const deadline = Date.now() + WAIT_MS;
  const attempt = () => {
    const el = document.getElementById(id);
    // A section or tab that was just opened may render a little later; wait for the item.
    if (!el) {
      if (Date.now() < deadline) window.setTimeout(attempt, 50);
      return;
    }
    el.scrollIntoView?.({ behavior: "smooth", block });
    const style = document.createElement("style");
    style.dataset.reveal = id;
    style.textContent = `[id="${CSS.escape(id)}"] { animation: reveal-flash ${FLASH_MS}ms ease-out forwards; outline: 3px solid var(--accent); outline-offset: 2px; position: relative; z-index: 1; }`;
    document.querySelectorAll(`style[data-reveal="${CSS.escape(id)}"]`).forEach((s) => s.remove());
    document.head.appendChild(style);
    window.setTimeout(() => style.remove(), FLASH_MS);
  };
  window.setTimeout(attempt, delayMs);
}
