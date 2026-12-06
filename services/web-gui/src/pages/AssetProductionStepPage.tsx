import { useCallback, useContext, useState } from "react";
import { Navigate, useNavigate, useParams } from "react-router-dom";
import type { AssetProductionState } from "../api/client";
import { AssetProductionChecksBlock } from "../components/assetproduction/AssetProductionChecksBlock";
import { AssetProductionInputsBlock } from "../components/assetproduction/AssetProductionInputsBlock";
import { AssetProductionLockBlock } from "../components/assetproduction/AssetProductionLockBlock";
import { AssetProductionTilesBlock } from "../components/assetproduction/AssetProductionTilesBlock";
import {
  inputsFine,
  missingInputs,
  sectionStates,
  staleInputs,
} from "../components/assetproduction/assetProductionModel";
import { AppShell } from "../components/AppShell";
import { countChip } from "../components/assetdesign/AssetDesignBlocks";
import researchStyles from "../components/research/research.module.css";
import type { StepStripProps } from "../components/StepStrip";
import storyboardStyles from "../components/storyboard/storyboard.module.css";
import { StoryboardSection } from "../components/storyboard/StoryboardSection";
import { Button } from "../components/ui";
import { WizardNav } from "../components/WizardNav";
import { ProjectDraftContext } from "../context/ProjectDraftContext";
import { useProjectFlow } from "../context/ProjectFlowContext";
import { useAssetProduction } from "../hooks/useAssetProduction";
import {
  FLOW_VIEW,
  VIEW_ASSET_PRODUCTION,
  animaticRoute,
  assetDesignRoute,
  comingRoute,
  readOnlyReason,
  screenRoute,
  storyboardRedrawRoute,
} from "../utils/flow";
import { revealElement } from "../utils/revealElement";

const SUBTITLE =
  "Kiểm từng tài nguyên của manifest đã đủ mức sẵn sàng animation: đúng ngôn ngữ hình, đủ lớp (Part) và state mà chuyển động cần. Bước này không vẽ; tài nguyên chưa đạt được vẽ lại ở bước 11.";

const ROLE =
  "Máy đọc code hiện tại của từng tài nguyên và so với manifest, motion-spec, storyboard; bạn xem hình, bấm Hoàn tất từng tài nguyên rồi chốt asset-production.json cho bước dựng animation.";

/** Where the step stands and what comes next, for the line under the heading. */
function stripOf(s: AssetProductionState): StepStripProps {
  if (s.status === "locked") {
    return {
      tone: "ok",
      label: `Đã chốt v${s.locked_version}`,
      message: "Tài nguyên đã sẵn sàng. Tiếp theo: sản xuất animation.",
    };
  }
  if (missingInputs(s).length > 0 || !s.can_run)
    return { tone: "todo", label: "Chưa chạy được", message: s.run_blocker };
  if (s.status === "empty")
    return { tone: "todo", label: "Chưa có bản nháp", message: "Tạo bản nháp từ input." };
  if (staleInputs(s).length > 0)
    return { tone: "wait", label: "Input đã đổi", message: "Dùng bản input mới rồi kiểm lại." };
  if (s.error_count > 0)
    return { tone: "wait", label: `${s.error_count} lỗi kiểm`, message: "Sửa lỗi kiểm rồi chốt." };
  return {
    tone: "wait",
    label: `Bản nháp v${s.version}`,
    message: `${s.completed_count}/${s.total} tài nguyên đã hoàn tất.`,
  };
}

/**
 * Step 15 of the 21-step flow: asset production. Nothing is drawn or asked of an AI here: the
 * server checks each asset's current code (kept at the storyboard step) against the locked
 * manifest, motion-spec, storyboard and visual concept; the Creator marks each asset done per code
 * version and locks asset-production.json, which carries a copy of every asset's code and preview.
 */
