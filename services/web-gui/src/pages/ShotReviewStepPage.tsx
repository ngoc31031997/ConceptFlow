import { useCallback, useContext, useState } from "react";
import { Navigate, useNavigate, useParams } from "react-router-dom";
import type { ShotReviewIssue, ShotReviewState } from "../api/client";
import { AiRunsProvider } from "../components/airun/AiRunsContext";
import { ShotRunQueueProvider } from "../components/animationproduction/ShotRunQueue";
import { AppShell } from "../components/AppShell";
import { countChip } from "../components/assetdesign/AssetDesignBlocks";
import researchStyles from "../components/research/research.module.css";
import { FixDialog, IssueActDialog, IssueDialog, type IssueAct } from "../components/shotreview/IssueDialogs";
import { ShotReviewChecksBlock, ShotReviewLockBlock } from "../components/shotreview/ShotReviewChecksLockBlocks";
import { ShotReviewInputsBlock } from "../components/shotreview/ShotReviewInputsBlock";
import { ShotReviewIssuesBlock } from "../components/shotreview/ShotReviewIssuesBlock";
import { blocking, inputsFine, issuesOf, sectionStates, unclosed } from "../components/shotreview/shotReviewModel";
import { ShotReviewShotsBlock } from "../components/shotreview/ShotReviewShotsBlock";
import type { StepStripProps } from "../components/StepStrip";
import { StoryboardSection } from "../components/storyboard/StoryboardSection";
import { Button } from "../components/ui";
import { WizardNav } from "../components/WizardNav";
import { ProjectDraftContext } from "../context/ProjectDraftContext";
import { useProjectFlow } from "../context/ProjectFlowContext";
import { useShotReview } from "../hooks/useShotReview";
import {
  FLOW_VIEW,
  VIEW_SHOT_REVIEW,
  animationFixRoute,
  animationProductionRoute,
  editManifestRoute,
  readOnlyReason,
  screenRoute,
} from "../utils/flow";
import { revealElement } from "../utils/revealElement";

const SUBTITLE =
  "Xem từng shot đã render ở bước 16, ghi issue và cách sửa, quyết định duyệt. Shot cần sửa quay lại bước 16 để render lại.";

const ROLE =
  "Máy đo mp4 và AI (đọc chữ và số đo) gợi ý issue; bạn xem từng shot, quyết định rồi chốt shot-review.json cho bước dựng.";

/** Which dialog of the page is open. */
type OpenDialog =
  | { kind: "issue"; issue: ShotReviewIssue | null; shotId: string }
  | { kind: "act"; act: IssueAct; issue: ShotReviewIssue }
  | { kind: "fix"; shotId: string; issueId: string | null };

/** Where the step stands and what comes next, for the line under the heading. */
function stripOf(s: ShotReviewState): StepStripProps {
  if (s.status === "locked") {
    return { tone: "ok", label: `Đã chốt v${s.locked_version}`, message: "Tiếp theo: dựng và compositing." };
  }
  if (!s.can_run) return { tone: "todo", label: "Chưa chạy được", message: s.run_blocker };
  if (s.status === "empty") return { tone: "todo", label: "Chưa có bản nháp", message: "Tạo bản nháp từ input." };
  if (s.inputs.some((i) => i.state === "stale")) {
    return { tone: "wait", label: "Input đã đổi", message: "Dùng bản mới rồi xem lại shot có render mới." };
  }
  if (s.review_running.length > 0) {
    return { tone: "wait", label: "AI đang chạy", message: `AI đang rà ${s.review_running.join(", ")}.` };
  }
  if (s.error_count > 0) {
    return { tone: "wait", label: "Có lỗi kiểm", message: `${s.error_count} lỗi phải sửa trước khi chốt.` };
  }
  const reviewed = s.shots.filter((x) => x.decision !== "pending").length;
  return {
    tone: "wait",
    label: `Bản nháp v${s.version}`,
    message: `${reviewed}/${s.shots.length} shot đã có quyết định.`,
  };
}

/**
 * Step 17 of the 21-step flow: review of the rendered shots. Nothing is rendered or changed here:
 * the Creator records issues and decisions, sends a shot back to step 16 to be fixed, and locks
 * shot-review.json.
 */
