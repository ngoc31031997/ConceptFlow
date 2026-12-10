import { useState } from "react";
import {
  describeAiRequest,
  fixMotionShot,
  motionShotFixPath,
  type AiChannel,
  type MotionBeatPreview,
  type MotionShotView,
} from "../../api/client";
import { AiRunDialog, AiRunPill } from "../airun/AiRunDialog";
import { isOpen, useAiRuns } from "../airun/AiRunsContext";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button } from "../ui";
import { MotionShotCard } from "./MotionShotCard";

/** The shots that have fields, each written as "SH-001 (actions, end_state)". */
function shotFieldList(fields: Record<string, string[] | null> | null | undefined) {
  return Object.entries(fields ?? {})
    .flatMap(([shot, f]) => (f?.length ? [`${shot} (${f.join(", ")})`] : []))
    .join("; ");
}

/** What applying an AI run would store: its shots, their checks and the Creator's fields. */
export function MotionRunPreview({ preview, projectId }: { preview: unknown; projectId: string }) {
  const p = preview as MotionBeatPreview;
  const kept = shotFieldList(p.creator_kept);
  const replaced = shotFieldList(p.creator_replaced);
  const checks = p.checks ?? [];
  return (
    <div className={researchStyles.body} data-testid="ms-run-preview">
      {p.shots.map((s) => (
        <MotionShotCard
          key={s.shot_id}
          projectId={projectId}
          shot={s}
          checks={checks.filter((c) => c.shot_id === s.shot_id)}
          testId={`ms-preview-${s.shot_id}`}
        />
      ))}
      {kept && <p className={storyboardStyles.notice}>Giữ trường bạn đã sửa: {kept}.</p>}
      {replaced && (
        <p className={storyboardStyles.notice} data-testid="ms-run-replaced">
          Áp dụng sẽ thay trường bạn đã sửa tay: {replaced}.
        </p>
      )}
      {checks
        .filter((c) => !c.shot_id)
        .map((c, i) => (
          <p key={`${c.code}-${i}`} className={researchStyles.hint}>
            <span className={storyboardStyles.mono}>{c.code}</span> · {c.text}
          </p>
        ))}
    </div>
  );
}

interface MotionShotFixProps {
  projectId: string;
  shot: MotionShotView;
  disabled: boolean;
  /** The screen loads what an applied fix stored. */
  onApplied: () => void | Promise<void>;
  testId: string;
}

/**
 * "AI sửa" of a shot with failed checks: one click runs the AI on the step's channel with those
 * checks, and the dialog previews the rewritten shot before it is stored. The button shows only
 * while the shot has an error; the pill stays while a run is open.
 */
export function MotionShotFix({
  projectId,
  shot,
  disabled,
  onApplied,
  testId,
}: MotionShotFixProps) {
  const ai = useAiRuns();
  const runPath = motionShotFixPath(projectId, shot.shot_id);
  const [open, setOpen] = useState(false);
  /** The channel a click on "AI sửa" starts on; undefined when the pill only reopens a run. */
  const [autoChannel, setAutoChannel] = useState<AiChannel>();
  /** Counts the openings, so each one mounts a fresh dialog that can start its own run. */
  const [seq, setSeq] = useState(0);
  const errors = (shot.checks ?? []).filter((c) => c.level === "error");

  function show(channel?: AiChannel) {
    setAutoChannel(channel);
    setSeq((n) => n + 1);
    setOpen(true);
  }

  return (
    <>
      <AiRunPill runPath={runPath} onOpen={() => show()} testId={`${testId}-pill`} />
      {errors.length > 0 && !isOpen(ai.runs[runPath]) && (
        <Button
          variant="run"
          disabled={disabled}
          onClick={() => show(ai.defaultChannel)}
          data-testid={testId}
        >
          AI sửa
        </Button>
      )}
      <AiRunDialog
        key={seq}
        open={open}
        onClose={() => setOpen(false)}
        autoChannel={autoChannel}
        title={`AI sửa shot ${shot.shot_id}`}
        runPath={runPath}
        describe={(note) =>
          describeAiRequest((external) =>
            fixMotionShot(projectId, shot.shot_id, note, { external }),
          )
        }
        renderPreview={(p) => <MotionRunPreview preview={p} projectId={projectId} />}
        impact={
          <div className={researchStyles.hint} data-testid={`${testId}-impact`}>
            <p>
              AI sửa riêng {shot.shot_id} theo {errors.length} lỗi máy kiểm, các shot khác giữ
              nguyên. AI được thay cả trường bạn đã sửa tay trong shot này; bản xem trước liệt kê
              các trường đó trước khi bạn áp dụng.
            </p>
            <ul className={storyboardStyles.noticeList}>
              {errors.map((c, i) => (
                <li key={`${c.code}-${i}`}>
                  <span className={storyboardStyles.mono}>{c.code}</span> · {c.text}
                </li>
              ))}
            </ul>
          </div>
        }
        onApplied={onApplied}
        testId={`${testId}-dialog`}
      />
    </>
  );
}