export function AssetProductionStepPage() {
  const params = useParams<{ id?: string }>();
  const draft = useContext(ProjectDraftContext);
  const flow = useProjectFlow();
  const navigate = useNavigate();
  const projectId = params.id ?? draft.projectId;
  const production = useAssetProduction(projectId);
  const [toggled, setToggled] = useState<ReadonlySet<number>>(new Set());

  const toggle = useCallback((i: number) => {
    setToggled((prev) => {
      const next = new Set(prev);
      if (next.has(i)) next.delete(i);
      else next.add(i);
      return next;
    });
  }, []);

  if (!projectId) return <Navigate to="/" replace />;

  const state = production.state;
  const readOnly = !flow.editable;
  const states = state ? sectionStates(state) : [];

  /** A done block starts folded and an open one starts open; the Creator's click flips it. */
  const isExpanded = (i: number) => {
    const open = (states[i] ?? "locked") !== "done";
    return toggled.has(i) ? !open : open;
  };
  const section = (i: number) => ({
    number: i + 1,
    state: states[i] ?? "locked",
    note: states[i] === "locked" ? "Tạo bản nháp từ input trước." : undefined,
    expanded: isExpanded(i),
    onToggle: () => toggle(i),
  });

  /** Opens the asset block if it is folded, then scrolls to the asset's tile and lights it up. */
  function openAsset(assetId: string) {
    if (!isExpanded(1)) toggle(1);
    revealElement(`ap-asset-${assetId}`, "center");
  }

  return (
    <div data-testid="asset-production-page">
      <AppShell
        viewStep={VIEW_ASSET_PRODUCTION}
        wide
        title="Sản xuất hình"
        subtitle={SUBTITLE}
        role={ROLE}
        strip={state ? stripOf(state) : undefined}
      >
        {readOnly && flow.status && (
          <p className={researchStyles.banner} role="status" data-testid="ap-read-only">
            {readOnlyReason(flow.status)}
          </p>
        )}
        {!state && production.loadError && (
          <>
            <p className={researchStyles.error} role="alert" data-testid="ap-load-error">
              Không tải được bước Sản xuất hình: {production.loadError}
            </p>
            <div className={researchStyles.actions}>
              <Button variant="ghost" onClick={() => void production.reload()} data-testid="ap-reload">
                Tải lại
              </Button>
            </div>
          </>
        )}
        {!state && !production.loadError && (
          <p className={researchStyles.hint} role="status">
            Đang tải…
          </p>
        )}
        {state && (
          <div className={researchStyles.body}>
            <StoryboardSection
              {...section(0)}
              title="Input"
              intro="Phiên bản đang dùng của từng tài liệu đầu vào. Bước này chỉ chạy khi mọi input đã chốt và animatic-review duyệt tiền kỳ."
              chip={countChip(
                inputsFine(state),
                `${state.inputs.filter((i) => i.state === "locked").length}/${state.inputs.length} đã chốt`,
                "ap-chip-inputs",
              )}
              testId="ap-section-inputs"
            >
              <AssetProductionInputsBlock
                production={production}
                state={state}
                readOnly={readOnly}
                onOpenStep={(step) => {
                  const view = FLOW_VIEW[step - 1];
                  if (view) navigate(screenRoute(view, projectId));
                }}
              />
            </StoryboardSection>
            <StoryboardSection
              {...section(1)}
              title="Tài nguyên"
              intro="Máy đọc code hiện tại của từng tài nguyên và so với manifest, motion-spec, storyboard. Anh xem hình rồi bấm “Hoàn tất”; tài nguyên đổi phiên bản thì phải xem lại."
              chip={countChip(
                state.total > 0 && state.completed_count === state.total,
                `${state.completed_count}/${state.total} hoàn tất`,
                "ap-chip-assets",
              )}
              testId="ap-section-assets"
            >
              <AssetProductionTilesBlock
                production={production}
                state={state}
                projectId={projectId}
                readOnly={readOnly}
                onFixInStep11={(assetId, note) =>
                  navigate(storyboardRedrawRoute(projectId, assetId, note))
                }
                onOpenStep12={() => navigate(assetDesignRoute(projectId))}
              />
            </StoryboardSection>
            <StoryboardSection
              {...section(2)}
              title="Máy kiểm"
              intro="Luật tất định chạy mỗi lần đọc; lỗi phải sửa trước khi chốt, cảnh báo thì không chặn."
              chip={countChip(
                state.error_count === 0,
                state.error_count > 0
                  ? `${state.error_count} lỗi · ${state.warning_count} cảnh báo`
                  : state.warning_count > 0
                    ? `Không có lỗi · ${state.warning_count} cảnh báo`
                    : "Không có lỗi",
                "ap-chip-checks",
              )}
              testId="ap-section-checks"
            >
              <AssetProductionChecksBlock state={state} onOpenAsset={openAsset} />
            </StoryboardSection>
            <StoryboardSection
              {...section(3)}
              title="Chốt"
              intro={
                <>
                  Chốt tạo bản cố định của{" "}
                  <span className={storyboardStyles.mono}>asset-production.json</span>; bước sau
                  dùng bản này.
                </>
              }
              chip={
                state.status === "locked"
                  ? countChip(true, `Đã chốt v${state.locked_version}`, "ap-chip-lock")
                  : countChip(state.can_lock, state.can_lock ? "Sẵn sàng chốt" : "Chưa chốt", "ap-chip-lock")
              }
              testId="ap-section-lock"
            >
              <AssetProductionLockBlock
                production={production}
                state={state}
                projectId={projectId}
                readOnly={readOnly}
                onLockChanged={flow.refetch}
                onNext={() => navigate(comingRoute(VIEW_ASSET_PRODUCTION + 1, projectId))}
              />
            </StoryboardSection>
          </div>
        )}
      </AppShell>
      <WizardNav
        allowWhenLocked
        hint={
          state?.status === "locked"
            ? `Đã chốt tài nguyên ở v${state.locked_version}. Sang Sản xuất animation.`
            : "Chốt asset-production để sang bước sau."
        }
        onBack={() => navigate(animaticRoute(projectId))}
        onNext={() => navigate(comingRoute(VIEW_ASSET_PRODUCTION + 1, projectId))}
        nextDisabled={state?.status !== "locked"}
        nextLabel="Sang Sản xuất animation"
        nextTestId="ap-next-step"
      />
    </div>
  );
}
