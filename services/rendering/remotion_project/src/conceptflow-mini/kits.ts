import {getInputProps} from 'remotion';

/** Lighting and colour state of one scene; every colour comes from the video's palette. */
export interface Look {
  light: {
    /** Position of the main light source in the frame, 0..1 on both axes. */
    x: number;
    y: number;
    color: string;
    /** 0..1 */
    intensity: number;
  };
  /** Fill light colour reaching the shadow side of every form. */
  ambient: string;
  atmosphere: {color: string; density: number};
  /** Which depth layer stays sharp. */
  focus: 'sky' | 'far' | 'mid' | 'near' | 'figures';
  grade: {warmth: number; contrast: number; saturation: number};
}

/**
 * Name of a material in the material table (`<Shape material="…">`). The valid
 * names arrive at render time in the `materials` input prop, so the type is an
 * open string; `currentMaterials()` rejects a name that is not in the table.
 */
export type MaterialName = string;

/** Channel of `kit.specular` a material borrows; `none` = no specular spot. */
export const SPECULAR_CHANNELS = ['none', 'glossy', 'metal', 'glass'] as const;
/** Channel of `kit.texture` a material borrows; `none` = no surface grain. */
export const TEXTURE_CHANNELS = ['none', 'fur', 'fabric', 'wood', 'stone', 'organic', 'leaf'] as const;

/**
 * How one material is painted: which kit channels it borrows and by how much.
 * A profile carries no effect of its own, so the kit schema stays the same for
 * every material. See ADR-0056.
 */
export interface MaterialProfile {
  name: MaterialName;
  specular_channel: (typeof SPECULAR_CHANNELS)[number];
  /** Multiplier of `kit.specular[specular_channel]`, 0..2. */
  specular_scale: number;
  texture_channel: (typeof TEXTURE_CHANNELS)[number];
  /** Multiplier of `kit.texture[texture_channel]`, 0..2. */
  texture_scale: number;
  /** Base frequency of the grain noise for a drawing about 300 units across. */
  grain_frequency: number;
  /** Light bleeds through the thin edges of the form. */
  thin: boolean;
  /** The form glows instead of being lit. */
  emissive: boolean;
  /**
   * 0..1. 0 = a hard-edged solid; above 0 the edges blur, the form turns
   * translucent and its rim light and core shadow fade in proportion (smoke,
   * cloud, mist).
   */
  softness: number;
}

/** The material table of a render, by name, in the order the table lists it. */
export type MaterialTable = ReadonlyMap<MaterialName, MaterialProfile>;

const SCALE_MAX = 2;
const GRAIN_FREQUENCY_MIN = 0.005;
const GRAIN_FREQUENCY_MAX = 2;
const SOFTNESS_MAX = 1;

function materialField(index: number, record: Record<string, unknown>, key: string): unknown {
  if (!(key in record)) throw new Error(`materials[${index}] thiếu trường ${key}`);
  return record[key];
}

function materialChoice<T extends string>(index: number, record: Record<string, unknown>, key: string, allowed: readonly T[]): T {
  const value = materialField(index, record, key);
  if (typeof value !== 'string' || !allowed.includes(value as T)) {
    throw new Error(`materials[${index}].${key} phải là một trong ${allowed.join(', ')}, nhận ${JSON.stringify(value)}`);
  }
  return value as T;
}

function materialNumber(index: number, record: Record<string, unknown>, key: string, low: number, high: number): number {
  const value = materialField(index, record, key);
  if (typeof value !== 'number' || !Number.isFinite(value) || value < low || value > high) {
    throw new Error(`materials[${index}].${key} phải là số trong khoảng ${low}..${high}, nhận ${JSON.stringify(value)}`);
  }
  return value;
}

function materialFlag(index: number, record: Record<string, unknown>, key: string): boolean {
  const value = materialField(index, record, key);
  if (typeof value !== 'boolean') throw new Error(`materials[${index}].${key} phải là true hoặc false, nhận ${JSON.stringify(value)}`);
  return value;
}

