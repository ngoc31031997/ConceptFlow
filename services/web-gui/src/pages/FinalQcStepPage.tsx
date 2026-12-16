import { useCallback, useContext, useState } from "react";
import { Navigate, useNavigate, useParams } from "react-router-dom";
import type { FinalQcState } from "../api/client";
import { AiRunsProvider } from "../components/airun/AiRunsContext";
import { AppShell } from "../components/AppShell";
import { countChip } from "../components/assetdesign/AssetDesignBlocks";
import { FinalQcChecklistBlock } from "../components/finalqc/FinalQcChecklistBlock";
import { FinalQcContentBlock } from "../components/finalqc/FinalQcContentBlock";
import { FinalQcGateBlock, FinalQcLockBlock } from "../components/finalqc/FinalQcGateLockBlocks";
import { FinalQcInputsBlock } from "../components/finalqc/FinalQcInputsBlock";
import { FinalQcIssuesBlock } from "../components/finalqc/FinalQcIssuesBlock";
import {
  chosenGate,
  gateOf,
  inputsFine,
  issuesOf,
  itemElementId,
  sectionStates,
  type DecisionPick,
} from "../components/finalqc/finalQcModel";
import researchStyles from "../components/research/research.module.css";
import type { StepStripProps } from "../components/StepStrip";
import { StoryboardSection } from "../components/storyboard/StoryboardSection";
import { Button } from "../components/ui";
import { WizardNav } from "../components/WizardNav";
import { ProjectDraftContext } from "../context/ProjectDraftContext";
import { useProjectFlow } from "../context/ProjectFlowContext";
import { useFinalQc } from "../hooks/useFinalQc";
import { FLOW_VIEW, VIEW_FINAL_QC, deliveryRoute, readOnlyReason, screenRoute, soundMixRoute } from "../utils/flow";
import { revealElement } from "../utils/revealElement";

const SUBTITLE = "Kiểm nội dung, hình, âm thanh và kỹ thuật của video cuối trước khi xuất. Chưa đạt thì không sang bước 21.";

const ROLE =
  "Máy đo video cuối và kiểm tất định; AI (đọc chữ) gợi ý đối chiếu claim; bạn xem video, tick, ghi vấn đề và chốt final-qc.json.";

/** The positions of the blocks a button of another block scrolls to. */
const CHECKLIST_BLOCK = 2;

/** Where the step stands and what comes next, for the line under the heading. */
function stripOf(s: FinalQcState): StepStripProps {
  if (s.status === "locked") {
    return s.can_continue
      ? { tone: "ok", label: `Đã chốt v${s.locked_version}`, message: "Tiếp theo: xuất và bàn giao." }
      : { tone: "wait", label: `Đã chốt v${s.locked_version}`, message: "Bước 21 chưa mở: xem lý do ở khối Quyết định." };
  }
  if (!s.can_run) return { tone: "todo", label: "Chưa chạy được", message: s.run_blocker };
  if (s.status === "empty") return { tone: "todo", label: "Chưa có bản nháp", message: "Tạo bản nháp từ input." };
  if (s.measure?.status === "pending" || s.measure?.status === "running") {
    return { tone: "wait", label: "Đang đo", message: "Máy đang đo video cuối." };
  }
  if (s.content_running) return { tone: "wait", label: "AI đang chạy", message: "AI đang đối chiếu nội dung." };
  if (s.inputs.some((i) => i.state === "stale")) {
    return { tone: "wait", label: "Input đã đổi", message: "Dùng bản mới rồi kiểm lại." };
  }
  if (s.error_count > 0) {
    return { tone: "wait", label: "Có lỗi kiểm", message: `${s.error_count} lỗi máy kiểm; xem rồi quyết định ở khối 5.` };
  }
  return {
    tone: "wait",
    label: `Bản nháp v${s.version}`,
    message: `Máy đề xuất: ${gateOf(s.gate).text}. Bạn quyết định và chốt.`,
  };
}

