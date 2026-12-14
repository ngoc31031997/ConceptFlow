import { useState } from "react";
import {
  animationFileSrc,
  cancelAiRun,
  describeAiRequest,
  reviewShotWithAi,
  shotReviewAiPath,
  type AiRun,
  type ShotDecision,
  type ShotReviewIssue,
  type ShotReviewPreview,
  type ShotReviewShot,
  type ShotReviewState,
} from "../../api/client";
import type { ShotReviewControls } from "../../hooks/useShotReview";
import { visualErrorText } from "../../hooks/useVisualConcept";
import { AiRunDialog, AiRunPill, ChannelButton } from "../airun/AiRunDialog";
import { isOpen, useAiRuns } from "../airun/AiRunsContext";
import { seconds } from "../animationproduction/animationModel";
import { useShotRunQueue } from "../animationproduction/ShotRunQueue";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Dialog, Dropdown } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { DECISIONS, ISSUE_SOURCES, SEVERITY_TONE, aiBlocker, blocking, chip, issuesOf, unclosed } from "./shotReviewModel";
import styles from "./shotReview.module.css";

interface ShotsProps {
  review: ShotReviewControls;
  state: ShotReviewState;
  projectId: string;
  readOnly: boolean;
  /** Opens the dialog that adds an issue to the shot. */
  onAddIssue: (shotId: string) => void;
  /** Opens the "fix at step 16" dialog of the shot. */
  onFix: (shotId: string) => void;
}

/**
 * Block 2 of step 17: one card per rendered shot (video, measures, decision) and, below the cards,
 * the one AI button that reviews the chosen shots in a queue, each previewed before it is stored.
 */
