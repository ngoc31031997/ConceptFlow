import { useCallback, useContext, useState } from "react";
import { Navigate, useNavigate, useParams } from "react-router-dom";
import type { AnimaticState } from "../api/client";
import { AiRunsProvider } from "../components/airun/AiRunsContext";
import { AnimaticChecksBlock } from "../components/animatic/AnimaticChecksBlock";
import { AnimaticInputsBlock } from "../components/animatic/AnimaticInputsBlock";
import { AnimaticIssuesBlock } from "../components/animatic/AnimaticIssuesBlock";
import { AnimaticLockBlock } from "../components/animatic/AnimaticLockBlock";
import { AnimaticPlayerBlock, type SeekRequest } from "../components/animatic/AnimaticPlayerBlock";
import {
  buildInProgress,
  documentInputs,
  fileName,
  inputsFine,
  inputsMissing,
  issueRowId,
  openIssueCount,
  sectionStates,
  voiceBox,
} from "../components/animatic/animaticModel";
import { AppShell } from "../components/AppShell";
import { countChip } from "../components/assetdesign/AssetDesignBlocks";
import { sec } from "../components/motion/motionModel";
import researchStyles from "../components/research/research.module.css";
import type { StepStripProps } from "../components/StepStrip";
import storyboardStyles from "../components/storyboard/storyboard.module.css";
import { StoryboardSection } from "../components/storyboard/StoryboardSection";
import { Button } from "../components/ui";
import { WizardNav } from "../components/WizardNav";
import { ProjectDraftContext } from "../context/ProjectDraftContext";
import { useProjectFlow } from "../context/ProjectFlowContext";
import { useAnimaticReview } from "../hooks/useAnimaticReview";
import {
  FLOW_VIEW,
  VIEW_ANIMATIC,
  assetProductionRoute,
  screenRoute,
  lockRoute,
  motionRoute,
  readOnlyReason,
  storyboardRoute,
  visualConceptRoute,
} from "../utils/flow";
import { revealElement } from "../utils/revealElement";

const SUBTITLE =
  "Ghép khung shot với giọng đọc theo motion-spec, xem cả mạch, ghi vấn đề và quyết định duyệt tiền kỳ.";

const ROLE =
  "Máy dựng animatic từ khung storyboard và giọng đọc, bạn xem cả mạch, ghi vấn đề theo shot rồi chốt animatic-review.json; chỉ bản duyệt mới mở bước 15.";

/** The screen of the step that locks each input of step 14. */
const STEP_ROUTES: Record<number, (projectId: string) => string> = {
  7: lockRoute,
  8: visualConceptRoute,
  11: (id) => storyboardRoute(id),
  13: motionRoute,
};

/** Where the step stands and what comes next, for the line under the heading. */
function stripOf(s: AnimaticState): StepStripProps {
  if (s.status === "locked") {
    return s.can_continue
      ? {
          tone: "ok",
          label: `Đã chốt v${s.locked_version}`,
          message: "Tiền kỳ đã duyệt. Tiếp theo: sản xuất hình.",
        }
      : {
          tone: "wait",
          label: `Đã chốt v${s.locked_version}`,
          message: "Tiền kỳ chưa duyệt. Sửa theo vấn đề rồi mở khoá để duyệt lại.",
        };
  }
  if (inputsMissing(s)) return { tone: "todo", label: "Chưa chạy được", message: s.build_blocker };
  if (s.status === "empty")
    return { tone: "todo", label: "Chưa có bản nháp", message: "Tạo bản nháp từ input." };
  if (documentInputs(s).some((i) => i.state === "stale"))
    return {
      tone: "wait",
      label: "Input đã đổi",
      message: "Dùng bản input mới rồi dựng lại animatic.",
    };
  if (buildInProgress(s))
    return { tone: "run", label: "Đang dựng animatic", message: "Màn tự cập nhật khi dựng xong." };
  if (voiceBox(s)?.state === "reading")
    return {
      tone: "run",
      label: "Đang tạo giọng đọc",
      message: "Dựng animatic khi giọng đọc đủ câu.",
    };
  if (!s.document?.animatic)
    return { tone: "wait", label: "Chưa có animatic", message: "Dựng animatic để xem cả mạch." };
  if (s.error_count > 0)
    return { tone: "wait", label: `${s.error_count} lỗi kiểm`, message: "Sửa lỗi kiểm rồi chốt." };
  return {
    tone: "wait",
    label: `Bản nháp v${s.version}`,
    message: "Xem animatic, ghi vấn đề rồi quyết định duyệt tiền kỳ.",
  };
}

