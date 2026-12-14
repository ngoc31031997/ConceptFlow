import { useState } from "react";
import {
  cancelAiRun,
  describeAiRequest,
  generateMotionBeat,
  getMotionInputsImpact,
  getMotionSpecDocument,
  motionBeatGeneratePath,
  type MotionBeatView,
  type MotionInputsImpact,
  type MotionShot,
  type MotionState,
} from "../../api/client";
import type { MotionSpecControls } from "../../hooks/useMotionSpec";
import { usePresence } from "../../hooks/usePresence";
import { visualErrorText } from "../../hooks/useVisualConcept";
import glass from "../../styles/glass.module.css";
import { AiRunDialog, AiRunPill, ChannelButton } from "../airun/AiRunDialog";
import { isOpen, useAiRuns } from "../airun/AiRunsContext";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Dropdown, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { useBeatsRunQueue } from "./BeatsRunQueue";
import { MotionShotCard } from "./MotionShotCard";
import { MotionShotFix, MotionRunPreview } from "./MotionShotFix";
import { BEAT_STATE_LABELS, beatsToWrite, canEditShot, runBlocker, sec } from "./motionModel";
import styles from "./motion.module.css";

interface BlockProps {
  motion: MotionSpecControls;
  state: MotionState;
  projectId: string;
  readOnly: boolean;
}

// --- 1. Inputs --------------------------------------------------------------------------

interface InputsBlockProps extends BlockProps {
  /** Opens the step that locks an input. */
  onOpenStep: (step: number) => void;
}

/** The five inputs, the version the draft uses, and "Dùng v{m}" or "Mở bước N" where one is not current. */
export function InputsBlock({ motion, state, readOnly, onOpenStep, projectId }: InputsBlockProps) {
  const [impact, setImpact] = useState<MotionInputsImpact | null>(null);
  const [impactError, setImpactError] = useState<string | null>(null);
  const [asking, setAsking] = useState(false);
  const missing = state.inputs.filter((i) => i.state === "missing");
  const stale = state.inputs.some((i) => i.state === "stale");

  async function askUseNew() {
    setImpact(null);
    setImpactError(null);
    setAsking(true);
    try {
      setImpact(await getMotionInputsImpact(projectId));
    } catch (err) {
      setImpactError(visualErrorText(err));
    }
  }

  return (
    <>
      <div className={styles.inputs}>
        {state.inputs.map((i) => (
          <div
            key={i.input}
            className={`${styles.input} ${i.state === "missing" ? styles.inputMissing : i.state === "stale" ? styles.inputStale : ""}`}
            data-testid={`ms-input-${i.input}`}
          >
            <div className={styles.row}>
              <strong className={storyboardStyles.mono}>{i.file}</strong>
              <span className={styles.grow} />
              {i.state === "missing" ? (
                <span className={`${researchStyles.chip} ${storyboardStyles.tagBad}`}>
                  chưa chốt
                </span>
              ) : i.state === "stale" ? (
                <span className={`${researchStyles.chip} ${researchStyles.chipWait}`}>
                  có v{i.latest_version}
                </span>
              ) : (
                <span className={`${researchStyles.chip} ${researchStyles.chipOk}`}>đã chốt</span>
              )}
            </div>
            <span className={researchStyles.hint}>
              Bước {i.step}
              {i.version > 0 ? ` · v${i.version}` : ""}
            </span>
            {i.state === "missing" && (
              <Button
                variant="view"
                onClick={() => onOpenStep(i.step)}
                data-testid={`ms-input-open-${i.input}`}
              >
                Mở bước {i.step}
              </Button>
            )}
            {i.state === "stale" && state.status === "draft" && (
              <Button
                variant="impact"
                disabled={readOnly}
                onClick={() => void askUseNew()}
                data-testid={`ms-input-use-${i.input}`}
              >
                Dùng v{i.latest_version}
              </Button>
            )}
          </div>
        ))}
      </div>
      {missing.length > 0 && (
        <p
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`}
          data-testid="ms-inputs-missing"
        >
          Chưa chạy được: {state.run_blocker}
        </p>
      )}
      {stale && state.status === "draft" && (
        <p
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`}
          data-testid="ms-inputs-stale"
        >
          Có input đã chốt bản mới sau khi bản nháp dựng. Bấm “Dùng v…” rồi chạy lại các beat bị ảnh
          hưởng; dữ liệu hiện tại được giữ.
        </p>
      )}
      {state.status === "empty" && state.can_run && (
        <div className={researchStyles.actions}>
          <Button
            variant="primary"
            disabled={readOnly}
            onClick={() => setAsking(true)}
            data-testid="ms-create-draft"
          >
            Tạo bản nháp từ input
          </Button>
        </div>
      )}
      <FormDialog
        open={asking}
        onClose={() => setAsking(false)}
        title={state.status === "empty" ? "Tạo bản nháp motion-spec?" : "Dùng bản input mới?"}
        confirmLabel={state.status === "empty" ? "Tạo bản nháp" : "Dùng bản mới"}
        confirmVariant={state.status === "empty" ? "primary" : "impact"}
        confirmDisabled={state.status === "draft" && impact === null}
        onConfirm={motion.refresh}
        hasInput={false}
        size="md"
        testId="ms-use-new-dialog"
      >
        {state.status === "empty" ? (
          <p>
            Máy dựng bản nháp v1 từ các input đã chốt: mỗi shot của storyboard một mục, thời lượng
            đề xuất sẵn cho unit một shot. Chưa gọi AI.
          </p>
        ) : (
          <ImpactList impact={impact} error={impactError} />
        )}
      </FormDialog>
    </>
  );
}

