import { useState } from "react";
import {
  describeAiRequest,
  fixStoryboardFinding,
  reviewStoryboardBeat,
  getStoryboardVersion,
  type AiChannel,
  type StoryboardState,
} from "../../api/client";
import { visualErrorText } from "../../hooks/useVisualConcept";
import type { StoryboardControls } from "../../hooks/useStoryboard";
import { usePresence } from "../../hooks/usePresence";
import glass from "../../styles/glass.module.css";
import lockStyles from "../lock/lock.module.css";
import researchStyles from "../research/research.module.css";
import { Button, Card, CopyBox, Dialog, FormField, TextInput } from "../ui";
import { AiRunDialog, AiRunPill, CHANNEL_LABEL, ChannelButton } from "../airun/AiRunDialog";
import { useAiRuns } from "../airun/AiRunsContext";
import { UnitStatusChip } from "../units/UnitStatusChip";
import { BulkShotActions } from "./BulkShotActions";
import { useFindingFixRunQueue } from "./RunQueue";
import { StoryboardRunPreview } from "./StoryboardRunPreview";
import visualStyles from "../visual/visual.module.css";
import {
  ACCEPTABLE_CHECKS,
  aiFixableFindings,
  allShots,
  blockersTooltip,
  findingFixRunPath,
  keyTarget,
  storyboardCriteria,
} from "./storyboardModel";
import { queuePlace, useRunQueueStop } from "./useRunQueueStop";
import styles from "./storyboard.module.css";

const FIX_STOP_WORDS = {
  item: "vấn đề",
  kept: "Các bản sửa đã áp dụng được giữ.",
  pill: "cạnh vấn đề đó",
};

const STATE_LABEL: Record<string, string> = {
  fixed: "✓ Đã sửa (AI không báo lại)",
  applied: "✓ Đã áp dụng gợi ý · về chờ duyệt",
};

/** The beat whose review dialog is open, the beats that follow it and the channel they start on. */
interface ReviewSession {
  beat: string;
  rest: string[];
  /** Absent when the Creator opened one beat: the dialog shows its note form or its open run. */
  channel?: AiChannel;
  /** Counts the dialogs opened, so each opens fresh. */
  seq: number;
}

interface StoryboardReviewTabProps {
  projectId: string;
  state: StoryboardState;
  storyboard: StoryboardControls;
  readOnly: boolean;
  /** Opens the shot, unit or asset a finding points to on its own tab. */
  onOpen: (key: string) => void;
}

/**
 * "Rà soát và chốt" of step 11: the machine checks that fail, the AI review's
 * findings on shots, units and assets with what to do on each ("AI sửa tất cả"
 * runs "AI sửa" on every open shot finding, one previewed run at a time), the conditions to
 * lock, and the lock of a version with the versions already locked. The AI
 * review is optional: not running it or leaving its findings open only warns,
 * and the lock dialog names those warnings before the storyboard is locked past
 * them. See ADR-0083.
 */
