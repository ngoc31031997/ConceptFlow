import { useState } from "react";
import { Link } from "react-router-dom";
import { describeAiRequest, reviewScript, type FindingState, type ReviewFinding } from "../../api/client";
import type { ScriptLockControls } from "../../hooks/useScriptLock";
import { scriptLineRoute } from "../../utils/flow";
import { AiRunDialog, AiRunPill } from "../airun/AiRunDialog";
import researchStyles from "../research/research.module.css";
import { Button, Card, FormField, TextArea } from "../ui";
import { LockApplyFixDialog, type ApplyFixTarget } from "./LockApplyFixDialog";
import styles from "./lock.module.css";
import { LockRunPreview } from "./LockRunPreview";
import { REVIEW_GROUP_LABELS, REVIEW_GROUP_ORDER } from "./roles";

interface LockReviewTabProps {
  projectId: string;
  lock: ScriptLockControls;
  aiAvailable: boolean;
  /** The step cannot be changed now (the project is past editing). */
  locked: boolean;
}

/** What the server keeps for a finding accepted without a reason. */
const NO_REASON = "không ghi lý do";

const CHIP: Record<FindingState, { label: string; className: string }> = {
  open: { label: "! cần xử lý", className: styles.chipOpen },
  ok: { label: "✓ đạt", className: styles.chipOk },
  fixed: { label: "✓ đã sửa", className: styles.chipOk },
  accepted: { label: "– đã chấp nhận", className: styles.chipInfo },
  info: { label: "i thông tin", className: styles.chipInfo },
};

/** A review group that the filter offers: its key, its label and how many findings it holds. */
interface GroupChip {
  key: string;
  label: string;
  count: number;
}

/**
 * The filter chips of the groups: the known groups in the server's order, and
 * any other group a finding carries. A group with no finding stays as a dimmed chip.
 */
function groupChips(findings: ReviewFinding[]): GroupChip[] {
  const labels = new Map<string, string>();
  for (const f of findings) if (!labels.has(f.group)) labels.set(f.group, f.groupLabel);
  const order: string[] = [...REVIEW_GROUP_ORDER];
  const known = order.filter((key) => key in REVIEW_GROUP_LABELS || labels.has(key));
  const other = [...labels.keys()].filter((key) => !order.includes(key));
  return [...known, ...other].map((key) => ({
    key,
    label: labels.get(key) ?? REVIEW_GROUP_LABELS[key] ?? key,
    count: findings.filter((f) => f.group === key).length,
  }));
}

/**
 * Picks or drops one group in the filter. With every group shown (null) a pick
 * narrows to that group alone; dropping the last picked group shows every group again.
 */
function toggleGroup(current: Set<string> | null, key: string): Set<string> | null {
  if (current === null) return new Set([key]);
  const next = new Set(current);
  if (next.has(key)) next.delete(key);
  else next.add(key);
  return next.size === 0 ? null : next;
}

/**
 * The first tab: what the machine and the AI found over the whole script. A
 * finding offers what fits it: open the line, open research, apply the AI's
 * replacement line after a confirmation (the beat's dialogue then waits for
 * review again), add its note to a beat's handoff, or accept it as it stands
 * in one click. "Rà soát lại" has the AI compare the script as it stands with the
 * findings it made before.
 */