export function ShotReviewShotsBlock({ review, state, projectId, readOnly, onAddIssue, onFix }: ShotsProps) {
  const ai = useAiRuns();
  const queue = useShotRunQueue();
  /** Shots whose AI box the Creator flipped away from the default (the unreviewed ones). */
  const [flipped, setFlipped] = useState<ReadonlySet<string>>(new Set());
  const [playing, setPlaying] = useState<string | null>(null);
  const [cancelError, setCancelError] = useState<string | null>(null);
  /** What the last "Duyệt tất cả" did, shown next to the button. */
  const [approvedNote, setApprovedNote] = useState<string | null>(null);
  const [confirmingAll, setConfirmingAll] = useState(false);

  const draft = state.status === "draft";
  const blocker = aiBlocker(state);
  const session = queue.session;
  const wanted = (s: ShotReviewShot) => (s.decision === "pending") !== flipped.has(s.shot_id);
  const selected = state.shots.filter(wanted).map((s) => s.shot_id);
  const playedAt = state.shots.findIndex((s) => s.shot_id === playing);
  const played = playedAt >= 0 ? state.shots[playedAt] : null;

  /** Stops the shot's run on the server and ends the queue; the shots already applied stay. */
  async function cancelQueue() {
    if (!session) return;
    setCancelError(null);
    const run = ai.runs[shotReviewAiPath(projectId, session.shotId)];
    queue.stop();
    if (!isOpen(run)) return;
    try {
      ai.put(await cancelAiRun("visual", projectId, run.id));
    } catch (err) {
      setCancelError(visualErrorText(err));
    }
  }

  const error = review.errorFor("model") ?? cancelError;
  const unseen = state.shots.filter((s) => s.decision === "pending");
  const unseenIds = new Set(unseen.map((s) => s.shot_id));
  /** The critical/major issues that hold unseen shots back; "Duyệt tất cả" closes them once confirmed. */
  const heldIssues = issuesOf(state).filter((i) => blocking(i) && unseenIds.has(i.shot_id));
  const held = unseen.filter((s) => !s.can_approve).length;
  const approvingAll = review.isPending("approve-all");

  /** Closes the confirmed issues, approves every unseen shot and says what it did. */
  async function approveAll(closeIssueIds: string[]) {
    setApprovedNote(null);
    const { closed, approved } = await review.approvePendingShots(closeIssueIds);
    if (closed > 0) setApprovedNote(`Đã đóng ${closed} issue, duyệt ${approved} shot.`);
    else if (approved > 0) setApprovedNote(`Đã duyệt ${approved} shot.`);
  }

  return (
    <>
      {draft && (
        <div className={motionStyles.bar} data-testid="sr-approve-all-bar">
          <Button
            variant="primary"
            className={styles.holdSize}
            disabled={readOnly || unseen.length === 0 || session !== null}
            loading={approvingAll}
            onClick={() => (heldIssues.length > 0 ? setConfirmingAll(true) : void approveAll([]))}
            data-testid="sr-approve-all"
          >
            {approvingAll ? "Đang duyệt…" : `Duyệt tất cả shot chưa xem (${unseen.length})`}
          </Button>
          {held > 0 && (
            <span className={researchStyles.hint} data-testid="sr-approve-all-held">
              {held} shot chưa xem còn issue critical/major chưa đóng: bấm duyệt sẽ hỏi trước khi đóng các issue đó.
            </span>
          )}
          {approvedNote && !approvingAll && (
            <span className={researchStyles.hint} role="status" data-testid="sr-approve-all-done">
              {approvedNote}
            </span>
          )}
          {review.errorFor("approve-all") && (
            <span className={researchStyles.error} role="alert" data-testid="sr-approve-all-error">
              {review.errorFor("approve-all")}
            </span>
          )}
        </div>
      )}
      <ApproveAllDialog
        open={confirmingAll}
        issues={heldIssues}
        unseenCount={unseen.length}
        onClose={() => setConfirmingAll(false)}
        onConfirm={() => approveAll(heldIssues.map((i) => i.issue_id))}
      />
      <div className={styles.cards}>
        {state.shots.map((s) => (
          <ShotCard
            key={s.shot_id}
            shot={s}
            review={review}
            state={state}
            projectId={projectId}
            off={readOnly || !draft}
            aiChecked={wanted(s)}
            onAiToggle={() =>
              setFlipped((f) => {
                const next = new Set(f);
                if (!next.delete(s.shot_id)) next.add(s.shot_id);
                return next;
              })
            }
            onPlay={() => setPlaying(s.shot_id)}
            onAddIssue={() => onAddIssue(s.shot_id)}
            onFix={() => onFix(s.shot_id)}
          />
        ))}
      </div>
      {draft && (
        <div className={motionStyles.bar} data-testid="sr-run-bar">
          <span className={researchStyles.hint}>
            AI chỉ đọc chữ và số đo (motion-spec, timeline, máy đo), không thấy hình: lỗi thẩm mỹ do bạn ghi tay.
          </span>
          <span className={motionStyles.grow} />
          <Dropdown
            aria-label="Model của bước"
            value={state.model}
            options={[
              { value: "", label: `Theo mặc định của bước (${state.default_model || "chưa đặt"})` },
              ...state.models.map((m) => ({
                value: m.id,
                label: m.label || m.id,
                hint: m.local ? "chạy trên máy" : undefined,
              })),
            ]}
            onChange={(m) => void review.setModel(m)}
            disabled={readOnly || review.isPending("model") || session !== null}
            data-testid="sr-model"
          />
          {session ? (
            <>
              <span className={chip("run")} data-testid="sr-queue-progress">
                AI đang chạy · shot {session.index}/{session.total} · {session.shotId}
              </span>
              <Button variant="danger" onClick={() => void cancelQueue()} data-testid="sr-queue-cancel">
                Huỷ hàng đợi
              </Button>
            </>
          ) : (
            <ChannelButton
              channel={ai.defaultChannel}
              label={`Chạy AI · ${selected.length} shot`}
              onRun={(c) => queue.start(selected, c)}
              disabled={readOnly || blocker !== "" || selected.length === 0}
              unavailable={
                ai.queue.available ? {} : { extension: "Chưa có extension AI Bridge trên trình duyệt này" }
              }
              testId="sr-ai"
            />
          )}
        </div>
      )}
      {draft && blocker && (
        <p className={researchStyles.hint} data-testid="sr-ai-blocker">
          {blocker}.
        </p>
      )}
      {error && (
        <p className={researchStyles.error} role="alert" data-testid="sr-run-error">
          {error}
        </p>
      )}
      <Dialog
        open={played !== null}
        onClose={() => setPlaying(null)}
        title={played ? `Xem ${played.shot_id} · render v${played.render_version}` : "Xem shot"}
        size="xl"
        testId="sr-video-dialog"
        footer={
          <>
            <Button
              variant="ghost"
              disabled={playedAt <= 0}
              onClick={() => setPlaying(state.shots[playedAt - 1].shot_id)}
              data-testid="sr-video-prev"
            >
              ‹ Shot trước
            </Button>
            <Button
              variant="ghost"
              disabled={playedAt >= state.shots.length - 1}
              onClick={() => setPlaying(state.shots[playedAt + 1].shot_id)}
              data-testid="sr-video-next"
            >
              Shot sau ›
            </Button>
            <Button variant="ghost" onClick={() => setPlaying(null)} data-testid="sr-video-close">
              Đóng
            </Button>
          </>
        }
      >
        {played && (
          <>
            {/* A shot is rendered without any sound, so there is nothing to caption. */}
            {/* eslint-disable-next-line jsx-a11y/media-has-caption */}
            <video
              key={played.video_url}
              className={styles.video}
              src={animationFileSrc(played.video_url)}
              poster={played.preview_url ? animationFileSrc(played.preview_url) : undefined}
              controls
              data-testid="sr-video"
            />
            <dl className={storyboardStyles.kv}>
              <dt>File</dt>
              <dd className={storyboardStyles.mono}>{played.render_path}</dd>
              <dt>Thời lượng</dt>
              <dd>
                {played.measure ? `đo ${seconds(played.measure.duration_seconds)} · ` : ""}motion-spec{" "}
                {seconds(played.duration_seconds)}
              </dd>
              {played.measure && (
                <>
                  <dt>Định dạng đo được</dt>
                  <dd>
                    {played.measure.width}×{played.measure.height} · {played.measure.fps} fps ·{" "}
                    {played.measure.has_audio ? "có tiếng" : "không tiếng"}
                  </dd>
                </>
              )}
            </dl>
          </>
        )}
      </Dialog>
    </>
  );
}