function ImpactList({
  impact,
  error,
}: {
  impact: MotionInputsImpact | null;
  error: string | null;
}) {
  if (error) {
    return (
      <p className={researchStyles.error} role="alert">
        {error}
      </p>
    );
  }
  if (!impact) return <p className={researchStyles.hint}>Đang tính ảnh hưởng…</p>;
  return (
    <div data-testid="ms-impact">
      <ul className={storyboardStyles.noticeList}>
        {impact.changes.map((c) => (
          <li key={c.input}>
            {c.input}: v{c.from} → v{c.to}
          </li>
        ))}
        {impact.shots_added.length > 0 && <li>Shot mới: {impact.shots_added.join(", ")}</li>}
        {impact.shots_removed.length > 0 && <li>Shot bị bỏ: {impact.shots_removed.join(", ")}</li>}
        {impact.units_retimed.map((u) => (
          <li key={u.unit_id}>
            {u.unit_id}: kế hoạch {sec(u.from_planned_s)} → {sec(u.to_planned_s)}, lời đọc tối thiểu{" "}
            {sec(u.from_narration_min_s)} → {sec(u.to_narration_min_s)}
          </li>
        ))}
      </ul>
      <p className={storyboardStyles.notice}>
        {impact.beats.length > 0
          ? `Beat cần chạy lại hoặc xác nhận: ${impact.beats.join(", ")}.`
          : "Không beat nào cần chạy lại."}{" "}
        Chuyển động đã có và trường bạn đã sửa được giữ.
      </p>
    </div>
  );
}

// --- 2. Beats ---------------------------------------------------------------------------

interface BeatsBlockProps extends BlockProps {
  /** Opens the edit dialog of the shot. */
  onEdit: (shotId: string) => void;
  /** The ids of the beats and shots folded to their head. */
  folded: ReadonlySet<string>;
  /** Folds or opens the beat or shot with this id. */
  onToggleFold: (id: string) => void;
}

