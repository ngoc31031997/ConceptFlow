import { useCallback, useContext, useState } from "react";
import { Navigate, useNavigate, useParams } from "react-router-dom";
import { ApiError, deleteProject, type DeliveryState } from "../api/client";
import { AiRunsProvider } from "../components/airun/AiRunsContext";
import { AppShell } from "../components/AppShell";
import { countChip } from "../components/assetdesign/AssetDesignBlocks";
import { ConfirmModal } from "../components/ConfirmModal";
import { DeleteProgressCard } from "../components/DeleteProgressCard";
import { DeliveryAiBar } from "../components/delivery/DeliveryAiBar";
import { DeliveryMediaBlock } from "../components/delivery/DeliveryMediaBlock";
import { DeliveryMetadataBlock } from "../components/delivery/DeliveryMetadataBlock";
import {
  exportRunning,
  metadataBlockers,
  packageStanding,
  publishing,
  sectionStates,
} from "../components/delivery/deliveryModel";
import { DeliveryPackageBlock } from "../components/delivery/DeliveryPackageBlock";
import { DeliveryPublishBlock } from "../components/delivery/DeliveryPublishBlock";
import { DeliveryVideoBlock } from "../components/delivery/DeliveryVideoBlock";
import motionStyles from "../components/motion/motion.module.css";
import researchStyles from "../components/research/research.module.css";
import type { StepStripProps } from "../components/StepStrip";
import { StoryboardSection } from "../components/storyboard/StoryboardSection";
import { Button } from "../components/ui";
import { WizardNav } from "../components/WizardNav";
import { ProjectDraftContext } from "../context/ProjectDraftContext";
import { useProjectFlow } from "../context/ProjectFlowContext";
import { useDelivery } from "../hooks/useDelivery";
import { FLOW_VIEW, VIEW_DELIVERY, finalQcRoute, readOnlyReason, screenRoute } from "../utils/flow";
import { revealElement } from "../utils/revealElement";

const SUBTITLE = "Xuất gói bàn giao của video đã qua QC cuối và đăng lên YouTube.";

const ROLE = "Bạn soạn tiêu đề, mô tả, tag và thumbnail (AI viết giúp được), xuất gói rồi đăng. Máy không kiểm lại video.";

/** The block the page opens and scrolls to when an export blocker is fixed there. */
const CONTENT_BLOCK = 0;
const CONTENT_ID = "dl-section-content";

const PACKAGE_CHIPS = {
  none: "chưa xuất",
  running: "đang xuất",
  stale: "có thay đổi chưa xuất",
  failed: "lỗi xuất",
  done: "đã xuất",
} as const;

/** Where the step stands and what comes next, for the line under the heading. */
function stripOf(s: DeliveryState): StepStripProps {
  if (publishing(s)) return { tone: "run", label: "Đang đăng", message: "Video đang được tải lên YouTube." };
  if (!s.can_run) return { tone: "todo", label: "Chưa chạy được", message: s.run_blocker };
  if (s.status === "empty") return { tone: "todo", label: "Chưa có bản nháp", message: "Tạo bản nháp để bắt đầu." };
  if (exportRunning(s)) return { tone: "run", label: "Đang xuất", message: "Máy đang ghi gói bàn giao." };
  if (s.status === "locked") {
    const published = s.publications.some((p) => p.status === "published");
    return {
      tone: "ok",
      label: `Bản bàn giao v${s.locked_version}`,
      message: published ? "Đã đăng lên YouTube." : "Tải gói hoặc đăng lên YouTube.",
    };
  }
  if (s.can_export) return { tone: "wait", label: `Bản nháp v${s.version}`, message: "Xuất gói bàn giao." };
  return { tone: "wait", label: `Bản nháp v${s.version}`, message: "Xem khối Gói bàn giao: còn điều chặn xuất." };
}

/**
 * Step 21 of the 21-step flow, the last one: publishing and handing over the video that passed the
 * final QC. The video sits on top; below it the Creator writes what goes out with it (the AI can
 * write the metadata and an image prompt for the thumbnail), exports the package, which becomes the
 * delivery version at once, and publishes it.
 */
