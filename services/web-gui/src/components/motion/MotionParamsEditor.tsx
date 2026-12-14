import { useState } from "react";
import type { MotionAction } from "../../api/client";
import researchStyles from "../research/research.module.css";
import { POSITION_LABELS } from "../storyboard/storyboardModel";
import { Select, TextInput } from "../ui";
import { byBounds, missingParams, paramSpec, usesBy, type ParamField } from "./motionParams";
import styles from "./motion.module.css";

type Params = Record<string, unknown>;

/** The params with `key` set, or without it when `value` is undefined. */
function withKey(params: Params, key: string, value: unknown): Params {
  const next = { ...params };
  if (value === undefined) delete next[key];
  else next[key] = value;
  return next;
}

/** A number box that keeps what is typed and reports a number, or none while the box is empty. */
function NumberBox({
  label,
  value,
  min,
  max,
  disabled,
  testId,
  onChange,
}: {
  label: string;
  value: unknown;
  min: number;
  max: number;
  disabled: boolean;
  testId: string;
  onChange: (n: number | undefined) => void;
}) {
  const [text, setText] = useState(typeof value === "number" ? String(value) : "");
  return (
    <label className={styles.paramField}>
      <span className={researchStyles.hint}>
        {label} [{min}; {max}]
      </span>
      <TextInput
        className={styles.num}
        type="number"
        step="any"
        min={min}
        max={max}
        value={text}
        disabled={disabled}
        onChange={(e) => {
          setText(e.target.value);
          const raw = e.target.value.trim().replace(",", ".");
          const n = Number(raw);
          onChange(raw === "" || !Number.isFinite(n) ? undefined : n);
        }}
        data-testid={testId}
      />
    </label>
  );
}

/**
 * The parameters of one action as the fields of its type and column (whole asset or a part), with the
 * ranges of step 16's parameter table. An empty value means the action has no parameters yet; the
 * server checks the final shape when the shot is saved.
 */
export function MotionParamsEditor({
  action,
  disabled = false,
  onChange,
  testId,
}: {
  action: Pick<MotionAction, "type" | "part" | "params">;
  disabled?: boolean;
  onChange: (params: Params) => void;
  testId: string;
}) {
  const params = action.params ?? {};
  const spec = paramSpec(action.type, action.part);
  const whole = action.part === "";
  const byMode = action.type === "translate" && (!whole || usesBy(params));
  const by = (params.by ?? {}) as Record<string, unknown>;
  const bounds = byBounds(action.part);
  const missing = missingParams(action);

  function setBy(axis: "dx" | "dy", n: number | undefined) {
    const next = { ...by };
    if (n === undefined) delete next[axis];
    else next[axis] = n;
    onChange(withKey(params, "by", Object.keys(next).length ? next : undefined));
  }

  function field(f: ParamField) {
    const id = `${testId}-${f.key}`;
    if (f.kind === "number") {
      return (
        <NumberBox
          key={f.key}
          label={f.key}
          value={params[f.key]}
          min={f.min}
          max={f.max}
          disabled={disabled}
          testId={id}
          onChange={(n) => onChange(withKey(params, f.key, n))}
        />
      );
    }
    const options = f.kind === "bool" ? ["true", "false"] : f.options;
    const current =
      f.kind === "bool"
        ? typeof params[f.key] === "boolean"
          ? String(params[f.key])
          : ""
        : String(params[f.key] ?? "");
    return (
      <label key={f.key} className={styles.paramField}>
        <span className={researchStyles.hint}>{f.key}</span>
        <Select
          value={current}
          disabled={disabled}
          onChange={(e) => {
            const v = e.target.value;
            onChange(
              withKey(params, f.key, v === "" ? undefined : f.kind === "bool" ? v === "true" : v),
            );
          }}
          data-testid={id}
        >
          <option value="">—</option>
          {options.map((o) => (
            <option key={o} value={o}>
              {POSITION_LABELS[o] ? `${o} · ${POSITION_LABELS[o]}` : o}
            </option>
          ))}
        </Select>
      </label>
    );
  }

  if (spec.unsupported) {
    return <span className={researchStyles.hint}>{spec.unsupported}</span>;
  }

  return (
    <div className={styles.paramGrid} data-testid={testId}>
      {action.type === "translate" && whole && (
        <div className={styles.paramField}>
          <span className={researchStyles.hint}>Đích</span>
          <Select
            aria-label="Đích"
            value={byMode ? "by" : "to_position"}
            disabled={disabled}
            onChange={(e) => {
              const next = { ...params };
              delete next.to_position;
              delete next.by;
              onChange(e.target.value === "by" ? { ...next, by: {} } : next);
            }}
            data-testid={`${testId}-mode`}
          >
            <option value="to_position">đến một ô</option>
            <option value="by">dịch dx, dy</option>
          </Select>
        </div>
      )}
      {action.type === "translate" && byMode && (
        <>
          <NumberBox
            label="dx"
            value={by.dx}
            min={-bounds.dx}
            max={bounds.dx}
            disabled={disabled}
            testId={`${testId}-dx`}
            onChange={(n) => setBy("dx", n)}
          />
          <NumberBox
            label="dy"
            value={by.dy}
            min={-bounds.dy}
            max={bounds.dy}
            disabled={disabled}
            testId={`${testId}-dy`}
            onChange={(n) => setBy("dy", n)}
          />
        </>
      )}
      {spec.fields
        .filter((f) => !(action.type === "translate" && f.key === "to_position" && byMode))
        .map(field)}
      {missing.length > 0 && (
        <span className={styles.paramMissing} data-testid={`${testId}-missing`}>
          còn thiếu: {missing.join(", ")}
        </span>
      )}
    </div>
  );
}
