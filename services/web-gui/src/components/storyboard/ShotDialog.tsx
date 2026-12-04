import { useEffect, useState } from "react";
import {
  ASSET_VIEW_LABELS,
  SHOT_CAMERA_VIEWS,
  SHOT_LABEL_STYLES,
  SHOT_POSITIONS,
  type ShotAssetRef,
  type ShotLabel,
  type StoryboardAsset,
  type StoryboardAssetView,
  type StoryboardShot,
  type StoryboardUnit,
} from "../../api/client";
import researchStyles from "../research/research.module.css";
import { Button, FormField, Select, TextArea, TextInput } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { CAMERA_LABELS, LABEL_STYLE_LABELS, POSITION_LABELS, shownState, textLines } from "./storyboardModel";
import styles from "./storyboard.module.css";

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

interface ShotDialogProps {
  open: boolean;
  onClose: () => void;
  unit: StoryboardUnit;
  /** The shot being edited; null adds a new one at the end of the unit. */
  shot: StoryboardShot | null;
  /** Every asset of the video: the subject, the main object and the asset list are picked from them. */
  assets: StoryboardAsset[];
  onSave: (fields: Record<string, unknown>) => Promise<void>;
}

/** The select of an asset (or a free name already on the shot) with an optional empty entry. */
function AssetSelect({
  value,
  assets,
  emptyLabel,
  onChange,
  testId,
}: {
  value: string;
  assets: StoryboardAsset[];
  emptyLabel?: string;
  onChange: (value: string) => void;
  testId: string;
}) {
  const known = value === "" || assets.some((a) => a.asset_id === value);
  return (
    <Select value={value} onChange={(e) => onChange(e.target.value)} data-testid={testId}>
      {emptyLabel !== undefined ? <option value="">{emptyLabel}</option> : <option value="">Chọn</option>}
      {!known && <option value={value}>{value}</option>}
      {assets.map((a) => (
        <option key={a.asset_id} value={a.asset_id}>
          {a.asset_id} · {a.name}
        </option>
      ))}
    </Select>
  );
}

/**
 * The angle of a subject or main object: only the angles the asset is drawn from are offered.
 * A free name (or no object) has no angle, so the select is disabled and shows nothing.
 */
function AngleSelect({
  asset,
  value,
  emptyLabel,
  onChange,
  testId,
  ariaLabel,
}: {
  asset: StoryboardAsset | undefined;
  /** The angle the shot stores; "" means the asset's first view. */
  value: StoryboardAssetView | "";
  emptyLabel: string;
  onChange: (value: StoryboardAssetView) => void;
  testId: string;
  ariaLabel: string;
}) {
  if (asset === undefined) {
    return (
      <Select value="" disabled aria-label={ariaLabel} data-testid={testId}>
        <option value="">{emptyLabel}</option>
      </Select>
    );
  }
  const shown = asset.views.includes(value as StoryboardAssetView) ? value : asset.views[0];
  return (
    <Select
      value={shown}
      onChange={(e) => onChange(e.target.value as StoryboardAssetView)}
      aria-label={ariaLabel}
      data-testid={testId}
    >
      {asset.views.map((v) => (
        <option key={v} value={v}>
          {ASSET_VIEW_LABELS[v]}
        </option>
      ))}
    </Select>
  );
}

/** The select of a closed list (positions or camera views), shown with its Vietnamese name. */
function ClosedSelect({
  value,
  values,
  labels,
  emptyLabel,
  onChange,
  testId,
}: {
  value: string;
  values: readonly string[];
  labels: Record<string, string>;
  emptyLabel: string;
  onChange: (value: string) => void;
  testId: string;
}) {
  return (
    <Select value={value} onChange={(e) => onChange(e.target.value)} data-testid={testId}>
      <option value="">{emptyLabel}</option>
      {values.map((v) => (
        <option key={v} value={v}>
          {labels[v] ?? v} ({v})
        </option>
      ))}
    </Select>
  );
}

