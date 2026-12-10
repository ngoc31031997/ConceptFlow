import { useCallback, useContext, useState } from "react";
import { Navigate, useNavigate, useParams } from "react-router-dom";
import { ApiError, deleteProject, type DeliveryState } from "../api/client";
import { AppShell } from "../components/AppShell";
import { countChip } from "../components/assetdesign/AssetDesignBlocks";
import { ConfirmModal } from "../components/ConfirmModal";
import { DeleteProgressCard } from "../components/DeleteProgressCard";
import { DeliveryChecksBlock, DeliveryLockBlock } from "../components/delivery/DeliveryChecksLockBlocks";
import { DeliveryInputsBlock } from "../components/delivery/DeliveryInputsBlock";
import { DeliveryMetadataBlock } from "../components/delivery/DeliveryMetadataBlock";
import {
  captionElementId,
  exportRunning,
  inputsFine,
  metadataFine,
  packageStanding,
  sectionStates,
} from "../components/delivery/deliveryModel";
import { DeliveryOptionsBlock } from "../components/delivery/DeliveryOptionsBlock";
import { DeliveryPackageBlock } from "../components/delivery/DeliveryPackageBlock";
import { DeliveryPublishBlock } from "../components/delivery/DeliveryPublishBlock";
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

const SUBTITLE = "Đóng gói video đã qua QC cùng phụ đề, thumbnail và credits, chốt hồ sơ bàn giao rồi đăng YouTube.";

const ROLE =
  "Máy xuất gói, tính SHA-256 và kiểm tất định; bạn sửa metadata, chọn thumbnail, chốt delivery-manifest.json và quyết định đăng.";

/** The position of the subtitles block, which a check scrolls to. */
const OPTIONS_BLOCK = 2;

const PACKAGE_CHIPS = {
  none: "chưa xuất",
  running: "đang xuất",
  stale: "gói đã cũ",
  failed: "lỗi xuất",
  done: "đã xuất",
} as const;

/** Where the step stands and what comes next, for the line under the heading. */
function stripOf(s: DeliveryState): StepStripProps {
  if (s.publications.some((p) => p.status === "pending" || p.status === "running")) {
    return { tone: "run", label: "Đang đăng", message: "Video đang được tải lên YouTube." };
  }
  if (s.status === "locked") {
    const published = s.publications.some((p) => p.status === "published");
    return {
      tone: "ok",
      label: `Đã chốt v${s.locked_version}`,
      message: published ? "Đã đăng lên YouTube." : "Có thể tải gói bàn giao hoặc đăng lên YouTube.",
    };
  }
  if (!s.can_run) return { tone: "todo", label: "Chưa chạy được", message: s.run_blocker };
  if (s.status === "empty") return { tone: "todo", label: "Chưa có bản nháp", message: "Tạo bản nháp từ input." };
  if (exportRunning(s)) return { tone: "run", label: "Đang xuất", message: "Máy đang ghi gói bàn giao." };
  if (s.inputs.some((i) => i.state === "stale")) {
    return { tone: "wait", label: "Input đã đổi", message: "Dùng bản mới rồi xuất lại." };
  }
  if (s.can_lock) return { tone: "wait", label: `Bản nháp v${s.version}`, message: "Sẵn sàng chốt." };
  if (s.can_export && packageStanding(s) !== "done") {
    return { tone: "wait", label: `Bản nháp v${s.version}`, message: "Xuất gói bàn giao." };
  }
  return { tone: "wait", label: `Bản nháp v${s.version}`, message: "Xử lý các mục ở khối Máy kiểm rồi chốt." };
}

