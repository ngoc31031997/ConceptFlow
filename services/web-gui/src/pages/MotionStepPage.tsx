import { useCallback, useContext, useEffect, useState } from "react";
import { Navigate, useNavigate, useParams, useSearchParams } from "react-router-dom";
import {
  getAssetManifest,
  type ManifestAsset,
  type MotionShotFields,
  type MotionShotView,
  type MotionState,
} from "../api/client";
import { AiRunsProvider } from "../components/airun/AiRunsContext";
import { AppShell } from "../components/AppShell";
import { countChip } from "../components/assetdesign/AssetDesignBlocks";
import { BeatsRunQueueProvider } from "../components/motion/BeatsRunQueue";
import { BeatsBlock, ChecksBlock, InputsBlock, LockBlock } from "../components/motion/MotionBlocks";
import { MotionShotDialog, type NextShot } from "../components/motion/MotionShotDialog";
import { findShot, nextShotOf, sec } from "../components/motion/motionModel";
import researchStyles from "../components/research/research.module.css";
import type { StepStripProps } from "../components/StepStrip";
import { StoryboardSection, type SectionState } from "../components/storyboard/StoryboardSection";
import { Button } from "../components/ui";
import { WizardNav } from "../components/WizardNav";
import { ProjectDraftContext } from "../context/ProjectDraftContext";
import { useProjectFlow } from "../context/ProjectFlowContext";
import { visualErrorText } from "../hooks/useVisualConcept";
import { useMotionSpec } from "../hooks/useMotionSpec";
import { revealElement } from "../utils/revealElement";
import {
  MOTION_SHOT_PARAM,
  VIEW_MOTION,
  assetDesignRoute,
  comingRoute,
  lockRoute,
  readOnlyReason,
  storyboardRoute,
  visualConceptRoute,
  visualPlanRoute,
  visualSequenceRoute,
} from "../utils/flow";

const SUBTITLE =
  "Trạng thái đầu/cuối, hành động, timing, đồng bộ lời đọc và chuyển cảnh theo từng shot. Thời gian là kế hoạch; keyframe chi tiết ở bước 16.";

const ROLE =
  "AI soạn chuyển động theo beat, máy kiểm theo luật, bạn sửa từng shot rồi chốt motion-spec.json cho bước 14.";

/** The screen of the step that locks each input. */
const STEP_ROUTES: Record<number, (projectId: string) => string> = {
  7: lockRoute,
  8: visualConceptRoute,
  9: visualPlanRoute,
  10: visualSequenceRoute,
  11: (id) => storyboardRoute(id),
  12: assetDesignRoute,
};

/** Where each of the four blocks stands. */
function sectionStates(s: MotionState): SectionState[] {
  const inputsOk = s.inputs.every((i) => i.state === "locked") && s.status !== "empty";
  if (s.status === "locked") return ["done", "done", "done", "current"];
  if (s.status === "empty") return ["current", "locked", "locked", "locked"];
  const beatsDone = s.beats.every((b) => b.state === "applied");
  return [
    inputsOk ? "done" : "current",
    beatsDone ? "done" : "current",
    s.error_count > 0 ? "current" : "open",
    "open",
  ];
}

/** Where the step stands and what comes next, for the line under the heading. */
function stripOf(s: MotionState): StepStripProps {
  if (s.status === "locked") {
    return {
      tone: "ok",
      label: `Đã chốt v${s.locked_version}`,
      message: "Tiếp theo: animatic và duyệt tiền kỳ.",
    };
  }
  if (!s.can_run && s.status === "empty")
    return { tone: "todo", label: "Chưa chạy được", message: s.run_blocker };
  if (s.status === "empty")
    return { tone: "todo", label: "Chưa có bản nháp", message: "Tạo bản nháp từ input." };
  if (s.inputs.some((i) => i.state === "stale")) {
    return {
      tone: "wait",
      label: "Input đã đổi",
      message: "Dùng bản input mới rồi chạy lại beat bị ảnh hưởng.",
    };
  }
  if (s.beats.some((b) => b.state === "running"))
    return { tone: "wait", label: "AI đang chạy", message: "Xem trước rồi áp dụng từng beat." };
  if (s.error_count > 0)
    return { tone: "wait", label: `${s.error_count} lỗi kiểm`, message: "Sửa shot rồi chốt." };
  return {
    tone: "wait",
    label: `Bản nháp v${s.version}`,
    message: "Xem lại cảnh báo rồi chốt motion-spec.",
  };
}

/** What a saved shot stored, so a save that changes nothing visible on a folded card still says what it did. */
function savedText(shotId: string, fields: MotionShotFields): string {
  const withParams = fields.actions.filter((a) => Object.keys(a.params ?? {}).length > 0).length;
  return `Đã lưu ${shotId}: ${withParams}/${fields.actions.length} hành động có tham số, ${fields.extra_placements.length} chỗ đặt thêm.`;
}

