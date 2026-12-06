import { useEffect, useState } from "react";
import { storyboardFrameUrl, type MotionCheck, type MotionShot } from "../../api/client";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button } from "../ui";
import { percentOf, sec, stateValue } from "./motionModel";
import styles from "./motion.module.css";

/** The narrowest an action bar is drawn, in percent, so a short action stays readable. */
const MIN_BAR_PERCENT = 6;

/** The storyboard frame of the shot; a frame that cannot be loaded says so in the box. */
function Frame({ projectId, shotId }: { projectId: string; shotId: string }) {
  const [broken, setBroken] = useState(false);
  useEffect(() => setBroken(false), [shotId]);
  if (broken) {
    return (
      <div className={`${storyboardStyles.thumb} ${storyboardStyles.placeholder}`}>
        {shotId} · không tải được khung
      </div>
    );
  }
  return (
    <img
      className={storyboardStyles.thumb}
      src={storyboardFrameUrl(projectId, shotId)}
      alt={`Khung storyboard ${shotId}`}
      onError={() => setBroken(true)}
    />
  );
}

/** The shot's actions as bars over its duration, with the narration sync points as dashed marks. */
export function ShotTimeline({ shot }: { shot: MotionShot }) {
  const d = shot.duration_seconds;
  return (
    <div className={styles.timeline} data-testid={`ms-tl-${shot.shot_id}`}>
      {shot.actions.length === 0 ? (
        <div className={`${styles.lane} ${styles.laneEmpty}`}>
          {shot.is_static ? "Shot tĩnh · không có hành động" : "Chưa có hành động"}
        </div>
      ) : (
        shot.actions.map((a, i) => {
          const over = a.end_time_seconds > d;
          const left = percentOf(shot, a.start_time_seconds);
          const width = Math.max(
            MIN_BAR_PERCENT,
            percentOf(shot, Math.min(a.end_time_seconds, d)) - left,
          );
          return (
            <div key={a.action_id || i} className={styles.lane}>
              <div
                className={`${styles.act} ${over ? styles.actBad : ""}`}
                style={{ left: `${Math.min(left, 100 - width)}%`, width: `${width}%` }}
                title={`${a.action_id ?? ""} ${a.type} · ${a.target_asset_id}${a.part ? ` · ${a.part}` : ""} · ${sec(a.start_time_seconds)}–${sec(a.end_time_seconds)} · ${a.easing}${a.description ? ` · ${a.description}` : ""}`}
              >
                {a.type} · {a.target_asset_id}
                {a.part ? `.${a.part}` : ""}
                {a.to_state ? ` → ${a.to_state}` : ""}
              </div>
            </div>
          );
        })
      )}
      {shot.narration_sync.map((m) => (
        <div
          key={`${m.script_ref}-${m.sync_point_seconds}`}
          className={styles.sync}
          style={{ left: `calc(6px + ${percentOf(shot, m.sync_point_seconds)}% * 0.97)` }}
          title={`${m.script_ref} @ ${sec(m.sync_point_seconds)}${m.purpose ? ` · ${m.purpose}` : ""}`}
        />
      ))}
      <div className={styles.axis}>
        <span>0 s</span>
        <span>{sec(d / 2)}</span>
        <span>{sec(d)}</span>
      </div>
    </div>
  );
}

function StateBox({ label, map }: { label: string; map: MotionShot["start_state"] }) {
  const entries = Object.entries(map ?? {});
  return (
    <div className={styles.stateBox}>
      <span className={researchStyles.hint}>{label}</span>
      {entries.length === 0 ? (
        <div>—</div>
      ) : (
        entries.map(([k, v]) => (
          <div key={k}>
            {k}: <strong>{stateValue(v)}</strong>
          </div>
        ))
      )}
    </div>
  );
}

interface MotionShotCardProps {
  projectId: string;
  shot: MotionShot;
  /** The shot's findings; empty for a shot in a preview. */
  checks?: MotionCheck[];
  /** Opens the edit dialog; absent in a preview. */
  onEdit?: () => void;
  editDisabled?: boolean;
  testId: string;
}

/**
 * One shot of step 13: its frame, duration, static and transition chips, the action timeline with
 * sync marks, start → end state, the sync points and risks. "Sửa" sits next to the shot id, so
 * long risk text never pushes it out of the card; it turns yellow when the shot has errors.
 */
export function MotionShotCard({
  projectId,
  shot,
  checks = [],
  onEdit,
  editDisabled,
  testId,
}: MotionShotCardProps) {
  const errors = checks.filter((c) => c.level === "error").length;
  return (
    <article className={styles.shot} id={`ms-shot-${shot.shot_id}`} data-testid={testId}>
      <div className={styles.side}>
        <Frame projectId={projectId} shotId={shot.shot_id} />
        <div className={styles.row}>
          <strong className={storyboardStyles.mono}>{shot.shot_id}</strong>
          <span className={storyboardStyles.mono}>{shot.unit_id}</span>
          <span className={styles.grow} />
          {onEdit && (
            <Button
              variant={errors > 0 ? "primary" : "ghost"}
              onClick={onEdit}
              disabled={editDisabled}
              data-testid={`${testId}-edit`}
            >
              Sửa
            </Button>
          )}
        </div>
        <div className={styles.row}>
          <span className={researchStyles.chip} data-testid={`${testId}-duration`}>
            {sec(shot.duration_seconds)}
          </span>
          {shot.is_static && (
            <span className={`${researchStyles.chip} ${researchStyles.chipTodo}`}>tĩnh</span>
          )}
          <span className={researchStyles.chip}>
            {shot.transition_out
              ? `→ ${shot.transition_out.type}${shot.transition_out.duration_seconds > 0 ? ` ${sec(shot.transition_out.duration_seconds)}` : ""}`
              : "shot cuối"}
          </span>
        </div>
        {shot.script_refs.length > 0 && (
          <span className={researchStyles.hint}>Lời đọc: {shot.script_refs.join(", ")}</span>
        )}
      </div>
      <div className={styles.main}>
        <ShotTimeline shot={shot} />
        <div className={styles.states}>
          <StateBox label="Đầu" map={shot.start_state} />
          <span>→</span>
          <StateBox label="Cuối" map={shot.end_state} />
        </div>
        <div className={styles.row}>
          {shot.narration_sync.map((m) => (
            <span
              key={`${m.script_ref}-${m.sync_point_seconds}`}
              className={`${researchStyles.chip} ${researchStyles.chipRun}`}
              title={m.purpose}
            >
              {m.script_ref} @ {sec(m.sync_point_seconds)}
            </span>
          ))}
          {shot.technical_risks.map((r) => (
            <span
              key={r}
              className={`${researchStyles.chip} ${researchStyles.chipWait} ${styles.risk}`}
            >
              ⚠ {r}
            </span>
          ))}
          {errors > 0 && (
            <span
              className={`${researchStyles.chip} ${storyboardStyles.tagBad}`}
              data-testid={`${testId}-errors`}
            >
              {errors} lỗi kiểm
            </span>
          )}
        </div>
        {checks.length > 0 && (
          <ul className={storyboardStyles.noticeList} data-testid={`${testId}-checks`}>
            {checks.map((c, i) => (
              <li key={`${c.code}-${i}`}>
                <span className={storyboardStyles.mono}>{c.code}</span> · {c.text}
              </li>
            ))}
          </ul>
        )}
      </div>
    </article>
  );
}