/** The chip of the Inputs block: how many documents are locked. */
function inputsChip(s: AnimaticState) {
  const docs = documentInputs(s);
  const locked = docs.filter((i) => i.state === "locked").length;
  const text = `${locked}/${docs.length} đã chốt`;
  return countChip(inputsFine(s), text, "an-chip-inputs");
}

/** The chip of the Animatic block: the file and its length, or where the build stands. */
function animaticChip(s: AnimaticState) {
  const built = s.document?.animatic ?? null;
  if (buildInProgress(s)) return countChip(false, "Đang dựng", "an-chip-animatic");
  if (!built) return countChip(false, "Chưa dựng", "an-chip-animatic");
  return countChip(
    true,
    `${fileName(built.animatic_path)} · ${sec(built.duration_seconds)}`,
    "an-chip-animatic",
  );
}

/** The chip of the Issues block: how many issues are still open. */
function issuesChip(s: AnimaticState) {
  const open = openIssueCount(s.document);
  return countChip(open === 0, `${open} mở`, "an-chip-issues");
}

/** The chip of the Checks block: how many errors and warnings the draft has. */
function checksChip(s: AnimaticState) {
  const text =
    s.error_count > 0
      ? `${s.error_count} lỗi · ${s.warning_count} cảnh báo`
      : s.warning_count > 0
        ? `Không có lỗi · ${s.warning_count} cảnh báo`
        : "Không có lỗi";
  return countChip(s.error_count === 0, text, "an-chip-checks");
}

/** The chip of the Lock block: the locked version and its decision, or whether it can lock. */
function lockChip(s: AnimaticState) {
  if (s.status === "locked") {
    return countChip(
      s.can_continue,
      `Đã chốt v${s.locked_version} · ${s.can_continue ? "đã duyệt" : "cần sửa"}`,
      "an-chip-lock",
    );
  }
  return countChip(s.can_lock, s.can_lock ? "Sẵn sàng chốt" : "Chưa chốt", "an-chip-lock");
}

/**
 * Step 14 of the 21-step flow: animatic and pre-production review. From the locked motion-spec,
 * the storyboard frames and the narration voice-over (each line read with the project voice),
 * the machine builds an animatic mp4; the Creator watches it shot by shot before the review
 * decides whether production may start.
 */
