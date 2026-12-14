import { useCallback, useContext, useState } from "react";
import { Navigate, useNavigate, useParams, useSearchParams } from "react-router-dom";
import type { AnimationProductionState } from "../api/client";
import { AiRunsProvider } from "../components/airun/AiRunsContext";
import {
  AnimationChecksBlock,
  AnimationLockBlock,
} from "../components/animationproduction/AnimationChecksLockBlocks";
import { AnimationInputsBlock } from "../components/animationproduction/AnimationInputsBlock";
import {
  inputsFine,
  needsAi,
  sectionStates,
} from "../components/animationproduction/animationModel";
import styles from "../components/animationproduction/animationProduction.module.css";
import { AnimationShotsBlock } from "../components/animationproduction/AnimationShotsBlock";
import { TimelineEditDialog } from "../components/animationproduction/ShotDialogs";
import { ShotRunQueueProvider } from "../components/animationproduction/ShotRunQueue";
import { AppShell } from "../components/AppShell";
import { countChip } from "../components/assetdesign/AssetDesignBlocks";
import researchStyles from "../components/research/research.module.css";
import type { StepStripProps } from "../components/StepStrip";
import { StoryboardSection } from "../components/storyboard/StoryboardSection";
import storyboardStyles from "../components/storyboard/storyboard.module.css";
import { Button } from "../components/ui";
import { WizardNav } from "../components/WizardNav";
import { ProjectDraftContext } from "../context/ProjectDraftContext";
import { useProjectFlow } from "../context/ProjectFlowContext";
import { useAnimationProduction } from "../hooks/useAnimationProduction";
import {
  FLOW_VIEW,
  VIEW_ANIMATION_PRODUCTION,
  animationFixOf,
  assetProductionRoute,
  readOnlyReason,
  screenRoute,
  shotReviewRoute,
} from "../utils/flow";
import { revealElement } from "../utils/revealElement";

const SUBTITLE =
  "AI điền tham số timeline cho từng action của shot; bộ dựng Remotion ghép cảnh từ khung storyboard, tài nguyên đã chốt ở bước 15 và action của motion-spec, rồi render mp4 từng shot. Không vẽ, không viết code.";

const ROLE =
  "AI điền tham số, máy dựng và kiểm từng shot; bạn xem trước, sửa nếu cần rồi chốt animation-production.json cho bước duyệt shot.";

/** Where the step stands and what comes next, for the line under the heading. */
function stripOf(s: AnimationProductionState): StepStripProps {
  if (s.status === "locked") {
    return {
      tone: "ok",
      label: `Đã chốt v${s.locked_version}`,
      message: "Tiếp theo: review shot và sửa.",
    };
  }
  if (!s.can_run) return { tone: "todo", label: "Chưa chạy được", message: s.run_blocker };
  if (s.status === "empty")
    return { tone: "todo", label: "Chưa có bản nháp", message: "Tạo bản nháp từ input." };
  if (s.inputs.some((i) => i.state === "stale")) {
    return {
      tone: "wait",
      label: "Input đã đổi",
      message: "Dùng bản input mới rồi dựng lại shot bị ảnh hưởng.",
    };
  }
  if (s.shots.some((x) => x.status === "rendering")) {
    return { tone: "wait", label: "Đang render", message: "Màn tự cập nhật khi video xong." };
  }
  const failed = s.shots.filter((x) => x.status === "needs_fix").length;
  if (failed > 0)
    return { tone: "wait", label: `${failed} shot lỗi`, message: "Sửa lỗi rồi dựng lại." };
  return {
    tone: "wait",
    label: `Bản nháp v${s.version}`,
    message: `${s.rendered_count}/${s.total} shot đã render.`,
  };
}

/**
 * Step 16 of the 21-step flow: animation production. The AI only fills the timeline parameters of
 * each shot, previewed before they are applied; a deterministic builder renders the shot. The
 * Creator reviews and edits each shot, then locks animation-production.json.
 */
