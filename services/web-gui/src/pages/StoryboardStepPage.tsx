import { useCallback, useContext, useEffect, useMemo, useState } from "react";
import { Navigate, useNavigate, useParams, useSearchParams } from "react-router-dom";
import type { StoryboardState } from "../api/client";
import { AiRunsProvider } from "../components/airun/AiRunsContext";
import { AppShell } from "../components/AppShell";
import researchStyles from "../components/research/research.module.css";
import type { StepStripProps } from "../components/StepStrip";
import {
  StoryboardAssetDrawSection,
  StoryboardAssetListSection,
} from "../components/storyboard/StoryboardAssetSections";
import { StoryboardReviewTab } from "../components/storyboard/StoryboardReviewTab";
import { StoryboardRunCard } from "../components/storyboard/StoryboardRunCard";
import { StoryboardRunningBanner } from "../components/storyboard/StoryboardRunningBanner";
import { StoryboardSection, type SectionState } from "../components/storyboard/StoryboardSection";
import { StoryboardShotsTab } from "../components/storyboard/StoryboardShotsTab";
import { ShotsRunQueueProvider } from "../components/storyboard/RunQueue";
import {
  blockersSummary,
  blockersTooltip,
  keyTarget,
  shotsDone,
  writeBlocker,
} from "../components/storyboard/storyboardModel";
import { Button, Card } from "../components/ui";
import { WizardNav } from "../components/WizardNav";
import { ProjectDraftContext } from "../context/ProjectDraftContext";
import { useProjectFlow } from "../context/ProjectFlowContext";
import { useRecentProject } from "../hooks/useRecentProject";
import {
  useStoryboard,
  type StoryboardControls,
  type StoryboardNotOpen,
} from "../hooks/useStoryboard";
import {
  STORYBOARD_ASSET_PARAM,
  STORYBOARD_BLOCK_PARAM,
  STORYBOARD_FOCUS_PARAM,
  STORYBOARD_REDRAW_NOTE_PARAM,
  STORYBOARD_SHOT_PARAM,
  STORYBOARD_FIX_PARAM,
  VIEW_STORYBOARD,
  storyboardFocusOf,
  storyboardRedrawOf,
  type StoryboardRedrawRequest,
  type StoryboardFocus,
  comingRoute,
  lockRoute,
  readOnlyReason,
  visualConceptRoute,
  visualPlanRoute,
  visualSequenceRoute,
} from "../utils/flow";
import { revealElement } from "../utils/revealElement";

const SUBTITLE =
  "Tài sản dùng lại và các shot của từng unit: cái gì ở đâu trong khung, chữ trên màn hình, khung hình vẽ sẵn.";

const ROLE =
  "Mỗi unit của chuỗi hình thành những shot nào, với những tài sản nào? Không đổi thứ tự unit của bước 9 và 10, không dựng chuyển động chi tiết.";

/** The keys of the four sections in the Creator's set of opened items. */
const SECTION_KEYS = ["section-1", "section-2", "section-3", "section-4"] as const;

/**
 * The key a section that is not done gets in the set while the Creator folded it:
 * a done section starts folded and opens on request, any other one starts open.
 */
function foldedKey(sectionKey: string): string {
  return `${sectionKey}-folded`;
}

/** Where each of the four sections stands, top to bottom, and the line each one shows under its head. */
interface SectionPlan {
  states: SectionState[];
  notes: (string | undefined)[];
}

/**
 * Works out the four sections from the state. A section is done when its work
 * is approved; it is locked while it has nothing yet and the section above is
 * not done; a section that has content while one above waits stays open with a
 * note. The first section with work left is current.
 */
