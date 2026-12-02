import {
  MATERIAL_GROUPS,
  SPECULAR_CHANNELS,
  TEXTURE_CHANNELS,
  type Material,
  type MaterialGroup,
  type MaterialInput,
  type SpecularChannel,
  type TextureChannel,
} from "../../api/client";

/** Limits of docs/contracts/illustration-library-v1.md, mirrored so the form answers before the server does. */
export const MATERIAL_NAME_PATTERN = /^[a-z]{2,24}$/;
export const LABEL_MAX = 60;
export const AI_DESCRIPTION_MAX = 400;
export const SCALE_MAX = 2;
export const GRAIN_MIN = 0.005;
export const GRAIN_MAX = 2;
export const SOFTNESS_MAX = 1;

/** The form's values: numbers stay text while typing so "0." and "" are possible. */
export interface MaterialDraft {
  name: string;
  label: string;
  group: MaterialGroup;
  ai_description: string;
  specular_channel: SpecularChannel;
  specular_scale: string;
  texture_channel: TextureChannel;
  texture_scale: string;
  grain_frequency: string;
  softness: string;
  thin: boolean;
  emissive: boolean;
}

export type MaterialDraftErrors = Partial<Record<keyof MaterialDraft, string>>;

/** A blank draft for "+ Thêm vật liệu". */
export function emptyMaterialDraft(): MaterialDraft {
  return {
    name: "",
    label: "",
    group: MATERIAL_GROUPS[0],
    ai_description: "",
    specular_channel: SPECULAR_CHANNELS[0],
    specular_scale: "0",
    texture_channel: TEXTURE_CHANNELS[0],
    texture_scale: "0",
    grain_frequency: "0.3",
    softness: "0",
    thin: false,
    emissive: false,
  };
}

/** The draft that edits an existing material. */
export function materialToDraft(material: Material): MaterialDraft {
  return {
    name: material.name,
    label: material.label,
    group: material.group,
    ai_description: material.ai_description,
    specular_channel: material.specular_channel,
    specular_scale: String(material.specular_scale),
    texture_channel: material.texture_channel,
    texture_scale: String(material.texture_scale),
    grain_frequency: String(material.grain_frequency),
    softness: String(material.softness),
    thin: material.thin,
    emissive: material.emissive,
  };
}

function numberProblem(text: string, min: number, max: number, what: string): string | undefined {
  if (text.trim() === "" || !Number.isFinite(Number(text))) return `${what} phải là một số.`;
  const value = Number(text);
  if (value < min || value > max) return `${what} nằm trong khoảng ${min} đến ${max}.`;
  return undefined;
}

/** Every field the contract would refuse, keyed by field; empty when the draft can be sent. */
export function materialDraftErrors(draft: MaterialDraft, creating: boolean): MaterialDraftErrors {
  const errors: MaterialDraftErrors = {};
  if (creating && !MATERIAL_NAME_PATTERN.test(draft.name)) {
    errors.name = "Tên gồm 2 đến 24 chữ cái a-z thường, không dấu, không số.";
  }
  const label = draft.label.trim();
  if (!label) errors.label = "Tên hiển thị không được để trống.";
  else if (label.length > LABEL_MAX) errors.label = `Tên hiển thị tối đa ${LABEL_MAX} ký tự.`;
  const description = draft.ai_description.trim();
  if (!description) errors.ai_description = "Mô tả cho AI không được để trống.";
  else if (description.length > AI_DESCRIPTION_MAX) errors.ai_description = `Mô tả cho AI tối đa ${AI_DESCRIPTION_MAX} ký tự.`;
  errors.specular_scale = numberProblem(draft.specular_scale, 0, SCALE_MAX, "Độ bóng");
  errors.texture_scale = numberProblem(draft.texture_scale, 0, SCALE_MAX, "Độ vân");
  errors.grain_frequency = numberProblem(draft.grain_frequency, GRAIN_MIN, GRAIN_MAX, "Tần số vân");
  errors.softness = numberProblem(draft.softness, 0, SOFTNESS_MAX, "Độ nhoè");
  for (const key of Object.keys(errors) as (keyof MaterialDraft)[]) {
    if (errors[key] === undefined) delete errors[key];
  }
  return errors;
}

/**
 * The whole profile for POST/PUT. PUT replaces the profile, so every field is
 * always sent, softness included (a missing softness would reset it to 0).
 */
export function draftToMaterialInput(draft: MaterialDraft): MaterialInput {
  return {
    name: draft.name,
    label: draft.label.trim(),
    group: draft.group,
    ai_description: draft.ai_description.trim(),
    specular_channel: draft.specular_channel,
    specular_scale: Number(draft.specular_scale),
    texture_channel: draft.texture_channel,
    texture_scale: Number(draft.texture_scale),
    grain_frequency: Number(draft.grain_frequency),
    thin: draft.thin,
    emissive: draft.emissive,
    softness: Number(draft.softness),
  };
}
