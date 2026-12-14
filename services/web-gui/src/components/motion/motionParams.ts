import type { MotionAction, MotionActionType } from "../../api/client";
import { SHOT_POSITIONS } from "../../api/client";

/** The size of the stage the shot builder draws on; the `by` of a whole-asset translate is bounded by it. */
export const STAGE_WIDTH = 1280;
export const STAGE_HEIGHT = 720;

/** The translate targets just outside each edge of the stage. */
export const OFF_STAGE_POSITIONS = ["off_left", "off_right", "off_top", "off_bottom"] as const;

const ORIGINS = ["center", "top", "bottom"] as const;
const DEFORM_MODES = ["squash_stretch", "skew_x", "skew_y"] as const;
const STATE_TRANSITIONS = ["cut", "crossfade"] as const;

/** One parameter the Creator fills: a number in a range, a word from a list, or true/false. */
export type ParamField =
  | { kind: "number"; key: string; label: string; min: number; max: number; required: boolean }
  | { kind: "word"; key: string; label: string; options: readonly string[]; required: boolean }
  | { kind: "bool"; key: string; label: string; required: boolean };

/** The parameters of one action type and column; the ranges are step 16's parameter table. */
export interface ParamSpec {
  fields: ParamField[];
  /** A whole-asset translate takes either `to_position` or `by {dx, dy}`, never both. */
  translateChoice?: boolean;
  /** Why this type and column take no parameters; "" when they do. */
  unsupported?: string;
}

const num = (
  key: string,
  label: string,
  min: number,
  max: number,
  required = true,
): ParamField => ({
  kind: "number",
  key,
  label,
  min,
  max,
  required,
});
const word = (
  key: string,
  label: string,
  options: readonly string[],
  required = true,
): ParamField => ({ kind: "word", key, label, options, required });

const origin = word("origin", "origin", ORIGINS, false);

/** Which parameters an action of this type takes, for the whole asset (part "") or for one of its parts. */
export function paramSpec(type: MotionActionType, part: string): ParamSpec {
  const whole = part === "";
  switch (type) {
    case "translate":
      return whole
        ? {
            translateChoice: true,
            fields: [
              word("to_position", "to_position", [...SHOT_POSITIONS, ...OFF_STAGE_POSITIONS]),
              num("arc", "arc", -0.5, 0.5, false),
            ],
          }
        : { fields: [] };
    case "scale":
      return {
        fields: whole
          ? [num("to_scale", "to_scale", 0.05, 8), origin]
          : [num("to_scale", "to_scale", 0.1, 4)],
      };
    case "rotate":
      return { fields: [num("to_degrees", "to_degrees", -720, 720), ...(whole ? [origin] : [])] };
    case "fade_in":
      return {
        fields: [num("from_opacity", "from_opacity", 0, 1), num("to_opacity", "to_opacity", 0, 1)],
      };
    case "fade_out":
      return { fields: [num("to_opacity", "to_opacity", 0, 1)] };
    case "deform":
      return {
        fields: [
          word("mode", "mode", DEFORM_MODES),
          num("amount", "amount", -0.5, 0.5),
          { kind: "bool", key: "hold", label: "hold", required: true },
          ...(whole ? [origin] : []),
        ],
      };
    case "state_change":
      return whole
        ? { fields: [word("transition", "transition", STATE_TRANSITIONS)] }
        : { fields: [], unsupported: "Đổi trạng thái không áp dụng cho một bộ phận" };
  }
}

/** The `by {dx, dy}` bounds of a translate: the stage for a whole asset, a share of the long side for a part. */
export function byBounds(part: string): { dx: number; dy: number } {
  return part === "" ? { dx: STAGE_WIDTH, dy: STAGE_HEIGHT } : { dx: 1, dy: 1 };
}

/** Whether the action has no parameters yet. */
export function paramsEmpty(a: Pick<MotionAction, "params">): boolean {
  return Object.keys(a.params ?? {}).length === 0;
}

/** Whether a translate's params use `by` rather than `to_position`. */
export function usesBy(params: Record<string, unknown>): boolean {
  return "by" in params;
}

/** The required parameters still missing, as the keys the Creator must fill; [] when none or when the params are empty. */
export function missingParams(a: Pick<MotionAction, "type" | "part" | "params">): string[] {
  const params = a.params ?? {};
  if (Object.keys(params).length === 0) return [];
  if (a.type === "translate") {
    const by = params.by as Record<string, unknown> | undefined;
    const missing = ["dx", "dy"].filter((k) => typeof by?.[k] !== "number").map((k) => `by.${k}`);
    if (a.part !== "" || usesBy(params)) return missing;
    return [...(params.to_position ? [] : ["to_position"])];
  }
  return paramSpec(a.type, a.part)
    .fields.filter((f) => f.required && !(f.key in params))
    .map((f) => f.key);
}

/** One short line of an action's parameters, "to_position: center_right · arc: 0,2"; "" when none. */
export function paramsText(params: Record<string, unknown> | undefined): string {
  return Object.entries(params ?? {})
    .map(([k, v]) => {
      if (v !== null && typeof v === "object") {
        const inner = Object.entries(v as Record<string, unknown>)
          .map(([ik, iv]) => `${ik} ${String(iv)}`)
          .join(", ");
        return `${k} {${inner}}`;
      }
      return `${k}: ${String(v)}`;
    })
    .join(" · ");
}