export function DeliveryStepPage() {
  const params = useParams<{ id?: string }>();
  const draft = useContext(ProjectDraftContext);
  const flow = useProjectFlow();
  const navigate = useNavigate();
  const projectId = params.id ?? draft.projectId;
  const delivery = useDelivery(projectId ?? "");
  const [toggled, setToggled] = useState<ReadonlySet<number>>(new Set());
  const [captionsOpen, setCaptionsOpen] = useState(false);
  const [askingDelete, setAskingDelete] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);

  const toggle = useCallback((i: number) => {
    setToggled((prev) => {
      const next = new Set(prev);
      if (next.has(i)) next.delete(i);
      else next.add(i);
      return next;
    });
  }, []);
  const deleted = useCallback(() => navigate("/videos"), [navigate]);

  if (!projectId) return <Navigate to="/" replace />;

  const state = delivery.state;
  const readOnly = !flow.editable;
  const states = state ? sectionStates(state) : [];

  /** A done block starts folded and an open one starts open; the Creator's click flips it. */
  const section = (i: number) => {
    const st = states[i] ?? "locked";
    const open = st !== "done";
    return {
      number: i + 1,
      state: st,
      note: st === "locked" ? "Tạo bản nháp trước." : undefined,
      expanded: toggled.has(i) ? !open : open,
      onToggle: () => toggle(i),
    };
  };

  const openStep = (step: number) => {
    const view = FLOW_VIEW[step - 1];
    if (view) navigate(screenRoute(view, projectId));
  };
  const openContent = () => {
    if (!section(CONTENT_BLOCK).expanded) toggle(CONTENT_BLOCK);
    revealElement(CONTENT_ID);
  };

  /** Starts the deletion; the progress card follows it and leaves the page when it ends. */
  async function remove() {
    setDeleteError(null);
    setDeleting(true);
    try {
      await deleteProject(projectId ?? "");
    } catch (err) {
      setDeleteError(err instanceof ApiError ? err.message : String(err));
      setDeleting(false);
    }
  }

  const standing = state ? packageStanding(state) : "none";
  const published = state?.publications.filter((p) => p.status === "published").length ?? 0;
  const metaProblems = state ? metadataBlockers(state).length : 0;

  return (
    <div data-testid="delivery-page">
      <AppShell
        viewStep={VIEW_DELIVERY}
        wide
        title="Xuất & bàn giao"
        subtitle={SUBTITLE}
        role={ROLE}
        strip={state ? stripOf(state) : undefined}
      >
        {readOnly && flow.status && (
          <p className={researchStyles.banner} role="status" data-testid="dl-read-only">
            {readOnlyReason(flow.status)}
          </p>
        )}
        {delivery.loadError && (
          <>
            <p className={researchStyles.error} role="alert" data-testid="dl-load-error">
              Không tải được bước Xuất & bàn giao: {delivery.loadError}
            </p>
            <div className={researchStyles.actions}>
              <Button variant="ghost" onClick={() => void delivery.reload()} data-testid="dl-reload">
                Tải lại
              </Button>
            </div>
          </>
        )}
        {!state && !delivery.loadError && (
          <p className={researchStyles.hint} role="status">
            Đang tải…
          </p>
        )}
        {state && (
          <AiRunsProvider projectId={projectId} step="visual_delivery" service="visual">
            <div className={researchStyles.body}>
              <DeliveryVideoBlock delivery={delivery} state={state} readOnly={readOnly} onOpenStep={openStep} />
              <StoryboardSection
                {...section(CONTENT_BLOCK)}
                title="Nội dung đăng"
                intro="Tiêu đề, mô tả, tag, credits, phụ đề và thumbnail đi kèm video. AI viết giúp metadata và prompt tạo thumbnail."
                chip={countChip(
                  metaProblems === 0,
                  metaProblems === 0 ? (state.document?.metadata.title ?? "chưa có tiêu đề") : `${metaProblems} điều YouTube không nhận`,
                  "dl-chip-content",
                )}
                testId={CONTENT_ID}
              >
                <DeliveryAiBar delivery={delivery} state={state} projectId={projectId} readOnly={readOnly} />
                <DeliveryMetadataBlock delivery={delivery} state={state} readOnly={readOnly} />
                <DeliveryMediaBlock
                  delivery={delivery}
                  state={state}
                  projectId={projectId}
                  readOnly={readOnly}
                  captionsOpen={captionsOpen}
                  onToggleCaptions={() => setCaptionsOpen((v) => !v)}
                />
              </StoryboardSection>
              <StoryboardSection
                {...section(1)}
                title="Gói bàn giao"
                intro="Chọn đầu ra rồi xuất gói. Gói xuất xong là bản bàn giao, đăng được ngay; sửa nội dung sau đó thì xuất lại."
                chip={countChip(standing === "done", PACKAGE_CHIPS[standing], "dl-chip-package")}
                testId="dl-section-package"
              >
                <DeliveryPackageBlock
                  delivery={delivery}
                  state={state}
                  projectId={projectId}
                  readOnly={readOnly}
                  onOpenStep={openStep}
                  onOpenContent={openContent}
                />
              </StoryboardSection>
              <StoryboardSection
                {...section(2)}
                title="Đăng YouTube"
                intro="Đăng bản bàn giao lên kênh bạn chọn. Đây là việc ra ngoài ứng dụng nên luôn hỏi lại."
                chip={countChip(published > 0, published > 0 ? `đã đăng ${published} lần` : "chưa đăng", "dl-chip-publish")}
                testId="dl-section-publish"
              >
                <DeliveryPublishBlock delivery={delivery} state={state} projectId={projectId} readOnly={readOnly} />
              </StoryboardSection>
            </div>
          </AiRunsProvider>
        )}
        <div className={motionStyles.bar}>
          <span className={researchStyles.hint}>Thao tác khác: xóa vĩnh viễn video này và dữ liệu liên quan.</span>
          <span className={motionStyles.grow} />
          <Button variant="dangerGhost" disabled={deleting} onClick={() => setAskingDelete(true)} data-testid="dl-delete">
            {deleting ? "Đang xóa…" : "Xóa video"}
          </Button>
        </div>
        {deleteError && (
          <p className={researchStyles.error} role="alert" data-testid="dl-delete-error">
            {deleteError}
          </p>
        )}
        {deleting && <DeleteProgressCard projectId={projectId} onDone={deleted} />}
      </AppShell>
      <ConfirmModal
        isOpen={askingDelete}
        onClose={() => setAskingDelete(false)}
        onConfirm={remove}
        title="Xác nhận xóa video"
        message="Bạn có chắc chắn muốn xóa video này và toàn bộ dữ liệu liên quan? Hành động này không thể hoàn tác."
        confirmLabel="Xóa video"
        cancelLabel="Hủy"
        isDangerous
      />
      <WizardNav
        allowWhenLocked
        hint={
          state?.status === "locked"
            ? `Bản bàn giao v${state.locked_version}. Đây là bước cuối.`
            : "Đây là bước cuối: xuất gói rồi đăng YouTube."
        }
        onBack={() => navigate(finalQcRoute(projectId))}
        onNext={deleted}
        nextLabel="Về danh sách video"
        nextTestId="dl-done"
      />
    </div>
  );
}