/**
 * Step 20 of the 21-step flow: the final quality control of the video with its final sound. The
 * machine measures the video and checks it by rule, the AI only suggests on the content, and the
 * Creator ticks the rest and locks final-qc.json, which opens step 21.
 */
export function FinalQcStepPage() {
  const params = useParams<{ id?: string }>();
  const draft = useContext(ProjectDraftContext);
  const flow = useProjectFlow();
  const navigate = useNavigate();
  const projectId = params.id ?? draft.projectId;
  const qc = useFinalQc(projectId);
  const [toggled, setToggled] = useState<ReadonlySet<number>>(new Set());
  const [pick, setPick] = useState<DecisionPick | null>(null);

  const toggle = useCallback((i: number) => {
    setToggled((prev) => {
      const next = new Set(prev);
      if (next.has(i)) next.delete(i);
      else next.add(i);
      return next;
    });
  }, []);

  if (!projectId) return <Navigate to="/" replace />;

  const state = qc.state;
  const readOnly = !flow.editable;
  const states = state ? sectionStates(state) : [];
  const gate = state ? chosenGate(state, pick) : null;
  const decided = state?.status === "locked" ? state.gate : gate;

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
  const reveal = (itemId: string) => {
    if (!section(CHECKLIST_BLOCK).expanded) toggle(CHECKLIST_BLOCK);
    revealElement(itemElementId(itemId), "center");
  };
  const next = () => navigate(deliveryRoute(projectId));
  const issues = state ? issuesOf(state) : [];
  const openIssues = issues.filter((i) => i.status === "open").length;

  return (
    <div data-testid="final-qc-page">
      <AppShell
        viewStep={VIEW_FINAL_QC}
        wide
        title="QC cuối"
        subtitle={SUBTITLE}
        role={ROLE}
        strip={state ? stripOf(state) : undefined}
      >
        {readOnly && flow.status && (
          <p className={researchStyles.banner} role="status" data-testid="fq-read-only">
            {readOnlyReason(flow.status)}
          </p>
        )}
        {qc.loadError && (
          <>
            <p className={researchStyles.error} role="alert" data-testid="fq-load-error">
              Không tải được bước QC cuối: {qc.loadError}
            </p>
            <div className={researchStyles.actions}>
              <Button variant="ghost" onClick={() => void qc.reload()} data-testid="fq-reload">
                Tải lại
              </Button>
            </div>
          </>
        )}
        {!state && !qc.loadError && (
          <p className={researchStyles.hint} role="status">
            Đang tải…
          </p>
        )}
        {state && (
          <div className={researchStyles.body}>
            <AiRunsProvider projectId={projectId} step="visual_final_qc" service="visual">
              <StoryboardSection
                {...section(0)}
                title="Input"
                intro="Phiên bản đang dùng của từng tài liệu. QC chạy trên video cuối của bản đã chốt ở bước 19."
                chip={countChip(
                  inputsFine(state),
                  `${state.inputs.filter((i) => i.state === "locked").length}/${state.inputs.length} đã chốt`,
                  "fq-chip-inputs",
                )}
                testId="fq-section-inputs"
              >
                <FinalQcInputsBlock qc={qc} state={state} readOnly={readOnly} onOpenStep={openStep} />
              </StoryboardSection>
              <StoryboardSection
                {...section(1)}
                title="Đối chiếu nội dung"
                intro="AI đọc lời đọc của kịch bản chốt và đối chiếu từng claim khoa học với dữ kiện nghiên cứu. Chỉ gợi ý; bạn là người tick ở mục C-01 và C-02."
                chip={countChip(
                  !!state.document?.content_review,
                  state.document?.content_review
                    ? `${state.document.content_review.counts.match} khớp · ${state.document.content_review.counts.check + state.document.content_review.counts.unsupported} cần xem`
                    : "chưa chạy",
                  "fq-chip-content",
                )}
                testId="fq-section-content"
              >
                <FinalQcContentBlock qc={qc} state={state} projectId={projectId} readOnly={readOnly} />
              </StoryboardSection>
              <StoryboardSection
                {...section(2)}
                title="Danh mục kiểm"
                intro="Mục máy kiểm hiện số đo so với ngưỡng và không tick được; mục máy báo không đạt thì bạn bấm “Chấp nhận” để chấp nhận ngay. Mục AI gợi ý và mục Creator chờ bạn tick sau khi xem video."
                chip={countChip(
                  state.error_count === 0 && state.pending_count === 0,
                  `${state.error_count} lỗi · ${state.pending_count} chưa xong · ${state.warning_count} cảnh báo`,
                  "fq-chip-checklist",
                )}
                testId="fq-section-checklist"
              >
                <FinalQcChecklistBlock qc={qc} state={state} readOnly={readOnly} />
              </StoryboardSection>
              <StoryboardSection
                {...section(3)}
                title="Vấn đề"
                intro="Mỗi vấn đề có mức, cách sửa và nút mở đúng bước cần sửa. Vấn đề còn mở thì máy đề xuất không đạt; vấn đề ở mức nào cũng chấp nhận được bằng một lần bấm."
                chip={countChip(openIssues === 0, openIssues === 0 ? "không còn mở" : `${openIssues} còn mở`, "fq-chip-issues")}
                testId="fq-section-issues"
              >
                <FinalQcIssuesBlock qc={qc} state={state} readOnly={readOnly} onOpenStep={openStep} />
              </StoryboardSection>
              <StoryboardSection
                {...section(4)}
                title="Quyết định QC"
                intro="Máy đề xuất “Đạt” khi mọi mục bắt buộc đạt và không còn lỗi mở, “Đạt kèm ghi chú” khi mọi lỗi còn lại đã được chấp nhận, còn lại “Không đạt”. Bạn là người quyết định cuối và có thể chọn khác đề xuất."
                chip={countChip(
                  decided === "pass" || decided === "pass_with_notes",
                  decided ? gateOf(decided).text : "chưa chọn",
                  "fq-chip-gate",
                )}
                testId="fq-section-gate"
              >
                <FinalQcGateBlock
                  state={state}
                  gate={gate}
                  readOnly={readOnly}
                  onPick={(g) => setPick({ version: state.version, gate: g })}
                  onReveal={reveal}
                  onNext={next}
                />
              </StoryboardSection>
              <StoryboardSection
                {...section(5)}
                title="Chốt"
                intro="Chốt tạo bản cố định của final-qc.json và mở bước 21."
                chip={countChip(
                  state.status === "locked" || state.can_lock,
                  state.status === "locked"
                    ? `Đã chốt v${state.locked_version}`
                    : state.can_lock
                      ? "Sẵn sàng chốt"
                      : "Chưa chốt",
                  "fq-chip-lock",
                )}
                testId="fq-section-lock"
              >
                <FinalQcLockBlock
                  qc={qc}
                  state={state}
                  gate={gate}
                  projectId={projectId}
                  readOnly={readOnly}
                  onLockChanged={flow.refetch}
                />
              </StoryboardSection>
            </AiRunsProvider>
          </div>
        )}
      </AppShell>
      <WizardNav
        allowWhenLocked
        hint={
          state?.can_continue
            ? `Đã chốt final-qc ở v${state.locked_version}. Sang Xuất & bàn giao.`
            : "Chốt final-qc với quyết định “Đạt” hoặc “Đạt kèm ghi chú” để sang bước sau."
        }
        onBack={() => navigate(soundMixRoute(projectId))}
        onNext={next}
        nextDisabled={!state?.can_continue}
        nextLabel="Sang Xuất & bàn giao"
        nextTestId="fq-next-step"
      />
    </div>
  );
}