function sectionsOf(s: StoryboardState): SectionPlan {
  const items = s.assets.items;
  const listDone = s.assets.approved;
  const drawDone = listDone && items.length > 0 && items.every((a) => a.status === "approved");
  const shotsAllDone = shotsDone(s);
  const lockDone = s.locked_version > 0 && s.draft.length === 0;
  const done = [listDone, drawDone, shotsAllDone, lockDone];
  const reachable = [
    true,
    listDone || items.some((a) => a.status !== "planned"),
    drawDone || s.shots_total > 0,
    shotsAllDone || s.locked_version > 0 || s.review.rounds > 0,
  ];
  const lockedWhy = [
    "",
    "Mở khi danh sách tài sản ở khối 1 đã duyệt.",
    "Mở khi mọi tài sản ở khối 2 đã vẽ và duyệt.",
    "Mở khi mọi unit ở khối 3 đã có shot và mọi shot đã duyệt.",
  ];
  const waitingWhy = [
    "",
    "Danh sách tài sản ở khối 1 đang chờ duyệt lại; duyệt lại để vẽ tiếp.",
    `${writeBlocker(s) || "Tài sản ở khối 2 chưa duyệt hết"}. Shot mới chỉ viết được khi khối 2 xong.`,
    "Khối 3 chưa xong: còn unit chưa có shot hoặc shot chưa duyệt.",
  ];
  let currentSet = false;
  const states: SectionState[] = done.map((d, i) => {
    if (d) return "done";
    if (!reachable[i]) return "locked";
    if (!currentSet) {
      currentSet = true;
      return "current";
    }
    return "open";
  });
  const notes = states.map((st, i) => {
    if (st === "locked") return lockedWhy[i];
    if (st === "done" || i === 0 || done[i - 1]) return undefined;
    return waitingWhy[i];
  });
  return { states, notes };
}

/** What each closed gate says and where it leads. */
const GATES: Record<
  Exclude<StoryboardNotOpen, null>,
  { text: string; back: string; route: (id: string) => string }
> = {
  script: { text: "Chốt kịch bản ở bước 7 trước.", back: "← Rà soát và chốt", route: lockRoute },
  concept: {
    text: "Chốt Ngôn ngữ hình ảnh ở bước 8 trước.",
    back: "← Ngôn ngữ hình ảnh",
    route: visualConceptRoute,
  },
  plan: {
    text: "Chốt Kế hoạch hình ở bước 9 trước.",
    back: "← Kế hoạch hình",
    route: visualPlanRoute,
  },
  sequence: {
    text: "Chốt Chuỗi hình ở bước 10 trước.",
    back: "← Chuỗi hình",
    route: visualSequenceRoute,
  },
};

/** Where the step stands and what comes next, for the line under the heading. */
/** What to do here, in order, when a link from asset design (step 12) lands on a block. */
function arrivalText(f: StoryboardFocus): string {
  const back = "chốt lại bước 11 ở khối 4 rồi bấm “Dựng lại manifest” ở bước 12";
  if (f.block === "list") {
    return `Từ bước 12: bấm “Sửa” ở dòng ${f.assetId} (khối 1) để sửa loại, trạng thái, tài sản cha hoặc mục quy tắc; sau đó “AI viết lại chi tiết”, duyệt lại danh sách, vẽ lại và duyệt hình ở khối 2, ${back}.`;
  }
  if (f.block === "draw") {
    return `Từ bước 12: vẽ lại hoặc duyệt hình ${f.assetId} ở khối 2, ${back}.`;
  }
  const where = f.shotId ? `shot ${f.shotId}` : `các shot dùng ${f.assetId}`;
  return `Từ bước 12: chỉnh ${where} ở khối 3 (tài sản và trạng thái trong shot), duyệt shot, ${back}.`;
}