/**
 * Asks before "Duyệt tất cả shot chưa xem" closes the critical/major issues that hold unseen shots
 * back: names each issue it closes, what gets approved and what stays as it is. A refusal of the
 * server is shown next to the button, under `approve-all`.
 */
function ApproveAllDialog({
  open,
  issues,
  unseenCount,
  onClose,
  onConfirm,
}: {
  open: boolean;
  issues: ShotReviewIssue[];
  unseenCount: number;
  onClose: () => void;
  onConfirm: () => Promise<void>;
}) {
  return (
    <FormDialog
      open={open}
      onClose={onClose}
      title="Đóng issue chặn và duyệt mọi shot chưa xem?"
      confirmLabel={`Đóng ${issues.length} issue và duyệt ${unseenCount} shot`}
      confirmVariant="impact"
      onConfirm={onConfirm}
      hasInput={false}
      size="md"
      testId="sr-approve-all-dialog"
    >
      <p>Các issue critical/major này đang chặn duyệt shot chưa xem; chúng được đóng như bấm “Đã xử lý”:</p>
      <ul className={storyboardStyles.noticeList} data-testid="sr-approve-all-issues">
        {issues.map((i) => (
          <li key={i.issue_id}>
            <strong>{i.issue_id}</strong> · {i.shot_id} · {i.severity} · {ISSUE_SOURCES[i.source]}: {i.issue}
          </li>
        ))}
      </ul>
      <p className={storyboardStyles.notice}>
        <strong>Ảnh hưởng:</strong> {unseenCount} shot chưa xem được duyệt; sau khi chốt, bước 18 dựng từ các shot này.
        Shot đã chọn “Cần sửa” hay “Bị chặn” và issue của chúng, cùng mọi issue minor, giữ nguyên. Bước này không tự
        chốt. Trước khi chốt, issue mở lại được ở mục Issue và quyết định đổi được trên từng shot.
      </p>
    </FormDialog>
  );
}

