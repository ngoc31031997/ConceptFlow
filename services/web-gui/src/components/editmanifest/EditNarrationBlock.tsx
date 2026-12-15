import { useState } from "react";
import { editFileUrl, type EditManifestState } from "../../api/client";
import type { EditManifestControls } from "../../hooks/useEditManifest";
import { seconds } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Dialog } from "../ui";
import { buildRunning, NARRATION_PX_PER_SECOND, narrationAxisTicks } from "./editModel";
import styles from "./editManifest.module.css";

/**
 * Block 2 of step 18: the narration, which is the per-line voice of the script. It shows where each
 * line and shot sit on the timeline, reads missing lines and plays the voice-over of the build.
 */
export function EditNarrationBlock({
  edit,
  state,
  projectId,
  readOnly,
}: {
  edit: EditManifestControls;
  state: EditManifestState;
  projectId: string;
  readOnly: boolean;
}) {
  const [playing, setPlaying] = useState(false);
  const narration = state.narration_state;
  const doc = state.document;
  const total = doc?.timeline.total_seconds ?? 0;
  const lines = doc?.narration.lines ?? [];
  const missing = narration.lines_total - narration.lines_ready;
  const voicePath = doc?.narration.voiceover_path ?? "";
  const failed = narration.lines.filter((l) => l.error);
  const error = edit.errorFor("narration");
  const place = (start: number, length: number) => ({
    left: `${(start / total) * 100}%`,
    width: `${(length / total) * 100}%`,
  });

  return (
    <>
      {narration.state === "missing" && (
        <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`} data-testid="ed-voice-missing">
          Lời dẫn còn thiếu {missing}/{narration.lines_total} câu; chưa dựng được picture lock.
          {failed.map((l) => (
            <p key={l.line_id}>
              {l.line_id}: {l.error}
            </p>
          ))}
        </div>
      )}
      {narration.state === "reading" && (
        <p className={storyboardStyles.notice} role="status" data-testid="ed-voice-reading">
          Đang đọc lời dẫn {narration.lines_ready}/{narration.lines_total} câu; màn tự cập nhật.
        </p>
      )}
      <dl className={storyboardStyles.kv}>
        <dt>File</dt>
        <dd className={storyboardStyles.mono}>{voicePath || "có sau khi dựng picture lock"}</dd>
        <dt>Timeline</dt>
        <dd>{seconds(total)}</dd>
        <dt>Giọng</dt>
        <dd>{narration.voice_id || "chưa có"}</dd>
        <dt>Khớp kịch bản</dt>
        <dd>
          script-final v{doc?.narration.script_version ?? 0} · {narration.lines_ready}/{narration.lines_total} câu
        </dd>
      </dl>
      {total > 0 && (
        <div className={styles.voiceScroll} data-testid="ed-voice-timeline">
          <div className={styles.voiceTrack} style={{ width: total * NARRATION_PX_PER_SECOND }}>
            <div className={motionStyles.lane}>
              {lines.map((l) => (
                <div
                  key={l.line_id}
                  className={motionStyles.act}
                  style={place(l.start_seconds, l.duration_seconds)}
                  title={`${l.line_id} · ${seconds(l.start_seconds)}`}
                >
                  {l.line_id}
                </div>
              ))}
            </div>
            <div className={motionStyles.lane}>
              {state.clips.map((c) => (
                <div
                  key={c.shot_id}
                  className={motionStyles.act}
                  style={place(c.record_in_seconds, c.duration_seconds)}
                  title={`${c.shot_id} · ${seconds(c.record_in_seconds)}`}
                >
                  {c.shot_id}
                </div>
              ))}
            </div>
            <div className={styles.voiceAxis}>
              {narrationAxisTicks(total).map((t) => (
                <span key={t} className={styles.voiceTick} style={{ left: `${(t / total) * 100}%` }}>
                  {seconds(t)}
                </span>
              ))}
            </div>
          </div>
        </div>
      )}
      <div className={motionStyles.row}>
        <Button variant="ghost" disabled={!voicePath} onClick={() => setPlaying(true)} data-testid="ed-voice-play">
          ▶ Nghe lời dẫn
        </Button>
        {!voicePath && (
          <span className={styles.hint} data-testid="ed-voice-play-hint">
            File lời dẫn được ghép khi dựng picture lock; nghe được sau khi dựng.
          </span>
        )}
        {narration.state === "missing" && state.status === "draft" && (
          <Button
            variant="run"
            disabled={readOnly || buildRunning(state) || edit.isPending("narration")}
            onClick={() => void edit.readNarration()}
            data-testid="ed-voice-read"
          >
            {edit.isPending("narration") ? "Đang gửi…" : "Đọc câu còn thiếu"}
          </Button>
        )}
      </div>
      {error && (
        <p className={researchStyles.error} role="alert" data-testid="ed-voice-error">
          {error}
        </p>
      )}
      <Dialog
        open={playing}
        onClose={() => setPlaying(false)}
        title="Nghe lời dẫn"
        testId="ed-voice-dialog"
        footer={
          <Button variant="ghost" onClick={() => setPlaying(false)}>
            Đóng
          </Button>
        }
      >
        {/* The audio is the narration of the script itself; no caption file exists at this step. */}
        {/* eslint-disable-next-line jsx-a11y/media-has-caption */}
        <audio className={styles.audio} controls autoPlay src={editFileUrl(`/v1/projects/${projectId}/${voicePath}`)} />
      </Dialog>
    </>
  );
}