/** The run bar (model, one button for every beat still to write, the queue's progress) and the beats. */
export function BeatsBlock({
  motion,
  state,
  projectId,
  readOnly,
  onEdit,
  folded,
  onToggleFold,
}: BeatsBlockProps) {
  const ai = useAiRuns();
  const queue = useBeatsRunQueue();
  const [cancelError, setCancelError] = useState<string | null>(null);
  const toWrite = beatsToWrite(state);
  const blocker = runBlocker(state);
  const locked = state.status !== "draft";
  const session = queue?.session ?? null;
  const modelOptions = [
    { value: "", label: `Theo mặc định của bước (${state.default_model || "chưa đặt"})` },
    ...state.models.map((m) => ({
      value: m.id,
      label: m.label || m.id,
      hint: m.local ? "chạy trên máy" : undefined,
    })),
  ];

  /** "Huỷ" of the run bar: stops the beat's run on the server and ends the queue; the beat keeps its data. */
  async function cancelQueue() {
    if (!session) return;
    setCancelError(null);
    const run = ai.runs[motionBeatGeneratePath(projectId, session.beatId)];
    queue?.stop();
    if (!isOpen(run)) return;
    try {
      ai.put(await cancelAiRun("visual", projectId, run.id));
    } catch (err) {
      setCancelError(visualErrorText(err));
    }
  }

  return (
    <>
      <div className={styles.bar} data-testid="ms-run-bar">
        <Dropdown
          aria-label="Model của bước"
          value={state.model}
          options={modelOptions}
          onChange={(m) => void motion.setModel(m)}
          disabled={readOnly || motion.isPending("model") || session !== null}
          data-testid="ms-model"
        />
        <span className={styles.grow} />
        {session ? (
          <>
            <span
              className={`${researchStyles.chip} ${researchStyles.chipRun}`}
              data-testid="ms-queue-progress"
            >
              Đang chạy · {session.index}/{session.total}
            </span>
            <span className={researchStyles.hint}>Beat {session.beatId}</span>
            <Button
              variant="danger"
              onClick={() => void cancelQueue()}
              data-testid="ms-queue-cancel"
            >
              Huỷ
            </Button>
          </>
        ) : (
          <ChannelButton
            channel={ai.defaultChannel}
            label={
              toWrite.length > 0
                ? `Soạn chuyển động · ${toWrite.length} beat`
                : "Mọi beat đã có chuyển động"
            }
            onRun={(c) => queue?.start(c)}
            disabled={readOnly || blocker !== "" || toWrite.length === 0 || queue === null}
            unavailable={
              ai.queue.available
                ? {}
                : { extension: "Chưa có extension AI Bridge trên trình duyệt này" }
            }
            testId="ms-generate"
          />
        )}
      </div>
      {blocker && state.status !== "locked" && (
        <p className={researchStyles.hint} data-testid="ms-run-blocker">
          {blocker}.
        </p>
      )}
      {(motion.errorFor("model") || cancelError) && (
        <p className={researchStyles.error} role="alert">
          {motion.errorFor("model") ?? cancelError}
        </p>
      )}
      {state.beats.map((b) => (
        <BeatCard
          key={b.beat_id}
          beat={b}
          state={state}
          motion={motion}
          projectId={projectId}
          readOnly={readOnly || locked}
          blocker={blocker}
          onEdit={(shot) => onEdit(shot.shot_id)}
          folded={folded}
          onToggleFold={onToggleFold}
        />
      ))}
    </>
  );
}

interface BeatCardProps {
  beat: MotionBeatView;
  state: MotionState;
  motion: MotionSpecControls;
  projectId: string;
  readOnly: boolean;
  blocker: string;
  onEdit: (shot: MotionShot) => void;
  folded: ReadonlySet<string>;
  onToggleFold: (id: string) => void;
}

/**
 * One beat: its state, its units' timing, "Vẫn hợp" when stale, the redo with a note, and its
 * shots, which fold away under the beat's head.
 */