function parseMaterial(index: number, value: unknown): MaterialProfile {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) throw new Error(`materials[${index}] phải là object`);
  const record = value as Record<string, unknown>;
  const name = materialField(index, record, 'name');
  if (typeof name !== 'string' || !name) throw new Error(`materials[${index}].name phải là chuỗi không rỗng, nhận ${JSON.stringify(name)}`);
  return {
    name,
    specular_channel: materialChoice(index, record, 'specular_channel', SPECULAR_CHANNELS),
    specular_scale: materialNumber(index, record, 'specular_scale', 0, SCALE_MAX),
    texture_channel: materialChoice(index, record, 'texture_channel', TEXTURE_CHANNELS),
    texture_scale: materialNumber(index, record, 'texture_scale', 0, SCALE_MAX),
    grain_frequency: materialNumber(index, record, 'grain_frequency', GRAIN_FREQUENCY_MIN, GRAIN_FREQUENCY_MAX),
    thin: materialFlag(index, record, 'thin'),
    emissive: materialFlag(index, record, 'emissive'),
    softness: materialNumber(index, record, 'softness', 0, SOFTNESS_MAX),
  };
}

/**
 * The material table from the `materials` input prop: a non-empty array of
 * profiles with distinct names. Fields the painter does not read (label,
 * group, position...) may come along and are ignored. Anything else is an
 * error naming the entry and the field.
 */
export function parseMaterials(value: unknown): MaterialTable {
  if (value === undefined || value === null) throw new Error('Thiếu materials: lượt vẽ không nhận được input prop `materials`');
  if (!Array.isArray(value) || value.length === 0) throw new Error('materials phải là một mảng hồ sơ vật liệu không rỗng');
  const table = new Map<MaterialName, MaterialProfile>();
  value.forEach((item, index) => {
    const profile = parseMaterial(index, item);
    if (table.has(profile.name)) throw new Error(`materials có hai vật liệu cùng tên "${profile.name}"`);
    table.set(profile.name, profile);
  });
  return table;
}

/** The profile of `name`; a name not in the table is an error listing the valid names. */
export function materialProfile(table: MaterialTable, name: string): MaterialProfile {
  const profile = table.get(name);
  if (!profile) throw new Error(`Vật liệu "${name}" không có trong bộ vật liệu (có: ${[...table.keys()].join(', ')})`);
  return profile;
}

/** What a material adds to a lit form, from its profile and the kit's channels. */
export interface MaterialPaint {
  /** Strength of the specular spot; 0 = none. */
  specular: number;
  /** Strength of the surface grain; 0 = none. */
  grain: number;
  /** Base frequency of the grain noise for a drawing about 300 units across. */
  grainFrequency: number;
  thin: boolean;
  emissive: boolean;
  /** 0..1, how far the form dissolves into the air; 0 = a hard-edged solid. */
  softness: number;
}

/** How `profile` paints with `kit`: the borrowed kit channel times the profile's scale. */
export function materialPaint(profile: MaterialProfile, kit: KitTokens): MaterialPaint {
  return {
    specular: profile.specular_channel === 'none' ? 0 : kit.specular[profile.specular_channel] * profile.specular_scale,
    grain: profile.texture_channel === 'none' ? 0 : kit.texture[profile.texture_channel] * profile.texture_scale,
    grainFrequency: profile.grain_frequency,
    thin: profile.thin,
    emissive: profile.emissive,
    softness: profile.softness,
  };
}

/**
 * Material table passed as the `materials` input prop, which rendering reads
 * from its database on every render. A missing or invalid table is an error:
 * no form is painted with a guessed material.
 */
export function currentMaterials(): MaterialTable {
  const raw = (getInputProps() as {materials?: unknown}).materials;
  if (typeof raw === 'object' && raw !== null) {
    const known = checkedMaterials.get(raw);
    if (known) return known;
  }
  const table = parseMaterials(raw);
  checkedMaterials.set(raw as object, table);
  return table;
}

/** Material tables already validated, so every `Shape` does not re-check the table. */
const checkedMaterials = new WeakMap<object, MaterialTable>();

/**
 * A kit is a set of tokens that say HOW forms are painted (rim width, shadow
 * strength, grain...). It never carries the colours of a scene: those arrive
 * through `Look` and the video's palette.
 */
export interface KitTokens {
  outline: number;
  /** Corner radius as a fraction of a shape's shorter side. */
  radius: number;
  rimWidth: number;
  rimStrength: number;
  shadowStrength: number;
  aoStrength: number;
  specular: {glossy: number; metal: number; glass: number};
  texture: {fur: number; fabric: number; wood: number; stone: number; organic: number; leaf: number};
  sss: number;
  glowBlur: number;
  bloom: number;
  haze: {far: number; mid: number};
  /** Blur radius in px per depth layer. */
  dof: {sky: number; far: number; mid: number; near: number};
  grain: number;
  vignette: number;
  /** Colour of fine detail strokes (eyes, mouths, thin lines). */
  ink: string;
  /** Neutral look for previews of a single illustration and the gallery; never used in a video. */
  previewLook: Look;
}