export function ShotReviewStepPage() {
  const params = useParams<{ id?: string }>();
  const draft = useContext(ProjectDraftContext);
  const flow = useProjectFlow();
  const navigate = useNavigate();
  const projectId = params.id ?? draft.projectId;
  const review = useShotReview(projectId);
  const [toggled, setToggled] = useState<ReadonlySet<number>>(new Set());
  const [dialog, setDialog] = useState<OpenDialog | null>(null);

  const toggle = useCallback((i: number) => {
    setToggled((prev) => {
      const next = new Set(prev);
      if (next.has(i)) next.delete(i);
      else next.add(i);
      return next;
    });
  }, []);

  if (!projectId) return <Navigate to="/" replace />;

  const state = review.state;
  const readOnly = !flow.editable;
  const states = state ? sectionStates(state) : [];
  const close = () => setDialog(null);

  /** A done block starts folded and an open one starts open; the Creator's click flips it. */
  const section = (i: number) => {
    const st = states[i] ?? "locked";
    const open = st !== "done";
    return {
      number: i + 1,
      state: st,
      note: st === "locked" ? "Tạo bản nháp từ input trước." : undefined,
      expanded: toggled.has(i) ? !open : open,
      onToggle: () => toggle(i),
    };
  };

  const openStep = (step: number) => {
    const view = FLOW_VIEW[step - 1];
    if (view) navigate(screenRoute(view, projectId));
  };
  const reveal = (block: "shots" | "issues", elementId: string) => {
    const i = block === "shots" ? 1 : 2;
    if (!section(i).expanded) toggle(i);
    revealElement(elementId, "center");
  };
  const next = () => navigate(editManifestRoute(projectId));
  const issues = state ? issuesOf(state) : [];
  const openCount = issues.filter(unclosed).length;
  const blockCount = issues.filter(blocking).length;
  const count = (d: string) => state?.shots.filter((s) => s.decision === d).length ?? 0;

  return (
    <div data-testid="shot-review-page">
      <AppShell
        viewStep={VIEW_SHOT_REVIEW}
        wide
        title="Review shot & sửa"
        subtitle={SUBTITLE}
        role={ROLE}
        strip={state ? stripOf(state) : undefined}
      >
        {readOnly && flow.status && (
          <p className={researchStyles.banner} role="status" data-testid="sr-read-only">
            {readOnlyReason(flow.status)}
          </p>
        )}
        {review.loadError && (
          <>
            <p className={researchStyles.error} role="alert" data-testid="sr-load-error">
              Không tải được bước Review shot: {review.loadError}
            </p>
            <div className={researchStyles.actions}>
              <Button variant="ghost" onClick={() => void review.reload()} data-testid="sr-reload">
                Tải lại
              </Button>
            </div>
          </>
        )}
        {!state && !review.loadError && (
          <p className={researchStyles.hint} role="status">
            Đang tải…
          </p>
        )}
        {state && (
          <div className={researchStyles.body}>
            <AiRunsProvider projectId={projectId} step="visual_shot_review" service="visual">
              <ShotRunQueueProvider state={state}>
                <StoryboardSection
                  {...section(0)}
                  title="Input"
                  intro="Phiên bản đang dùng của từng tài liệu đầu vào. Bước này chỉ chạy khi bước 16 đã chốt."
                  chip={countChip(
                    inputsFine(state),
                    `${state.inputs.filter((i) => i.state === "locked").length}/${state.inputs.length} đã chốt`,
                    "sr-chip-inputs",
                  )}
                  testId="sr-section-inputs"
                >
                  <ShotReviewInputsBlock review={review} state={state} readOnly={readOnly} onOpenStep={openStep} />
                </StoryboardSection>
                <StoryboardSection
                  {...section(1)}
                  title="Shot"
                  intro="Bấm khung hình để xem video, chọn quyết định cho từng shot, hoặc duyệt một lần mọi shot chưa xem bằng nút trên cùng. Chọn shot cho AI rà ở ô dưới mỗi khung; nút AI nằm dưới danh sách."
                  chip={countChip(
                    state.shots.length > 0 && count("pending") === 0,
                    `${count("approve")} duyệt · ${count("revise")} cần sửa · ${count("blocked")} bị chặn · ${count("pending")} chưa xem`,
                    "sr-chip-shots",
                  )}
                  testId="sr-section-shots"
                >
                  <ShotReviewShotsBlock
                    review={review}
                    state={state}
                    projectId={projectId}
                    readOnly={readOnly}
                    onAddIssue={(shotId) => setDialog({ kind: "issue", issue: null, shotId })}
                    onFix={(shotId) => setDialog({ kind: "fix", shotId, issueId: null })}
                  />
                </StoryboardSection>
                <StoryboardSection
                  {...section(2)}
                  title="Issue"
                  intro="Mỗi issue có mức, mô tả, cách sửa và trạng thái. Issue critical/major chưa đóng chặn chốt. Đây là nội dung của shot-review-log.csv."
                  chip={countChip(blockCount === 0, `${openCount} mở · ${blockCount} chặn`, "sr-chip-issues")}
                  testId="sr-section-issues"
                >
                  <ShotReviewIssuesBlock
                    review={review}
                    state={state}
                    readOnly={readOnly}
                    onAdd={() => setDialog({ kind: "issue", issue: null, shotId: state.shots[0]?.shot_id ?? "" })}
                    onEdit={(issue) => setDialog({ kind: "issue", issue, shotId: issue.shot_id })}
                    onFix={(issue) => setDialog({ kind: "fix", shotId: issue.shot_id, issueId: issue.issue_id })}
                    onAct={(act, issue) => setDialog({ kind: "act", act, issue })}
                  />
                </StoryboardSection>
                <StoryboardSection
                  {...section(3)}
                  title="Máy kiểm"
                  intro="Luật tất định chạy mỗi lần lưu. “Lỗi” và “Chưa xong” chặn chốt; cảnh báo không chặn."
                  chip={countChip(
                    state.error_count === 0,
                    `${state.error_count} lỗi · ${state.pending_count} chưa xong · ${state.warning_count} cảnh báo`,
                    "sr-chip-checks",
                  )}
                  testId="sr-section-checks"
                >
                  <ShotReviewChecksBlock state={state} onReveal={reveal} />
                </StoryboardSection>
                <StoryboardSection
                  {...section(4)}
                  title="Chốt"
                  intro="Chốt tạo bản cố định của shot-review.json; bước 18 chỉ nhận các shot trong approved_shots."
                  chip={countChip(
                    state.status === "locked" || state.can_lock,
                    state.status === "locked"
                      ? `Đã chốt v${state.locked_version}`
                      : state.can_lock
                        ? "Sẵn sàng chốt"
                        : "Chưa chốt",
                    "sr-chip-lock",
                  )}
                  testId="sr-section-lock"
                >
                  <ShotReviewLockBlock
                    review={review}
                    state={state}
                    projectId={projectId}
                    readOnly={readOnly}
                    onLockChanged={flow.refetch}
                    onNext={next}
                  />
                </StoryboardSection>
              </ShotRunQueueProvider>
            </AiRunsProvider>
            {dialog?.kind === "issue" && (
              <IssueDialog
                review={review}
                state={state}
                issue={dialog.issue}
                shotId={dialog.shotId}
                onClose={close}
              />
            )}
            {dialog?.kind === "act" && (
              <IssueActDialog review={review} act={dialog.act} issue={dialog.issue} onClose={close} />
            )}
            {dialog?.kind === "fix" && (
              <FixDialog
                review={review}
                state={state}
                shotId={dialog.shotId}
                issueId={dialog.issueId}
                onClose={close}
                onFix={(shotId, note) => navigate(animationFixRoute(projectId, shotId, note))}
              />
            )}
          </div>
        )}
      </AppShell>
      <WizardNav
        allowWhenLocked
        hint={
          state?.can_continue
            ? `Đã chốt shot-review ở v${state.locked_version}. Sang Dựng & compositing.`
            : "Chốt shot-review với ít nhất một shot được duyệt để sang bước sau."
        }
        onBack={() => navigate(animationProductionRoute(projectId))}
        onNext={next}
        nextDisabled={!state?.can_continue}
        nextLabel="Sang Dựng & compositing"
        nextTestId="sr-next-step"
      />
    </div>
  );
}