function BeatCard({
  beat,
  state,
  motion,
  projectId,
  readOnly,
  blocker,
  onEdit,
  folded,
  onToggleFold,
}: BeatCardProps) {
  const queue = useBeatsRunQueue();
  const [aiOpen, setAiOpen] = useState(false);
  const queued = queue?.session?.beatId === beat.beat_id ? queue.session : null;
  const runPath = motionBeatGeneratePath(projectId, beat.beat_id);
  const units = (state.timing?.units ?? []).filter((u) => u.beat_id === beat.beat_id);
  const written = beat.state !== "empty";
  const testId = `ms-beat-${beat.beat_id}`;
  const beatFolded = folded.has(beat.beat_id);
  const shots = usePresence(!beatFolded);
  const chipTone =
    beat.state === "applied"
      ? researchStyles.chipOk
      : beat.state === "running"
        ? researchStyles.chipRun
        : researchStyles.chipWait;

  return (
    <section
      className={`${styles.beat} ${beat.state === "running" ? styles.beatRunning : ""}`}
      data-testid={testId}
    >
      <div className={styles.row}>
        <strong className={storyboardStyles.mono}>{beat.beat_id}</strong>
        <span className={researchStyles.hint}>
          {units
            .map((u) => `${u.unit_id} ${sec(u.duration_seconds)} / kế hoạch ${sec(u.planned_s)}`)
            .join(" · ")}
        </span>
        <span className={styles.grow} />
        <span className={`${researchStyles.chip} ${chipTone}`} data-testid={`${testId}-state`}>
          {BEAT_STATE_LABELS[beat.state]}
        </span>
        <AiRunPill runPath={runPath} onOpen={() => setAiOpen(true)} testId={`${testId}-pill`} />
        {beat.state === "stale" && (
          <Button
            variant="primary"
            disabled={readOnly || motion.isPending(`confirm:${beat.beat_id}`)}
            onClick={() => void motion.confirmBeat(beat.beat_id)}
            data-testid={`${testId}-confirm`}
          >
            Vẫn hợp
          </Button>
        )}
        <Button
          variant="run"
          disabled={
            readOnly || blocker !== "" || beat.state === "running" || queue?.session != null
          }
          onClick={() => setAiOpen(true)}
          data-testid={`${testId}-redo`}
        >
          {written ? "Làm lại kèm ghi chú" : "Soạn beat này"}
        </Button>
        <Button
          variant="ghost"
          onClick={() => onToggleFold(beat.beat_id)}
          aria-expanded={!beatFolded}
          data-testid={`${testId}-fold`}
        >
          {beatFolded ? `Mở ${beat.shots.length} shot` : "Thu gọn"}
        </Button>
      </div>
      {motion.errorFor(`confirm:${beat.beat_id}`) && (
        <p className={researchStyles.error} role="alert">
          {motion.errorFor(`confirm:${beat.beat_id}`)}
        </p>
      )}
      {shots.mounted && (
        <div className={`${styles.shots} ${shots.closing ? glass.revealOut : glass.reveal}`}>
          {beat.shots.map((s) => (
            <MotionShotCard
              key={s.shot_id}
              projectId={projectId}
              shot={s}
              checks={s.checks ?? []}
              onEdit={() => onEdit(s)}
              editDisabled={readOnly || beat.state === "running"}
              aiFix={
                <MotionShotFix
                  projectId={projectId}
                  shot={s}
                  disabled={
                    readOnly || blocker !== "" || beat.state === "running" || queue?.session != null
                  }
                  onApplied={motion.reload}
                  testId={`ms-shot-${s.shot_id}-fix`}
                />
              }
              folded={folded.has(s.shot_id)}
              onToggleFold={() => onToggleFold(s.shot_id)}
              testId={`ms-shot-${s.shot_id}`}
            />
          ))}
        </div>
      )}
      <AiRunDialog
        key={queued ? `queue-${queued.seq}` : "own"}
        open={aiOpen || queued !== null}
        onClose={() => {
          setAiOpen(false);
          if (queued) queue?.stop();
        }}
        autoChannel={queued?.channel}
        onSettled={queued ? queue?.settled : undefined}
        title={
          written
            ? `Làm lại chuyển động ${beat.beat_id} kèm ghi chú`
            : `Soạn chuyển động ${beat.beat_id}`
        }
        runPath={runPath}
        describe={(note) =>
          describeAiRequest((external) =>
            generateMotionBeat(projectId, beat.beat_id, note, { external }),
          )
        }
        renderPreview={(p) => <MotionRunPreview preview={p} projectId={projectId} />}
        impact={
          <p className={researchStyles.hint} data-testid={`${testId}-ai-impact`}>
            AI soạn riêng {beat.beat_id} trong một lượt, đọc chuyển động đã lưu của shot cuối beat
            liền trước. Trường bạn đã sửa tay được giữ; bản đang có giữ đến khi bạn áp dụng kết quả
            mới. Các beat khác giữ nguyên. AI viết luôn tham số từng hành động và chỗ đặt thêm; bản
            xem trước có ảnh khung cuối của mỗi shot.
          </p>
        }
        onApplied={motion.reload}
        testId={`${testId}-ai-dialog`}
      />
    </section>
  );
}

