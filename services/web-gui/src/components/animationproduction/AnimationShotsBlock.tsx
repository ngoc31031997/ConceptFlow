import { useEffect, useState } from "react";
import {
  animationFileSrc,
  animationShotGeneratePath,
  cancelAiRun,
  describeAiRequest,
  generateAnimationShot,
  type AiChannel,
  type AnimationProductionState,
  type AnimationShot,
} from "../../api/client";
import type { AnimationProductionControls } from "../../hooks/useAnimationProduction";
import { useShotRenderProgress, type ShotRenderProgress } from "../../hooks/useShotRenderProgress";
import type { AnimationFixRequest } from "../../utils/flow";
import { revealElement } from "../../utils/revealElement";
import { visualErrorText } from "../../hooks/useVisualConcept";
import { AiRunDialog, AiRunPill, ChannelButton } from "../airun/AiRunDialog";
import { isOpen, useAiRuns } from "../airun/AiRunsContext";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Dialog, Dropdown } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import {
  SKIP_REASONS,
  canRender,
  hasTimeline,
  isQueued,
  needsAi,
  renderStage,
  renderable,
  runBlocker,
  seconds,
  shotErrors,
  shotStatusLabel,
  shotsInScope,
  type ShotScope,
} from "./animationModel";
import styles from "./animationProduction.module.css";
import { ShotRunPreview, TimelineViewDialog } from "./ShotDialogs";
import { useShotRunQueue } from "./ShotRunQueue";

const CHIP_TONE = {
  ok: researchStyles.chipOk,
  bad: storyboardStyles.tagBad,
  wait: researchStyles.chipWait,
  run: researchStyles.chipRun,
};

interface ShotsProps {
  animation: AnimationProductionControls;
  state: AnimationProductionState;
  projectId: string;
  readOnly: boolean;
  /** Opens the edit dialog of the shot. */
  onEdit: (shotId: string) => void;
  /** Opens the screen of a step of the flow. */
  onOpenStep: (step: number) => void;
  /** The shot step 17 asked to fix, with its note. */
  fix: AnimationFixRequest | null;
  /** Whether that shot's dialog has already been opened on arrival. */
  fixOpened: boolean;
  onFixOpened: () => void;
}

/**
 * Block 3 of step 16: the run bar (model, scope, the one AI button that fills the shots in a queue,
 * and the render of every shot that is ready) over the table of shots.
 */
