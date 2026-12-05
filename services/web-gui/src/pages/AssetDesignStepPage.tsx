import { useCallback, useContext, useState } from "react";
import { Navigate, useNavigate, useParams } from "react-router-dom";
import type { ManifestState } from "../api/client";
import { AiRunsProvider } from "../components/airun/AiRunsContext";
import { AppShell } from "../components/AppShell";
import {
  ChecksBlock,
  LockBlock,
  ProposalsBlock,
  SummaryBlock,
  countChip,
} from "../components/assetdesign/AssetDesignBlocks";
import { blocksOf, pendingProposals } from "../components/assetdesign/assetDesignModel";
import styles from "../components/assetdesign/assetdesign.module.css";
import researchStyles from "../components/research/research.module.css";
import type { StepStripProps } from "../components/StepStrip";
import { StoryboardSection } from "../components/storyboard/StoryboardSection";
import { Button } from "../components/ui";
import { WizardNav } from "../components/WizardNav";
import { ProjectDraftContext } from "../context/ProjectDraftContext";
import { useProjectFlow } from "../context/ProjectFlowContext";
import { useAssetManifest } from "../hooks/useAssetManifest";
import {
  VIEW_ASSET_DESIGN,
  comingRoute,
  readOnlyReason,
  storyboardRoute,
  type StoryboardFocus,
} from "../utils/flow";

const SUBTITLE =
  "Gom mọi tài sản đã chốt ở bước 11 thành asset-manifest cho bước thiết kế chuyển động: shot nào dùng tài sản nào, ở trạng thái nào, với bộ phận và điểm xoay nào.";

const ROLE =
  "Loại, bộ phận và trạng thái của tài sản được sửa ở bước 11, không sửa ở đây. Bước này kiểm, đề xuất thêm và chốt manifest.";

const SECTION_KEYS = ["section-1", "section-2", "section-3", "section-4"] as const;

/** The key a block that is not done gets in the set while the Creator folded it. */
function foldedKey(sectionKey: string): string {
  return `${sectionKey}-folded`;
}

/** Where the step stands and what comes next, for the line under the heading. */
function stripOf(s: ManifestState, pending: number): StepStripProps {
  if (s.locked_version > 0 && !s.stale && !s.can_lock) {
    return { tone: "ok", label: `Đã chốt v${s.locked_version}`, message: "Tiếp theo: thiết kế chuyển động." };
  }
  if (!s.built) {
    return { tone: "todo", label: "Chưa dựng manifest", message: "Dựng manifest từ storyboard đã chốt." };
  }
  if (s.stale) {
    return {
      tone: "wait",
      label: "Manifest là bản cũ",
      message: "Chốt lại bước 11 rồi dựng lại manifest.",
    };
  }
  if (s.blocking_count > 0) {
    return {
      tone: "wait",
      label: `${s.blocking_count} lỗi chặn`,
      message: "Sửa ở bước 11 rồi bấm Kiểm lại.",
    };
  }
  if (pending > 0) {
    return { tone: "wait", label: `${pending} đề xuất chờ xét`, message: "Duyệt hoặc bỏ từng đề xuất." };
  }
  return { tone: "wait", label: "Sẵn sàng chốt", message: "Xem lại cảnh báo rồi chốt manifest." };
}

/**
 * Step 12 of the 23-step flow: asset design. Reading the locked storyboard (and the
 * concept and plan behind it), it builds the asset manifest, checks it, lets the AI
 * propose missing assets and states, and locks a version the motion step reads.
 */
