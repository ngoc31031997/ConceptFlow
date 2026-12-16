import { useCallback, useContext, useState } from "react";
import { Navigate, useNavigate, useParams } from "react-router-dom";
import { ApiError, deleteProject, type DeliveryState } from "../api/client";
import { AiRunsProvider } from "../components/airun/AiRunsContext";
import { AppShell } from "../components/AppShell";
import { ConfirmModal } from "../components/ConfirmModal";
import { DeleteProgressCard } from "../components/DeleteProgressCard";
import { DeliveryAiBar } from "../components/delivery/DeliveryAiBar";
import { DeliveryMediaBlock } from "../components/delivery/DeliveryMediaBlock";
import { DeliveryMetadataBlock, METADATA_ID } from "../components/delivery/DeliveryMetadataBlock";
import { awaitingExport, exportRunning, publishing } from "../components/delivery/deliveryModel";
import { DeliveryPublishBlock } from "../components/delivery/DeliveryPublishBlock";
import { DeliveryVideoBlock } from "../components/delivery/DeliveryVideoBlock";
import styles from "../components/delivery/delivery.module.css";
import motionStyles from "../components/motion/motion.module.css";
import researchStyles from "../components/research/research.module.css";
import type { StepStripProps } from "../components/StepStrip";
import { Button } from "../components/ui";
import { WizardNav } from "../components/WizardNav";
import { YoutubeChannels } from "../components/YoutubeChannels";
import { ProjectDraftContext } from "../context/ProjectDraftContext";
import { useProjectFlow } from "../context/ProjectFlowContext";
import { useDelivery } from "../hooks/useDelivery";
import glass from "../styles/glass.module.css";
import { FLOW_VIEW, VIEW_DELIVERY, finalQcRoute, readOnlyReason, screenRoute } from "../utils/flow";
import { revealElement } from "../utils/revealElement";

const SUBTITLE = "Đăng video đã qua QC cuối lên YouTube và tải gói bàn giao về máy.";

const ROLE =
  "Bạn chọn kênh, soạn tiêu đề, mô tả, tag và thumbnail (AI viết giúp được) rồi bấm Đăng. Máy tự xuất gói khi cần và không kiểm lại video.";

/** Where the step stands and what comes next, for the line under the heading. */
function stripOf(s: DeliveryState): StepStripProps {
  if (awaitingExport(s)) {
    return {
      tone: "run",
      label: "Đang xuất gói rồi đăng",
      message: "Xuất gói xong, máy tự tải video lên YouTube.",
    };
  }
  if (publishing(s))
    return { tone: "run", label: "Đang đăng", message: "Video đang được tải lên YouTube." };
  if (!s.can_run) return { tone: "todo", label: "Chưa chạy được", message: s.run_blocker };
  if (s.status === "empty")
    return { tone: "todo", label: "Chưa có bản nháp", message: "Tạo bản nháp để bắt đầu." };
  if (exportRunning(s))
    return { tone: "run", label: "Đang xuất gói", message: "Máy đang ghi gói bàn giao." };
  const published = s.publications.some((p) => p.status === "published");
  if (s.status === "locked") {
    return {
      tone: "ok",
      label: `Bản bàn giao v${s.locked_version}`,
      message: published ? "Đã đăng lên YouTube." : "Chọn kênh rồi bấm Đăng.",
    };
  }
  if (s.can_publish) {
    return {
      tone: "wait",
      label: `Bản nháp v${s.version}`,
      message: "Chọn kênh rồi bấm Đăng; máy xuất gói trước rồi tải lên.",
    };
  }
  return {
    tone: "wait",
    label: `Bản nháp v${s.version}`,
    message: `Chưa đăng được: ${s.publish_blocker}`,
  };
}

/**
 * Step 21 of the 21-step flow, the last one: publishing the video that passed the final QC. The video
 * stays on the left; on the right one "Đăng lên YouTube" column reads top to bottom: the channel, the
 * AI that writes the metadata and the thumbnail prompt, the title, description and tags, the
 * thumbnail, the subtitles (folded), the visibility and the "Đăng" button. Publishing exports the
 * package first when it is missing or out of date; the zip of the delivered package is offered last.
 */
export function DeliveryStepPage() {
  const params = useParams<{ id?: string }>();
  const draft = useContext(ProjectDraftContext);
  const flow = useProjectFlow();
  const navigate = useNavigate();
  const projectId = params.id ?? draft.projectId;
  const delivery = useDelivery(projectId ?? "");
  const [channelId, setChannelId] = useState<string | null>(null);
  const [askingDelete, setAskingDelete] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);

  const deleted = useCallback(() => navigate("/videos"), [navigate]);

  if (!projectId) return <Navigate to="/" replace />;

  const state = delivery.state;
  const readOnly = !flow.editable;

  const openStep = (step: number) => {
    const view = FLOW_VIEW[step - 1];
    if (view) navigate(screenRoute(view, projectId));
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
              <Button
                variant="ghost"
                onClick={() => void delivery.reload()}
                data-testid="dl-reload"
              >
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
            <div className={styles.layout}>
              <div className={styles.videoColumn}>
                <DeliveryVideoBlock
                  delivery={delivery}
                  state={state}
                  readOnly={readOnly}
                  onOpenStep={openStep}
                />
              </div>
              <section
                className={`${glass.card} ${styles.publishCard}`}
                data-testid="dl-publish-card"
              >
                <h3 className={`${glass.cardTitle} ${styles.publishTitle}`}>Đăng lên YouTube</h3>
                {state.status === "empty" ? (
                  <p className={researchStyles.hint} data-testid="dl-publish-empty">
                    Tạo bản nháp ở cột video trước.
                  </p>
                ) : (
                  <>
                    <YoutubeChannels
                      compact
                      projectId={projectId}
                      onSelectedChannelChange={setChannelId}
                    />
                    <DeliveryAiBar
                      delivery={delivery}
                      state={state}
                      projectId={projectId}
                      readOnly={readOnly}
                    />
                    <DeliveryMetadataBlock delivery={delivery} state={state} readOnly={readOnly} />
                    <DeliveryMediaBlock
                      delivery={delivery}
                      state={state}
                      projectId={projectId}
                      readOnly={readOnly}
                    />
                    <DeliveryPublishBlock
                      delivery={delivery}
                      state={state}
                      projectId={projectId}
                      readOnly={readOnly}
                      channelId={channelId}
                      onOpenStep={openStep}
                      onOpenContent={() => revealElement(METADATA_ID)}
                    />
                  </>
                )}
              </section>
            </div>
          </AiRunsProvider>
        )}
        <div className={motionStyles.bar}>
          <span className={researchStyles.hint}>
            Thao tác khác: xóa vĩnh viễn video này và dữ liệu liên quan.
          </span>
          <span className={motionStyles.grow} />
          <Button
            variant="dangerGhost"
            disabled={deleting}
            onClick={() => setAskingDelete(true)}
            data-testid="dl-delete"
          >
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
            : "Đây là bước cuối: bấm Đăng để đăng lên YouTube."
        }
        onBack={() => navigate(finalQcRoute(projectId))}
        onNext={deleted}
        nextLabel="Về danh sách video"
        nextTestId="dl-done"
      />
    </div>
  );
}
