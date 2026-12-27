import { Fragment, useEffect, useState } from "react";
import {
  MOTION_ACTION_TYPES,
  MOTION_EASINGS,
  MOTION_TRANSITIONS,
  SHOT_POSITIONS,
  type ManifestAsset,
  type MotionAction,
  type MotionExtraPlacement,
  type PlacementSide,
  type MotionShot,
  type MotionShotFields,
  type MotionSyncMark,
  type MotionTransitionType,
} from "../../api/client";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, FormField, Select, TextArea, TextInput } from "../ui";
import { POSITION_LABELS } from "../storyboard/storyboardModel";
import { FormDialog } from "../visualplan/PlanDialogs";
import { MotionParamsEditor } from "./MotionParamsEditor";
import { PLACEMENT_SIDES, SIDE_LABELS, parseStateLines, stateLines } from "./motionModel";
import styles from "./motion.module.css";

/** The shot after the edited one, which its transition must point to; null for the last shot. */
export interface NextShot {
  shot_id: string;
  unit_id: string;
}

interface MotionShotDialogProps {
  shot: MotionShot | null;
  next: NextShot | null;
  /** The assets of the asset manifest, for the action's asset, part and state. */
  assets: ManifestAsset[];
  /** The assets the storyboard puts in this shot; any other asset is an MS-ASSET-REF error. */
  shotAssetIds: string[];
  /** A locked version exists: saving makes a draft that later steps see as changed once locked. */
  hasLocked: boolean;
  onClose: () => void;
  onSave: (shotId: string, fields: MotionShotFields) => Promise<void>;
}

function num(v: string): number {
  const n = Number(v.replace(",", "."));
  return Number.isFinite(n) ? n : 0;
}

/**
 * "Sửa chuyển động SH-xxx": every field of a shot the Creator can edit, saved in one request,
 * since duration, action times and sync points depend on each other. The transition always
 * points to the next shot; its kind and length are the Creator's.
 */