export function AnimationProductionStepPage() {
  const params = useParams<{ id?: string }>();
  const draft = useContext(ProjectDraftContext);
  const flow = useProjectFlow();
  const navigate = useNavigate();
  const projectId = params.id ?? draft.projectId;
  const animation = useAnimationProduction(projectId);
  const [toggled, setToggled] = useState<ReadonlySet<number>>(new Set());
  const [editing, setEditing] = useState<AnimationProductionState["shots"][number] | null>(null);
  const [search, setSearch] = useSearchParams();
  const fix = animationFixOf(search);
  /** The shot's AI dialog opens on the fix note once; closing it does not bring it back. */
  const [fixOpened, setFixOpened] = useState(false);
  const markFixOpened = useCallback(() => setFixOpened(true), []);

  const toggle = useCallback((i: number) => {
    setToggled((prev) => {
      const next = new Set(prev);
      if (next.has(i)) next.delete(i);
      else next.add(i);
      return next;
    });
  }, []);

  if (!projectId) return <Navigate to="/" replace />;

  const state = animation.state;
  const readOnly = !flow.editable;
  const states = state ? sectionStates(state) : [];

  /** A done block starts folded and an open one starts open; the Creator's click flips it. */
  const section = (i: number) => {
    const st = states[i] ?? "locked";
    // The shot step 17 sent here must be on screen, so its block starts open.
    const open = st !== "done" || (i === 2 && fix !== null);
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
  /** Opens the edit dialog on the shot as it is now; later reloads do not reset what is typed. */
  const openEdit = (shotId: string) =>
    setEditing(state?.shots.find((s) => s.shot_id === shotId) ?? null);
  const reveal = (shotId: string) => {
    if (!section(2).expanded) toggle(2);
    revealElement(`an-shot-${shotId}`, "center");
  };
  const next = () => navigate(shotReviewRoute(projectId));
  const rs = state?.render_settings;
  const fixShot = fix ? state?.shots.find((x) => x.shot_id === fix.shotId) : undefined;

  return (
    <div data-testid="animation-production-page">
      <AppShell
        viewStep={VIEW_ANIMATION_PRODUCTION}
        wide
        title="Sản xuất animation"
        subtitle={SUBTITLE}
        role={ROLE}
        strip={state ? stripOf(state) : undefined}
      >
        {readOnly && flow.status && (
          <p className={researchStyles.banner} role="status" data-testid="an-read-only">
            {readOnlyReason(flow.status)}
          </p>
        )}
        {!state && animation.loadError && (
          <>
            <p className={researchStyles.error} role="alert" data-testid="an-load-error">
              Không tải được bước Sản xuất animation: {animation.loadError}
            </p>
            <div className={researchStyles.actions}>
              <Button
                variant="ghost"
                onClick={() => void animation.reload()}
                data-testid="an-reload"
              >
                Tải lại
              </Button>
            </div>
          </>
        )}
        {!state && !animation.loadError && (
          <p className={researchStyles.hint} role="status">
            Đang tải…
          </p>
        )}
        {state && (
          <div className={researchStyles.body}>
            {fix && (
              <div className={storyboardStyles.notice} role="status" data-testid="an-fix-request">
                <strong>Từ bước 17: sửa {fix.shotId}.</strong>
                {fix.note && <p className={styles.params}>{fix.note}</p>}
                <p>
                  {!state.shots.some((x) => x.shot_id === fix.shotId)
                    ? `${fix.shotId} không có trong bản này.`
                    : state.status === "locked"
                      ? "Bước này đã chốt: bấm “Mở khoá để sửa” ở khối Chốt, rồi chạy lại shot với ghi chú trên."
                      : fixShot && !needsAi(fixShot)
                        ? "Shot đã đủ tham số và không lỗi nên AI không chạy lại: sửa bằng “Sửa” trong bảng rồi render lại."
                        : "Hộp “Dựng lại” của shot được điền sẵn ghi chú này; render xong thì chốt lại để bước 17 thấy bản mới."}
                </p>
                <Button
                  variant="ghost"
                  onClick={() => setSearch({}, { replace: true })}
                  data-testid="an-fix-dismiss"
                >
                  Bỏ ghi chú
                </Button>
              </div>
            )}
            {animation.pollError && (
              <p className={researchStyles.error} role="alert" data-testid="an-poll-error">
                Không đọc lại được trạng thái: {animation.pollError}
              </p>
            )}
            <AiRunsProvider projectId={projectId} step="visual_animation" service="visual">
              <ShotRunQueueProvider state={state}>
                {editing && (
                  <TimelineEditDialog
                    key={editing.shot_id}
                    shot={editing}
                    onClose={() => setEditing(null)}
                    onSave={animation.saveTimeline}
                  />
                )}
                <StoryboardSection
                  {...section(0)}
                  title="Input"
                  intro="Phiên bản đang dùng của từng tài liệu đầu vào. Bước này chỉ chạy khi mọi input đã chốt."
                  chip={countChip(
                    inputsFine(state),
                    `${state.inputs.filter((i) => i.state === "locked").length}/${state.inputs.length} đã chốt`,
                    "an-chip-inputs",
                  )}
                  testId="an-section-inputs"
                >
                  <AnimationInputsBlock
                    animation={animation}
                    state={state}
                    readOnly={readOnly}
                    onOpenStep={openStep}
                  />
                </StoryboardSection>
                <StoryboardSection
                  {...section(1)}
                  title="Cài đặt render của dự án"
                  intro="Đọc từ cài đặt của dự án, áp cho mọi shot. Không đổi ở bước này."
                  chip={countChip(!!rs, rs ? rs.quality : "Chưa có", "an-chip-settings")}
                  testId="an-section-settings"
                >
                  {rs ? (
                    <dl className={styles.settings} data-testid="an-render-settings">
                      <dt>Kích thước</dt>
                      <dd>
                        {rs.width}×{rs.height}
                      </dd>
                      <dt>FPS</dt>
                      <dd>{rs.fps}</dd>
                      <dt>Định dạng · codec</dt>
                      <dd>
                        {rs.container} · {rs.codec}
                      </dd>
                    </dl>
                  ) : (
                    <p className={researchStyles.hint}>Chưa có bản nháp.</p>
                  )}
                </StoryboardSection>
                <StoryboardSection
                  {...section(2)}
                  title="Shot"
                  intro="Tham số từ bước 13 đã có sẵn; AI chỉ điền shot còn thiếu tham số hoặc lỗi. Xem trước rồi mới áp dụng, áp dụng chỉ lưu timeline. Bấm «Render N shot» để render mp4."
                  chip={countChip(
                    state.total > 0 && state.rendered_count === state.total,
                    `${state.rendered_count}/${state.total} đã render`,
                    "an-chip-shots",
                  )}
                  testId="an-section-shots"
                >
                  <AnimationShotsBlock
                    animation={animation}
                    state={state}
                    projectId={projectId}
                    readOnly={readOnly}
                    onEdit={openEdit}
                    onOpenStep={openStep}
                    fix={fix}
                    fixOpened={fixOpened}
                    onFixOpened={markFixOpened}
                  />
                </StoryboardSection>
                <StoryboardSection
                  {...section(3)}
                  title="Máy kiểm"
                  intro="Luật tất định chạy mỗi lần đọc; lỗi phải sửa trước khi chốt, cảnh báo không chặn."
                  chip={countChip(
                    state.error_count === 0,
                    state.error_count === 0 && state.warning_count === 0
                      ? "Không có lỗi"
                      : `${state.error_count} lỗi · ${state.warning_count} cảnh báo`,
                    "an-chip-checks",
                  )}
                  testId="an-section-checks"
                >
                  <AnimationChecksBlock
                    state={state}
                    readOnly={readOnly}
                    onReveal={reveal}
                    onEdit={openEdit}
                  />
                </StoryboardSection>
                <StoryboardSection
                  {...section(4)}
                  title="Chốt"
                  intro="Chốt tạo bản cố định của animation-production.json cùng mp4 từng shot; bước 17 duyệt đúng bản này."
                  chip={countChip(
                    state.status === "locked" || state.can_lock,
                    state.status === "locked"
                      ? `Đã chốt v${state.locked_version}`
                      : state.can_lock
                        ? "Sẵn sàng chốt"
                        : "Chưa chốt",
                    "an-chip-lock",
                  )}
                  testId="an-section-lock"
                >
                  <AnimationLockBlock
                    animation={animation}
                    state={state}
                    projectId={projectId}
                    readOnly={readOnly}
                    onLockChanged={flow.refetch}
                    onNext={next}
                  />
                </StoryboardSection>
              </ShotRunQueueProvider>
            </AiRunsProvider>
          </div>
        )}
      </AppShell>
      <WizardNav
        allowWhenLocked
        hint={
          state?.status === "locked"
            ? `Đã chốt animation ở v${state.locked_version}. Sang Review shot & sửa.`
            : "Chốt animation-production để sang bước sau."
        }
        onBack={() => navigate(assetProductionRoute(projectId))}
        onNext={next}
        nextDisabled={state?.status !== "locked"}
        nextLabel="Sang Review shot & sửa"
        nextTestId="an-next-step"
      />
    </div>
  );
}