/** The proposed issues of an AI run, each of which the Creator may leave out before applying. */
function AiIssuesPreview({
  preview,
  dropped,
  onToggle,
}: {
  preview: ShotReviewPreview;
  dropped: ReadonlySet<number>;
  onToggle: (i: number) => void;
}) {
  const issues = preview.issues ?? [];
  if (issues.length === 0) {
    return <p className={researchStyles.hint}>AI không thấy thêm issue nào ở {preview.shot_id}.</p>;
  }
  return (
    <div className={researchStyles.body} data-testid="sr-run-preview">
      <p className={researchStyles.hint}>Chọn issue muốn thêm. Chưa có gì được lưu trước khi bấm “Áp dụng kết quả”.</p>
      {issues.map((p, i) => (
        <label key={i} className={styles.choice}>
          <input type="checkbox" checked={!dropped.has(i)} onChange={() => onToggle(i)} data-testid={`sr-pick-${i}`} />
          <span>
            <strong>
              {preview.shot_id} · {p.severity}
            </strong>
            <br />
            {p.issue}
            <br />
            <span className={researchStyles.hint}>Sửa: {p.action || "chưa có"}</span>
          </span>
        </label>
      ))}
    </div>
  );
}

function ShotCard({
  shot,
  review,
  state,
  projectId,
  off,
  aiChecked,
  onAiToggle,
  onPlay,
  onAddIssue,
  onFix,
}: {
  shot: ShotReviewShot;
  review: ShotReviewControls;
  state: ShotReviewState;
  projectId: string;
  /** Nothing of the draft may be written (read-only or locked). */
  off: boolean;
  aiChecked: boolean;
  onAiToggle: () => void;
  onPlay: () => void;
  onAddIssue: () => void;
  onFix: () => void;
}) {
  const queue = useShotRunQueue();
  const [aiOpen, setAiOpen] = useState(false);
  /** The proposals left out, for the preview they were unticked on. */
  const [choice, setChoice] = useState<{ of: string; dropped: ReadonlySet<number> }>({
    of: "",
    dropped: new Set(),
  });
  const id = shot.shot_id;
  const testId = `sr-shot-${id}`;
  const queued = queue.session?.shotId === id ? queue.session : null;
  const runPath = shotReviewAiPath(projectId, id);
  const open = issuesOf(state).filter((i) => i.shot_id === id && unclosed(i));
  const running = state.review_running.includes(id);
  const decision = DECISIONS[shot.decision];
  const error = review.errorFor(`decide:${id}`) ?? review.errorFor(`measure:${id}`);
  const dropped = (preview: unknown): ReadonlySet<number> =>
    choice.of === JSON.stringify(preview) ? choice.dropped : new Set<number>();

  /** The reply with only the ticked issues, or null when every proposal is kept. */
  function chosenReply(run: AiRun): string | null {
    const out = dropped(run.preview);
    if (out.size === 0) return null;
    const p = run.preview as ShotReviewPreview;
    return JSON.stringify({
      shot_id: p.shot_id,
      issues: (p.issues ?? [])
        .filter((_, i) => !out.has(i))
        .map(({ severity, issue, action }) => ({ severity, issue, action })),
    });
  }

  return (
    <div id={testId} className={`${styles.card} ${running ? styles.cardRunning : ""}`} data-testid={testId}>
      <button
        type="button"
        className={styles.frame}
        onClick={onPlay}
        aria-label={`Xem ${id}`}
        data-testid={`${testId}-play`}
      >
        {shot.preview_url ? <img src={animationFileSrc(shot.preview_url)} alt="" /> : <span>▶ {id}</span>}
      </button>
      <div className={motionStyles.row}>
        <strong className={storyboardStyles.mono}>{id}</strong>
        <span className={researchStyles.hint}>
          {seconds(shot.duration_seconds)} · render v{shot.render_version}
        </span>
        <span className={motionStyles.grow} />
        <span className={chip(decision.tone)} data-testid={`${testId}-decision`}>
          {decision.text}
        </span>
      </div>
      <div className={motionStyles.row}>
        {shot.reviewed_render_version !== null && (
          <span className={chip(shot.reviewed_render_version === shot.render_version ? "todo" : "bad")}>
            review bản v{shot.reviewed_render_version}
          </span>
        )}
        {shot.newer_render_version !== null && (
          <span className={chip("wait")}>có render mới v{shot.newer_render_version}</span>
        )}
        {running && <span className={chip("run")}>AI đang rà shot…</span>}
        {open.map((i) => (
          <span key={i.issue_id} className={chip(SEVERITY_TONE[i.severity])}>
            {i.severity} · {i.status === "fixing" ? "đang sửa" : "mở"}
          </span>
        ))}
        <AiRunPill runPath={runPath} onOpen={() => setAiOpen(true)} testId={`${testId}-pill`} />
      </div>
      {shot.measure_error ? (
        <span className={researchStyles.error} data-testid={`${testId}-measure-error`}>
          Đo lỗi: {shot.measure_error}
        </span>
      ) : (
        <span className={researchStyles.hint}>
          {shot.measure
            ? `Đã đo: ${seconds(shot.measure.duration_seconds)} · ${shot.measure.width}×${shot.measure.height} · ${shot.measure.fps} fps`
            : "Chưa đo"}
        </span>
      )}
      <fieldset className={styles.decisions} aria-label={`Quyết định ${id}`}>
        {(["approve", "revise", "blocked"] as ShotDecision[]).map((d) => {
          const held = d === "approve" && !shot.can_approve && shot.decision !== "approve";
          return (
            <label key={d} title={held ? "Còn issue critical/major chưa đóng: không duyệt được" : undefined}>
              <input
                type="radio"
                name={`sr-decision-${id}`}
                checked={shot.decision === d}
                disabled={off || held || review.isPending(`decide:${id}`) || review.isPending("approve-all")}
                onChange={() => void review.decide(id, d)}
                data-testid={`${testId}-${d}`}
              />{" "}
              {DECISIONS[d].text}
            </label>
          );
        })}
      </fieldset>
      <label className={styles.choice}>
        <input
          type="checkbox"
          checked={aiChecked}
          disabled={off || queue.session !== null}
          onChange={onAiToggle}
          data-testid={`${testId}-ai`}
        />
        Cho AI rà shot này
      </label>
      <div className={styles.actions}>
        <Button variant="ghost" onClick={onAddIssue} disabled={off} data-testid={`${testId}-add`}>
          + Issue
        </Button>
        <Button variant="impact" onClick={onFix} disabled={off || open.length === 0} data-testid={`${testId}-fix`}>
          Sửa ở bước 16
        </Button>
        <Button
          variant="ghost"
          onClick={() => void review.measure(id)}
          disabled={off || review.isPending(`measure:${id}`)}
          data-testid={`${testId}-measure`}
        >
          {review.isPending(`measure:${id}`) ? "Đang đo…" : "Đo lại"}
        </Button>
      </div>
      {error && (
        <span className={researchStyles.error} role="alert">
          {error}
        </span>
      )}
      <AiRunDialog
        key={queued ? `queue-${queued.seq}` : "own"}
        open={aiOpen || queued !== null}
        onClose={() => {
          setAiOpen(false);
          if (queued) queue.stop();
          void review.reload();
        }}
        autoChannel={queued?.channel}
        onSettled={queued ? queue.settled : undefined}
        title={`AI rà ${id}`}
        runPath={runPath}
        describe={(note) => describeAiRequest((external) => reviewShotWithAi(projectId, id, note, { external }))}
        renderPreview={(p) => (
          <AiIssuesPreview
            preview={p as ShotReviewPreview}
            dropped={dropped(p)}
            onToggle={(i) => {
              const next = new Set(dropped(p));
              if (!next.delete(i)) next.add(i);
              setChoice({ of: JSON.stringify(p), dropped: next });
            }}
          />
        )}
        replyBeforeApply={chosenReply}
        impact={
          <ul className={storyboardStyles.noticeList}>
            <li>Chỉ thêm issue mới của {id}, nguồn “AI gợi ý”; không đổi quyết định duyệt, không đụng issue đã có.</li>
            <li>AI chỉ nhận chữ và JSON (motion-spec, timeline, số đo), không thấy hình.</li>
          </ul>
        }
        onApplied={review.reload}
        testId={`${testId}-ai-dialog`}
      />
    </div>
  );
}
