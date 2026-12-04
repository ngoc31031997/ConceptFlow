import type { RefObject } from "react";

/**
 * The dialogs open right now, oldest first. A dialog opened from inside another
 * (an edit form over a detail modal) sits on top, and only the top one answers
 * Esc and Tab, so one Esc closes one dialog.
 */
const openDialogs: RefObject<HTMLElement>[] = [];

export function pushDialog(ref: RefObject<HTMLElement>): void {
  openDialogs.push(ref);
}

export function removeDialog(ref: RefObject<HTMLElement>): void {
  const at = openDialogs.lastIndexOf(ref);
  if (at >= 0) openDialogs.splice(at, 1);
}

export function isTopDialog(ref: RefObject<HTMLElement>): boolean {
  return openDialogs[openDialogs.length - 1] === ref;
}

/** The element of the dialog on top of the stack, or null when none is open. */
export function topmostDialog(): HTMLElement | null {
  return openDialogs.length > 0 ? openDialogs[openDialogs.length - 1].current : null;
}