const FOCUS_LAYERS = ['sky', 'far', 'mid', 'near', 'figures'];
const HEX_COLOR = /^#[0-9A-Fa-f]{6}$/;

type LeafKind = 'unit' | 'signed' | 'px' | 'color' | 'focus';
interface Shape {
  [key: string]: LeafKind | Shape;
}

/** Shape of a kit: leaves name the kind of value, branches are nested objects. */
const KIT_SHAPE: Shape = {
  outline: 'unit', radius: 'unit', rimWidth: 'unit', rimStrength: 'unit', shadowStrength: 'unit', aoStrength: 'unit',
  specular: {glossy: 'unit', metal: 'unit', glass: 'unit'},
  texture: {fur: 'unit', fabric: 'unit', wood: 'unit', stone: 'unit', organic: 'unit', leaf: 'unit'},
  sss: 'unit', glowBlur: 'unit', bloom: 'unit',
  haze: {far: 'unit', mid: 'unit'},
  dof: {sky: 'px', far: 'px', mid: 'px', near: 'px'},
  grain: 'unit', vignette: 'unit', ink: 'color',
  previewLook: {
    light: {x: 'unit', y: 'unit', color: 'color', intensity: 'unit'},
    ambient: 'color',
    atmosphere: {color: 'color', density: 'unit'},
    focus: 'focus',
    grade: {warmth: 'signed', contrast: 'signed', saturation: 'signed'},
  },
};

function checkLeaf(path: string, kind: LeafKind, value: unknown): void {
  if (kind === 'color') {
    if (typeof value !== 'string' || !HEX_COLOR.test(value)) throw new Error(`kit.${path} phải là màu #RRGGBB, nhận ${JSON.stringify(value)}`);
  } else if (kind === 'focus') {
    if (typeof value !== 'string' || !FOCUS_LAYERS.includes(value)) {
      throw new Error(`kit.${path} phải là một trong ${FOCUS_LAYERS.join(', ')}, nhận ${JSON.stringify(value)}`);
    }
  } else if (typeof value !== 'number' || !Number.isFinite(value)) {
    throw new Error(`kit.${path} phải là số, nhận ${JSON.stringify(value)}`);
  } else if (kind === 'unit' && (value < 0 || value > 1)) {
    throw new Error(`kit.${path} phải trong khoảng 0..1, nhận ${value}`);
  } else if (kind === 'signed' && (value < -1 || value > 1)) {
    throw new Error(`kit.${path} phải trong khoảng -1..1, nhận ${value}`);
  } else if (kind === 'px' && value < 0) {
    throw new Error(`kit.${path} (px) phải >= 0, nhận ${value}`);
  }
}

function checkShape(path: string, shape: Shape, value: unknown): void {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    throw new Error(`kit${path ? '.' + path : ''} phải là object`);
  }
  const record = value as Record<string, unknown>;
  for (const [key, sub] of Object.entries(shape)) {
    const child = path ? `${path}.${key}` : key;
    if (!(key in record)) throw new Error(`kit thiếu trường ${child}`);
    if (typeof sub === 'string') checkLeaf(child, sub, record[key]);
    else checkShape(child, sub, record[key]);
  }
  const extra = Object.keys(record).filter((k) => !(k in shape));
  if (extra.length) throw new Error(`kit${path ? '.' + path : ''} có trường lạ: ${extra.join(', ')}`);
}

/** The kit if it has every field with a value in range; otherwise an error naming the field. */
export function parseKit(value: unknown): KitTokens {
  if (value === undefined || value === null) throw new Error('Thiếu kit: lượt vẽ không nhận được input prop `kit`');
  checkShape('', KIT_SHAPE, value);
  return value as KitTokens;
}

/**
 * Tokens of the kit passed as the `kit` input prop. A missing or invalid kit is
 * an error: nothing is drawn without the drawing tokens of the project's
 * reference style.
 */
export function currentKit(): KitTokens {
  const raw = (getInputProps() as {kit?: unknown}).kit;
  if (typeof raw === 'object' && raw !== null) {
    const known = checked.get(raw);
    if (known) return known;
  }
  const kit = parseKit(raw);
  checked.set(raw as object, kit);
  return kit;
}

/** Kits already validated, so components that ask for the kit on every render do not re-check it. */
const checked = new WeakMap<object, KitTokens>();