export function MotionShotDialog({
  shot,
  next,
  assets,
  shotAssetIds,
  hasLocked,
  onClose,
  onSave,
}: MotionShotDialogProps) {
  const [duration, setDuration] = useState("0");
  const [isStatic, setIsStatic] = useState(false);
  const [transition, setTransition] = useState<MotionTransitionType>("cut");
  const [transitionSeconds, setTransitionSeconds] = useState("0");
  const [actions, setActions] = useState<MotionAction[]>([]);
  const [placements, setPlacements] = useState<MotionExtraPlacement[]>([]);
  const [sync, setSync] = useState<MotionSyncMark[]>([]);
  const [startText, setStartText] = useState("");
  const [endText, setEndText] = useState("");
  const [risksText, setRisksText] = useState("");

  useEffect(() => {
    if (!shot) return;
    setDuration(String(shot.duration_seconds));
    setIsStatic(shot.is_static);
    setTransition(shot.transition_out?.type ?? "cut");
    setTransitionSeconds(String(shot.transition_out?.duration_seconds ?? 0));
    setActions(shot.actions.map((a) => ({ ...a, params: { ...(a.params ?? {}) } })));
    setPlacements((shot.extra_placements ?? []).map((p) => ({ ...p })));
    setSync(shot.narration_sync.map((m) => ({ ...m })));
    setStartText(stateLines(shot.start_state));
    setEndText(stateLines(shot.end_state));
    setRisksText(shot.technical_risks.join("\n"));
  }, [shot]);

  if (!shot) return null;

  const assetOf = (id: string) => assets.find((a) => a.asset_id === id);
  const inShot = new Set(shotAssetIds);
  const shotAssets = assets.filter((a) => inShot.has(a.asset_id));
  const otherAssets = assets.filter((a) => !inShot.has(a.asset_id));
  const setAction = (i: number, patch: Partial<MotionAction>) =>
    setActions((list) => list.map((a, j) => (j === i ? { ...a, ...patch } : a)));
  const setPlacement = (i: number, patch: Partial<MotionExtraPlacement>) =>
    setPlacements((list) => list.map((p, j) => (j === i ? { ...p, ...patch } : p)));
  const setAttach = (i: number, patch: Partial<NonNullable<MotionExtraPlacement["attach_to"]>>) =>
    setPlacements((list) =>
      list.map((p, j) =>
        j === i && p.attach_to ? { ...p, attach_to: { ...p.attach_to, ...patch } } : p,
      ),
    );
  const setMark = (i: number, patch: Partial<MotionSyncMark>) =>
    setSync((list) => list.map((m, j) => (j === i ? { ...m, ...patch } : m)));

  async function save() {
    if (!shot) return;
    const fields: MotionShotFields = {
      duration_seconds: num(duration),
      is_static: isStatic,
      start_state: parseStateLines(startText),
      end_state: parseStateLines(endText),
      actions: isStatic
        ? []
        : actions.map((a) => ({ ...a, to_state: a.type === "state_change" ? a.to_state : "" })),
      extra_placements: isStatic ? [] : placements,
      narration_sync: sync,
      transition_out: next
        ? {
            type: transition,
            target_shot_id: next.shot_id,
            duration_seconds: transition === "cut" ? 0 : num(transitionSeconds),
            sequence_ref: next.unit_id !== shot.unit_id ? next.unit_id : "",
          }
        : null,
      technical_risks: risksText
        .split("\n")
        .map((r) => r.trim())
        .filter(Boolean),
    };
    await onSave(shot.shot_id, fields);
  }

  return (
    <FormDialog
      open
      onClose={onClose}
      title={`Sửa chuyển động ${shot.shot_id}`}
      confirmLabel="Lưu"
      confirmVariant={hasLocked ? "impact" : "primary"}
      onConfirm={save}
      size="xl"
      testId="ms-shot-dialog"
    >
      <div className={styles.form}>
        <FormField label="Thời lượng (s)">
          <TextInput
            type="number"
            step="0.1"
            min="0"
            value={duration}
            onChange={(e) => setDuration(e.target.value)}
            data-testid="ms-edit-duration"
          />
        </FormField>
        <FormField label="Shot tĩnh">
          <Select
            value={isStatic ? "yes" : "no"}
            onChange={(e) => setIsStatic(e.target.value === "yes")}
            data-testid="ms-edit-static"
          >
            <option value="no">không</option>
            <option value="yes">có</option>
          </Select>
        </FormField>
        {next ? (
          <>
            <FormField label={`Chuyển cảnh sang ${next.shot_id}`}>
              <Select
                value={transition}
                onChange={(e) => setTransition(e.target.value as MotionTransitionType)}
                data-testid="ms-edit-transition"
              >
                {MOTION_TRANSITIONS.map((t) => (
                  <option key={t} value={t}>
                    {t}
                  </option>
                ))}
              </Select>
            </FormField>
            {transition !== "cut" && (
              <FormField label="Chuyển cảnh dài (s)">
                <TextInput
                  type="number"
                  step="0.1"
                  min="0"
                  value={transitionSeconds}
                  onChange={(e) => setTransitionSeconds(e.target.value)}
                  data-testid="ms-edit-transition-seconds"
                />
              </FormField>
            )}
          </>
        ) : (
          <p className={researchStyles.hint}>Shot cuối video: không có chuyển cảnh ra.</p>
        )}
      </div>

      {!isStatic && (
        <>
          <h4>Hành động</h4>
          <div className={storyboardStyles.tableScroll}>
            <table className={styles.table} data-testid="ms-edit-actions">
              <thead>
                <tr>
                  <th>ID</th>
                  <th>Tài nguyên</th>
                  <th>Bộ phận</th>
                  <th>Loại</th>
                  <th>State đích</th>
                  <th>Từ (s)</th>
                  <th>Đến (s)</th>
                  <th>Easing</th>
                  <th>Mô tả</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {actions.map((a, i) => {
                  const asset = assetOf(a.target_asset_id);
                  return (
                    <Fragment key={a.action_id || `new-${i}`}>
                      <tr>
                        <td className={storyboardStyles.mono}>{a.action_id || "mới"}</td>
                        <td>
                          <Select
                            value={a.target_asset_id}
                            onChange={(e) =>
                              setAction(i, {
                                target_asset_id: e.target.value,
                                part: "",
                                to_state: "",
                                params: {},
                              })
                            }
                            aria-label="Tài nguyên"
                          >
                            {!asset && (
                              <option value={a.target_asset_id}>{a.target_asset_id || "—"}</option>
                            )}
                            <optgroup label="Asset của shot">
                              {shotAssets.map((x) => (
                                <option key={x.asset_id} value={x.asset_id}>
                                  {x.asset_id} · {x.name}
                                </option>
                              ))}
                            </optgroup>
                            <optgroup label="Không có trong shot (máy kiểm báo lỗi)">
                              {otherAssets.map((x) => (
                                <option key={x.asset_id} value={x.asset_id}>
                                  {x.asset_id} · {x.name} · không có trong shot
                                </option>
                              ))}
                            </optgroup>
                          </Select>
                        </td>
                        <td>
                          <Select
                            value={a.part}
                            onChange={(e) => setAction(i, { part: e.target.value, params: {} })}
                            aria-label="Bộ phận"
                          >
                            <option value="">cả tài sản</option>
                            {a.part && !asset?.parts.some((p) => p.name === a.part) && (
                              <option value={a.part}>{a.part}</option>
                            )}
                            {asset?.parts.map((p) => (
                              <option key={p.name} value={p.name}>
                                {p.name}
                              </option>
                            ))}
                          </Select>
                        </td>
                        <td>
                          <Select
                            value={a.type}
                            onChange={(e) =>
                              setAction(i, {
                                type: e.target.value as MotionAction["type"],
                                params: {},
                              })
                            }
                            aria-label="Loại"
                          >
                            {MOTION_ACTION_TYPES.map((t) => (
                              <option key={t} value={t}>
                                {t}
                              </option>
                            ))}
                          </Select>
                        </td>
                        <td>
                          {a.type === "state_change" ? (
                            <Select
                              value={a.to_state}
                              onChange={(e) => setAction(i, { to_state: e.target.value })}
                              aria-label="State đích"
                            >
                              <option value="">—</option>
                              {a.to_state &&
                                !asset?.states.some((s) => s.state_id === a.to_state) && (
                                  <option value={a.to_state}>{a.to_state}</option>
                                )}
                              {asset?.states.map((s) => (
                                <option key={s.state_id} value={s.state_id}>
                                  {s.state_id}
                                </option>
                              ))}
                            </Select>
                          ) : (
                            "—"
                          )}
                        </td>
                        <td>
                          <TextInput
                            className={styles.num}
                            type="number"
                            step="0.1"
                            value={String(a.start_time_seconds)}
                            onChange={(e) =>
                              setAction(i, { start_time_seconds: num(e.target.value) })
                            }
                            aria-label="Bắt đầu (s)"
                          />
                        </td>
                        <td>
                          <TextInput
                            className={styles.num}
                            type="number"
                            step="0.1"
                            value={String(a.end_time_seconds)}
                            onChange={(e) =>
                              setAction(i, { end_time_seconds: num(e.target.value) })
                            }
                            aria-label="Kết thúc (s)"
                          />
                        </td>
                        <td>
                          <Select
                            value={a.easing}
                            onChange={(e) =>
                              setAction(i, { easing: e.target.value as MotionAction["easing"] })
                            }
                            aria-label="Easing"
                          >
                            {MOTION_EASINGS.map((t) => (
                              <option key={t} value={t}>
                                {t}
                              </option>
                            ))}
                          </Select>
                        </td>
                        <td>
                          <TextInput
                            value={a.description}
                            onChange={(e) => setAction(i, { description: e.target.value })}
                            aria-label="Mô tả"
                          />
                        </td>
                        <td>
                          <Button
                            variant="dangerGhost"
                            onClick={() => setActions((l) => l.filter((_, j) => j !== i))}
                          >
                            Bỏ
                          </Button>
                        </td>
                      </tr>
                      <tr data-testid={`ms-edit-params-row-${i}`}>
                        <td />
                        <td colSpan={9}>
                          <MotionParamsEditor
                            key={`${a.type}-${a.part}-${a.target_asset_id}`}
                            action={a}
                            onChange={(params) => setAction(i, { params })}
                            testId={`ms-edit-params-${i}`}
                          />
                        </td>
                      </tr>
                    </Fragment>
                  );
                })}
              </tbody>
            </table>
          </div>
          <div>
            <Button
              variant="ghost"
              onClick={() =>
                setActions((l) => [
                  ...l,
                  {
                    target_asset_id: (shotAssets[0] ?? assets[0])?.asset_id ?? "",
                    type: "translate",
                    description: "",
                    start_time_seconds: 0,
                    end_time_seconds: num(duration),
                    easing: "linear",
                    part: "",
                    to_state: "",
                    params: {},
                  },
                ])
              }
              data-testid="ms-edit-add-action"
            >
              + Thêm hành động
            </Button>
          </div>

          <h4>Đặt thêm vào khung</h4>
          <p className={researchStyles.hint}>
            Tài sản mà hành động động tới nhưng khung storyboard không đặt (khung chỉ đặt chủ thể và
            vật chính).
          </p>
          {placements.map((p, i) => {
            const asset = assetOf(p.asset_id);
            return (
              <div key={i} className={styles.row} data-testid={`ms-edit-placement-${i}`}>
                <Select
                  value={p.asset_id}
                  onChange={(e) =>
                    setPlacement(i, { asset_id: e.target.value, angle: "", state: "" })
                  }
                  aria-label="Tài sản đặt thêm"
                >
                  {!asset && <option value={p.asset_id}>{p.asset_id || "—"}</option>}
                  {assets.map((x) => (
                    <option key={x.asset_id} value={x.asset_id}>
                      {x.asset_id} · {x.name}
                    </option>
                  ))}
                </Select>
                <Select
                  value={p.attach_to ? "attach" : "position"}
                  onChange={(e) =>
                    setPlacements((list) =>
                      list.map((x, j) => {
                        if (j !== i) return x;
                        const { position: _drop, ...rest } = x;
                        return e.target.value === "attach"
                          ? {
                              ...rest,
                              attach_to: {
                                asset_id: shotAssets.find((a) => a.asset_id !== x.asset_id)?.asset_id ?? "",
                                part: "",
                                side: "on",
                              },
                            }
                          : { ...rest, attach_to: null, position: "center" };
                      }),
                    )
                  }
                  aria-label="Cách đặt"
                  data-testid={`ms-edit-placement-${i}-mode`}
                >
                  <option value="position">theo vị trí khung</option>
                  <option value="attach">gắn vào tài sản khác</option>
                </Select>
                {p.attach_to ? (
                  <>
                    <Select
                      value={p.attach_to.asset_id}
                      onChange={(e) =>
                        setAttach(i, { asset_id: e.target.value, part: "" })
                      }
                      aria-label="Gắn vào tài sản"
                      data-testid={`ms-edit-placement-${i}-host`}
                    >
                      {!assetOf(p.attach_to.asset_id) && (
                        <option value={p.attach_to.asset_id}>{p.attach_to.asset_id || "—"}</option>
                      )}
                      {assets
                        .filter((x) => x.asset_id !== p.asset_id)
                        .map((x) => (
                          <option key={x.asset_id} value={x.asset_id}>
                            {x.asset_id} · {x.name}
                          </option>
                        ))}
                    </Select>
                    <Select
                      value={p.attach_to.part}
                      onChange={(e) => setAttach(i, { part: e.target.value })}
                      aria-label="Gắn vào bộ phận"
                      data-testid={`ms-edit-placement-${i}-part`}
                    >
                      <option value="">cả tài sản</option>
                      {p.attach_to.part &&
                        !assetOf(p.attach_to.asset_id)?.parts.some((x) => x.name === p.attach_to?.part) && (
                          <option value={p.attach_to.part}>{p.attach_to.part}</option>
                        )}
                      {assetOf(p.attach_to.asset_id)?.parts.map((x) => (
                        <option key={x.name} value={x.name}>
                          {x.name}
                        </option>
                      ))}
                    </Select>
                    <Select
                      value={p.attach_to.side}
                      onChange={(e) => setAttach(i, { side: e.target.value as PlacementSide })}
                      aria-label="Phía"
                      data-testid={`ms-edit-placement-${i}-side`}
                    >
                      {PLACEMENT_SIDES.map((x) => (
                        <option key={x} value={x}>
                          {SIDE_LABELS[x]}
                        </option>
                      ))}
                    </Select>
                  </>
                ) : (
                  <Select
                    value={p.position ?? ""}
                    onChange={(e) => setPlacement(i, { position: e.target.value })}
                    aria-label="Vị trí"
                  >
                    {!SHOT_POSITIONS.some((x) => x === p.position) && (
                      <option value={p.position ?? ""}>{p.position || "—"}</option>
                    )}
                    {SHOT_POSITIONS.map((x) => (
                      <option key={x} value={x}>
                        {x} · {POSITION_LABELS[x]}
                      </option>
                    ))}
                  </Select>
                )}
                <Select
                  value={p.angle}
                  onChange={(e) => setPlacement(i, { angle: e.target.value })}
                  aria-label="Góc"
                >
                  <option value="">góc chính</option>
                  {p.angle && !asset?.views?.includes(p.angle) && (
                    <option value={p.angle}>{p.angle}</option>
                  )}
                  {asset?.views?.map((v) => (
                    <option key={v} value={v}>
                      {v}
                    </option>
                  ))}
                </Select>
                <Select
                  value={p.state}
                  onChange={(e) => setPlacement(i, { state: e.target.value })}
                  aria-label="Trạng thái"
                >
                  <option value="">trạng thái đầu</option>
                  {p.state && !asset?.states.some((x) => x.state_id === p.state) && (
                    <option value={p.state}>{p.state}</option>
                  )}
                  {asset?.states.map((x) => (
                    <option key={x.state_id} value={x.state_id}>
                      {x.state_id}
                    </option>
                  ))}
                </Select>
                <Button
                  variant="dangerGhost"
                  onClick={() => setPlacements((l) => l.filter((_, j) => j !== i))}
                >
                  Bỏ
                </Button>
              </div>
            );
          })}
          <div>
            <Button
              variant="ghost"
              onClick={() =>
                setPlacements((l) => [
                  ...l,
                  {
                    asset_id: (otherAssets[0] ?? assets[0])?.asset_id ?? "",
                    position: "center",
                    angle: "",
                    state: "",
                  },
                ])
              }
              data-testid="ms-edit-add-placement"
            >
              + Thêm chỗ đặt
            </Button>
          </div>
        </>
      )}

      <h4>Đồng bộ lời đọc</h4>
      {sync.map((m, i) => (
        <div key={i} className={styles.row}>
          <Select
            value={m.script_ref}
            onChange={(e) => setMark(i, { script_ref: e.target.value })}
            aria-label="Câu"
          >
            {!shot.script_refs.includes(m.script_ref) && (
              <option value={m.script_ref}>{m.script_ref}</option>
            )}
            {shot.script_refs.map((r) => (
              <option key={r} value={r}>
                {r}
              </option>
            ))}
          </Select>
          <TextInput
            className={styles.num}
            type="number"
            step="0.1"
            value={String(m.sync_point_seconds)}
            onChange={(e) => setMark(i, { sync_point_seconds: num(e.target.value) })}
            aria-label="Mốc (s)"
          />
          <TextInput
            className={styles.grow}
            value={m.purpose}
            onChange={(e) => setMark(i, { purpose: e.target.value })}
            aria-label="Mục đích"
          />
          <Button variant="dangerGhost" onClick={() => setSync((l) => l.filter((_, j) => j !== i))}>
            Bỏ
          </Button>
        </div>
      ))}
      <div>
        <Button
          variant="ghost"
          disabled={shot.script_refs.length === 0}
          onClick={() =>
            setSync((l) => [
              ...l,
              { script_ref: shot.script_refs[0] ?? "", sync_point_seconds: 0, purpose: "" },
            ])
          }
          data-testid="ms-edit-add-sync"
        >
          + Thêm mốc
        </Button>
      </div>

      <div className={styles.form}>
        <FormField label="Trạng thái đầu (mỗi dòng khoá: giá trị)">
          <TextArea
            rows={4}
            value={startText}
            onChange={(e) => setStartText(e.target.value)}
            data-testid="ms-edit-start"
          />
        </FormField>
        <FormField label="Trạng thái cuối (mỗi dòng khoá: giá trị)">
          <TextArea
            rows={4}
            value={endText}
            onChange={(e) => setEndText(e.target.value)}
            data-testid="ms-edit-end"
          />
        </FormField>
        <FormField label="Rủi ro kỹ thuật (mỗi dòng một rủi ro)">
          <TextArea
            rows={4}
            value={risksText}
            onChange={(e) => setRisksText(e.target.value)}
            data-testid="ms-edit-risks"
          />
        </FormField>
      </div>
      <p className={storyboardStyles.notice} data-testid="ms-edit-impact">
        Mọi trường lưu ở đây thành trường của bạn: AI soạn lại beat vẫn giữ chúng.
        {hasLocked
          ? " Bản nháp này khác bản chốt; chốt lại thì animatic (bước 14) hiện “input đã đổi”."
          : ""}
      </p>
    </FormDialog>
  );
}