/**
 * Step 21 of the 21-step flow, the last one: the delivery package of the video that passed the final
 * QC. The Creator approves the metadata, exports the package, locks delivery-manifest.json and only
 * then publishes that locked version.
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
      note: st === "locked" ? "Tạo bản nháp từ input trước." : undefined,
      expanded: toggled.has(i) ? !open : open,
      onToggle: () => toggle(i),
    };
  };

  const openStep = (step: number) => {
    const view = FLOW_VIEW[step - 1];
    if (view) navigate(screenRoute(view, projectId));
  };
  const revealLine = (lineId: string) => {
    if (!section(OPTIONS_BLOCK).expanded) toggle(OPTIONS_BLOCK);
    setCaptionsOpen(true);
    revealElement(captionElementId(lineId), "center");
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
          <div className={researchStyles.body}>
            <StoryboardSection
              {...section(0)}
              title="Input"
              intro="Phiên bản đang dùng của từng tài liệu. Chỉ video đã qua QC cuối mới được xuất."
              chip={countChip(
                inputsFine(state),
                `${state.inputs.filter((i) => i.state === "locked").length}/${state.inputs.length} đã chốt`,
                "dl-chip-inputs",
              )}
              testId="dl-section-inputs"
            >
              <DeliveryInputsBlock delivery={delivery} state={state} readOnly={readOnly} onOpenStep={openStep} />
            </StoryboardSection>
            <StoryboardSection
              {...section(1)}
              title="Metadata và credits"
              intro="Tiêu đề, mô tả và tag dùng khi đăng; credits lấy từ giấy phép âm thanh. Sửa gì cũng phải duyệt lại."
              chip={countChip(metadataFine(state), metadataFine(state) ? "đã duyệt" : "chưa duyệt", "dl-chip-metadata")}
              testId="dl-section-metadata"
            >
              <DeliveryMetadataBlock delivery={delivery} state={state} readOnly={readOnly} />
            </StoryboardSection>
            <StoryboardSection
              {...section(OPTIONS_BLOCK)}
              title="Phụ đề, thumbnail và nền tảng"
              intro="Chọn nền tảng đầu ra, xem phụ đề sẽ đi kèm và chọn ảnh thumbnail."
              chip={countChip(
                !!state.document?.publishing.thumbnail.path,
                state.captions_preview?.cues ? `${state.captions_preview.cues.length} cue phụ đề` : "chưa có phụ đề",
                "dl-chip-options",
              )}
              testId="dl-section-options"
            >
              <DeliveryOptionsBlock
                delivery={delivery}
                state={state}
                projectId={projectId}
                readOnly={readOnly}
                captionsOpen={captionsOpen}
                onToggleCaptions={() => setCaptionsOpen((v) => !v)}
              />
            </StoryboardSection>
            <StoryboardSection
              {...section(3)}
              title="Gói bàn giao"
              intro="Các file máy ghi ra, kèm kích thước và SHA-256 để người nhận kiểm lại."
              chip={countChip(standing === "done", PACKAGE_CHIPS[standing], "dl-chip-package")}
              testId="dl-section-package"
            >
              <DeliveryPackageBlock delivery={delivery} state={state} projectId={projectId} readOnly={readOnly} />
            </StoryboardSection>
            <StoryboardSection
              {...section(4)}
              title="Máy kiểm"
              intro="Kiểm tất định trên dữ liệu và gói đã xuất. Còn lỗi hay mục chưa xong thì không chốt được."
              chip={countChip(
                state.error_count === 0 && state.pending_count === 0,
                `${state.error_count} lỗi · ${state.pending_count} chưa xong · ${state.warning_count} cảnh báo`,
                "dl-chip-checks",
              )}
              testId="dl-section-checks"
            >
              <DeliveryChecksBlock
                delivery={delivery}
                state={state}
                readOnly={readOnly}
                onOpenStep={openStep}
                onRevealLine={revealLine}
              />
            </StoryboardSection>
            <StoryboardSection
              {...section(5)}
              title="Chốt"
              intro="Chốt tạo bản cố định của delivery-manifest.json."
              chip={countChip(
                state.status === "locked" || state.can_lock,
                state.status === "locked"
                  ? `Đã chốt v${state.locked_version}`
                  : state.can_lock
                    ? "Sẵn sàng chốt"
                    : "Chưa chốt",
                "dl-chip-lock",
              )}
              testId="dl-section-lock"
            >
              <DeliveryLockBlock
                delivery={delivery}
                state={state}
                projectId={projectId}
                readOnly={readOnly}
                onLockChanged={flow.refetch}
              />
            </StoryboardSection>
            <StoryboardSection
              {...section(6)}
              title="Đăng YouTube"
              intro="Đăng bản đã chốt lên kênh bạn chọn. Đây là việc ra ngoài ứng dụng nên luôn hỏi lại."
              chip={countChip(published > 0, published > 0 ? `đã đăng ${published} lần` : "chưa đăng", "dl-chip-publish")}
              testId="dl-section-publish"
            >
              <DeliveryPublishBlock delivery={delivery} state={state} projectId={projectId} readOnly={readOnly} />
            </StoryboardSection>
          </div>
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
            ? `Đã chốt delivery-manifest v${state.locked_version}. Đây là bước cuối.`
            : "Đây là bước cuối: xuất gói rồi chốt delivery-manifest."
        }
        onBack={() => navigate(finalQcRoute(projectId))}
        onNext={deleted}
        nextLabel="Về danh sách video"
        nextTestId="dl-done"
      />
    </div>
  );
}