/**
 * Step 13 of the 21-step flow: motion design. From the locked storyboard, asset manifest,
 * visual concept, visual sequence and script, the AI drafts each beat's motion through a
 * queue (preview before apply), the checks run on every save, the Creator edits each shot
 * and locks motion-spec.json for the animatic.
 */
export function MotionStepPage() {
  const params = useParams<{ id?: string }>();
  const draft = useContext(ProjectDraftContext);
  const flow = useProjectFlow();
  const navigate = useNavigate();
  const projectId = params.id ?? draft.projectId;
  const motion = useMotionSpec(projectId);
  const [assets, setAssets] = useState<ManifestAsset[]>([]);
  const [assetsError, setAssetsError] = useState<string | null>(null);
  const [toggled, setToggled] = useState<ReadonlySet<number>>(new Set());
  const [folded, setFolded] = useState<ReadonlySet<string>>(new Set());
  const [saved, setSaved] = useState("");
  const [editing, setEditing] = useState<{
    shot: MotionShotView;
    next: NextShot | null;
  } | null>(null);

  useEffect(() => {
    if (!projectId) return;
    let alive = true;
    getAssetManifest(projectId).then(
      (m) => alive && setAssets(m.assets),
      (err: unknown) => alive && setAssetsError(visualErrorText(err)),
    );
    return () => {
      alive = false;
    };
  }, [projectId]);

  const toggle = useCallback((i: number) => {
    setToggled((prev) => {
      const next = new Set(prev);
      if (next.has(i)) next.delete(i);
      else next.add(i);
      return next;
    });
  }, []);

  const toggleFold = useCallback((id: string) => {
    setFolded((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }, []);

  /**
   * Scrolls to a shot, opening the beats block, the beat and the shot that hide it. The block's
   * open state is worked out from `s` so the call does not depend on this render's sections.
   */
  const revealShot = useCallback((s: MotionState, shotId: string) => {
    const beatsOpen = sectionStates(s)[1] !== "done";
    setToggled((prev) => {
      if (prev.has(1) ? !beatsOpen : beatsOpen) return prev;
      const next = new Set(prev);
      if (next.has(1)) next.delete(1);
      else next.add(1);
      return next;
    });
    const beatId = findShot(s, shotId)?.beat.beat_id;
    setFolded((prev) => new Set([...prev].filter((id) => id !== shotId && id !== beatId)));
    window.setTimeout(() => revealElement(`ms-shot-${shotId}`), 0);
  }, []);

  // Step 14 links here with `?shot=<shot id>` so the Creator lands on the shot to fix. The
  // parameter is consumed once the motion-spec has loaded.
  const [searchParams, setSearchParams] = useSearchParams();
  const urlShot = searchParams.get(MOTION_SHOT_PARAM);
  const [missingShot, setMissingShot] = useState<string | null>(null);
  useEffect(() => {
    const loaded = motion.state;
    if (!urlShot || !loaded) return;
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        next.delete(MOTION_SHOT_PARAM);
        return next;
      },
      { replace: true },
    );
    if (findShot(loaded, urlShot)) {
      setMissingShot(null);
      revealShot(loaded, urlShot);
    } else {
      setMissingShot(urlShot);
    }
  }, [urlShot, motion.state, setSearchParams, revealShot]);

  if (!projectId) return <Navigate to="/" replace />;

  const state = motion.state;
  const readOnly = !flow.editable;
  /** Opens the edit dialog on the shot as it is now; later reloads do not reset what is typed. */
  const openEdit = (shotId: string) => {
    const found = state ? findShot(state, shotId) : null;
    if (state && found) setEditing({ shot: found.shot, next: nextShotOf(state, shotId) });
  };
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

  const reveal = (shotId: string) => {
    if (state) revealShot(state, shotId);
  };

  return (
    <div data-testid="motion-page">
      <AppShell
        viewStep={VIEW_MOTION}
        wide
        title="Thiết kế chuyển động"
        subtitle={SUBTITLE}
        role={ROLE}
        strip={state ? stripOf(state) : undefined}
      >
        {saved && (
          <p className={researchStyles.hint} role="status" data-testid="ms-saved">
            {saved}
          </p>
        )}
        {readOnly && flow.status && (
          <p className={researchStyles.banner} role="status" data-testid="ms-read-only">
            {readOnlyReason(flow.status)}
          </p>
        )}
        {!state && motion.loadError && (
          <>
            <p className={researchStyles.error} role="alert" data-testid="ms-load-error">
              Không tải được bước Thiết kế chuyển động: {motion.loadError}
            </p>
            <div className={researchStyles.actions}>
              <Button variant="ghost" onClick={() => void motion.reload()} data-testid="ms-reload">
                Tải lại
              </Button>
            </div>
          </>
        )}
        {!state && !motion.loadError && (
          <p className={researchStyles.hint} role="status">
            Đang tải…
          </p>
        )}
        {missingShot && (
          <p className={researchStyles.hint} role="status" data-testid="ms-missing-shot">
            Không thấy {missingShot} trong motion-spec đang mở.
          </p>
        )}
        {state && (
          <div className={researchStyles.body}>
            <AiRunsProvider projectId={projectId} step="visual_motion" service="visual">
              <BeatsRunQueueProvider state={state}>
                <MotionShotDialog
                  shot={editing?.shot ?? null}
                  next={editing?.next ?? null}
                  assets={assets}
                  shotAssetIds={editing?.shot.shot_asset_ids ?? []}
                  hasLocked={state.locked_version > 0}
                  onClose={() => setEditing(null)}
                  onSave={async (shotId, fields) => {
                    await motion.saveShot(shotId, fields);
                    setSaved(savedText(shotId, fields));
                  }}
                />
                <StoryboardSection
                  {...section(0)}
                  title="Input"
                  intro="Phiên bản đang dùng của từng tài liệu đầu vào. Bước này chỉ chạy khi cả năm input đã chốt."
                  chip={countChip(
                    state.inputs.every((i) => i.state === "locked"),
                    `${state.inputs.filter((i) => i.state === "locked").length}/${state.inputs.length} đã chốt`,
                    "ms-chip-inputs",
                  )}
                  testId="ms-section-inputs"
                >
                  <InputsBlock
                    motion={motion}
                    state={state}
                    projectId={projectId}
                    readOnly={readOnly}
                    onOpenStep={(step) => {
                      const route = STEP_ROUTES[step];
                      if (route) navigate(route(projectId));
                    }}
                  />
                </StoryboardSection>
                <StoryboardSection
                  {...section(1)}
                  title="Chuyển động theo beat"
                  intro="AI soạn từng beat theo hàng đợi, đọc beat liền trước để giữ nhất quán. Mỗi beat xem trước rồi mới áp dụng; đóng hộp thoại là dừng hàng."
                  chip={countChip(
                    states[1] === "done",
                    state.timing
                      ? `${state.beats.reduce((n, b) => n + b.shots.length, 0)} shot · ${sec(state.timing.total_duration_seconds)} / kế hoạch ${sec(state.timing.total_planned_seconds)}`
                      : "Chưa có",
                    "ms-chip-beats",
                  )}
                  testId="ms-section-beats"
                >
                  {assetsError && (
                    <p className={researchStyles.error} role="alert" data-testid="ms-assets-error">
                      Không tải được tài sản của asset-manifest cho hộp thoại sửa shot:{" "}
                      {assetsError}
                    </p>
                  )}
                  <BeatsBlock
                    motion={motion}
                    state={state}
                    projectId={projectId}
                    readOnly={readOnly}
                    onEdit={openEdit}
                    folded={folded}
                    onToggleFold={toggleFold}
                  />
                </StoryboardSection>
                <StoryboardSection
                  {...section(2)}
                  title="Máy kiểm"
                  intro="Luật tất định chạy mỗi lần lưu; lỗi phải sửa trước khi chốt, cảnh báo không chặn."
                  chip={countChip(
                    state.error_count === 0,
                    state.error_count === 0 && state.warning_count === 0
                      ? "Không có lỗi"
                      : `${state.error_count} lỗi · ${state.warning_count} cảnh báo`,
                    "ms-chip-checks",
                  )}
                  testId="ms-section-checks"
                >
                  <ChecksBlock
                    state={state}
                    readOnly={readOnly}
                    onReveal={reveal}
                    onEdit={openEdit}
                  />
                </StoryboardSection>
                <StoryboardSection
                  {...section(3)}
                  title="Chốt"
                  intro="Chốt tạo bản cố định của motion-spec.json; bước 14 dùng bản này."
                  chip={countChip(
                    state.status === "locked",
                    state.status === "locked"
                      ? `Đã chốt v${state.locked_version}`
                      : state.can_lock
                        ? "Sẵn sàng chốt"
                        : "Chưa chốt",
                    "ms-chip-lock",
                  )}
                  testId="ms-section-lock"
                >
                  <LockBlock
                    motion={motion}
                    state={state}
                    projectId={projectId}
                    readOnly={readOnly}
                    onNext={() => navigate(comingRoute(VIEW_MOTION + 1, projectId))}
                  />
                </StoryboardSection>
              </BeatsRunQueueProvider>
            </AiRunsProvider>
          </div>
        )}
      </AppShell>
      <WizardNav
        allowWhenLocked
        hint={
          state && state.locked_version > 0
            ? `Đã chốt v${state.locked_version}. Sang Animatic & duyệt tiền kỳ.`
            : "Chốt motion-spec để sang bước sau."
        }
        onBack={() => navigate(assetDesignRoute(projectId))}
        onNext={() => navigate(comingRoute(VIEW_MOTION + 1, projectId))}
        nextDisabled={!state || state.locked_version === 0}
        nextLabel="Sang Animatic & duyệt tiền kỳ"
        nextTestId="ms-next-step"
      />
    </div>
  );
}