// --- 3. Checks --------------------------------------------------------------------------

/**
 * The deterministic checks. A finding on a shot has "Mở <shot>" to light the shot up and
 * "Sửa <shot>" to open its edit dialog straight from the finding.
 */
export function ChecksBlock({
  state,
  readOnly,
  onReveal,
  onEdit,
}: {
  state: MotionState;
  readOnly: boolean;
  onReveal: (shotId: string) => void;
  onEdit: (shotId: string) => void;
}) {
  if (state.status !== "draft") {
    return <p className={researchStyles.hint}>Máy kiểm chạy trên bản nháp.</p>;
  }
  if (state.checks.length === 0) {
    return (
      <p className={researchStyles.hint} data-testid="ms-checks-clear">
        Không có lỗi hay cảnh báo.
      </p>
    );
  }
  return (
    <div className={researchStyles.body} data-testid="ms-checks">
      {state.checks.map((c, i) => (
        <div key={`${c.code}-${c.shot_id}-${i}`} className={styles.checkRow}>
          <span
            className={`${researchStyles.chip} ${c.level === "error" ? storyboardStyles.tagBad : researchStyles.chipWait}`}
          >
            {c.level === "error" ? "Lỗi" : "Cảnh báo"}
          </span>
          <span className={styles.grow}>
            <span className={storyboardStyles.mono}>{c.code}</span> · {c.text}
          </span>
          {c.shot_id && (
            <>
              <Button
                variant="view"
                onClick={() => onReveal(c.shot_id)}
                data-testid={`ms-check-open-${i}`}
              >
                Mở {c.shot_id}
              </Button>
              <Button
                variant="primary"
                onClick={() => onEdit(c.shot_id)}
                disabled={!canEditShot(state, c.shot_id, readOnly)}
                data-testid={`ms-check-edit-${i}`}
              >
                Sửa {c.shot_id}
              </Button>
            </>
          )}
        </div>
      ))}
    </div>
  );
}

// --- 4. Lock ----------------------------------------------------------------------------

/** Saves an object as a JSON file the browser downloads. */
function saveJson(doc: Record<string, unknown>, name: string) {
  const url = URL.createObjectURL(
    new Blob([JSON.stringify(doc, null, 2)], { type: "application/json" }),
  );
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  URL.revokeObjectURL(url);
}

interface LockBlockProps extends BlockProps {
  onNext: () => void;
}