export function AnimaticStepPage() {
  const params = useParams<{ id?: string }>();
  const draft = useContext(ProjectDraftContext);
  const flow = useProjectFlow();
  const navigate = useNavigate();
  const projectId = params.id ?? draft.projectId;
  const animatic = useAnimaticReview(projectId);
  const [toggled, setToggled] = useState<ReadonlySet<number>>(new Set());
  const [seekTo, setSeekTo] = useState<SeekRequest | null>(null);

  const toggle = useCallback((i: number) => {
    setToggled((prev) => {
      const next = new Set(prev);
      if (next.has(i)) next.delete(i);
      else next.add(i);
      return next;
    });
  }, []);

  if (!projectId) return <Navigate to="/" replace />;

  const state = animatic.state;
  const readOnly = !flow.editable;
  const states = state ? sectionStates(state) : [];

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

  /** Opens a block when it is folded; leaves it alone when it is already open. */
  const openSection = (i: number) => {
    if (!section(i).expanded) toggle(i);
  };

  /** Plays the animatic from a shot, opening the Animatic block first. */
  const seekShot = (shotId: string) => {
    openSection(1);
    setSeekTo((prev) => ({ shotId, n: (prev?.n ?? 0) + 1 }));
  };

  return (
    <div data-testid="animatic-page">
      <AppShell
        viewStep={VIEW_ANIMATIC}
        wide
        title="Animatic & duyệt tiền kỳ"
        subtitle={SUBTITLE}
        role={ROLE}
        strip={state ? stripOf(state) : undefined}
      >
        {readOnly && flow.status && (
          <p className={researchStyles.banner} role="status" data-testid="an-read-only">
            {readOnlyReason(flow.status)}
          </p>
        )}
        {!state && animatic.loadError && (
          <>
            <p className={researchStyles.error} role="alert" data-testid="an-load-error">
              Không tải được bước Animatic & duyệt tiền kỳ: {animatic.loadError}
            </p>
            <div className={researchStyles.actions}>
              <Button
                variant="ghost"
                onClick={() => void animatic.reload()}
                data-testid="an-reload"
              >
                Tải lại
              </Button>
            </div>
          </>
        )}
        {!state && !animatic.loadError && (
          <p className={researchStyles.hint} role="status">
            Đang tải…
          </p>
        )}
        {state && (
          <div className={researchStyles.body}>
            <StoryboardSection
              {...section(0)}
              title="Input"
              intro="Phiên bản đang dùng của từng tài liệu đầu vào. Bước này chỉ chạy khi mọi input bắt buộc đã chốt."
              chip={inputsChip(state)}
              testId="an-section-inputs"
            >
              <AnimaticInputsBlock
                animatic={animatic}
                state={state}
                readOnly={readOnly}
                onOpenStep={(step) => {
                  const route = STEP_ROUTES[step];
                  if (route) navigate(route(projectId));
                }}
              />
            </StoryboardSection>
            <StoryboardSection
              {...section(1)}
              title="Animatic"
              intro="Dựng từ khung tĩnh của storyboard và giọng đọc tạm (máy đọc lời ngay tại đây); mỗi lần dựng là một bản animatic mới."
              chip={animaticChip(state)}
              testId="an-section-animatic"
            >
              <AnimaticPlayerBlock
                animatic={animatic}
                state={state}
                projectId={projectId}
                readOnly={readOnly}
                seekTo={seekTo}
              />
            </StoryboardSection>
            <AiRunsProvider projectId={projectId} step="visual_animatic" service="visual">
              <StoryboardSection
                {...section(2)}
                title="Vấn đề"
                intro="Ghi tay hoặc nhờ AI rà (đọc storyboard, motion-spec, lời đọc) rồi duyệt từng đề xuất. Mỗi vấn đề có nút mở đúng bước cần sửa."
                chip={issuesChip(state)}
                testId="an-section-issues"
              >
                <AnimaticIssuesBlock
                  animatic={animatic}
                  state={state}
                  projectId={projectId}
                  readOnly={readOnly}
                  onOpenStep={(step) => {
                    const view = FLOW_VIEW[step - 1];
                    if (view) navigate(screenRoute(view, projectId));
                  }}
                />
              </StoryboardSection>
            </AiRunsProvider>
            <StoryboardSection
              {...section(3)}
              title="Máy kiểm"
              intro="Luật tất định chạy mỗi lần lưu; lỗi phải sửa trước khi chốt, cảnh báo thì không chặn."
              chip={checksChip(state)}
              testId="an-section-checks"
            >
              <AnimaticChecksBlock
                animatic={animatic}
                state={state}
                readOnly={readOnly}
                onSeek={seekShot}
                onOpenMotion={(shotId) => navigate(motionRoute(projectId, shotId || undefined))}
                onShowInputs={() => {
                  openSection(0);
                  revealElement("an-section-inputs");
                }}
                onShowIssue={(issueId) => {
                  openSection(2);
                  revealElement(issueRowId(issueId), "center");
                }}
              />
            </StoryboardSection>
            <StoryboardSection
              {...section(4)}
              title="Chốt"
              intro={
                <>
                  Chốt tạo bản cố định của{" "}
                  <span className={storyboardStyles.mono}>animatic-review.json</span>; bước sau dùng
                  bản này.
                </>
              }
              chip={lockChip(state)}
              testId="an-section-lock"
            >
              <AnimaticLockBlock
                animatic={animatic}
                state={state}
                projectId={projectId}
                readOnly={readOnly}
                onLockChanged={flow.refetch}
                onNext={() => navigate(assetProductionRoute(projectId))}
              />
            </StoryboardSection>
          </div>
        )}
      </AppShell>
      <WizardNav
        allowWhenLocked
        hint={
          state?.can_continue
            ? `Đã duyệt tiền kỳ ở v${state.locked_version}. Sang Sản xuất hình.`
            : "Chốt animatic-review với quyết định “Duyệt tiền kỳ” để sang bước sau."
        }
        onBack={() => navigate(motionRoute(projectId))}
        onNext={() => navigate(assetProductionRoute(projectId))}
        nextDisabled={!state?.can_continue}
        nextLabel="Sang Sản xuất hình"
        nextTestId="an-next-step"
      />
    </div>
  );
}
