import { useEffect, useState } from "react";
import { editFileUrl, type EditClip, type EditManifestState, type EditTransition, type EditTransitionType } from "../../api/client";
import type { EditManifestControls } from "../../hooks/useEditManifest";
import { seconds } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Dialog, Dropdown, TextInput } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { TRANSITION_TYPES, buildRunning, stripClipFlex } from "./editModel";
import styles from "./editManifest.module.css";

const OPTIONS = TRANSITION_TYPES.map((t) => ({ value: t, label: t }));

const transitionText = (t: EditTransition) => (t.type === "cut" ? "cut" : `${t.type} ${seconds(t.duration_seconds)}`);

/**
 * The transition out of one clip: type and length, saved together. A cut has no length; a fade or a
 * dissolve cannot be saved until one is typed.
 */
function TransitionEditor({
  edit,
  clip,
  disabled,
}: {
  edit: EditManifestControls;
  clip: EditClip;
  disabled: boolean;
}) {
  const saved = clip.transition_out;
  const savedLength = saved && saved.duration_seconds > 0 ? String(saved.duration_seconds) : "";
  const [type, setType] = useState<EditTransitionType>(saved?.type ?? "cut");
  const [length, setLength] = useState(savedLength);
  useEffect(() => {
    setType(saved?.type ?? "cut");
    setLength(savedLength);
  }, [saved?.type, savedLength, clip.revision]);

  const value = type === "cut" ? 0 : Number(length.replace(",", "."));
  const valid = type === "cut" || value > 0;
  const changed = type !== saved?.type || value !== saved.duration_seconds;
  const key = `transition:${clip.shot_id}`;
  const busy = edit.isPending(key);
  const error = edit.errorFor(key);
  const spec = clip.motion_spec_transition;
  const differs = !!spec && !!saved && (spec.type !== saved.type || spec.duration_seconds !== saved.duration_seconds);

  return (
    <>
      <div className={motionStyles.row}>
        <Dropdown
          className={styles.type}
          value={type}
          options={OPTIONS}
          onChange={(v) => setType(v as EditTransitionType)}
          disabled={disabled || busy}
          aria-label={`Chuyển cảnh ra của ${clip.shot_id}`}
          data-testid={`ed-type-${clip.shot_id}`}
        />
        {type !== "cut" && (
          <TextInput
            className={styles.seconds}
            type="number"
            min="0"
            step="0.1"
            value={length}
            onChange={(e) => setLength(e.target.value)}
            disabled={disabled || busy}
            aria-label={`Thời lượng chuyển cảnh của ${clip.shot_id} (giây)`}
            data-testid={`ed-seconds-${clip.shot_id}`}
          />
        )}
        {changed && !disabled && (
          <Button
            variant="primary"
            disabled={busy || !valid}
            onClick={() => void edit.setTransition(clip.shot_id, type, value)}
            data-testid={`ed-save-${clip.shot_id}`}
          >
            Lưu
          </Button>
        )}
        {differs && !disabled && (
          <Button
            variant="ghost"
            disabled={busy}
            onClick={() => void edit.resetTransition(clip.shot_id)}
            title={`motion-spec: ${transitionText(spec)}`}
            data-testid={`ed-reset-${clip.shot_id}`}
          >
            Đặt lại theo motion-spec
          </Button>
        )}
      </div>
      {error && (
        <p className={researchStyles.error} role="alert" data-testid={`ed-transition-error-${clip.shot_id}`}>
          {error}
        </p>
      )}
    </>
  );
}

