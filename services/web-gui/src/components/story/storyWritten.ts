import type { Story } from "../../api/client";

/**
 * Whether the story has any of its three written fields: the central question, the core answer or
 * the narrative arc. Proposing or choosing an angle stores a story record with all three empty, so
 * the screen treats such a record as "no story yet": it offers to write the story, not to redo it,
 * and keeps approval closed.
 */
export function storyWritten(s: Story | null): boolean {
  if (!s) return false;
  return s.centralQuestion.trim() !== "" || s.coreAnswer.trim() !== "" || s.narrativeArc.length > 0;
}