function stripOf(s: StoryboardState, running: boolean): StepStripProps {
  if (running) {
    return {
      tone: "run",
      label: "AI đang làm",
      message: "Tài sản, shot đã duyệt và trường bạn sửa tay giữ nguyên.",
    };
  }
  if (s.locked_version > 0 && s.draft.length === 0) {
    return {
      tone: "ok",
      label: `Đã chốt v${s.locked_version}`,
      message: "Tiếp theo: thiết kế tài nguyên.",
    };
  }
  if (s.locked_version > 0) {
    return {
      tone: "wait",
      label: `v${s.locked_version} đã chốt · bản nháp v${s.next_version} có ${s.draft.length} thay đổi`,
      message: `Các bước sau vẫn dùng v${s.locked_version} tới khi bạn chốt bản mới.`,
    };
  }
  const assets = s.assets.items;
  if (assets.length === 0) {
    return {
      tone: "todo",
      label: "Chưa có tài sản",
      message: "Lập danh sách tài sản trước khi viết shot.",
    };
  }
  if (!s.assets.approved) {
    return {
      tone: "wait",
      label: "Danh sách tài sản chờ duyệt",
      message: "Viết chi tiết từng tài sản rồi duyệt danh sách để vẽ.",
    };
  }
  if (assets.some((a) => a.status !== "approved")) {
    return {
      tone: "wait",
      label: `Tài sản ${s.assets.approved_count}/${assets.length} đã duyệt`,
      message: "Vẽ và duyệt mọi tài sản trước khi AI viết shot.",
    };
  }
  if (s.empty_units.length > 0) {
    return {
      tone: "wait",
      label: `Còn ${s.empty_units.length} unit chưa có shot`,
      message: "Cho AI viết shot các unit còn trống.",
    };
  }
  if (s.shots_approved < s.shots_total) {
    return {
      tone: "wait",
      label: `Chờ bạn duyệt · ${s.shots_approved}/${s.shots_total} shot`,
      message: "Shot đã duyệt giữ nguyên khi unit khác viết lại.",
    };
  }
  return {
    tone: "wait",
    label: `Đã duyệt ${s.shots_total}/${s.shots_total} shot`,
    message:
      "Xử lý các máy kiểm ở khối Rà soát và chốt rồi chốt. AI rà soát là tuỳ chọn, không chặn chốt.",
  };
}

/**
 * Step 11 of the 21-step flow: the storyboard. Reading the locked sequence, it lists
 * the assets the video reuses (drawn once, approved one by one) and gives every
 * unit its shots, each with a frame drawn from the assets. The Creator has the AI
 * write them, edits, approves, has the whole storyboard reviewed and locks a
 * version the later steps read.
 */