export function AssetDesignStepPage() {
  const params = useParams<{ id?: string }>();
  const draft = useContext(ProjectDraftContext);
  const flow = useProjectFlow();
  const navigate = useNavigate();
  const projectId = params.id ?? draft.projectId;
  const manifest = useAssetManifest(projectId);
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(new Set());
  const toggle = useCallback((id: string, open: boolean) => {
    setExpanded((prev) => {
      if (prev.has(id) === open) return prev;
      const next = new Set(prev);
      if (open) next.add(id);
      else next.delete(id);
      return next;
    });
  }, []);

  if (!projectId) return <Navigate to="/" replace />;

  const state = manifest.state;
  const readOnly = !flow.editable;
  const openStep11 = (focus?: StoryboardFocus) => navigate(storyboardRoute(projectId, focus));
  const pending = pendingProposals(manifest.proposals).length;
  const plan = state ? blocksOf(state, manifest.proposals) : null;

  const section = (i: number) => {
    const key = SECTION_KEYS[i];
    const done = plan?.states[i] === "done";
    return {
      number: i + 1,
      state: plan?.states[i] ?? "locked",
      note: plan?.notes[i],
      expanded: done ? expanded.has(key) : !expanded.has(foldedKey(key)),
      onToggle: (open: boolean) => (done ? toggle(key, open) : toggle(foldedKey(key), !open)),
    };
  };

  return (
    <div data-testid="asset-design-page">
      <AppShell
        viewStep={VIEW_ASSET_DESIGN}
        wide
        title="Thiết kế tài nguyên"
        subtitle={SUBTITLE}
        role={ROLE}
        strip={state ? stripOf(state, pending) : undefined}
      >
        {readOnly && flow.status && (
          <p className={researchStyles.banner} role="status" data-testid="ad-read-only">
            {readOnlyReason(flow.status)}
          </p>
        )}
        {manifest.notOpen && (
          <>
            <p className={researchStyles.hint} data-testid="ad-not-open">
              Chốt Storyboard ở bước 11 trước.
            </p>
            <div className={researchStyles.actions}>
              <Button variant="ghost" onClick={() => openStep11()} data-testid="ad-go-back">
                ← Storyboard
              </Button>
            </div>
          </>
        )}
        {!state && !manifest.notOpen && manifest.loadError && (
          <>
            <p className={researchStyles.error} role="alert" data-testid="ad-load-error">
              Không tải được bước Thiết kế tài nguyên: {manifest.loadError}
            </p>
            <div className={researchStyles.actions}>
              <Button variant="ghost" onClick={() => void manifest.reload()} data-testid="ad-reload">
                Tải lại
              </Button>
            </div>
          </>
        )}
        {!state && !manifest.notOpen && !manifest.loadError && (
          <p className={researchStyles.hint} role="status">
            Đang tải…
          </p>
        )}
        {state && plan && !manifest.notOpen && (
          <div className={researchStyles.body}>
            <div data-testid="ad-sources">
              <b>Nguồn:</b> Ngôn ngữ hình ảnh v{state.sources.visual_concept} · Kế hoạch hình v
              {state.sources.visual_plan} · Storyboard v{state.sources.storyboard}
            </div>
            {state.stale && (
              <div className={`${styles.impact} ${styles.stale}`} role="status" data-testid="ad-stale">
                <span>
                  <b>Manifest đang là bản cũ.</b>{" "}
                  {state.stale_sources.length > 0
                    ? `${state.stale_sources
                        .map((s) => `${s.source} v${s.built_version} → v${s.current_version}`)
                        .join("; ")}. `
                    : ""}
                  Chốt lại storyboard ở bước 11 rồi bấm “Dựng lại manifest”.
                </span>
                <Button variant="view" onClick={() => openStep11()} data-testid="ad-stale-open">
                  Mở bước 11
                </Button>
              </div>
            )}
            <AiRunsProvider projectId={projectId} step="visual_storyboard" service="visual">
              <StoryboardSection
                {...section(0)}
                title="Tổng hợp tài sản"
                intro="Máy dựng manifest từ storyboard, tài sản, ngôn ngữ hình ảnh và kế hoạch hình đã chốt. Không gọi AI. Mỗi thẻ cho biết shot nào dùng tài sản và dùng ở trạng thái nào."
                chip={countChip(
                  plan.states[0] === "done",
                  `${state.assets.length} tài sản`,
                  "ad-chip-summary",
                )}
                testId="ad-section-summary"
              >
                <SummaryBlock manifest={manifest} state={state} readOnly={readOnly} onOpenStep11={openStep11} />
              </StoryboardSection>
              <StoryboardSection
                {...section(1)}
                title="Máy kiểm tra"
                intro="Code có đủ bộ phận và nhánh trạng thái; trạng thái nào không shot nào dùng; shot nào cần trạng thái chưa có; tài sản không ai dùng hoặc chưa duyệt hình. Mỗi phát hiện có nút mở bước 11."
                chip={countChip(
                  state.blocking_count === 0 && state.warning_count === 0,
                  state.blocking_count === 0 && state.warning_count === 0
                    ? "Không còn lỗi"
                    : `${state.blocking_count} chặn · ${state.warning_count} cảnh báo`,
                  "ad-chip-checks",
                )}
                testId="ad-section-checks"
              >
                <ChecksBlock manifest={manifest} state={state} readOnly={readOnly} onOpenStep11={openStep11} />
              </StoryboardSection>
              <StoryboardSection
                {...section(2)}
                title="Đề xuất tài sản và trạng thái"
                intro="AI đề xuất tài sản mới (hiệu ứng, bộ phận, ký hiệu đang nằm lẫn) hoặc trạng thái còn thiếu. Duyệt một đề xuất là ghi ngay về bước 11 và mở lại storyboard."
                chip={countChip(
                  plan.states[2] === "done",
                  (manifest.proposals?.proposals.length ?? 0) === 0 ? "Chưa chạy" : `${pending} chờ xét`,
                  "ad-chip-proposals",
                )}
                testId="ad-section-proposals"
              >
                <ProposalsBlock
                  manifest={manifest}
                  state={state}
                  readOnly={readOnly}
                  onOpenStep11={openStep11}
                  projectId={projectId}
                  proposals={manifest.proposals}
                />
              </StoryboardSection>
              <StoryboardSection
                {...section(3)}
                title="Chốt manifest"
                intro="Chốt tạo phiên bản asset-manifest mới cho bước sau. Khi storyboard, ngôn ngữ hình ảnh hoặc kế hoạch hình chốt lại, bản này bị đánh dấu cũ và cần dựng lại."
                chip={countChip(
                  plan.states[3] === "done",
                  state.locked_version > 0 ? `Đã chốt v${state.locked_version}` : state.can_lock ? "Sẵn sàng chốt" : "Chưa chốt",
                  "ad-chip-lock",
                )}
                testId="ad-section-lock"
              >
                <LockBlock
                  manifest={manifest}
                  state={state}
                  readOnly={readOnly}
                  onOpenStep11={openStep11}
                  projectId={projectId}
                  proposals={manifest.proposals}
                />
              </StoryboardSection>
            </AiRunsProvider>
          </div>
        )}
      </AppShell>
      <WizardNav
        allowWhenLocked
        hint={
          state && state.locked_version > 0
            ? `Đã chốt v${state.locked_version}. Sang Thiết kế chuyển động.`
            : "Chốt asset-manifest để sang bước sau."
        }
        onBack={() => navigate(storyboardRoute(projectId))}
        onNext={() => navigate(comingRoute(VIEW_ASSET_DESIGN + 1, projectId))}
        nextDisabled={!state || state.locked_version === 0}
        nextLabel="Sang Thiết kế chuyển động"
        nextTestId="ad-next"
      />
    </div>
  );
}