export function AnimationShotsBlock({
  animation,
  state,
  projectId,
  readOnly,
  onEdit,
  onOpenStep,
  fix,
  fixOpened,
  onFixOpened,
}: ShotsProps) {
  const ai = useAiRuns();
  const queue = useShotRunQueue();
  const progress = useShotRenderProgress(
    projectId,
    state.status === "draft" && state.shots.some((s) => s.status === "rendering"),
  );
  const [scope, setScope] = useState<ShotScope>("needs");
  const [rebuildOn, setRebuildOn] = useState<AiChannel | null>(null);
  // Shots the queue filled in this visit, shown in the notice after each apply.
  const [saved, setSaved] = useState<string[]>([]);
  const [cancelError, setCancelError] = useState<string | null>(null);
  const [viewing, setViewing] = useState<string | null>(null);
  const [playing, setPlaying] = useState<string | null>(null);

  const draft = state.status === "draft";
  const blocker = runBlocker(state);
  const inScope = shotsInScope(state, scope);
  const rebuilt = state.shots.filter((s) => inScope.includes(s.shot_id) && s.version > 0);
  const ready = renderable(state);
  const session = queue.session;
  const blocked = readOnly || !draft || blocker !== "";
  const viewed = state.shots.find((s) => s.shot_id === viewing) ?? null;
  const played = state.shots.find((s) => s.shot_id === playing) ?? null;

  const modelOptions = [
    { value: "", label: `Theo mặc định của bước (${state.default_model || "chưa đặt"})` },
    ...state.models.map((m) => ({
      value: m.id,
      label: m.label || m.id,
      hint: m.local ? "chạy trên máy" : undefined,
    })),
  ];
  const scopeOptions = [
    {
      value: "needs",
      label: `Shot thiếu tham số hoặc lỗi · ${shotsInScope(state, "needs").length}`,
    },
    { value: "errors", label: `Chỉ shot lỗi · ${shotsInScope(state, "errors").length}` },
  ];

  /** Starts the AI queue over the shots in scope; the notice of the last queue is cleared. */
  function startQueue(channel: AiChannel) {
    setSaved([]);
    queue.start(inScope, channel);
  }

  /** Stops the shot's run on the server and ends the queue; the shots already applied stay. */
  async function cancelQueue() {
    if (!session) return;
    setCancelError(null);
    const run = ai.runs[animationShotGeneratePath(projectId, session.shotId)];
    queue.stop();
    if (!isOpen(run)) return;
    try {
      ai.put(await cancelAiRun("visual", projectId, run.id));
    } catch (err) {
      setCancelError(visualErrorText(err));
    }
  }

  const actionError =
    animation.errorFor("model") ?? animation.errorFor("render-all") ?? cancelError;

  return (
    <>
      {draft && (
        <div className={motionStyles.bar} data-testid="an-run-bar">
          <Dropdown
            aria-label="Model của bước"
            value={state.model}
            options={modelOptions}
            onChange={(m) => void animation.setModel(m)}
            disabled={readOnly || animation.isPending("model") || session !== null}
            data-testid="an-model"
          />
          <Dropdown
            aria-label="Phạm vi"
            value={scope}
            options={scopeOptions}
            onChange={(v) => setScope(v as ShotScope)}
            disabled={blocked || session !== null}
            data-testid="an-scope"
          />
          <span className={motionStyles.grow} />
          {session ? (
            <>
              <span
                className={`${researchStyles.chip} ${researchStyles.chipRun}`}
                data-testid="an-queue-progress"
              >
                AI đang chạy · shot {session.index}/{session.total} · {session.shotId}
              </span>
              <Button
                variant="danger"
                onClick={() => void cancelQueue()}
                data-testid="an-queue-cancel"
              >
                Huỷ hàng đợi
              </Button>
            </>
          ) : (
            <>
              {/* Timeline first, render second: applying an AI run only saves the timeline. */}
              <ChannelButton
                channel={ai.defaultChannel}
                variant={rebuilt.length > 0 ? "impact" : "run"}
                label={`AI cho shot thiếu tham số / lỗi · ${inScope.length}`}
                onRun={(c) => (rebuilt.length > 0 ? setRebuildOn(c) : startQueue(c))}
                disabled={blocked || inScope.length === 0}
                unavailable={
                  ai.queue.available
                    ? {}
                    : { extension: "Chưa có extension AI Bridge trên trình duyệt này" }
                }
                testId="an-generate"
              />
              {ready.length > 0 && (
                <Button
                  variant="run"
                  disabled={blocked || animation.isPending("render-all")}
                  onClick={() => void animation.renderShots(ready)}
                  data-testid="an-render-all"
                >
                  {animation.isPending("render-all") ? "Đang gửi…" : `Render ${ready.length} shot`}
                </Button>
              )}
            </>
          )}
        </div>
      )}
      {draft && blocker && (
        <p className={researchStyles.hint} data-testid="an-shots-blocker">
          {blocker}.
        </p>
      )}
      {draft && !session && inScope.length === 0 && (
        <p className={researchStyles.hint} data-testid="an-ai-none">
          Không shot nào cần AI: mọi action đã có tham số và không còn lỗi.
        </p>
      )}
      {saved.length > 0 && (
        <p className={storyboardStyles.notice} role="status" data-testid="an-saved">
          Đã lưu timeline {saved.join(", ")}. Chưa render:{" "}
          {ready.length > 0
            ? `bấm «Render ${ready.length} shot» để dựng.`
            : "shot chưa đủ điều kiện render, xem cột Lỗi."}
        </p>
      )}
      {actionError && (
        <p className={researchStyles.error} role="alert" data-testid="an-run-error">
          {actionError}
        </p>
      )}
      {animation.skipped.length > 0 && (
        <div
          className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`}
          role="status"
          data-testid="an-skipped"
        >
          Chưa gửi render:
          <ul className={storyboardStyles.noticeList}>
            {animation.skipped.map((s) => (
              <li key={s.shot_id}>
                {s.shot_id}: {SKIP_REASONS[s.code] ?? s.code}
              </li>
            ))}
          </ul>
        </div>
      )}
      <div className={styles.scroll}>
        <table className={styles.table}>
          <thead>
            <tr>
              <th>Shot</th>
              <th>Xem trước</th>
              <th>Phiên bản</th>
              <th>Trạng thái</th>
              <th>Tài nguyên dùng</th>
              <th>Lỗi</th>
              <th>Thao tác</th>
            </tr>
          </thead>
          <tbody>
            {state.shots.map((s) => (
              <ShotRow
                key={s.shot_id}
                shot={s}
                live={s.build ? progress.get(s.build.build_no) : undefined}
                animation={animation}
                projectId={projectId}
                draft={draft}
                blocked={blocked}
                readOnly={readOnly}
                onView={() => setViewing(s.shot_id)}
                onPlay={() => setPlaying(s.shot_id)}
                onEdit={() => onEdit(s.shot_id)}
                onOpenStep={onOpenStep}
                fixNote={fix?.shotId === s.shot_id ? fix.note : null}
                fixOpened={fixOpened}
                onFixOpened={onFixOpened}
                onSaved={(shotId) =>
                  setSaved((ids) => [...ids.filter((id) => id !== shotId), shotId])
                }
              />
            ))}
          </tbody>
        </table>
      </div>
      <p className={storyboardStyles.notice}>
        Bước này không vẽ lại tài nguyên: lỗi của tài nguyên sửa ở bước 15 hoặc 11, chốt lại bước đó
        rồi bấm “Dùng bản mới” ở khối Input.
      </p>
      <TimelineViewDialog shot={viewed} onClose={() => setViewing(null)} />
      <Dialog
        open={played !== null}
        onClose={() => setPlaying(null)}
        title={played ? `Xem ${played.shot_id} · v${played.version}` : "Xem shot"}
        size="xl"
        testId="an-video-dialog"
        footer={
          <Button variant="ghost" onClick={() => setPlaying(null)} data-testid="an-video-close">
            Đóng
          </Button>
        }
      >
        {played && (
          // A shot is rendered without any sound, so there is nothing to caption.
          // eslint-disable-next-line jsx-a11y/media-has-caption
          <video
            className={styles.media}
            src={animationFileSrc(played.video_url)}
            poster={animationFileSrc(played.preview_url)}
            controls
            data-testid="an-video"
          />
        )}
      </Dialog>
      <FormDialog
        open={rebuildOn !== null}
        onClose={() => setRebuildOn(null)}
        title={`Dựng lại ${inScope.length} shot?`}
        confirmLabel="Dựng lại"
        confirmVariant="impact"
        onConfirm={async () => {
          if (rebuildOn) startQueue(rebuildOn);
        }}
        hasInput={false}
        size="md"
        testId="an-rebuild-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          <li>
            AI điền lại timeline từng shot: {inScope.join(", ")}. Mỗi shot xem trước rồi mới áp
            dụng.
          </li>
          <li>
            Áp dụng xong chỉ lưu timeline, shot chưa render.{" "}
            {rebuilt.map((s) => s.shot_id).join(", ")} đã có bản render: bản đó giữ nguyên đến khi
            bạn render lại.
          </li>
          <li>Tham số bạn đã sửa tay, tham số từ bước 13 và các shot ngoài phạm vi giữ nguyên.</li>
        </ul>
      </FormDialog>
    </>
  );
}

interface ShotRowProps {
  shot: AnimationShot;
  /** The live percent of the shot's latest render, when rendering has reported one. */
  live: ShotRenderProgress | undefined;
  animation: AnimationProductionControls;
  projectId: string;
  draft: boolean;
  /** The AI and renders are not available (read-only, locked or inputs to settle). */
  blocked: boolean;
  readOnly: boolean;
  onView: () => void;
  onPlay: () => void;
  onEdit: () => void;
  onOpenStep: (step: number) => void;
  /** The note step 17 sent for this shot; null for every other shot. */
  fixNote: string | null;
  fixOpened: boolean;
  onFixOpened: () => void;
  /** Called once the AI run of the shot was applied and its timeline saved. */
  onSaved: (shotId: string) => void;
}

/** One shot: its last frame, version, status, assets, errors, actions and its AI run dialog. */
function ShotRow({
  shot,
  live,
  animation,
  projectId,
  draft,
  blocked,
  readOnly,
  onView,
  onPlay,
  onEdit,
  onOpenStep,
  fixNote,
  fixOpened,
  onFixOpened,
  onSaved,
}: ShotRowProps) {
  const queue = useShotRunQueue();
  const [aiOpen, setAiOpen] = useState(false);
  const [rerender, setRerender] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const [fixing, setFixing] = useState(false);
  const id = shot.shot_id;
  const testId = `an-shot-${id}`;
  const queued = queue.session?.shotId === id ? queue.session : null;
  const runPath = animationShotGeneratePath(projectId, id);
  const rendering = shot.status === "rendering";
  const queuedRender = isQueued(shot);
  const stage = rendering ? renderStage(shot.build, live) : null;
  const errors = shotErrors(shot);
  const status = shotStatusLabel(shot);
  const stale = (shot.checks ?? []).some((c) => c.code === "AN-TIMELINE-STALE");
  const written = hasTimeline(shot);
  const error =
    animation.errorFor(`render:${id}`) ??
    animation.errorFor(`cancel:${id}`) ??
    animation.errorFor(`confirm:${id}`);
  const build = shot.build;
  const arriving = fixNote !== null && !fixOpened;
  const askAi = needsAi(shot);
  const canOpenFix = draft && !blocked && askAi;

  // Arriving from step 17 shows the shot and, when it can run, its dialog with the note filled in.
  useEffect(() => {
    if (!arriving) return;
    revealElement(testId, "center");
    if (!canOpenFix) return;
    setAiOpen(true);
    onFixOpened();
  }, [arriving, canOpenFix, testId, onFixOpened]);

  return (
    <tr
      id={testId}
      className={
        rendering && !queuedRender
          ? styles.rowRunning
          : shot.status === "needs_fix"
            ? styles.rowBad
            : undefined
      }
      data-testid={testId}
    >
      <td>
        <span className={storyboardStyles.mono}>{id}</span>
        <br />
        <span className={researchStyles.hint}>
          {seconds(shot.duration_seconds)}
          {shot.is_static ? " · tĩnh" : ""}
        </span>
      </td>
      <td>
        {shot.video_url ? (
          <button
            type="button"
            className={styles.thumb}
            onClick={onPlay}
            data-testid={`${testId}-play`}
          >
            <img src={animationFileSrc(shot.preview_url)} alt={`Phát video của ${id}`} />▶ Xem
          </button>
        ) : (
          <span className={styles.noThumb}>
            {queuedRender ? "chờ dựng…" : rendering ? "đang render…" : "chưa có"}
          </span>
        )}
      </td>
      <td>
        {shot.version > 0 ? `v${shot.version}` : "—"}
        {shot.version > 0 && (
          <>
            <br />
            <span className={researchStyles.hint}>{seconds(shot.rendered_duration_seconds)}</span>
          </>
        )}
      </td>
      <td>
        <span
          className={`${researchStyles.chip} ${CHIP_TONE[status.tone]}`}
          data-testid={`${testId}-status`}
        >
          {status.text}
        </span>
        {stage && (
          <div className={styles.stage} data-testid={`${testId}-stage`}>
            <span className={researchStyles.hint}>{stage.text}</span>
            {stage.percent !== null && (
              <div
                className={styles.bar}
                role="progressbar"
                aria-label={`Tiến độ dựng ${id}`}
                aria-valuemin={0}
                aria-valuemax={100}
                aria-valuenow={stage.percent}
              >
                <div className={styles.barFill} style={{ width: `${stage.percent}%` }} />
              </div>
            )}
          </div>
        )}
        <AiRunPill runPath={runPath} onOpen={() => setAiOpen(true)} testId={`${testId}-pill`} />
      </td>
      <td className={storyboardStyles.mono}>
        <span className={styles.assets}>
          {shot.asset_ids.map((a) => {
            const used = shot.used_assets.find((u) => u.asset_id === a);
            return <span key={a}>{used ? `${a} v${used.version}` : a}</span>;
          })}
        </span>
      </td>
      <td>
        <div className={styles.errors} data-testid={`${testId}-errors`}>
          {errors.length === 0 && !error && <span className={researchStyles.hint}>—</span>}
          {errors.map((text) => (
            <span key={text}>{text}</span>
          ))}
          {error && (
            <span className={researchStyles.error} role="alert">
              {error}
            </span>
          )}
        </div>
      </td>
      <td>
        <div className={styles.actions}>
          <Button variant="view" onClick={onView} data-testid={`${testId}-view`}>
            Xem timeline
          </Button>
          {draft && (
            <Button
              variant="ghost"
              onClick={onEdit}
              disabled={readOnly || rendering}
              data-testid={`${testId}-edit`}
            >
              Sửa
            </Button>
          )}
          {draft && rendering && build && (
            <Button
              variant="danger"
              onClick={() => setCancelling(true)}
              disabled={readOnly || animation.isPending(`cancel:${id}`)}
              data-testid={`${testId}-cancel`}
            >
              {animation.isPending(`cancel:${id}`) ? "Đang huỷ…" : "Huỷ render"}
            </Button>
          )}
          {draft && stale && (
            <Button
              variant="primary"
              onClick={() => void animation.confirmShot(id)}
              disabled={readOnly || animation.isPending(`confirm:${id}`)}
              data-testid={`${testId}-confirm`}
            >
              Vẫn hợp
            </Button>
          )}
          {draft && askAi && (
            <Button
              variant={shot.version > 0 ? "impact" : "run"}
              onClick={() => setAiOpen(true)}
              disabled={blocked || queue.session !== null}
              data-testid={`${testId}-generate`}
            >
              {written ? "Dựng lại shot" : "Tạo timeline"}
            </Button>
          )}
          {draft && canRender(shot) && (
            <Button
              variant={shot.version > 0 ? "impact" : "run"}
              onClick={() => (shot.version > 0 ? setRerender(true) : void animation.renderShot(id))}
              disabled={blocked || animation.isPending(`render:${id}`)}
              data-testid={`${testId}-render`}
            >
              {animation.isPending(`render:${id}`)
                ? "Đang gửi…"
                : shot.version > 0
                  ? "Render lại"
                  : "Render"}
            </Button>
          )}
          {draft && shot.fix_step !== null && (
            <Button variant="impact" onClick={() => setFixing(true)} data-testid={`${testId}-fix`}>
              Sửa ở bước {shot.fix_step}
            </Button>
          )}
        </div>
        <AiRunDialog
          key={queued ? `queue-${queued.seq}` : "own"}
          open={aiOpen || queued !== null}
          onClose={() => {
            setAiOpen(false);
            if (queued) queue.stop();
            void animation.reload();
          }}
          autoChannel={queued?.channel}
          onSettled={queued ? queue.settled : undefined}
          title={written ? `Dựng lại ${id}` : `Tạo timeline ${id}`}
          runPath={runPath}
          initialNote={queued ? "" : (fixNote ?? "")}
          describe={(note) =>
            describeAiRequest((external) =>
              generateAnimationShot(projectId, id, note, { external }),
            )
          }
          renderPreview={(p) => <ShotRunPreview preview={p} />}
          impact={
            <ul className={storyboardStyles.noticeList} data-testid={`${testId}-ai-impact`}>
              <li>
                AI chỉ điền tham số còn thiếu hoặc lỗi của {id}; tham số bạn đã sửa tay và tham số
                từ bước 13 được giữ.
              </li>
              <li>
                Áp dụng xong chỉ lưu timeline, shot chưa render. Bấm «Render» để dựng
                {shot.version > 0 ? `; bản v${shot.version} giữ nguyên đến khi render lại` : ""}.
                Các shot khác giữ nguyên.
              </li>
            </ul>
          }
          onApplied={() => {
            onSaved(id);
            return animation.reload();
          }}
          testId={`${testId}-ai-dialog`}
        />
        <FormDialog
          open={rerender}
          onClose={() => setRerender(false)}
          title={`Render lại ${id}?`}
          confirmLabel="Render lại"
          confirmVariant="impact"
          onConfirm={async () => {
            void animation.renderShot(id);
          }}
          hasInput={false}
          size="sm"
          testId={`${testId}-render-dialog`}
        >
          <p>
            Bản render v{shot.version} của {id} được thay bằng bản mới; các shot khác giữ nguyên.
          </p>
        </FormDialog>
        <FormDialog
          open={cancelling}
          onClose={() => setCancelling(false)}
          title={`Huỷ render ${id}?`}
          confirmLabel="Huỷ render"
          confirmVariant="danger"
          onConfirm={async () => {
            if (build) void animation.cancelRender(id, build.build_no);
          }}
          hasInput={false}
          size="sm"
          testId={`${testId}-cancel-dialog`}
        >
          <ul className={storyboardStyles.noticeList}>
            <li>
              Bản render {queuedRender ? "đang chờ dựng" : "đang dựng"} của {id} bị bỏ; shot render
              lại được ngay.
            </li>
            <li>
              {shot.version > 0
                ? `Bản v${shot.version} đã có giữ nguyên.`
                : "Shot chưa có bản render nào; vẫn giữ timeline."}
            </li>
            <li>
              {queuedRender
                ? "Máy dựng bỏ qua bản này khi tới lượt."
                : "Máy dựng dừng bản này ngay và nhận shot kế tiếp."}
            </li>
          </ul>
        </FormDialog>
        <FormDialog
          open={fixing}
          onClose={() => setFixing(false)}
          title={`Sửa ở bước ${shot.fix_step} · ${id}`}
          confirmLabel={`Mở bước ${shot.fix_step}`}
          confirmVariant="impact"
          onConfirm={async () => {
            if (shot.fix_step !== null) onOpenStep(shot.fix_step);
          }}
          hasInput={false}
          size="md"
          testId={`${testId}-fix-dialog`}
        >
          <ul className={storyboardStyles.noticeList}>
            {errors.map((text) => (
              <li key={text}>{text}</li>
            ))}
          </ul>
          <p className={storyboardStyles.notice}>
            Sửa và chốt lại bước {shot.fix_step} làm các bước sau nó hiện “input đã đổi”. Shot đã
            render không đổi cho đến khi bạn dựng lại.
          </p>
        </FormDialog>
      </td>
    </tr>
  );
}