/** Block 3 of step 18: the clips in motion-spec order and their transitions; the order cannot change. */
export function EditTimelineBlock({
  edit,
  state,
  readOnly,
  note,
  onNote,
}: {
  edit: EditManifestControls;
  state: EditManifestState;
  readOnly: boolean;
  /** The note the next build carries. */
  note: string;
  onNote: (note: string) => void;
}) {
  const [viewing, setViewing] = useState<EditClip | null>(null);
  const [rebuilding, setRebuilding] = useState(false);
  const [keep, setKeep] = useState(true);
  const disabled = readOnly || state.status !== "draft" || buildRunning(state);
  const motionVersion = state.inputs.find((i) => i.input === "motion_spec")?.version ?? 0;

  return (
    <>
      <div className={styles.stripScroll}>
        <div className={styles.strip} data-testid="ed-strip">
          {state.clips.map((c) => (
            <div
              key={c.shot_id}
              className={`${styles.stripClip} ${c.approved ? "" : styles.stripIssue}`}
              style={{ flex: stripClipFlex(c.duration_seconds) }}
              title={`${c.shot_id} · ${seconds(c.duration_seconds)}${c.transition_out ? ` → ${transitionText(c.transition_out)}` : ""}`}
            >
              <span>{c.shot_id}</span>
              {c.transition_out && <span className={styles.stripTransition}>→ {c.transition_out.type}</span>}
            </div>
          ))}
        </div>
      </div>
      <p className={researchStyles.hint}>
        fade và dissolve hoà hình căn giữa ranh giới hai shot (mỗi bên giữ khung một nửa thời lượng); cut đổi hình
        ngay. Tổng thời lượng không đổi.
      </p>
      <div className={styles.scroll}>
        <table className={motionStyles.table}>
          <thead>
            <tr>
              <th>#</th>
              <th>Shot</th>
              <th>Render dùng</th>
              <th>Bắt đầu</th>
              <th>Kết thúc</th>
              <th>Vào</th>
              <th>Ra</th>
            </tr>
          </thead>
          <tbody>
            {state.clips.map((c, i) => (
              <tr key={c.shot_id} id={`ed-clip-${c.shot_id}`} data-testid={`ed-clip-${c.shot_id}`}>
                <td>{c.position}</td>
                <td>
                  <span className={storyboardStyles.mono}>{c.shot_id}</span>
                  {!c.approved && <span className={chip("bad")}>chưa duyệt</span>}
                  {c.built === "changed" && <span className={chip("wait")}>đổi sau khi dựng</span>}
                </td>
                <td>
                  <span className={storyboardStyles.mono}>{c.render_path}</span>
                  {c.video_url && (
                    <Button variant="view" onClick={() => setViewing(c)} data-testid={`ed-view-${c.shot_id}`}>
                      Xem
                    </Button>
                  )}
                </td>
                <td>{seconds(c.record_in_seconds)}</td>
                <td>{seconds(c.record_out_seconds)}</td>
                <td>{state.clips[i - 1]?.transition_out?.type ?? "—"}</td>
                <td>
                  {i < state.clips.length - 1 ? <TransitionEditor edit={edit} clip={c} disabled={disabled} /> : "—"}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className={motionStyles.row}>
        <label htmlFor="ed-note">Ghi chú dựng</label>
        <TextInput
          id="ed-note"
          className={motionStyles.grow}
          value={note}
          onChange={(e) => onNote(e.target.value)}
          placeholder="Ghi chú cho bản dựng này"
          disabled={disabled}
          data-testid="ed-note"
        />
      </div>
      <div className={motionStyles.bar}>
        <span className={researchStyles.hint}>
          Chuyển cảnh mặc định lấy từ motion-spec v{motionVersion}; chỗ sửa tay được giữ khi dựng lại timeline trừ khi
          bạn bỏ chọn trong hộp xác nhận.
        </span>
        <span className={motionStyles.grow} />
        <Button
          variant="ghost"
          disabled={disabled}
          onClick={() => {
            setKeep(true);
            setRebuilding(true);
          }}
          data-testid="ed-rebuild"
        >
          Dựng lại timeline từ shot đã duyệt
        </Button>
      </div>
      <FormDialog
        open={rebuilding}
        onClose={() => setRebuilding(false)}
        title="Dựng lại timeline từ shot đã duyệt?"
        confirmLabel="Dựng lại timeline"
        confirmVariant="impact"
        onConfirm={() => edit.refresh(keep)}
        testId="ed-rebuild-dialog"
      >
        <p>Timeline được dựng lại từ shot-review mới nhất đã chốt và chuỗi nó ghim.</p>
        <label className={motionStyles.row}>
          <input type="checkbox" checked={keep} onChange={(e) => setKeep(e.target.checked)} />
          Giữ chuyển cảnh bạn đã sửa tay
        </label>
        <ul className={storyboardStyles.noticeList}>
          <li>Bỏ chọn ô trên thì chuyển cảnh sửa tay bị thay bằng của motion-spec.</li>
          <li>Lượt duyệt picture lock bị bỏ; phần timeline đổi thì phải dựng lại.</li>
        </ul>
      </FormDialog>
      <Dialog
        open={viewing !== null}
        onClose={() => setViewing(null)}
        title={`Xem ${viewing?.shot_id ?? ""}`}
        size="lg"
        testId="ed-shot-dialog"
        footer={
          <Button variant="ghost" onClick={() => setViewing(null)}>
            Đóng
          </Button>
        }
      >
        {/* A shot is rendered without any sound, so there is nothing to caption. */}
        {/* eslint-disable-next-line jsx-a11y/media-has-caption */}
        {viewing && <video className={styles.video} controls autoPlay src={editFileUrl(viewing.video_url)} />}
      </Dialog>
    </>
  );
}
