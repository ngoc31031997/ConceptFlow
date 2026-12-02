/**
 * conceptflow-mini/vocabulary — the closed value lists that kit code takes.
 *
 * Each list is written once, here; the prop types in the other kit files are
 * derived from it. `vocabulary.json` is generated from this file
 * (`npm run vocabulary`) so Python can read the same lists, and a kit test
 * fails when the two differ.
 */

export const MOODS = ['neutral', 'happy', 'sad', 'worried', 'surprised', 'pain', 'angry'] as const;
export const MECHANISM_VIEWS = ['outside', 'cutaway', 'exploded'] as const;
export const PART_MOTIONS = ['rotate', 'hinge', 'slide', 'none'] as const;
export const PERSON_POSES = [
  'stand', 'sit', 'wave', 'point', 'think', 'cheer', 'ouch', 'shrug', 'walk', 'hold', 'reach', 'crouch', 'jump', 'lookUp',
] as const;
export const PERSON_AGES = ['child', 'adult', 'elder'] as const;
export const PERSON_OUTFITS = ['shirt', 'coat', 'dress'] as const;
export const HAIR_STYLES = ['short', 'long', 'bald', 'bun'] as const;
export const PERSON_FRAMINGS = ['full', 'bust'] as const;
export const CYCLE_NAMES = ['walk', 'run', 'fly', 'swim', 'crawl'] as const;
export const HAND_POSES = ['open', 'point', 'grip', 'pinch', 'count'] as const;
export const SHADER_NAMES = ['sky', 'nebula', 'water', 'caustics', 'fog', 'godrays', 'tissue', 'aurora'] as const;
export const BACKDROP_LAYERS = ['sky', 'far', 'mid', 'near'] as const;
export const DETAIL_LEVELS = ['rich', 'medium', 'silhouette'] as const;

/** Every list by the name Python reads it under. */
export const VOCABULARY = {
  MOODS,
  MECHANISM_VIEWS,
  PART_MOTIONS,
  PERSON_POSES,
  PERSON_AGES,
  PERSON_OUTFITS,
  HAIR_STYLES,
  PERSON_FRAMINGS,
  CYCLE_NAMES,
  HAND_POSES,
  SHADER_NAMES,
  BACKDROP_LAYERS,
  DETAIL_LEVELS,
} as const;
