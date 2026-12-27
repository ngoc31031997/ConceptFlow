import { useState } from "react";
import {
  ApiError,
  type AnimationExtraPlacement,
  type AnimationShot,
  type AnimationShotPreview,
  type AnimationTimelineFields,
} from "../../api/client";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Dialog, TextArea, TextInput } from "../ui";
import { attachText, renderErrorDetail } from "../motion/motionModel";
import { FormDialog } from "../visualplan/PlanDialogs";
import { paramSourceText, placementSourceText, seconds } from "./animationModel";
import styles from "./animationProduction.module.css";

/** A small chip naming where a set of parameters came from; renders nothing for an empty text. */
function SourceChip({ text }: { text: string }) {
  if (!text) return null;
  return <span className={researchStyles.chip}>{text}</span>;
}

/** The actions of a shot with the parameters written for each and where they came from. */
function TrackTable({ shot }: { shot: AnimationShot }) {
  if (shot.timeline.tracks.length === 0) {
    return <p className={researchStyles.hint}>Shot tĩnh: không có action nào.</p>;
  }
  return (
    <div className={styles.scroll}>
      <table className={styles.table}>
        <thead>
          <tr>
            <th>Action</th>
            <th>Tài nguyên</th>
            <th>Loại</th>
            <th>Từ</th>
            <th>Đến</th>
            <th>Easing</th>
            <th>Tham số</th>
            <th>Nguồn</th>
          </tr>
        </thead>
        <tbody>
          {shot.timeline.tracks.map((t) => (
            <tr key={t.action_id}>
              <td className={storyboardStyles.mono}>{t.action_id}</td>
              <td className={storyboardStyles.mono}>
                {t.target_asset_id}
                {t.part ? ` / ${t.part}` : ""}
              </td>
              <td>
                {t.type}
                {t.to_state ? ` → ${t.to_state}` : ""}
              </td>
              <td>{seconds(t.start_time_seconds)}</td>
              <td>{seconds(t.end_time_seconds)}</td>
              <td>{t.easing}</td>
              <td className={`${storyboardStyles.mono} ${styles.params}`}>
                {t.params ? JSON.stringify(t.params) : "chưa có"}
              </td>
              <td>
                <SourceChip text={paramSourceText(shot, t.action_id)} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** The extra placements of a shot; `source` names where they came from when it is known. */
function Placements({
  placements,
  source = "",
}: {
  placements: AnimationExtraPlacement[];
  source?: string;
}) {
  if (placements.length === 0) return null;
  return (
    <p className={researchStyles.hint}>
      Đặt thêm{source ? ` (${source})` : ""}:{" "}
      {placements
        .map(
          (p) =>
            `${p.asset_id} ${p.attach_to ? attachText(p.attach_to) : `ở “${p.position}”`}${p.angle ? `, góc ${p.angle}` : ""}${p.state ? `, state ${p.state}` : ""}`,
        )
        .join("; ")}
      .
    </p>
  );
}

/** The read-only timeline of a shot. */
export function TimelineViewDialog({
  shot,
  onClose,
}: {
  shot: AnimationShot | null;
  onClose: () => void;
}) {
  return (
    <Dialog
      open={shot !== null}
      onClose={onClose}
      title={shot ? `Timeline ${shot.shot_id}` : "Timeline"}
      size="xl"
      testId="an-timeline-dialog"
      footer={
        <Button variant="ghost" onClick={onClose} data-testid="an-timeline-close">
          Đóng
        </Button>
      }
    >
      {shot && (
        <>
          <TrackTable shot={shot} />
          <Placements
            placements={shot.timeline.extra_placements}
            source={placementSourceText(shot)}
          />
          {shot.review_note && <p className={researchStyles.hint}>Ghi chú: {shot.review_note}</p>}
          <p className={researchStyles.hint}>
            Action, thời điểm và easing lấy từ motion-spec; AI và bạn chỉ điền tham số.
          </p>
        </>
      )}
    </Dialog>
  );
}

/** What applying a shot's AI run would store: the last frame or the builder's errors, and the parameters. */
export function ShotRunPreview({ preview }: { preview: unknown }) {
  const p = preview as AnimationShotPreview;
  const errors = p.render_errors ?? [];
  const checks = p.checks ?? [];
  const kept = p.creator_kept ?? [];
  const motionKept = p.motion_kept ?? [];
  return (
    <div className={researchStyles.body} data-testid="an-run-preview">
      {p.first_png_base64 && (
        <img
          className={styles.media}
          src={`data:image/png;base64,${p.first_png_base64}`}
          alt={`Khung đầu của ${p.shot_id}`}
          data-testid="an-run-first"
        />
      )}
      {p.still_png_base64 && (
        <img
          className={styles.media}
          src={`data:image/png;base64,${p.still_png_base64}`}
          alt={`Khung cuối của ${p.shot_id}`}
          data-testid="an-run-still"
        />
      )}
      {errors.length > 0 && (
        <div
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`}
          data-testid="an-run-errors"
        >
          <strong>Bộ dựng chưa dựng được cảnh này nên không có ảnh xem trước:</strong>
          <ul className={storyboardStyles.noticeList}>
            {errors.map((e, i) => (
              <li key={`${e.code}-${i}`}>
                <span className={storyboardStyles.mono}>{e.code}</span>
                {e.action_id ? ` · ${e.action_id}` : ""} · {e.text}
                {renderErrorDetail(e)}
              </li>
            ))}
          </ul>
          Vẫn áp dụng được: timeline được lưu, bản render sẽ báo lỗi nếu bộ dựng vẫn từ chối.
        </div>
      )}
      <ul className={storyboardStyles.noticeList}>
        {p.timeline.tracks.map((t) => (
          <li key={t.action_id}>
            <span className={storyboardStyles.mono}>
              {t.action_id} {JSON.stringify(t.params)}
            </span>
          </li>
        ))}
      </ul>
      <Placements placements={p.timeline.extra_placements} />
      {kept.length > 0 && (
        <p className={storyboardStyles.notice}>Giữ trường bạn đã sửa: {kept.join(", ")}.</p>
      )}
      {motionKept.length > 0 && (
        <p className={storyboardStyles.notice}>Giữ từ bước 13: {motionKept.join(", ")}.</p>
      )}
      {checks.map((c, i) => (
        <p key={`${c.code}-${i}`} className={researchStyles.hint}>
          {c.level === "error" ? "Lỗi" : "Cảnh báo"} ·{" "}
          <span className={storyboardStyles.mono}>{c.code}</span> · {c.text}
        </p>
      ))}
    </div>
  );
}

/** A JSON object typed in a box; throws with the field's name when it is something else. */
function parseObject(text: string, name: string): Record<string, unknown> {
  let value: unknown;
  try {
    value = JSON.parse(text);
  } catch {
    throw new ApiError(`${name}: không phải JSON hợp lệ.`);
  }
  if (!value || typeof value !== "object" || Array.isArray(value)) {
    throw new ApiError(`${name}: phải là một object JSON.`);
  }
  return value as Record<string, unknown>;
}

const PLACEMENT_FIELDS = [
  { key: "asset_id", label: "Tài nguyên" },
  { key: "position", label: "Vị trí" },
  { key: "angle", label: "Góc" },
  { key: "state", label: "State" },
] as const;

/**
 * The Creator's edit of one shot: each action's parameters as JSON, the extra placements and the
 * review note. Only the fields that changed are sent: a field sent replaces the stored one whole and
 * becomes the Creator's. The server checks the shape and says what it refuses. Mount it per shot (`key`).
 */
export function TimelineEditDialog({
  shot,
  onClose,
  onSave,
}: {
  shot: AnimationShot;
  onClose: () => void;
  onSave: (shotId: string, fields: AnimationTimelineFields) => Promise<void>;
}) {
  const initialParams = Object.fromEntries(
    shot.timeline.tracks.map((t) => [t.action_id, t.params ? JSON.stringify(t.params) : ""]),
  );
  const [params, setParams] = useState<Record<string, string>>(initialParams);
  const [placements, setPlacements] = useState<AnimationExtraPlacement[]>(
    shot.timeline.extra_placements,
  );
  const [note, setNote] = useState(shot.review_note);

  const paramsChanged = Object.keys(params).some((id) => params[id] !== initialParams[id]);
  const placementsChanged =
    JSON.stringify(placements) !== JSON.stringify(shot.timeline.extra_placements);
  const noteChanged = note !== shot.review_note;

  async function save() {
    const fields: AnimationTimelineFields = {};
    if (paramsChanged) {
      fields.tracks = shot.timeline.tracks
        .filter((t) => params[t.action_id].trim() !== "")
        .map((t) => ({
          action_id: t.action_id,
          params: parseObject(params[t.action_id], t.action_id),
        }));
    }
    if (placementsChanged) fields.extra_placements = placements;
    if (noteChanged) fields.review_note = note;
    await onSave(shot.shot_id, fields);
  }

  return (
    <FormDialog
      open
      onClose={onClose}
      title={`Sửa timeline ${shot.shot_id}`}
      confirmLabel="Lưu"
      confirmVariant={shot.version > 0 ? "impact" : "primary"}
      confirmDisabled={!paramsChanged && !placementsChanged && !noteChanged}
      onConfirm={save}
      size="xl"
      testId="an-edit-dialog"
    >
      {shot.timeline.tracks.map((t) => (
        <label key={t.action_id} className={styles.field}>
          <span>
            <span className={storyboardStyles.mono}>{t.action_id}</span> · {t.type} ·{" "}
            {t.target_asset_id}
            {t.part ? ` / ${t.part}` : ""}
          </span>
          <SourceChip text={paramSourceText(shot, t.action_id)} />
          <TextArea
            value={params[t.action_id]}
            rows={2}
            onChange={(e) => setParams((p) => ({ ...p, [t.action_id]: e.target.value }))}
            placeholder='Tham số dạng JSON, ví dụ {"to_scale":1.3}'
            data-testid={`an-edit-params-${t.action_id}`}
          />
        </label>
      ))}
      {placements.map((p, i) => (
        <div key={i} className={styles.actions}>
          {PLACEMENT_FIELDS.filter((f) => !(f.key === "position" && p.attach_to)).map((f) => (
            <label key={f.key} className={styles.field}>
              {f.label}
              <TextInput
                value={p[f.key] ?? ""}
                onChange={(e) =>
                  setPlacements((all) =>
                    all.map((x, n) => (n === i ? { ...x, [f.key]: e.target.value } : x)),
                  )
                }
                data-testid={`an-edit-placement-${i}-${f.key}`}
              />
            </label>
          ))}
          {p.attach_to && (
            <>
              <span className={researchStyles.hint} data-testid={`an-edit-placement-${i}-attach`}>
                {attachText(p.attach_to)}
              </span>
              <Button
                variant="ghost"
                onClick={() =>
                  setPlacements((all) =>
                    all.map((x, n) => (n === i ? { ...x, attach_to: null, position: "" } : x)),
                  )
                }
                data-testid={`an-edit-placement-${i}-detach`}
              >
                Đặt theo vị trí khung
              </Button>
            </>
          )}
          <Button
            variant="dangerGhost"
            onClick={() => setPlacements((all) => all.filter((_, n) => n !== i))}
            data-testid={`an-edit-placement-${i}-remove`}
          >
            Bỏ vị trí
          </Button>
        </div>
      ))}
      <div className={styles.actions}>
        <Button
          variant="ghost"
          onClick={() =>
            setPlacements((all) => [...all, { asset_id: "", position: "", angle: "", state: "" }])
          }
          data-testid="an-edit-placement-add"
        >
          + Đặt thêm tài nguyên
        </Button>
        <SourceChip text={placementSourceText(shot)} />
      </div>
      <label className={styles.field} htmlFor="an-edit-note">
        Ghi chú cho shot
        <TextArea
          id="an-edit-note"
          value={note}
          rows={2}
          onChange={(e) => setNote(e.target.value)}
          data-testid="an-edit-note"
        />
      </label>
      <p className={storyboardStyles.notice}>
        <strong>Ảnh hưởng:</strong> phần bạn sửa (cả bộ tham số, các vị trí đặt thêm, ghi chú) thành
        của bạn, AI không ghi đè.
        {shot.version > 0 &&
          " Bản render hiện tại thành bản cũ: shot phải render lại trước khi chốt."}
      </p>
    </FormDialog>
  );
}