/** Download motion-spec.json, lock the draft, or unlock a locked version to edit it. */
export function LockBlock({ motion, state, projectId, readOnly, onNext }: LockBlockProps) {
  const [locking, setLocking] = useState(false);
  const [unlocking, setUnlocking] = useState(false);
  const [note, setNote] = useState("");
  const [downloadError, setDownloadError] = useState<string | null>(null);
  const next = state.locked_version + 1;
  const isDraft = state.status === "draft";

  async function download() {
    setDownloadError(null);
    try {
      saveJson(await getMotionSpecDocument(projectId, isDraft), "motion-spec.json");
    } catch (err) {
      setDownloadError(visualErrorText(err));
    }
  }

  return (
    <>
      {isDraft && state.blockers.length > 0 && (
        <ul className={storyboardStyles.noticeList} data-testid="ms-blockers">
          {state.blockers.map((b) => (
            <li key={b}>{b}</li>
          ))}
        </ul>
      )}
      <div className={styles.bar}>
        <Button
          variant="ghost"
          disabled={state.status === "empty"}
          onClick={() => void download()}
          data-testid="ms-download"
        >
          Tải motion-spec.json{isDraft ? " (bản nháp)" : ""}
        </Button>
        <span className={styles.grow} />
        {state.locked_version > 0 && (
          <span
            className={`${researchStyles.chip} ${researchStyles.chipOk}`}
            data-testid="ms-locked"
          >
            Đã chốt v{state.locked_version}
            {state.locked_at ? ` · ${new Date(state.locked_at).toLocaleString("vi-VN")}` : ""}
          </span>
        )}
        {state.status === "locked" ? (
          <>
            <Button
              variant="impact"
              disabled={readOnly}
              onClick={() => setUnlocking(true)}
              data-testid="ms-unlock"
            >
              Mở khoá để sửa
            </Button>
            <Button variant="primary" onClick={onNext} data-testid="ms-next">
              Sang bước 14
            </Button>
          </>
        ) : (
          <Button
            variant={state.locked_version > 0 ? "impact" : "primary"}
            disabled={readOnly || !state.can_lock}
            onClick={() => {
              setNote("");
              setLocking(true);
            }}
            data-testid="ms-lock"
          >
            Chốt motion-spec v{next}
          </Button>
        )}
      </div>
      {downloadError && (
        <p className={researchStyles.error} role="alert">
          {downloadError}
        </p>
      )}
      <FormDialog
        open={locking}
        onClose={() => setLocking(false)}
        title={`Chốt motion-spec v${next}?`}
        confirmLabel={`Chốt v${next}`}
        confirmVariant={state.locked_version > 0 ? "impact" : "primary"}
        onConfirm={() => motion.lock(note.trim())}
        testId="ms-lock-dialog"
      >
        <TextArea
          value={note}
          onChange={(e) => setNote(e.target.value)}
          rows={3}
          placeholder="Ghi chú cho bản chốt (không bắt buộc)"
          aria-label="Ghi chú cho bản chốt"
          data-testid="ms-lock-note"
        />
        <ul className={storyboardStyles.noticeList}>
          <li>Tạo bản cố định v{next}; bước 14 dùng bản này.</li>
          {state.warning_count > 0 && (
            <li>{state.warning_count} cảnh báo còn lại được ghi vào review của bản chốt.</li>
          )}
          {state.locked_version > 0 && (
            <li>Bước nào đã dùng v{state.locked_version} sẽ hiện “input đã đổi”.</li>
          )}
        </ul>
      </FormDialog>
      <FormDialog
        open={unlocking}
        onClose={() => setUnlocking(false)}
        title="Mở khoá motion-spec để sửa?"
        confirmLabel="Mở khoá"
        confirmVariant="impact"
        onConfirm={motion.unlock}
        hasInput={false}
        size="sm"
        testId="ms-unlock-dialog"
      >
        <p>
          Tạo bản nháp v{state.locked_version + 1} chép từ bản chốt v{state.locked_version}. Bước 14
          trở đi vẫn dùng v{state.locked_version} cho tới khi bạn chốt lại; lúc đó chúng hiện “input
          đã đổi”.
        </p>
      </FormDialog>
    </>
  );
}