export function LockReviewTab({ projectId, lock, aiAvailable, locked }: LockReviewTabProps) {
  const state = lock.state;
  const [note, setNote] = useState("");
  const [reviewOpen, setReviewOpen] = useState(false);
  /** The groups shown; null shows every group. */
  const [groupFilter, setGroupFilter] = useState<Set<string> | null>(null);
  /** The finding whose suggestion waits for confirmation. */
  const [applyTarget, setApplyTarget] = useState<ApplyFixTarget | null>(null);
  /** The finding whose suggestion the server is applying, for its button's loading. */
  const [applyingId, setApplyingId] = useState<string | null>(null);
  if (!state) return null;
  const busy = locked || lock.busy || lock.running !== null;
  const reviewed = state.reviewed;
  const reviewPath = `/v1/projects/${projectId}/script-lock/review`;

  const row = (f: ReviewFinding) => {
    const chip = CHIP[f.state];
    const open = f.state === "open";
    return (
      <div className={styles.finding} key={f.id} data-testid={`finding-${f.id}`} data-state={f.state}>
        <span className={`${chip.className}`} data-testid={`finding-chip-${f.id}`}>
          {chip.label}
        </span>
        <div>
          <span className={styles.eyebrow}>{f.groupLabel}</span>
          <br />
          <span className={styles.findingTitle}>{f.title}</span>
          {f.detail && (
            <>
              <br />
              <span className={styles.detail}>{f.detail}</span>
            </>
          )}
          {open && f.fix && <div className={styles.quote}>Gợi ý: {f.fix}</div>}
          {f.state === "accepted" && f.why && f.why !== NO_REASON && <div className={styles.detail}>Lý do: {f.why}</div>}
        </div>
        {open && (
          <div className={styles.findingActions}>
            {f.line && (
              <Link to={scriptLineRoute(projectId, f.line)} data-testid={`finding-open-line-${f.id}`}>
                <Button variant="view" className={researchStyles.sm} type="button">
                  Mở câu đó
                </Button>
              </Link>
            )}
            {f.research && (
              <Link to={`/projects/${projectId}/research`} data-testid={`finding-open-research-${f.id}`}>
                <Button variant="view" className={researchStyles.sm} type="button">
                  Mở ở Nghiên cứu
                </Button>
              </Link>
            )}
            {f.fix && f.line && (
              <Button
                variant="impact"
                className={researchStyles.sm}
                onClick={() => setApplyTarget({ id: f.id, line: f.line, fix: f.fix })}
                disabled={busy}
                loading={applyingId === f.id}
                data-testid={`finding-apply-${f.id}`}
              >
                Áp dụng gợi ý
              </Button>
            )}
            {f.handoff && (
              <Button variant="primary" className={researchStyles.sm} onClick={() => void lock.toHandoff(f.id)} disabled={busy} data-testid={`finding-handoff-${f.id}`}>
                Thêm vào ghi chú bàn giao
              </Button>
            )}
            <Button variant="ghost" className={researchStyles.sm} onClick={() => void lock.accept(f.id, "")} disabled={busy} data-testid={`finding-accept-${f.id}`}>
              Chấp nhận
            </Button>
          </div>
        )}
      </div>
    );
  };

  return (
    <>
      <Card data-testid="lock-review-card">
        <div className={researchStyles.body}>
          <div className={researchStyles.head}>
            <h3>Kiểm tra</h3>
            <span className={researchStyles.hint}>máy kiểm và AI rà soát · {state.openCount} mục cần xử lý</span>
          </div>
          <div className={researchStyles.actions} style={{ justifyContent: "flex-start" }}>
            <Button variant="run" onClick={() => setReviewOpen(true)} disabled={busy || !state.scriptReady} data-testid="lock-review-run">
              {reviewed ? "Rà soát lại" : "Rà soát bằng AI"}
            </Button>
            <AiRunPill runPath={reviewPath} onOpen={() => setReviewOpen(true)} testId="lock-review-ai-run" />
            <span className={researchStyles.hint}>
              {reviewed ? "AI so bản lời thoại hiện tại với các mục đã phát hiện." : "AI đọc cả kịch bản một lượt."}
              {!aiAvailable && " Chưa cấu hình AI của hệ thống: chạy bằng extension hoặc thủ công."}
            </span>
          </div>
          <div className={styles.groupChips} role="group" aria-label="Lọc theo nhóm">
            <button
              type="button"
              className={`${styles.groupChip} ${groupFilter === null ? styles.groupChipOn : ""}`}
              aria-pressed={groupFilter === null}
              onClick={() => setGroupFilter(null)}
              data-testid="lock-group-chip-all"
            >
              Tất cả · {state.findings.length}
            </button>
            {groupChips(state.findings).map((chip) => {
              const picked = groupFilter?.has(chip.key) ?? false;
              return (
                <button
                  key={chip.key}
                  type="button"
                  className={`${styles.groupChip} ${picked ? styles.groupChipOn : ""} ${chip.count === 0 ? styles.groupChipEmpty : ""}`}
                  aria-pressed={picked}
                  onClick={() => setGroupFilter((current) => toggleGroup(current, chip.key))}
                  data-testid={`lock-group-chip-${chip.key}`}
                >
                  {chip.label} · {chip.count}
                </button>
              );
            })}
          </div>
          <div className={styles.findings}>{state.findings.filter((f) => groupFilter === null || groupFilter.has(f.group)).map(row)}</div>
        </div>
      </Card>

      <Card data-testid="lock-notes-card">
        <div className={researchStyles.body}>
          <h3>Ghi chú rà soát</h3>
          <span className={researchStyles.hint}>AI rà soát viết; bạn thêm ghi chú của mình. Lưu cùng phiên bản kịch bản.</span>
          <div className={styles.notes}>
            {state.aiNotes.map((n, i) => (
              <div className={styles.noteLine} key={`ai-${i}`}>
                AI: {n}
              </div>
            ))}
            {state.myNotes.map((n, i) => (
              <div className={styles.noteLine} key={`me-${i}`}>
                Bạn: {n}
              </div>
            ))}
          </div>
          <FormField label="Ghi chú của bạn">
            <TextArea value={note} onChange={(e) => setNote(e.target.value)} rows={2} placeholder="Ví dụ: beat 2 có thể rút ngắn" data-testid="lock-note-input" />
          </FormField>
          <div>
            <Button
              variant="primary"
              className={researchStyles.sm}
              onClick={() => void lock.addNote(note).then((ok) => ok && setNote(""))}
              disabled={busy || note.trim() === ""}
              data-testid="lock-note-add"
            >
              Thêm ghi chú
            </Button>
          </div>
        </div>
      </Card>

      <LockApplyFixDialog
        projectId={projectId}
        target={applyTarget}
        lockedVersion={state.lockedVersion}
        onClose={() => setApplyTarget(null)}
        onConfirm={(target) => {
          setApplyTarget(null);
          setApplyingId(target.id);
          void lock.applyFix(target.id, target.line).finally(() => setApplyingId(null));
        }}
      />

      <AiRunDialog
        open={reviewOpen}
        onClose={() => setReviewOpen(false)}
        title={reviewed ? "Rà soát lại kịch bản" : "Rà soát kịch bản"}
        runPath={reviewPath}
        describe={() => describeAiRequest((external) => reviewScript(projectId, { external }))}
        noNote
        renderPreview={(p) => <LockRunPreview kind="review" preview={p} />}
        impact={
          <p className={researchStyles.hint}>
            AI so bản lời thoại hiện tại với các mục đã phát hiện: mục đã hết thì đánh dấu đã sửa, mục mới thì thêm vào.
          </p>
        }
        onApplied={lock.reload}
        testId="lock-review-dialog"
      />
    </>
  );
}
