import { useCallback, useContext, useState } from "react";
import { Navigate, useNavigate, useParams } from "react-router-dom";
import type { EditCheck, EditManifestState } from "../api/client";
import { AppShell } from "../components/AppShell";
import { countChip } from "../components/assetdesign/AssetDesignBlocks";
import { EditChecksBlock, EditLockBlock } from "../components/editmanifest/EditChecksLockBlocks";
import { EditInputsBlock } from "../components/editmanifest/EditInputsBlock";
import { EditNarrationBlock } from "../components/editmanifest/EditNarrationBlock";
import { EditPictureBlock } from "../components/editmanifest/EditPictureBlock";
import { EditTimelineBlock } from "../components/editmanifest/EditTimelineBlock";
import { buildCurrent, buildRunning, inputsFine, sectionStates } from "../components/editmanifest/editModel";
import { seconds } from "../components/animationproduction/animationModel";
import researchStyles from "../components/research/research.module.css";
import type { StepStripProps } from "../components/StepStrip";
import { StoryboardSection } from "../components/storyboard/StoryboardSection";
import { Button } from "../components/ui";
import { WizardNav } from "../components/WizardNav";
import { ProjectDraftContext } from "../context/ProjectDraftContext";
import { useProjectFlow } from "../context/ProjectFlowContext";
import { useEditManifest } from "../hooks/useEditManifest";
import { FLOW_VIEW, VIEW_EDIT_MANIFEST, readOnlyReason, screenRoute, shotReviewRoute, soundMixRoute } from "../utils/flow";
import { revealElement } from "../utils/revealElement";

const SUBTITLE =
  "Ghép các shot đã duyệt theo thứ tự, thời điểm và chuyển cảnh, đồng bộ lời dẫn, rồi dựng bản picture lock.";

const ROLE =
  "Máy dựng timeline từ các bản đã chốt; bạn đổi chuyển cảnh, dựng, xem, duyệt và chốt edit-manifest.json cho bước mix âm thanh.";

/** The position of the timeline block among the six blocks. */
const TIMELINE_BLOCK = 2;

/** Where the step stands and what comes next, for the line under the heading. */
function stripOf(s: EditManifestState): StepStripProps {
  if (s.status === "locked") {
    return { tone: "ok", label: `Đã chốt v${s.locked_version}`, message: "Tiếp theo: âm thanh và mix." };
  }
  if (!s.can_run) return { tone: "todo", label: "Chưa chạy được", message: s.run_blocker };
  if (s.status === "empty") return { tone: "todo", label: "Chưa có bản nháp", message: "Tạo bản nháp từ input." };
  if (buildRunning(s)) return { tone: "wait", label: "Đang dựng", message: `Đang dựng picture lock b${s.build?.build_no}.` };
  if (s.inputs.some((i) => i.state === "stale")) {
    return { tone: "wait", label: "Input đã đổi", message: "Dùng bản mới rồi dựng lại picture lock." };
  }
  if (s.error_count > 0) {
    return { tone: "wait", label: "Có lỗi kiểm", message: `${s.error_count} lỗi phải sửa trước khi chốt.` };
  }
  return {
    tone: "wait",
    label: `Bản nháp v${s.version}`,
    message: s.can_lock ? "Sẵn sàng chốt." : "Dựng picture lock, xem rồi duyệt.",
  };
}

/**
 * Step 18 of the 21-step flow: the approved shots are joined with the narration into the picture
 * lock. The Creator only changes transitions, builds, watches, approves and locks.
 */