/** Why a label cannot be saved, or "" when it can: it needs a text and an object drawn in the frame. */
function labelProblem(label: ShotLabel, drawn: string[]): string {
  if (label.text.trim() === "") return "Nhãn chưa có chữ.";
  if (!drawn.includes(label.target)) return "Vật của nhãn không còn được vẽ trong khung: chọn lại vật.";
  return "";
}

/**
 * Add or edit one shot by hand: purpose, what is where in the frame (positions and
 * camera view from the closed lists), action, the labels drawn on its objects, the assets it uses
 * and the script lines it covers. An edit sends only the fields the Creator
 * changed, so only those become the Creator's and survive the AI writing the unit
 * again. Saving sends the shot back to "Chưa duyệt" and draws its frame again.
 */
export function ShotDialog({ open, onClose, unit, shot, assets, onSave }: ShotDialogProps) {
  const [purpose, setPurpose] = useState("");
  const [subject, setSubject] = useState("");
  const [subjectPosition, setSubjectPosition] = useState("");
  const [mainObject, setMainObject] = useState("");
  const [mainObjectPosition, setMainObjectPosition] = useState("");
  const [subjectAngle, setSubjectAngle] = useState<StoryboardAssetView | "">("");
  const [mainObjectAngle, setMainObjectAngle] = useState<StoryboardAssetView | "">("");
  const [camera, setCamera] = useState("");
  const [action, setAction] = useState("");
  const [labels, setLabels] = useState<ShotLabel[]>([]);
  // The assets the shot uses, each with the state the shot gives it; "" keeps the asset's first state.
  const [refs, setRefs] = useState<ShotAssetRef[]>([]);
  const [scriptRefs, setScriptRefs] = useState<string[]>([]);
  const [notes, setNotes] = useState("");

  useEffect(() => {
    if (!open) return;
    setPurpose(shot?.shot_purpose ?? "");
    setSubject(shot?.composition.subject ?? "");
    setSubjectPosition(shot?.composition.subject_position ?? "");
    setMainObject(shot?.composition.main_object ?? "");
    setMainObjectPosition(shot?.composition.main_object_position ?? "");
    setSubjectAngle(shot?.composition.subject_angle ?? "");
    setMainObjectAngle(shot?.composition.main_object_angle ?? "");
    setCamera(shot?.composition.camera_view ?? "");
    setAction(shot?.action_summary ?? "");
    setLabels((shot?.on_screen_text ?? []).map((l) => ({ ...l })));
    setRefs((shot?.asset_refs ?? []).map((r) => ({ ...r })));
    setScriptRefs(shot?.script_refs ?? []);
    setNotes((shot?.notes ?? []).join("\n"));
    // The form starts from the shot when it opens; a refresh of the screen behind must not reset typed text.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, shot?.shot_id, unit.unit_id]);

  const subjectAsset = assets.find((a) => a.asset_id === subject);
  const mainObjectAsset = mainObject === "" ? undefined : assets.find((a) => a.asset_id === mainObject);
  const composition = {
    subject,
    subject_position: subjectPosition,
    subject_angle: subjectAsset ? subjectAngle : "",
    main_object: mainObject,
    main_object_position: mainObject === "" ? "" : mainObjectPosition,
    main_object_angle: mainObjectAsset ? mainObjectAngle : "",
    camera_view: camera,
  };
  const next: Record<string, unknown> = {
    script_refs: unit.lines.map((l) => l.id).filter((id) => scriptRefs.includes(id)),
    shot_purpose: purpose.trim(),
    composition,
    action_summary: action.trim(),
    on_screen_text: labels.map((l) => ({ text: l.text.trim(), target: l.target, style: l.style })),
    asset_refs: assets.flatMap((a) => refs.filter((r) => r.asset_id === a.asset_id).map((r) => ({ asset_id: r.asset_id, state: r.state }))),
    notes: textLines(notes),
  };
  // Same key order as `composition` above: the change check compares the JSON text.
  const savedComposition = shot && {
    subject: shot.composition.subject,
    subject_position: shot.composition.subject_position,
    subject_angle: shot.composition.subject_angle ?? "",
    main_object: shot.composition.main_object,
    main_object_position: shot.composition.main_object_position,
    main_object_angle: shot.composition.main_object_angle ?? "",
    camera_view: shot.composition.camera_view,
  };
  const prev: Record<string, unknown> = shot
    ? {
        script_refs: shot.script_refs,
        shot_purpose: shot.shot_purpose,
        composition: savedComposition,
        action_summary: shot.action_summary,
        on_screen_text: shot.on_screen_text,
        asset_refs: shot.asset_refs.map((r) => ({ asset_id: r.asset_id, state: r.state })),
        notes: shot.notes,
      }
    : {};
  const changed = Object.keys(next).filter((k) => shot === null || !same(next[k], prev[k]));
  // Objects a label may name: the subject and the main object, as far as the shot uses them.
  const refIds = refs.map((r) => r.asset_id);
  const drawn = [subject, mainObject].filter((id, i, all) => id !== "" && refIds.includes(id) && all.indexOf(id) === i);
  const problems = labels.map((l) => labelProblem(l, drawn));
  /** Picking an asset starts from its first view; a free name or no object has no angle. */
  const pickSubject = (id: string) => {
    setSubject(id);
    setSubjectAngle(assets.find((a) => a.asset_id === id)?.views[0] ?? "");
  };
  const pickMainObject = (id: string) => {
    setMainObject(id);
    setMainObjectAngle(assets.find((a) => a.asset_id === id)?.views[0] ?? "");
  };
  const setLabel = (i: number, patch: Partial<ShotLabel>) =>
    setLabels(labels.map((l, j) => (j === i ? { ...l, ...patch } : l)));
  const complete =
    problems.every((p) => p === "") &&
    purpose.trim() !== "" &&
    action.trim() !== "" &&
    subject !== "" &&
    subjectPosition !== "" &&
    camera !== "" &&
    (mainObject === "" || mainObjectPosition !== "");
  const approved = shot?.status === "approved";
  const toggle = (list: string[], set: (next: string[]) => void, id: string) =>
    set(list.includes(id) ? list.filter((x) => x !== id) : [...list, id]);
  /** Ticking an asset starts it in its first state; unticking drops it from the frame. */
  const toggleAsset = (id: string) =>
    setRefs(refs.some((r) => r.asset_id === id) ? refs.filter((r) => r.asset_id !== id) : [...refs, { asset_id: id, state: "" }]);
  const setRefState = (id: string, state: string) =>
    setRefs(refs.map((r) => (r.asset_id === id ? { ...r, state } : r)));

  async function save() {
    const fields: Record<string, unknown> = {};
    for (const k of changed) fields[k] = next[k];
    if (Object.keys(fields).length > 0) await onSave(fields);
  }

  return (
    <FormDialog
      open={open}
      onClose={onClose}
      title={shot ? `Sửa shot ${shot.shot_id}` : `Thêm shot vào ${unit.unit_id}`}
      confirmLabel={shot ? "Lưu và vẽ lại khung" : "Thêm shot và vẽ khung"}
      confirmVariant={approved ? "impact" : "primary"}
      confirmDisabled={!complete || (shot !== null && changed.length === 0)}
      onConfirm={save}
      size="xl"
      testId="sb-shot-dialog"
    >
      <FormField label="Mục đích">
        <TextInput
          value={purpose}
          onChange={(e) => setPurpose(e.target.value)}
          data-testid="sb-shot-purpose"
        />
      </FormField>
      <div className={researchStyles.grid2}>
        <FormField label="Chủ thể">
          <AssetSelect
            value={subject}
            assets={assets}
            onChange={pickSubject}
            testId="sb-shot-subject"
          />
        </FormField>
        <FormField label="Vị trí chủ thể">
          <ClosedSelect
            value={subjectPosition}
            values={SHOT_POSITIONS}
            labels={POSITION_LABELS}
            emptyLabel="Chọn vị trí"
            onChange={setSubjectPosition}
            testId="sb-shot-subject-position"
          />
        </FormField>
      </div>
      <div className={researchStyles.grid2}>
        <FormField label="Góc nhìn chủ thể">
          <AngleSelect
            asset={subjectAsset}
            value={subjectAngle}
            emptyLabel="(chủ thể không phải tài sản)"
            onChange={setSubjectAngle}
            testId="sb-shot-subject-angle"
            ariaLabel="Góc nhìn chủ thể"
          />
        </FormField>
        <FormField label="Góc nhìn vật chính">
          <AngleSelect
            asset={mainObjectAsset}
            value={mainObjectAngle}
            emptyLabel="(không có vật chính)"
            onChange={setMainObjectAngle}
            testId="sb-shot-main-object-angle"
            ariaLabel="Góc nhìn vật chính"
          />
        </FormField>
      </div>
      <div className={researchStyles.grid2}>
        <FormField label="Vật chính">
          <AssetSelect
            value={mainObject}
            assets={assets}
            emptyLabel="(không có)"
            onChange={pickMainObject}
            testId="sb-shot-main-object"
          />
        </FormField>
        <FormField label="Vị trí vật chính">
          <ClosedSelect
            value={mainObject === "" ? "" : mainObjectPosition}
            values={SHOT_POSITIONS}
            labels={POSITION_LABELS}
            emptyLabel={mainObject === "" ? "(không có vật chính)" : "Chọn vị trí"}
            onChange={setMainObjectPosition}
            testId="sb-shot-main-object-position"
          />
        </FormField>
      </div>
      <FormField label="Góc máy">
        <ClosedSelect
          value={camera}
          values={SHOT_CAMERA_VIEWS}
          labels={CAMERA_LABELS}
          emptyLabel="Chọn góc máy"
          onChange={setCamera}
          testId="sb-shot-camera"
        />
      </FormField>
      <FormField label="Hành động">
        <TextArea
          value={action}
          onChange={(e) => setAction(e.target.value)}
          rows={2}
          data-testid="sb-shot-action"
        />
      </FormField>
      <FormField label="Nhãn chữ gọi tên vật (không phải lời thoại)">
        <div className={styles.labelRows} data-testid="sb-shot-labels">
          {labels.length === 0 && <span className={researchStyles.hint}>Chưa có nhãn.</span>}
          {labels.map((l, i) => (
            <div key={i} className={styles.labelRow}>
              <TextInput
                value={l.text}
                onChange={(e) => setLabel(i, { text: e.target.value })}
                aria-label={`Chữ của nhãn ${i + 1}`}
                data-testid={`sb-shot-label-${i}-text`}
              />
              <Select
                value={l.target}
                onChange={(e) => setLabel(i, { target: e.target.value })}
                aria-label={`Vật của nhãn ${i + 1}`}
                data-testid={`sb-shot-label-${i}-target`}
              >
                {!drawn.includes(l.target) && <option value={l.target}>{l.target || "Chọn vật"}</option>}
                {drawn.map((id) => (
                  <option key={id} value={id}>
                    {assets.find((a) => a.asset_id === id)?.name ?? id} ({id})
                  </option>
                ))}
              </Select>
              <Select
                value={l.style}
                onChange={(e) => setLabel(i, { style: e.target.value as ShotLabel["style"] })}
                aria-label={`Kiểu nhãn ${i + 1}`}
                data-testid={`sb-shot-label-${i}-style`}
              >
                {SHOT_LABEL_STYLES.map((s) => (
                  <option key={s} value={s}>
                    {LABEL_STYLE_LABELS[s]}
                  </option>
                ))}
              </Select>
              <Button
                variant="ghost"
                onClick={() => setLabels(labels.filter((_, j) => j !== i))}
                data-testid={`sb-shot-label-${i}-remove`}
              >
                Xoá
              </Button>
              {problems[i] !== "" && (
                <p className={styles.labelError} role="alert" data-testid={`sb-shot-label-${i}-error`}>
                  {problems[i]}
                </p>
              )}
            </div>
          ))}
          <div>
            <Button
              variant="ghost"
              disabled={drawn.length === 0}
              onClick={() => setLabels([...labels, { text: "", target: drawn[0] ?? "", style: "sign" }])}
              data-testid="sb-shot-label-add"
            >
              Thêm nhãn
            </Button>
            {drawn.length === 0 && (
              <span className={researchStyles.hint}> Chọn chủ thể (hoặc vật chính) và đánh dấu tài sản shot dùng để gắn nhãn.</span>
            )}
          </div>
        </div>
      </FormField>
      <div className={researchStyles.grid2}>
        <FormField label="Tài sản trong khung (mỗi tài sản kèm trạng thái của nó)">
          <div className={styles.checks}>
            {assets.length === 0 && <span className={researchStyles.hint}>Chưa có tài sản.</span>}
            {assets.map((a) => {
              const ref = refs.find((r) => r.asset_id === a.asset_id);
              return (
                <div key={a.asset_id} className={styles.refRow}>
                  <label>
                    <input
                      type="checkbox"
                      checked={ref !== undefined}
                      onChange={() => toggleAsset(a.asset_id)}
                      data-testid={`sb-shot-ref-${a.asset_id}`}
                    />
                    {a.asset_id} · {a.name}
                  </label>
                  {ref !== undefined && a.states.length > 0 && (
                    <Select
                      value={shownState(a, ref.state)}
                      onChange={(e) => setRefState(a.asset_id, e.target.value)}
                      aria-label={`Trạng thái của ${a.name}`}
                      data-testid={`sb-shot-ref-${a.asset_id}-state`}
                    >
                      {a.states.map((st) => (
                        <option key={st.state_id} value={st.state_id}>
                          {st.state_id} · {st.description}
                        </option>
                      ))}
                    </Select>
                  )}
                </div>
              );
            })}
          </div>
          <p className={researchStyles.hint}>
            Cần trạng thái chưa có? Thêm ở tài sản (khối 1); tài sản sẽ được vẽ lại.
          </p>
        </FormField>
        <FormField label="Dòng lời đọc shot phủ">
          <div className={styles.checks}>
            {unit.lines.map((l) => (
              <label key={l.id}>
                <input
                  type="checkbox"
                  checked={scriptRefs.includes(l.id)}
                  onChange={() => toggle(scriptRefs, setScriptRefs, l.id)}
                  data-testid={`sb-shot-line-${l.id}`}
                />
                {l.id} · {l.text}
              </label>
            ))}
          </div>
        </FormField>
      </div>
      <FormField label="Ghi chú (mỗi dòng một mục)">
        <TextArea
          value={notes}
          onChange={(e) => setNotes(e.target.value)}
          rows={2}
          data-testid="sb-shot-notes"
        />
      </FormField>
      <div className={researchStyles.banner} data-testid="sb-shot-impact">
        {shot
          ? approved
            ? `Lưu đưa shot về “Chưa duyệt”, khung vẽ lại và unit ${unit.unit_id} mất trạng thái đã duyệt.`
            : "Lưu đưa shot về “Chưa duyệt” và vẽ lại khung nếu bố cục, chữ hay tài sản đổi."
          : `Shot mới vào cuối ${unit.unit_id} ở trạng thái “Chưa duyệt”; unit mất trạng thái đã duyệt.`}
      </div>
      <p className={researchStyles.hint}>
        Trường bạn sửa được giữ khi AI viết lại các shot của unit.
      </p>
    </FormDialog>
  );
}