export function StoryboardStepPage() {
  const params = useParams<{ id?: string }>();
  const draft = useContext(ProjectDraftContext);
  const flow = useProjectFlow();
  const navigate = useNavigate();
  const projectId = params.id ?? draft.projectId;
  const storyboard = useStoryboard(projectId);
  const recent = useRecentProject(projectId);
  // The done sections the Creator opened, and the sections not done that the Creator folded.
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(new Set());
  const [focusShot, setFocusShot] = useState<string | null>(null);
  const onFocused = useCallback(() => setFocusShot(null), []);
  const toggle = useCallback((id: string, open: boolean) => {
    setExpanded((prev) => {
      if (prev.has(id) === open) return prev;
      const next = new Set(prev);
      if (open) next.add(id);
      else next.delete(id);
      return next;
    });
  }, []);

  /** Shows a section's body whether it is done (opened) or not (no longer folded). */
  const openSection = useCallback(
    (sectionKey: string) => {
      toggle(sectionKey, true);
      toggle(foldedKey(sectionKey), false);
    },
    [toggle],
  );

  /** Opens the asset-drawing section, then scrolls to the asset's card and highlights it. */
  const revealAsset = useCallback(
    (assetId: string) => {
      openSection(SECTION_KEYS[1]);
      toggle(assetId, true);
      revealElement(`sb-asset-${assetId}`);
    },
    [openSection, toggle],
  );

  /** Lands on what a link from another step points to: the asset's row, its card, or the shots. */
  const revealFocus = useCallback(
    (focus: StoryboardFocus) => {
      if (focus.block === "list") {
        openSection(SECTION_KEYS[0]);
        revealElement(`sb-asset-row-${focus.assetId}`, "center");
        return;
      }
      if (focus.block === "draw") {
        revealAsset(focus.assetId);
        return;
      }
      openSection(SECTION_KEYS[2]);
      if (focus.shotId) setFocusShot(focus.shotId);
      else revealElement("sb-section-shots");
    },
    [openSection, revealAsset],
  );

  // Asset design (step 12) links here with `?focus=<asset id>&block=list|draw|shots[&shot=<id>]`
  // and one `fix=<note>` per problem, so the Creator lands where the problem is fixed and
  // reads what to fix. The parameters are consumed once the
  // asset list has loaded; the arrival note stays until the Creator closes it.
  const [searchParams, setSearchParams] = useSearchParams();
  const urlFocus = useMemo(() => storyboardFocusOf(searchParams), [searchParams]);
  const assetItems = storyboard.state?.assets.items;
  const [arrival, setArrival] = useState<StoryboardFocus | null>(null);
  const [missingFocus, setMissingFocus] = useState<string | null>(null);
  useEffect(() => {
    if (!urlFocus || !assetItems) return;
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        next.delete(STORYBOARD_FOCUS_PARAM);
        next.delete(STORYBOARD_BLOCK_PARAM);
        next.delete(STORYBOARD_SHOT_PARAM);
        next.delete(STORYBOARD_FIX_PARAM);
        return next;
      },
      { replace: true },
    );
    if (assetItems.some((a) => a.asset_id === urlFocus.assetId)) {
      setMissingFocus(null);
      setArrival(urlFocus);
      revealFocus(urlFocus);
    } else {
      setArrival(null);
      setMissingFocus(urlFocus.assetId);
    }
  }, [urlFocus, assetItems, setSearchParams, revealFocus]);

  // Asset production (step 15) links here with `?asset=<asset id>[&redraw_note=<text>]`: the page
  // scrolls to the asset and opens its redraw-with-note dialog with the note filled in. An asset
  // that cannot be redrawn here (not "drawn" yet, or approved) is only revealed, with a notice
  // that carries the note. The parameters are consumed once the asset list has loaded.
  const urlRedraw = useMemo(() => storyboardRedrawOf(searchParams), [searchParams]);
  const [redraw, setRedraw] = useState<StoryboardRedrawRequest | null>(null);
  const [redrawNotice, setRedrawNotice] = useState<StoryboardRedrawRequest | null>(null);
  const [missingRedraw, setMissingRedraw] = useState<string | null>(null);
  const redrawHandled = useCallback(() => setRedraw(null), []);
  useEffect(() => {
    if (!urlRedraw || !assetItems) return;
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        next.delete(STORYBOARD_ASSET_PARAM);
        next.delete(STORYBOARD_REDRAW_NOTE_PARAM);
        return next;
      },
      { replace: true },
    );
    const target = assetItems.find((a) => a.asset_id === urlRedraw.assetId);
    if (!target) {
      setMissingRedraw(urlRedraw.assetId);
      setRedrawNotice(null);
      return;
    }
    setMissingRedraw(null);
    revealAsset(urlRedraw.assetId);
    if (target.status === "drawn" && target.preview_path !== "") {
      setRedrawNotice(null);
      setRedraw(urlRedraw);
    } else {
      setRedrawNotice(urlRedraw);
    }
  }, [urlRedraw, assetItems, setSearchParams, revealAsset]);

  if (!projectId) return <Navigate to="/" replace />;

  const state = storyboard.state;
  const readOnly = !flow.editable;
  const gate = storyboard.notOpen ? GATES[storyboard.notOpen] : null;
  // The video's title goes into the description of every asset that is put in the library.
  const projectName =
    (recent?.project_id === projectId ? recent.topic?.trim() : "") ||
    draft.authoringTopic.trim() ||
    projectId.slice(0, 8);

  /** Opens what a finding or a pending unit points to, in the section that holds it. */
  function open(key: string) {
    const target = keyTarget(key);
    if (target === "asset") {
      revealAsset(key);
      return;
    }
    openSection(SECTION_KEYS[2]);
    // The shots block opens a shot in its modal, or shows a unit in the "by beat" view.
    setFocusShot(key);
  }

  return (
    <div data-testid="storyboard-page">
      <AppShell
        viewStep={VIEW_STORYBOARD}
        wide
        title="Storyboard"
        subtitle={SUBTITLE}
        role={ROLE}
        strip={state ? stripOf(state, storyboard.running !== null) : undefined}
      >
        {readOnly && flow.status && (
          <p className={researchStyles.banner} role="status" data-testid="sb-read-only">
            {readOnlyReason(flow.status)}
          </p>
        )}
        {missingFocus && (
          <p className={researchStyles.banner} role="status" data-testid="sb-focus-missing">
            Không tìm thấy tài sản {missingFocus} trong danh sách tài sản của bước 11.
          </p>
        )}
        {missingRedraw && (
          <p className={researchStyles.banner} role="status" data-testid="sb-redraw-missing">
            Không tìm thấy tài sản {missingRedraw} trong danh sách tài sản của bước 11.
          </p>
        )}
        {redrawNotice && (
          <div className={researchStyles.banner} role="status" data-testid="sb-redraw-notice">
            <span>
              {redrawNotice.assetId} chưa ở trạng thái “đã vẽ” (đã duyệt hoặc chưa có hình) nên chưa
              vẽ lại kèm ghi chú được ở đây. Bỏ duyệt hoặc mở khoá storyboard trước.
              {redrawNotice.note !== "" ? ` Ghi chú từ bước 15: ${redrawNotice.note}` : ""}
            </span>{" "}
            <Button variant="ghost" onClick={() => setRedrawNotice(null)} data-testid="sb-redraw-notice-close">
              Đóng
            </Button>
          </div>
        )}
        {arrival && state && (
          <div className={researchStyles.banner} role="status" data-testid="sb-arrival">
            {arrival.fixes && arrival.fixes.length > 0 && (
              <div data-testid="sb-arrival-fixes">
                <b>{arrival.assetId} CẦN SỬA:</b>
                <ul>
                  {arrival.fixes.map((fix) => (
                    <li key={fix}>{fix}</li>
                  ))}
                </ul>
              </div>
            )}
            <span>{arrivalText(arrival)}</span>{" "}
            <Button variant="ghost" onClick={() => setArrival(null)} data-testid="sb-arrival-close">
              Đóng
            </Button>
          </div>
        )}
        {gate && (
          <>
            <p className={researchStyles.hint} data-testid="sb-not-open">
              {gate.text}
            </p>
            <div className={researchStyles.actions}>
              <Button
                variant="ghost"
                onClick={() => navigate(gate.route(projectId))}
                data-testid="sb-go-back"
              >
                {gate.back}
              </Button>
            </div>
          </>
        )}
        {!state && !gate && storyboard.loadError && (
          <>
            <p className={researchStyles.error} role="alert" data-testid="sb-load-error">
              Không tải được bước Storyboard: {storyboard.loadError}
            </p>
            <div className={researchStyles.actions}>
              <Button
                variant="ghost"
                onClick={() => void storyboard.reload()}
                data-testid="sb-reload"
              >
                Tải lại
              </Button>
            </div>
          </>
        )}
        {!state && !gate && !storyboard.loadError && (
          <p className={researchStyles.hint} role="status">
            Đang tải…
          </p>
        )}
        {state && !gate && (
          <div className={researchStyles.body}>
            <StoryboardRunningBanner storyboard={storyboard} />
            <Card data-testid="sb-head-card">
              <div className={researchStyles.body}>
                <div data-testid="sb-input">
                  <b>Đầu vào:</b> Chuỗi hình v{state.input.sequence_version} ·{" "}
                  {state.input.units_count} unit · Kế hoạch hình v{state.input.plan_version} · Ngôn
                  ngữ hình ảnh v{state.input.concept_version} · Kịch bản v
                  {state.input.script_version}
                  {state.kit.ref_id ? ` · Kit ${state.kit.ref_id}` : ""}
                </div>
                {state.kit.missing && (
                  <div className={researchStyles.banner} role="status" data-testid="sb-kit-missing">
                    ⚠ {state.kit.message || "Dự án chưa chọn phong cách có kit vẽ ở bước 8."} Chưa
                    vẽ được tài sản và khung.
                  </div>
                )}
                {state.input.outdated.length > 0 && (
                  <div className={researchStyles.banner} role="status" data-testid="sb-outdated">
                    ⚠ Chuỗi hình chưa theo bản chốt mới nhất: {state.input.outdated.join("; ")}. Vẫn
                    sửa và duyệt được, nhưng chỉ chốt được sau khi bước 10 chốt lại.
                  </div>
                )}
              </div>
            </Card>
            <AiRunsProvider projectId={projectId} step="visual_storyboard" service="visual">
              <StoryboardSections
                projectId={projectId}
                projectName={projectName}
                state={state}
                storyboard={storyboard}
                readOnly={readOnly}
                expanded={expanded}
                onToggle={toggle}
                focusShot={focusShot}
                onFocused={onFocused}
                onOpen={open}
                redraw={redraw}
                onRedrawHandled={redrawHandled}
              />
            </AiRunsProvider>
            {storyboard.actionError && (
              <p className={researchStyles.error} role="alert" data-testid="sb-error">
                {storyboard.actionError}
              </p>
            )}
          </div>
        )}
      </AppShell>

      <WizardNav
        allowWhenLocked
        hint={
          state && state.locked_version > 0 ? (
            `Đã chốt v${state.locked_version}. Sang Thiết kế tài nguyên.`
          ) : state && state.blockers.length > 0 ? (
            <span data-testid="sb-hint-blockers" title={blockersTooltip(state.blockers)}>
              {blockersSummary(state.blockers)}
            </span>
          ) : (
            "Chốt storyboard để sang bước sau."
          )
        }
        onBack={() => navigate(visualSequenceRoute(projectId))}
        onNext={() => navigate(comingRoute(VIEW_STORYBOARD + 1, projectId))}
        nextDisabled={!state || state.locked_version === 0}
        nextLabel="Sang Thiết kế tài nguyên"
        nextTestId="sb-next"
      />
    </div>
  );
}