export function EditManifestStepPage() {
  const params = useParams<{ id?: string }>();
  const draft = useContext(ProjectDraftContext);
  const flow = useProjectFlow();
  const navigate = useNavigate();
  const projectId = params.id ?? draft.projectId;
  const edit = useEditManifest(projectId);
  const [toggled, setToggled] = useState<ReadonlySet<number>>(new Set());
  const [note, setNote] = useState("");

  const toggle = useCallback((i: number) => {
    setToggled((prev) => {
      const next = new Set(prev);
      if (next.has(i)) next.delete(i);
      else next.add(i);
      return next;
    });
  }, []);

  if (!projectId) return <Navigate to="/" replace />;

  const state = edit.state;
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

  const openStep = (step: number) => {
    const view = FLOW_VIEW[step - 1];
    if (view) navigate(screenRoute(view, projectId));
  };
  const reveal = (check: EditCheck) => {
    if (!section(TIMELINE_BLOCK).expanded) toggle(TIMELINE_BLOCK);
    revealElement(`ed-clip-${check.shot_id}`, "center");
  };
  const next = () => navigate(soundMixRoute(projectId));

  return (
    <div data-testid="edit-manifest-page">
      <AppShell
        viewStep={VIEW_EDIT_MANIFEST}
        wide
        title="Dựng & compositing"
        subtitle={SUBTITLE}
        role={ROLE}
        strip={state ? stripOf(state) : undefined}
      >
        {readOnly && flow.status && (
          <p className={researchStyles.banner} role="status" data-testid="ed-read-only">
            {readOnlyReason(flow.status)}
          </p>
        )}
        {edit.loadError && (
          <>
            <p className={researchStyles.error} role="alert" data-testid="ed-load-error">
              Không tải được bước Dựng & compositing: {edit.loadError}
            </p>
            <div className={researchStyles.actions}>
              <Button variant="ghost" onClick={() => void edit.reload()} data-testid="ed-reload">
                Tải lại
              </Button>
            </div>
          </>
        )}
        {!state && !edit.loadError && (
          <p className={researchStyles.hint} role="status">
            Đang tải…
          </p>
        )}
        {state && (
          <div className={researchStyles.body}>
            <StoryboardSection
              {...section(0)}
              title="Input"
              intro="Phiên bản đang dùng của từng tài liệu đầu vào. Bước này chỉ chạy khi bước 17 đã chốt."
              chip={countChip(
                inputsFine(state),
                `${state.inputs.filter((i) => i.state === "locked").length}/${state.inputs.length} đã chốt`,
                "ed-chip-inputs",
              )}
              testId="ed-section-inputs"
            >
              <EditInputsBlock edit={edit} state={state} readOnly={readOnly} onOpenStep={openStep} />
            </StoryboardSection>
            <StoryboardSection
              {...section(1)}
              title="Lời dẫn chính thức"
              intro="Máy đọc sẵn từng câu của kịch bản và đặt đúng mốc đã duyệt ở animatic. Bạn làm: kiểm đủ câu và xem câu nào rơi vào shot nào; thiếu câu thì bấm “Đọc câu còn thiếu”. Nghe cả bài ở khối Picture lock sau khi dựng."
              chip={countChip(
                state.narration_state.state === "ready",
                `${state.narration_state.lines_ready}/${state.narration_state.lines_total} câu`,
                "ed-chip-narration",
              )}
              testId="ed-section-narration"
            >
              <EditNarrationBlock edit={edit} state={state} readOnly={readOnly} />
            </StoryboardSection>
            <StoryboardSection
              {...section(TIMELINE_BLOCK)}
              title="Timeline"
              intro="Các shot đã duyệt, theo thứ tự và thời lượng của motion-spec (không đổi được ở đây). Bạn làm: bấm “Xem” để xem từng shot, đổi chuyển cảnh giữa hai shot nếu muốn. Không cần đổi gì thì sang khối Picture lock."
              chip={countChip(
                state.clips.every((c) => c.approved),
                `${state.clips.length} shot · ${seconds(state.document?.timeline.total_seconds ?? 0)}`,
                "ed-chip-timeline",
              )}
              testId="ed-section-timeline"
            >
              <EditTimelineBlock edit={edit} state={state} readOnly={readOnly} note={note} onNote={setNote} />
            </StoryboardSection>
            <StoryboardSection
              {...section(3)}
              title="Picture lock"
              intro="Toàn bộ timeline cùng lời dẫn thành một video; bạn xem và duyệt bản này."
              chip={countChip(
                state.status === "locked" || buildCurrent(state),
                buildRunning(state)
                  ? "đang dựng"
                  : state.document?.build
                    ? `b${state.document.build.build_no}`
                    : "chưa dựng",
                "ed-chip-picture",
              )}
              testId="ed-section-picture"
            >
              <EditPictureBlock
                edit={edit}
                state={state}
                projectId={projectId}
                readOnly={readOnly}
                note={note}
                onNote={setNote}
              />
            </StoryboardSection>
            <StoryboardSection
              {...section(4)}
              title="Máy kiểm"
              intro="Luật tất định chạy mỗi lần đọc và lưu. “Lỗi” và “Chưa xong” chặn chốt; cảnh báo không chặn."
              chip={countChip(
                state.error_count === 0,
                `${state.error_count} lỗi · ${state.pending_count} chưa xong · ${state.warning_count} cảnh báo`,
                "ed-chip-checks",
              )}
              testId="ed-section-checks"
            >
              <EditChecksBlock state={state} onReveal={reveal} />
            </StoryboardSection>
            <StoryboardSection
              {...section(5)}
              title="Chốt"
              intro="Chốt tạo bản cố định của edit-manifest.json cho bước 19."
              chip={countChip(
                state.status === "locked" || state.can_lock,
                state.status === "locked"
                  ? `Đã chốt v${state.locked_version}`
                  : state.can_lock
                    ? "Sẵn sàng chốt"
                    : "Chưa chốt",
                "ed-chip-lock",
              )}
              testId="ed-section-lock"
            >
              <EditLockBlock
                edit={edit}
                state={state}
                projectId={projectId}
                readOnly={readOnly}
                onLockChanged={flow.refetch}
                onNext={next}
              />
            </StoryboardSection>
          </div>
        )}
      </AppShell>
      <WizardNav
        allowWhenLocked
        hint={
          state?.can_continue
            ? `Đã chốt edit-manifest ở v${state.locked_version}. Sang Âm thanh & mix.`
            : "Chốt edit-manifest để sang bước sau."
        }
        onBack={() => navigate(shotReviewRoute(projectId))}
        onNext={next}
        nextDisabled={!state?.can_continue}
        nextLabel="Sang Âm thanh & mix"
        nextTestId="ed-next-step"
      />
    </div>
  );
}