export function StoryboardReviewTab({
  projectId,
  state,
  storyboard,
  readOnly,
  onOpen,
}: StoryboardReviewTabProps) {
  const [session, setSession] = useState<ReviewSession | null>(null);
  const ai = useAiRuns();
  const [fixingId, setFixingId] = useState<string | null>(null);
  const fixQueue = useFindingFixRunQueue(state);
  const queuedFix = fixQueue.session;
  const fixStop = useRunQueueStop(
    fixQueue,
    (id) => findingFixRunPath(projectId, id),
    FIX_STOP_WORDS,
  );
  const shownFix = queuedFix ?? fixStop.stopping;
  const fixPresence = usePresence(shownFix !== null);
  const fixable = aiFixableFindings(state);
  /** The finding whose "AI sửa" dialog is open: the queue's current one, else the one opened by hand. */
  const dialogFindingId = queuedFix?.itemId ?? fixingId;
  const [lockOpen, setLockOpen] = useState(false);
  const [lockNote, setLockNote] = useState("");
  const [viewing, setViewing] = useState<{ version: number; text: string } | null>(null);
  const [viewError, setViewError] = useState<string | null>(null);
  const disabled = readOnly || storyboard.busy || storyboard.running !== null;
  /** The fix queue owns the review's AI while it runs: no review round, other fix or accept-all starts meanwhile. */
  const fixQueueBusy = shownFix !== null;
  const failing = state.checks.filter((c) => !c.ok);
  // What "Chấp nhận tất cả" accepts: the open AI findings and the failing checks that may be waived.
  const acceptable = [
    ...failing.filter((c) => !c.accepted && ACCEPTABLE_CHECKS.has(c.id)).map((c) => c.id),
    ...state.review.findings.filter((f) => f.state === "open").map((f) => f.id),
  ];
  const [acceptAllOpen, setAcceptAllOpen] = useState(false);
  const [acceptingAll, setAcceptingAll] = useState(false);

  /** Accepts every open item one after another, so each answer builds on the last; stops at the first failure. */
  async function acceptAll() {
    setAcceptAllOpen(false);
    setAcceptingAll(true);
    try {
      for (const id of acceptable) {
        if (!(await storyboard.accept(id, ""))) break;
      }
    } finally {
      setAcceptingAll(false);
    }
  }
  const locked = state.locked_version > 0;
  const upToDate = locked && state.draft.length === 0;
  const criteria = storyboardCriteria(state);
  const written = allShots(state).length > 0;
  const lockBlockers = state.can_lock ? [] : state.blockers;
  const warnings = state.warnings;
  const lockVariant = locked || warnings.length > 0 ? "impact" : "primary";
  const versions = Array.from({ length: state.locked_version }, (_, i) => i + 1);

  const beats = state.review.beats;
  const pending = beats.filter((b) => !b.reviewed);
  /** What the main button reviews: the beats not yet reviewed, else every beat again. */
  const due = (pending.length > 0 ? pending : beats).map((b) => b.key);
  const runLabel =
    pending.length === 0 && written
      ? `Rà soát lại ${beats.length} beat`
      : pending.length < beats.length
        ? `Rà soát ${pending.length} beat còn lại`
        : `Rà soát ${beats.length} beat bằng AI`;
  const fixPath = (findingId: string) => findingFixRunPath(projectId, findingId);
  const findingOf = (id: string | null) => state.review.findings.find((f) => f.id === id) ?? null;
  const fixingFinding = findingOf(dialogFindingId);

  function startFixAll(channel: AiChannel) {
    fixStop.setNotice(null);
    fixQueue.start(channel);
  }
  const reviewPath = (beatKey: string) => `/v1/projects/${projectId}/storyboard/review/${beatKey}`;

  /** Opens the first beat's run; with a channel it starts at once and the next beats follow. */
  function openRuns(keys: string[], channel?: AiChannel) {
    const [first, ...rest] = keys;
    if (first) setSession((s) => ({ beat: first, rest, channel, seq: (s?.seq ?? 0) + 1 }));
  }

  /** The current beat was applied or dropped: opens the next one, or ends after the last. */
  function settled() {
    setSession((s) => {
      if (!s || s.rest.length === 0) return null;
      const [next, ...rest] = s.rest;
      return { beat: next, rest, channel: s.channel, seq: s.seq + 1 };
    });
  }

  async function openVersion(n: number) {
    setViewError(null);
    try {
      const v = await getStoryboardVersion(projectId, n);
      setViewing({ version: n, text: JSON.stringify(v.document, null, 2) });
    } catch (err) {
      setViewError(visualErrorText(err));
    }
  }

  return (
    <>
      <Card data-testid="sb-bulk">
        <div className={researchStyles.body}>
          <div className={researchStyles.head}>
            <h3>Dọn shot trước khi chốt</h3>
            <span className={researchStyles.hint}>
              Vẽ lại mọi khung cũ rồi duyệt các shot còn lại; shot có lỗi máy kiểm hoặc thiếu tài sản ở lại.
            </span>
            <span className={researchStyles.grow} />
            <BulkShotActions state={state} storyboard={storyboard} readOnly={readOnly} testId="sb-review-bulk" />
          </div>
        </div>
      </Card>

      <Card data-testid="sb-review">
        <div className={researchStyles.body}>
          <div className={researchStyles.head}>
            <h3>Rà soát</h3>
            <span className={researchStyles.hint}>
              Máy luôn kiểm: shot thuộc unit có thật, tài sản đã duyệt, vị trí và góc máy hợp lệ, số
              dòng chữ, ảnh khung còn mới. AI rà soát từng beat, mỗi beat một lượt có xem trước; áp
              dụng hoặc bỏ lượt thì beat kế tiếp mở, đóng hộp thoại là dừng. AI rà soát là tuỳ
              chọn, không chặn chốt.
            </span>
            <span className={researchStyles.grow} />
            <ChannelButton
              channel={ai.defaultChannel}
              label={runLabel}
              onRun={(c) => openRuns(due, c)}
              disabled={disabled || !written || session !== null || fixQueueBusy}
              unavailable={ai.queue.available ? {} : { extension: "Chưa có extension AI Bridge trên trình duyệt này" }}
              testId="sb-review-run"
            />
          </div>
          {beats.length > 0 && (
            <ul className={styles.reviewBeats} data-testid="sb-review-beats">
              {beats.map((b) => (
                <li key={b.key} className={styles.reviewBeat}>
                  <span className={styles.mono}>{b.key}</span>
                  <span className={researchStyles.hint}>{b.shots} shot</span>
                  <span className={`${researchStyles.chip} ${b.reviewed ? researchStyles.chipOk : researchStyles.chipWait}`}>
                    {b.reviewed ? "Đã rà soát" : "Chưa rà soát"}
                  </span>
                  <Button
                    variant="ghost"
                    onClick={() => openRuns([b.key])}
                    disabled={disabled || session !== null || fixQueueBusy}
                    data-testid={`sb-review-beat-${b.key}`}
                  >
                    {b.reviewed ? "Rà lại" : "Rà soát"}
                  </Button>
                  <AiRunPill runPath={reviewPath(b.key)} onOpen={() => openRuns([b.key])} testId={`sb-review-ai-run-${b.key}`} />
                </li>
              ))}
            </ul>
          )}
          {(fixable.length > 0 || fixQueueBusy) && (
            <div className={researchStyles.actions}>
              <span className={researchStyles.hint} data-testid="sb-fix-all-count">
                {fixable.length} vấn đề của shot AI sửa được, mỗi vấn đề một lượt có xem trước.
              </span>
              <ChannelButton
                channel={ai.defaultChannel}
                label={`AI sửa tất cả · ${fixable.length}`}
                onRun={startFixAll}
                disabled={
                  disabled ||
                  fixable.length === 0 ||
                  fixQueueBusy ||
                  session !== null ||
                  acceptingAll
                }
                unavailable={
                  ai.queue.available
                    ? {}
                    : { extension: "Chưa có extension AI Bridge trên trình duyệt này" }
                }
                testId="sb-fix-all"
              />
            </div>
          )}
          {fixPresence.mounted && shownFix && (
            <div
              className={`${researchStyles.actions} ${fixPresence.closing ? glass.revealOut : glass.reveal}`}
              role="status"
              data-testid="sb-fix-all-progress"
            >
              <UnitStatusChip state="running" />
              <span>
                {fixStop.stopping
                  ? `Đang dừng lượt AI của ${fixStop.stopping.itemId}…`
                  : `Đang sửa ${queuePlace(shownFix)} · ${findingOf(shownFix.itemId)?.unit_key ?? ""} (${CHANNEL_LABEL[shownFix.channel]})`}
              </span>
              <Button
                variant="ghost"
                onClick={() => void fixStop.stop()}
                loading={fixStop.stopping !== null}
                disabled={queuedFix === null}
                data-testid="sb-fix-all-stop"
              >
                {fixStop.stopping ? "Đang dừng…" : "Dừng"}
              </Button>
            </div>
          )}
          {fixStop.notice && (
            <p
              className={fixStop.notice.tone === "ok" ? researchStyles.hint : researchStyles.error}
              role="status"
              data-testid="sb-fix-all-notice"
            >
              {fixStop.notice.text}
            </p>
          )}
          {acceptable.length > 0 && (
            <div className={researchStyles.actions}>
              <span className={researchStyles.hint}>
                {acceptable.length} vấn đề đang mở có thể chấp nhận bỏ qua.
              </span>
              <Button
                variant="ghost"
                onClick={() => setAcceptAllOpen(true)}
                disabled={disabled || acceptingAll || fixQueueBusy}
                data-testid="sb-accept-all"
              >
                {acceptingAll ? "Đang chấp nhận…" : `Chấp nhận tất cả · ${acceptable.length}`}
              </Button>
            </div>
          )}
          <Dialog
            open={acceptAllOpen}
            onClose={() => setAcceptAllOpen(false)}
            title={`Chấp nhận ${acceptable.length} vấn đề?`}
            size="sm"
            testId="sb-accept-all-dialog"
            footer={
              <>
                <Button variant="ghost" onClick={() => setAcceptAllOpen(false)}>
                  Huỷ
                </Button>
                <Button variant="primary" onClick={() => void acceptAll()} data-testid="sb-accept-all-confirm">
                  Chấp nhận tất cả
                </Button>
              </>
            }
          >
            <p data-testid="sb-accept-all-impact">
              Mọi vấn đề đang mở của AI và các mục máy kiểm được phép bỏ qua sẽ được ghi là đã chấp nhận, không ghi
              lý do. Shot và tài sản giữ nguyên. Mục máy kiểm bắt buộc (như khung cũ, tài sản chưa duyệt) vẫn phải sửa.
            </p>
          </Dialog>
          {state.review.rounds === 0 && failing.length === 0 && (
            <p className={researchStyles.hint} data-testid="sb-review-none">
              AI chưa rà soát. Rà soát là tuỳ chọn, không chặn chốt; nếu chạy thì chạy sau khi các
              unit đã có shot.
            </p>
          )}
          <div className={`${lockStyles.findings} ${lockStyles.findingsWide}`}>
            {failing.map((c) => (
              <div key={c.id} className={lockStyles.finding} data-testid={`sb-check-row-${c.id}`}>
                <span className={lockStyles.eyebrow}>Máy kiểm</span>
                <b className={lockStyles.findingTitle}>{c.label}</b>
                <span className={lockStyles.detail}>{c.detail}</span>
                {c.accepted ? (
                  <span className={lockStyles.chipOk}>✓ Đã chấp nhận: {c.why}</span>
                ) : ACCEPTABLE_CHECKS.has(c.id) ? (
                  <div className={lockStyles.findingActions}>
                    <Button
                      variant="ghost"
                      onClick={() => void storyboard.accept(c.id, "")}
                      disabled={disabled || storyboard.isPending(`finding:${c.id}`)}
                      data-testid={`sb-accept-${c.id}`}
                    >
                      Chấp nhận
                    </Button>
                  </div>
                ) : (
                  <span className={researchStyles.hint}>
                    Phải sửa ở tab Tài sản hoặc Shot; không chấp nhận bỏ qua được.
                  </span>
                )}
                {storyboard.errorFor(`finding:${c.id}`) && (
                  <p className={researchStyles.error} role="alert" data-testid={`sb-check-error-${c.id}`}>
                    {storyboard.errorFor(`finding:${c.id}`)}
                  </p>
                )}
              </div>
            ))}
            {state.review.findings.map((f) => {
              const target = keyTarget(f.unit_key);
              return (
                <div key={f.id} className={lockStyles.finding} data-testid={`sb-finding-${f.id}`}>
                  <span className={lockStyles.eyebrow}>
                    {f.group_label} · {f.unit_key}
                  </span>
                  <b className={lockStyles.findingTitle}>{f.text}</b>
                  {f.detail && <span className={lockStyles.detail}>{f.detail}</span>}
                  {f.state === "open" ? (
                    <>
                      {f.fix && <span className={researchStyles.hint}>Gợi ý: {f.fix}</span>}
                      <div className={lockStyles.findingActions}>
                        {target !== "other" && (
                          <Button
                            variant="view"
                            onClick={() => onOpen(f.unit_key)}
                            data-testid={`sb-finding-open-${f.id}`}
                          >
                            Mở {f.unit_key}
                          </Button>
                        )}
                        {f.fix && f.field && (target === "shot" || target === "asset") && (
                          <Button
                            variant="primary"
                            onClick={() =>
                              void storyboard.applyFix(f.id).then((ok) => ok && onOpen(f.unit_key))
                            }
                            disabled={disabled || storyboard.isPending(`finding:${f.id}`)}
                            data-testid={`sb-finding-apply-${f.id}`}
                          >
                            Áp dụng gợi ý
                          </Button>
                        )}
                        {f.unit_key.startsWith("SH-") && (
                          <>
                            <Button
                              variant="run"
                              onClick={() => setFixingId(f.id)}
                              disabled={disabled || fixQueueBusy}
                              data-testid={`sb-finding-ai-fix-${f.id}`}
                            >
                              AI sửa
                            </Button>
                            <AiRunPill
                              runPath={fixPath(f.id)}
                              onOpen={() => setFixingId(f.id)}
                              testId={`sb-finding-ai-fix-run-${f.id}`}
                            />
                          </>
                        )}
                        <Button
                          variant="ghost"
                          onClick={() => void storyboard.accept(f.id, "")}
                          disabled={disabled || storyboard.isPending(`finding:${f.id}`)}
                          data-testid={`sb-finding-accept-${f.id}`}
                        >
                          Chấp nhận
                        </Button>
                      </div>
                      {storyboard.errorFor(`finding:${f.id}`) && (
                        <p className={researchStyles.error} role="alert" data-testid={`sb-finding-error-${f.id}`}>
                          {storyboard.errorFor(`finding:${f.id}`)}
                        </p>
                      )}
                    </>
                  ) : (
                    <span className={lockStyles.chipOk} data-testid={`sb-finding-state-${f.id}`}>
                      {f.state === "accepted" ? `✓ Đã chấp nhận: ${f.why}` : STATE_LABEL[f.state]}
                    </span>
                  )}
                </div>
              );
            })}
          </div>
          {state.review.notes.length > 0 && (
            <div className={lockStyles.notes}>
              <b>Nhận xét của AI</b>
              <ul className={visualStyles.list}>
                {state.review.notes.map((n, i) => (
                  <li key={i}>{n}</li>
                ))}
              </ul>
            </div>
          )}
        </div>
      </Card>

      <Card data-testid="sb-criteria">
        <div className={researchStyles.body}>
          <h3>Chốt storyboard</h3>
          <p className={researchStyles.hint}>
            Điều kiện: bước 10 đã chốt, mọi tài sản và shot đã duyệt, khung còn mới, máy kiểm đạt
            hoặc đã chấp nhận. AI rà soát chỉ cảnh báo, không chặn chốt.
          </p>
          <ul className={visualStyles.criteria}>
            {criteria.map((c) => (
              <li
                key={c.label}
                data-testid={c.blocking ? "sb-criterion-blocking" : "sb-criterion-warning"}
              >
                <span className={c.ok ? visualStyles.critOk : visualStyles.critNo}>
                  {c.ok ? "✓" : c.blocking ? "✘" : "!"}
                </span>
                <span>
                  {c.label} {c.detail && <span className={researchStyles.hint}>· {c.detail}</span>}
                  {!c.ok && !c.blocking && (
                    <span className={researchStyles.hint}> · cảnh báo, không chặn chốt</span>
                  )}
                </span>
              </li>
            ))}
          </ul>
          {state.pending_units.length > 0 && (
            <div className={researchStyles.actions}>
              <span data-testid="sb-pending-units">
                Chưa duyệt đủ: <b>{state.pending_units.join(", ")}</b>
              </span>
              <Button
                variant="view"
                onClick={() => onOpen(state.pending_units[0])}
                data-testid="sb-go-pending"
              >
                Tới {state.pending_units[0]}
              </Button>
            </div>
          )}
          {lockBlockers.length > 0 && (
            <ul className={visualStyles.problems} data-testid="sb-blockers">
              {lockBlockers.map((b, i) => (
                <li key={`${i}-${b}`}>{b}</li>
              ))}
            </ul>
          )}
          <div className={researchStyles.actionsEnd}>
            {upToDate ? (
              <span
                className={`${researchStyles.chip} ${researchStyles.chipOk}`}
                data-testid="sb-locked"
              >
                ✓ Đã chốt storyboard v{state.locked_version}
              </span>
            ) : (
              <Button
                variant={lockVariant}
                onClick={() => setLockOpen(true)}
                disabled={disabled || !state.can_lock}
                title={
                  state.can_lock
                    ? undefined
                    : state.blockers.length > 0
                      ? blockersTooltip(state.blockers)
                      : "Chưa đủ điều kiện chốt: xem các điều kiện ở trên"
                }
                data-testid="sb-lock"
              >
                Chốt storyboard v{state.next_version}
              </Button>
            )}
          </div>
          <p className={researchStyles.hint}>
            Khi chốt: ghi <code>storyboard.json</code> và ảnh khung của phiên bản vào{" "}
            <code>/shared/{"{dự án}"}/storyboard/v{state.next_version}/</code>.
          </p>
          <div className={styles.versions} data-testid="sb-versions">
            <b>Phiên bản đã chốt</b>
            {versions.length === 0 && <span className={researchStyles.hint}>Chưa có.</span>}
            {versions.map((n) => (
              <div key={n} className={researchStyles.actions}>
                <span>
                  v{n}
                  {n === state.locked_version && state.locked_at
                    ? ` · ${new Date(state.locked_at).toLocaleString("vi-VN")}${state.locked_note ? ` · ${state.locked_note}` : ""}`
                    : ""}
                </span>
                <Button
                  variant="view"
                  onClick={() => void openVersion(n)}
                  data-testid={`sb-version-${n}`}
                >
                  Xem
                </Button>
              </div>
            ))}
            {viewError && (
              <p className={researchStyles.error} role="alert" data-testid="sb-version-error">
                {viewError}
              </p>
            )}
          </div>
        </div>
      </Card>

      {session && (
        <AiRunDialog
          key={session.seq}
          open
          onClose={() => setSession(null)}
          autoChannel={session.channel}
          onSettled={settled}
          title={`Rà soát storyboard · beat ${session.beat}`}
          runPath={reviewPath(session.beat)}
          describe={(note) =>
            describeAiRequest((external) => reviewStoryboardBeat(projectId, session.beat, note, { external }))
          }
          renderPreview={(p) => <StoryboardRunPreview kind="review" preview={p} />}
          impact={
            <p className={researchStyles.hint}>
              AI so các shot của beat {session.beat} với những vấn đề cũ của beat này: vấn đề đã hết thì đánh dấu
              đã sửa, vấn đề mới thì thêm vào. Vấn đề của các beat khác giữ nguyên.
            </p>
          }
          onApplied={storyboard.reload}
          testId="sb-review-dialog"
        />
      )}

      {dialogFindingId !== null && (
        <AiRunDialog
          key={queuedFix ? `queue-${queuedFix.seq}` : dialogFindingId}
          open
          onClose={() => {
            setFixingId(null);
            if (queuedFix) fixQueue.stop();
          }}
          autoChannel={queuedFix?.channel}
          onSettled={queuedFix ? fixQueue.settled : undefined}
          title={`AI sửa ${fixingFinding?.unit_key ?? ""} theo vấn đề đã rà soát`}
          runPath={fixPath(dialogFindingId)}
          describe={(note) =>
            describeAiRequest((external) =>
              fixStoryboardFinding(projectId, dialogFindingId, note, { external }),
            )
          }
          renderPreview={(p) => <StoryboardRunPreview kind="finding_fix" preview={p} />}
          impact={
            <p className={researchStyles.hint} data-testid="sb-finding-ai-fix-impact">
              AI chỉ viết lại mục đích, bố cục, hành động, chữ trên màn hình và tài sản của {fixingFinding?.unit_key}{" "}
              để sửa vấn đề này. Trường bạn đã sửa tay được giữ. Khi áp dụng, shot về “Chưa duyệt” và vấn đề được đánh
              dấu đã sửa. Nếu bạn sửa shot sau khi xem trước, hãy chạy lại lượt sửa.
            </p>
          }
          onApplied={storyboard.reload}
          testId="sb-finding-ai-fix-dialog"
        />
      )}

      <Dialog
        open={lockOpen}
        onClose={() => setLockOpen(false)}
        title={`Chốt storyboard v${state.next_version}`}
        hasInput
        testId="sb-lock-dialog"
        footer={
          <>
            <Button variant="ghost" onClick={() => setLockOpen(false)}>
              Huỷ
            </Button>
            <Button
              variant={lockVariant}
              onClick={() => {
                setLockOpen(false);
                void storyboard.lock(lockNote.trim()).then((ok) => ok && setLockNote(""));
              }}
              data-testid="sb-lock-confirm"
            >
              Chốt v{state.next_version}
            </Button>
          </>
        }
      >
        <FormField label="Ghi chú phiên bản (không bắt buộc)">
          <TextInput
            value={lockNote}
            onChange={(e) => setLockNote(e.target.value)}
            maxLength={200}
            data-testid="sb-lock-note"
          />
        </FormField>
        {warnings.length > 0 && (
          <div className={researchStyles.banner} data-testid="sb-lock-warnings">
            <b>Chốt khi còn cảnh báo:</b>
            <ul className={visualStyles.list}>
              {warnings.map((w) => (
                <li key={w}>{w}</li>
              ))}
            </ul>
            Lịch sử phiên bản ghi lại các cảnh báo này. Bạn vẫn rà soát được sau đó và chốt bản mới.
          </div>
        )}
        {locked ? (
          <div className={researchStyles.banner} data-testid="sb-lock-draft">
            <b>Đổi so với v{state.locked_version}:</b>
            <ul className={visualStyles.list}>
              {state.draft.map((d) => (
                <li key={d}>{d}</li>
              ))}
            </ul>
            Các bước sau đọc bản mới nhất; bản v{state.locked_version} vẫn giữ nguyên trong lịch
            sử.
          </div>
        ) : (
          <p className={researchStyles.hint} data-testid="sb-lock-first">
            Bản đầu tiên. Sau khi chốt, sửa tài sản hay shot tạo bản nháp mới; các bước sau vẫn
            dùng bản đã chốt tới lần chốt kế tiếp.
          </p>
        )}
      </Dialog>

      <Dialog
        open={viewing !== null}
        onClose={() => setViewing(null)}
        title={`Storyboard v${viewing?.version ?? ""}`}
        size="lg"
        testId="sb-version-dialog"
        footer={
          <Button variant="ghost" onClick={() => setViewing(null)}>
            Đóng
          </Button>
        }
      >
        <CopyBox text={viewing?.text ?? ""} what="tài liệu storyboard">
          <pre className={visualStyles.pre}>{viewing?.text}</pre>
        </CopyBox>
      </Dialog>
    </>
  );
}