interface StoryboardSectionsProps {
  projectId: string;
  projectName: string;
  state: StoryboardState;
  storyboard: StoryboardControls;
  readOnly: boolean;
  expanded: ReadonlySet<string>;
  onToggle: (id: string, open: boolean) => void;
  focusShot: string | null;
  onFocused: () => void;
  onOpen: (key: string) => void;
  redraw: StoryboardRedrawRequest | null;
  onRedrawHandled: () => void;
}

/**
 * The four sections of step 11 in the order the work is done: the asset list,
 * drawing the assets, the shots of each unit, then the review and the lock.
 */
function StoryboardSections({
  projectId,
  projectName,
  state,
  storyboard,
  readOnly,
  expanded,
  onToggle,
  focusShot,
  onFocused,
  onOpen,
  redraw,
  onRedrawHandled,
}: StoryboardSectionsProps) {
  const { states, notes } = sectionsOf(state);
  const items = state.assets.items;
  const chip = (ok: boolean, text: string, testId: string) => (
    <span
      className={`${researchStyles.chip} ${ok ? researchStyles.chipOk : researchStyles.chipWait}`}
      data-testid={testId}
    >
      {text}
    </span>
  );
  const section = (i: number) => {
    const key = SECTION_KEYS[i];
    const done = states[i] === "done";
    return {
      number: i + 1,
      state: states[i],
      note: notes[i],
      expanded: done ? expanded.has(key) : !expanded.has(foldedKey(key)),
      onToggle: (open: boolean) => (done ? onToggle(key, open) : onToggle(foldedKey(key), !open)),
    };
  };

  return (
    <>
      <StoryboardSection
        {...section(0)}
        title="Danh sách tài sản cần vẽ"
        intro="AI đọc ngôn ngữ hình ảnh (bước 8) và kế hoạch hình (bước 9), liệt kê nhân vật, vật thể, phông nền sẽ xuất hiện, rồi viết chi tiết từng cái. Mỗi tài sản vẽ một lần, dùng lại ở nhiều shot. Duyệt danh sách để sang vẽ."
        chip={chip(
          state.assets.approved,
          items.length === 0
            ? "Chưa có"
            : state.assets.approved
              ? `Đã duyệt · ${items.length} tài sản`
              : `${state.assets.with_detail}/${items.length} có chi tiết`,
          "sb-chip-assets",
        )}
        testId="sb-section-assets"
      >
        <StoryboardAssetListSection
          projectId={projectId}
          state={state}
          storyboard={storyboard}
          readOnly={readOnly}
        />
      </StoryboardSection>
      <StoryboardSection
        {...section(1)}
        title="Vẽ tài sản"
        intro="Vẽ từng tài sản của danh sách đã duyệt theo kit của phong cách dự án, rồi duyệt hình từng cái."
        chip={chip(
          states[1] === "done",
          `${state.assets.approved_count}/${items.length} đã duyệt`,
          "sb-chip-draw",
        )}
        testId="sb-section-draw"
      >
        <StoryboardAssetDrawSection
          projectId={projectId}
          projectName={projectName}
          state={state}
          storyboard={storyboard}
          readOnly={readOnly}
          redraw={redraw}
          onRedrawHandled={onRedrawHandled}
        />
      </StoryboardSection>
      <StoryboardSection
        {...section(2)}
        title="Shot theo từng unit"
        intro="Mỗi unit của chuỗi hình thành 1 hoặc vài shot, viết lần lượt từ unit đầu; AI đọc shot của unit liền trước để giữ nhất quán. Khung hình ghép từ tài sản ở khối 2, không vẽ bằng AI."
        chip={chip(
          states[2] === "done",
          state.empty_units.length > 0
            ? `${state.shots_approved}/${state.shots_total} đã duyệt · ${state.empty_units.length} unit trống`
            : `${state.shots_approved}/${state.shots_total} đã duyệt`,
          "sb-chip-shots",
        )}
        testId="sb-section-shots"
      >
        <ShotsRunQueueProvider state={state}>
          <StoryboardRunCard state={state} storyboard={storyboard} readOnly={readOnly} />
          <StoryboardShotsTab
            projectId={projectId}
            state={state}
            storyboard={storyboard}
            readOnly={readOnly}
            focusShot={focusShot}
            onFocused={onFocused}
          />
        </ShotsRunQueueProvider>
      </StoryboardSection>
      <StoryboardSection
        {...section(3)}
        title="Rà soát và chốt"
        intro="Máy tự kiểm các điều kiện; AI rà soát khi bạn bấm và chỉ cảnh báo. Đủ điều kiện thì chốt thành phiên bản cho bước sau."
        chip={chip(
          states[3] === "done",
          state.locked_version > 0
            ? `Đã chốt v${state.locked_version}`
            : `${state.review.open_count} vấn đề`,
          "sb-chip-review",
        )}
        testId="sb-section-review"
      >
        <StoryboardReviewTab
          projectId={projectId}
          state={state}
          storyboard={storyboard}
          readOnly={readOnly}
          onOpen={onOpen}
        />
      </StoryboardSection>
    </>
  );
}
