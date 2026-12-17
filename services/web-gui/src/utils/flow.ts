/**
 * The 13 running steps of the production flow. The Creator sees them through
 * the 21-step view below (FLOW_VIEW). The server decides where
 * a project stands (`flow_step` + `run_state` on GET /v1/projects/:id, derived
 * by domain.FlowStateFor); this file only names the steps, says which screen
 * shows each, and whether the inputs behind a screen may still be edited.
 *
 * Review (8) is a screen, not a saved state: validate (7) finishes at
 * `awaiting_review` and nothing runs until the Creator presses start.
 *
 * "Hình minh hoạ" is its own numbered step at 5, BEFORE Code (6):
 * illustrations run first and Code reads what they drew.
 */
export const FLOW_LABELS = [
  "Ý tưởng",
  "Creative brief",
  "Viết kịch bản",
  "Storyboard",
  "Hình minh hoạ",
  "Code",
  "Validate",
  "Review",
  "Giọng đọc",
  "Render từng cảnh",
  "Merge + QC",
  "Kết quả",
  "Publish",
] as const;

/**
 * What each step is for, one sentence: the "Bước này:" line under a step's
 * title, and the preview of a step not reached yet.
 */
export const FLOW_STEP_PURPOSE = [
  "Viết ý tưởng ban đầu thành một câu hỏi rõ: vì sao đáng xem, điều đã biết và chưa biết. Chưa cần lời giải và chưa chọn cách kể.",
  "Thống nhất video làm cho ai, để người xem hiểu và nhớ điều gì, dài bao lâu, đăng ở đâu, giọng điệu nào và điều gì không nói tới.",
  "Dựng dàn ý và lời thoại theo các beat của format, bám theo brief đã duyệt.",
  "Chia chuyện thành cảnh và shot: mỗi cảnh có lời đọc và những gì xuất hiện trên màn hình.",
  "Chuẩn bị hình cho từng shot: dùng lại hình trong thư viện, AI vẽ hình còn thiếu, bạn duyệt.",
  "Viết code Remotion dựng từng cảnh từ storyboard và hình; hệ thống tự kiểm code trước khi gửi đi.",
  "Máy kiểm code và luật trước khi render. Chưa tốn chi phí.",
  "Nhìn lại toàn bộ một lần: lời thoại, chất lượng, phụ đề, nhạc nền, rồi bắt đầu tạo video.",
  "Đọc giọng chính thức cho từng câu thoại.",
  "Render từng cảnh thành video.",
  "Ghép cảnh, giọng, phụ đề và nhạc; kiểm chất lượng.",
  "Xem, tải video, dựng lại với cấu hình khác hoặc làm bản Shorts.",
  "Kết nối kênh YouTube, điền tiêu đề, mô tả và đăng video.",
] as const;


export const FLOW_INIT = 1;
export const FLOW_CONFIG = 2;
export const FLOW_STORY = 3;
export const FLOW_VISUAL = 4;
export const FLOW_ILLUSTRATIONS = 5;
export const FLOW_CODE = 6;
export const FLOW_VALIDATE = 7;
export const FLOW_REVIEW = 8;
export const FLOW_TTS = 9;
export const FLOW_RESULT = 12;

export const FLOW_PUBLISH = 13;

/** The theme colour that marks a phase (a token in theme.css). */
export type PhaseTone = "info" | "accent" | "run" | "accent2";

/** The four phases of the flow (see ADR-0042), in order. */
export const FLOW_VIEW_PHASES = [
  { name: "Tiền kỳ · Nội dung", tone: "info" },
  { name: "Tiền kỳ · Hình ảnh", tone: "accent" },
  { name: "Sản xuất", tone: "run" },
  { name: "Hậu kỳ", tone: "accent2" },
] as const satisfies readonly { name: string; tone: PhaseTone }[];

/**
 * One step of the 21-step flow the Creator sees (ADR-0059, the mockup). The
 * project still runs the 13 steps above; `server` lists which of them this
 * step shows, and is empty for a step with a screen of its own or not built
 * yet. Running steps 5-13 (illustrations to publish) have no step here.
 */
export interface FlowViewStep {
  n: number;
  label: string;
  /** Screen title when it differs from the label ("Định hướng sáng tạo"). */
  title?: string;
  /** Index in FLOW_VIEW_PHASES. */
  phase: 0 | 1 | 2 | 3;
  /** The flow waits here for the Creator to approve (◆). */
  gate?: boolean;
  /** The Creator may skip the step; it never holds the flow back. */
  optional?: boolean;
  server: readonly number[];
  /**
   * The step has a screen of its own that no running step stands behind (it
   * is not one of the 13 steps the server derives a project's position from).
   */
  screen?: "research" | "story" | "beats" | "script" | "lock" | "visual-concept" | "visual-plan" | "visual-sequence" | "storyboard" | "asset-design" | "motion" | "animatic" | "asset-production" | "animation-production" | "shot-review" | "edit-manifest" | "sound-mix" | "final-qc" | "delivery";
  /** The JSON file the step produces; the "not developed" page names it. */
  output?: string;
  /** What the step holds, in a few words, for the flow map. */
  note: string;
}

export const FLOW_VIEW: readonly FlowViewStep[] = [
  { n: 1, phase: 0, label: "Ý tưởng", title: "Ý tưởng ban đầu", gate: true, server: [1], note: "Đề tài, câu hỏi trung tâm, vì sao thú vị, đã biết và chưa biết" },
  { n: 2, phase: 0, label: "Creative brief", title: "Định hướng sáng tạo", gate: true, server: [2], note: "Khán giả, thời lượng, giọng điệu, mục tiêu học tập, điều cần tránh" },
  { n: 3, phase: 0, label: "Nghiên cứu", title: "Nghiên cứu và kiểm chứng", gate: true, optional: true, server: [], screen: "research", note: "Câu hỏi cần tra, prompt chép ra ngoài, dán kết quả, kiểm link và đoạn trích" },
  { n: 4, phase: 0, label: "Câu chuyện", title: "Xây dựng câu chuyện", gate: true, server: [], screen: "story", note: "Góc tiếp cận, câu hỏi mở đầu, lời hứa, chuỗi nhân quả, payoff, dữ kiện dùng" },
  { n: 5, phase: 0, label: "Beat sheet", title: "Dàn ý · beat sheet", gate: true, server: [], screen: "beats", note: "Beat, chức năng, mục tiêu, dữ kiện, thời lượng" },
  { n: 6, phase: 0, label: "Viết kịch bản", gate: true, server: [3], screen: "script", note: "Lời thoại theo beat, chuyển tiếp, nghe thử" },
  { n: 7, phase: 0, label: "Rà soát và chốt", title: "Rà soát và chốt kịch bản", gate: true, server: [], screen: "lock", note: "Rà soát, ghi chú bàn giao, chốt phiên bản" },
  { n: 8, phase: 1, label: "Ngôn ngữ hình ảnh", gate: true, server: [], screen: "visual-concept", note: "Phong cách, bảng màu, cách vẽ khái niệm, chữ, chuyển động, điều không dùng, kiểm khả thi" },
  { n: 9, phase: 1, label: "Kế hoạch hình", gate: true, server: [], screen: "visual-plan", note: "Chia kịch bản thành các đơn vị hình, mỗi đơn vị một mục tiêu truyền đạt, cách hiển thị và thời lượng" },
  { n: 10, phase: 1, label: "Chuỗi hình", gate: true, server: [], screen: "visual-sequence", note: "Vai trò trong mạch, nhịp, chuyển cảnh và motif của từng đơn vị hình" },
  { n: 11, phase: 1, label: "Storyboard", gate: true, server: [4], screen: "storyboard", note: "Cảnh, shot, lời đọc, hình trên màn" },
  { n: 12, phase: 1, label: "Thiết kế tài nguyên", gate: true, server: [], screen: "asset-design", note: "Nhân vật, vật thể, bối cảnh dùng chung cả video" },
  { n: 13, phase: 1, label: "Thiết kế chuyển động", gate: true, server: [], screen: "motion", output: "motion-spec.json", note: "Trạng thái đầu/cuối, hành động, timing, đồng bộ lời đọc và chuyển cảnh theo từng shot" },
  { n: 14, phase: 1, label: "Animatic & duyệt tiền kỳ", gate: true, server: [], screen: "animatic", output: "animatic-review.json", note: "Ghép khung shot với giọng đọc, xem cả mạch, ghi vấn đề và duyệt tiền kỳ" },
  { n: 15, phase: 2, label: "Sản xuất hình", server: [], screen: "asset-production", output: "asset-production.json", note: "Hoàn thiện từng tài nguyên đến mức sẵn sàng animation: đủ lớp (Part) và state" },
  { n: 16, phase: 2, label: "Sản xuất animation", server: [], screen: "animation-production", output: "animation-production.json", note: "Từng shot: AI điền tham số timeline, bộ dựng Remotion ghép cảnh và render" },
  { n: 17, phase: 2, label: "Review shot & sửa", gate: true, server: [], screen: "shot-review", output: "shot-review.json", note: "Xem từng shot đã render, ghi lỗi, mức độ, cách sửa và quyết định duyệt" },
  { n: 18, phase: 2, label: "Dựng & compositing", server: [], screen: "edit-manifest", output: "edit-manifest.json", note: "Ghép các shot đã duyệt theo thứ tự, thời điểm và chuyển cảnh, render bản picture lock" },
  { n: 19, phase: 3, label: "Âm thanh & mix", server: [], screen: "sound-mix", output: "sound-mix.json", note: "Các track âm thanh, nguồn, gain, giấy phép; xuất master audio và video có âm thanh" },
  { n: 20, phase: 3, label: "QC cuối", gate: true, server: [], screen: "final-qc", output: "final-qc.json", note: "Kiểm khoa học, hình, âm thanh, kỹ thuật và giấy phép trước khi xuất" },
  { n: 21, phase: 3, label: "Xuất & bàn giao", gate: true, server: [], screen: "delivery", output: "delivery-manifest.json", note: "Bản master, bản theo nền tảng, thumbnail, phụ đề, metadata, giấy phép và thông tin bàn giao" },
];

/**
 * The step of the 21-step flow that shows running step `step`, if any. Running
 * steps 5-13 show in no step, so callers must handle `undefined`; a project
 * standing at one of them is placed with `viewOfProject`.
 */
export function viewStepOf(step: number): FlowViewStep | undefined {
  return FLOW_VIEW.find((v) => v.server.includes(step));
}

/** The last running step that a step of the 21-step flow shows (the storyboard). */
export const LAST_VIEWED_RUNNING_STEP = 4;

/**
 * The step of the 21-step flow where a project past the storyboard stands: the motion design step,
 * whose not-developed link forwards to its screen.
 */
export const VIEW_FIRST_COMING = 13;

/** The highest step number a saved link to a step page may carry. */
export const LINKED_VIEW_STEP_MAX = 23;

/**
 * The step of the 21-step flow where a project at running step `flowStep`
 * stands: the step that shows it, or, for a project at running step 5-13 (no
 * step shows those), the first step after the storyboard that has no screen.
 * Undefined for a position outside the 13 running steps (0, or a stale number).
 */
export function viewOfProject(flowStep: number): FlowViewStep | undefined {
  if (flowStep > LAST_VIEWED_RUNNING_STEP && flowStep <= FLOW_LABELS.length) {
    return FLOW_VIEW.find((v) => v.n === VIEW_FIRST_COMING);
  }
  return viewStepOf(flowStep);
}

/**
 * Where a project's current step opens, for a link that no longer has a screen
 * of its own: the not-developed page of the step the project stands at when
 * it is past the storyboard, otherwise the resume page that picks the right
 * screen; home when there is no project.
 */
export function currentStepRoute(flowStep: number, projectId: string): string {
  if (!projectId) return "/";
  if (flowStep > LAST_VIEWED_RUNNING_STEP) return comingRoute(VIEW_FIRST_COMING, projectId);
  return `/projects/${projectId}/resume`;
}

/** The number, in the 21-step flow, of the research step. */
export const VIEW_RESEARCH = 3;

/** The number, in the 21-step flow, of the story step. */
export const VIEW_STORY = 4;

/** The number, in the 21-step flow, of the beat sheet step. */
export const VIEW_BEATS = 5;

/** Whether the app has a screen for the step: a running step behind it, or a screen of its own. */
export function isBuilt(view: FlowViewStep): boolean {
  return view.server.length > 0 || !!view.screen;
}

/** The screen that tells the Creator step `n` of the 21-step flow is not developed yet. */
export function comingRoute(n: number, projectId: string): string {
  return projectId ? `/projects/${projectId}/coming/${n}` : `/create/coming/${n}`;
}

/** The screen of a step of the 21-step flow that has one of its own (not a running step's). */
export function screenRoute(view: FlowViewStep, projectId: string): string {
  return `/projects/${projectId}/${view.screen}`;
}

/** The screen of the story step. */
export function storyRoute(projectId: string): string {
  return `/projects/${projectId}/story`;
}

/** What the steps before a step with a screen of its own have finished. */
export interface ScreenStanding {
  /** The research table is approved or the step was skipped. */
  researchResolved: boolean;
  storyApproved: boolean;
  beatsApproved: boolean;
  scriptApproved: boolean;
  /** A version of the script is locked. */
  scriptLocked: boolean;
  /** A version of the visual concept is locked. */
  conceptLocked: boolean;
  /** A version of the visual plan is locked. */
  planLocked: boolean;
  /** A version of the visual sequence is locked. */
  sequenceLocked: boolean;
  /** A version of the storyboard is locked. */
  storyboardLocked: boolean;
  /** A version of the asset manifest is locked. */
  assetManifestLocked: boolean;
  /** A version of the motion spec is locked. */
  motionLocked: boolean;
  /** The newest locked version of the animatic review approves pre-production. */
  animaticApproved: boolean;
  /** A version of the asset production is locked. */
  assetProductionLocked: boolean;
  /** A version of the animation production is locked. */
  animationLocked: boolean;
  /** The newest locked version of the shot review approves at least one shot. */
  shotReviewApproved: boolean;
  /** A version of the edit manifest is locked. */
  editLocked: boolean;
  /** A version of the sound mix is locked. */
  soundLocked: boolean;
  /** The newest locked version of the final QC passes and is current, so step 21 may open. */
  finalQcPassed: boolean;
  /** A version of the delivery manifest is locked. */
  deliveryLocked: boolean;
}

/**
 * Where a step with a screen of its own stands for a project at running step
 * `flowStep`. Confirming the config step moves the project to the story step
 * (3), which opens research; each later screen opens once the one before it is
 * approved (research: or skipped). All count as passed once the project has
 * moved on to the script. A "pending" step is closed in the step menu.
 */
export function screenStatus(view: FlowViewStep, flowStep: number, standing: ScreenStanding): StepStatus {
  if (flowStep <= FLOW_CONFIG) return "pending";
  if (flowStep > FLOW_STORY) return "done";
  switch (view.screen) {
    case "research":
      return standing.researchResolved ? "done" : "waiting";
    case "story":
      if (!standing.researchResolved) return "pending";
      return standing.storyApproved ? "done" : "waiting";
    case "beats":
      if (!standing.storyApproved) return "pending";
      return standing.beatsApproved ? "done" : "waiting";
    case "lock":
      if (!standing.scriptApproved) return "pending";
      return standing.scriptLocked ? "done" : "waiting";
    case "visual-concept":
      if (!standing.scriptLocked) return "pending";
      return standing.conceptLocked ? "done" : "waiting";
    case "visual-plan":
      if (!standing.conceptLocked) return "pending";
      return standing.planLocked ? "done" : "waiting";
    case "visual-sequence":
      if (!standing.planLocked) return "pending";
      return standing.sequenceLocked ? "done" : "waiting";
    case "storyboard":
      if (!standing.sequenceLocked) return "pending";
      return standing.storyboardLocked ? "done" : "waiting";
    case "asset-design":
      if (!standing.storyboardLocked) return "pending";
      return standing.assetManifestLocked ? "done" : "waiting";
    case "motion":
      if (!standing.assetManifestLocked) return "pending";
      return standing.motionLocked ? "done" : "waiting";
    case "animatic":
      if (!standing.motionLocked) return "pending";
      return standing.animaticApproved ? "done" : "waiting";
    case "asset-production":
      if (!standing.animaticApproved) return "pending";
      return standing.assetProductionLocked ? "done" : "waiting";
    case "animation-production":
      if (!standing.assetProductionLocked) return "pending";
      return standing.animationLocked ? "done" : "waiting";
    case "shot-review":
      if (!standing.animationLocked) return "pending";
      return standing.shotReviewApproved ? "done" : "waiting";
    case "edit-manifest":
      if (!standing.shotReviewApproved) return "pending";
      return standing.editLocked ? "done" : "waiting";
    case "sound-mix":
      if (!standing.editLocked) return "pending";
      return standing.soundLocked ? "done" : "waiting";
    case "final-qc":
      if (!standing.soundLocked) return "pending";
      return standing.finalQcPassed ? "done" : "waiting";
    case "delivery":
      if (!standing.finalQcPassed) return "pending";
      return standing.deliveryLocked ? "done" : "waiting";
    default:
      if (!standing.beatsApproved) return "pending";
      return standing.scriptApproved ? "done" : "waiting";
  }
}

/**
 * Whether step `view` lies past the pre-production review (step 14) while that review is not
 * done for the project, i.e. its newest locked version does not approve. Such a step stays
 * closed in the step menu, the way a screen step stays closed until the one before it is done.
 */
export function closedByPreproductionGate(
  view: FlowViewStep,
  flowStep: number,
  standing: ScreenStanding,
): boolean {
  if (view.n <= VIEW_ANIMATIC) return false;
  const gate = FLOW_VIEW[VIEW_ANIMATIC - 1];
  return !gate || screenStatus(gate, flowStep, standing) !== "done";
}

/** The number, in the 21-step flow, of the script step. */
export const VIEW_SCRIPT = 6;

/** The number, in the 21-step flow, of the lock step. */
export const VIEW_LOCK = 7;

/** The number, in the 21-step flow, of the visual concept step. */
export const VIEW_VISUAL_CONCEPT = 8;

/** The number, in the 21-step flow, of the visual plan step. */
export const VIEW_VISUAL_PLAN = 9;

/** The number, in the 21-step flow, of the visual sequence step. */
export const VIEW_VISUAL_SEQUENCE = 10;

/** The number, in the 21-step flow, of the storyboard step. */
export const VIEW_STORYBOARD = 11;

/** The number, in the 21-step flow, of the asset design step. */
export const VIEW_ASSET_DESIGN = 12;

/** The number, in the 21-step flow, of the motion design step. */
export const VIEW_MOTION = 13;

/** The screen of the motion design step; with `shotId` it opens and scrolls to that shot. */
export function motionRoute(projectId: string, shotId?: string): string {
  const base = `/projects/${projectId}/motion`;
  if (!shotId) return base;
  return `${base}?${new URLSearchParams({ [MOTION_SHOT_PARAM]: shotId }).toString()}`;
}

/** The query parameter that makes the motion screen open and scroll to one shot. */
export const MOTION_SHOT_PARAM = "shot";

/** The number, in the 21-step flow, of the animatic and pre-production review step. */
export const VIEW_ANIMATIC = 14;

/** The screen of the animatic and pre-production review step. */
export function animaticRoute(projectId: string): string {
  return `/projects/${projectId}/animatic`;
}

/** The number, in the 21-step flow, of the asset production step. */
export const VIEW_ASSET_PRODUCTION = 15;

/** The screen of the asset production step. */
export function assetProductionRoute(projectId: string): string {
  return `/projects/${projectId}/asset-production`;
}

/** The number, in the 21-step flow, of the animation production step. */
export const VIEW_ANIMATION_PRODUCTION = 16;

/** The screen of the animation production step. */
export function animationProductionRoute(projectId: string): string {
  return `/projects/${projectId}/animation-production`;
}

/** The number, in the 21-step flow, of the shot review step. */
export const VIEW_SHOT_REVIEW = 17;

/** The screen of the shot review step. */
export function shotReviewRoute(projectId: string): string {
  return `/projects/${projectId}/shot-review`;
}

/** The number, in the 21-step flow, of the edit and compositing step. */
export const VIEW_EDIT_MANIFEST = 18;

/** The screen of the edit and compositing step. */
export function editManifestRoute(projectId: string): string {
  return `/projects/${projectId}/edit-manifest`;
}

/** The number, in the 21-step flow, of the audio and mix step. */
export const VIEW_SOUND_MIX = 19;

/** The screen of the audio and mix step. */
export function soundMixRoute(projectId: string): string {
  return `/projects/${projectId}/sound-mix`;
}

/** The number, in the 21-step flow, of the final QC step. */
export const VIEW_FINAL_QC = 20;

/** The screen of the final QC step. */
export function finalQcRoute(projectId: string): string {
  return `/projects/${projectId}/final-qc`;
}

/** The number, in the 21-step flow, of the export and delivery step. */
export const VIEW_DELIVERY = 21;

/** The screen of the export and delivery step. */
export function deliveryRoute(projectId: string): string {
  return `/projects/${projectId}/delivery`;
}

/**
 * Whether step `view` lies past the final QC while the QC is not done for the project: its newest
 * locked version does not pass or is no longer current. Such a step stays closed in the step menu,
 * the way a step past the pre-production review does.
 */
export function closedByFinalQcGate(view: FlowViewStep, flowStep: number, standing: ScreenStanding): boolean {
  if (view.n <= VIEW_FINAL_QC) return false;
  const gate = FLOW_VIEW[VIEW_FINAL_QC - 1];
  return !gate || screenStatus(gate, flowStep, standing) !== "done";
}

/** The query parameters step 17 sends to step 16: the shot to fix and the note for it. */
export const ANIMATION_FIX_SHOT_PARAM = "shot";
export const ANIMATION_FIX_NOTE_PARAM = "fix_note";

/** What step 17 asks of step 16: fix one shot, following a note. */
export interface AnimationFixRequest {
  shotId: string;
  note: string;
}

/** The screen of step 16 opened on one shot, with the note that prefills its AI run. */
export function animationFixRoute(projectId: string, shotId: string, note: string): string {
  const q = new URLSearchParams({ [ANIMATION_FIX_SHOT_PARAM]: shotId });
  if (note.trim() !== "") q.set(ANIMATION_FIX_NOTE_PARAM, note.trim());
  return `${animationProductionRoute(projectId)}?${q.toString()}`;
}

/** The fix request in the URL of step 16; null when there is none. */
export function animationFixOf(params: URLSearchParams): AnimationFixRequest | null {
  const shotId = params.get(ANIMATION_FIX_SHOT_PARAM);
  if (!shotId) return null;
  return { shotId, note: params.get(ANIMATION_FIX_NOTE_PARAM) ?? "" };
}

/** The screen of the asset design step. */
export function assetDesignRoute(projectId: string): string {
  return `/projects/${projectId}/asset-design`;
}

/** The query parameters that make the storyboard screen land on one asset to fix. */
export const STORYBOARD_FOCUS_PARAM = "focus";
export const STORYBOARD_BLOCK_PARAM = "block";
export const STORYBOARD_SHOT_PARAM = "shot";
/** One note of what to fix on the asset; the parameter repeats, one note each. */
export const STORYBOARD_FIX_PARAM = "fix";

/**
 * The query parameters step 15 sends to the storyboard screen: the asset to redraw and the
 * Creator's note, which prefills that asset's redraw-with-note dialog.
 */
export const STORYBOARD_ASSET_PARAM = "asset";
export const STORYBOARD_REDRAW_NOTE_PARAM = "redraw_note";

/** What step 15 asks of the storyboard screen: redraw one asset, with the Creator's note. */
export interface StoryboardRedrawRequest {
  assetId: string;
  note: string;
}

/** The screen of the storyboard step with the redraw dialog of one asset to open (step 15's "Sửa ở bước 11"). */
export function storyboardRedrawRoute(projectId: string, assetId: string, note: string): string {
  const q = new URLSearchParams({ [STORYBOARD_ASSET_PARAM]: assetId });
  if (note.trim() !== "") q.set(STORYBOARD_REDRAW_NOTE_PARAM, note.trim());
  return `/projects/${projectId}/storyboard?${q.toString()}`;
}

/** The redraw request in the URL of the storyboard screen; null when there is none. */
export function storyboardRedrawOf(params: URLSearchParams): StoryboardRedrawRequest | null {
  const assetId = params.get(STORYBOARD_ASSET_PARAM);
  if (!assetId) return null;
  return { assetId, note: params.get(STORYBOARD_REDRAW_NOTE_PARAM) ?? "" };
}

/** The block of the storyboard screen a fix is made in: asset list, drawing, or shots. */
export type StoryboardFocusBlock = "list" | "draw" | "shots";

/** What the storyboard screen opens on arrival: an asset, in a block, and maybe one shot. */
export interface StoryboardFocus {
  assetId: string;
  block: StoryboardFocusBlock;
  shotId?: string;
  /** What step 12 says must be fixed on the asset at this place, one note each. */
  fixes?: string[];
}

/**
 * The screen of the storyboard step; with `focus` the screen opens that block, scrolls
 * to the asset's row or card (or opens the shot) and highlights it.
 */
export function storyboardRoute(projectId: string, focus?: StoryboardFocus): string {
  const base = `/projects/${projectId}/storyboard`;
  if (!focus) return base;
  const q = new URLSearchParams({ [STORYBOARD_FOCUS_PARAM]: focus.assetId, [STORYBOARD_BLOCK_PARAM]: focus.block });
  if (focus.shotId) q.set(STORYBOARD_SHOT_PARAM, focus.shotId);
  for (const fix of focus.fixes ?? []) q.append(STORYBOARD_FIX_PARAM, fix);
  return `${base}?${q.toString()}`;
}

/** The focus a storyboard URL carries, or null; an unknown block falls back to the drawing. */
export function storyboardFocusOf(params: URLSearchParams): StoryboardFocus | null {
  const assetId = params.get(STORYBOARD_FOCUS_PARAM);
  if (!assetId) return null;
  const raw = params.get(STORYBOARD_BLOCK_PARAM);
  const block: StoryboardFocusBlock = raw === "list" || raw === "shots" ? raw : "draw";
  const shotId = params.get(STORYBOARD_SHOT_PARAM) || undefined;
  const fixes = params.getAll(STORYBOARD_FIX_PARAM).filter((f) => f.trim() !== "");
  return {
    assetId,
    block,
    ...(shotId ? { shotId } : {}),
    ...(fixes.length > 0 ? { fixes } : {}),
  };
}

/** The screen of the visual sequence step. */
export function visualSequenceRoute(projectId: string): string {
  return `/projects/${projectId}/visual-sequence`;
}

/** The screen of the visual plan step. */
export function visualPlanRoute(projectId: string): string {
  return `/projects/${projectId}/visual-plan`;
}

/** The screen of the visual concept step. */
export function visualConceptRoute(projectId: string): string {
  return `/projects/${projectId}/visual-concept`;
}

/** The screen of the lock step. */
export function lockRoute(projectId: string): string {
  return `/projects/${projectId}/lock`;
}

/** The screen of the script step. */
export function scriptRoute(projectId: string): string {
  return `/projects/${projectId}/script`;
}

/** The script screen opened on one line ("b2.4"), which it scrolls to and lights up. */
export function scriptLineRoute(projectId: string, line: string): string {
  return `${scriptRoute(projectId)}?line=${encodeURIComponent(line)}`;
}

/** The beat a line id belongs to ("b2.4" → "b2"). */
export function beatOfLine(lineId: string): string {
  return lineId.split(".")[0];
}

/** The screen of the beat sheet step. */
export function beatsRoute(projectId: string): string {
  return `/projects/${projectId}/beats`;
}

/** The phase that holds step `n` of the 21-step flow, or null for a number outside it. */
export function phaseOfView(n: number): FlowPhase | null {
  const view = FLOW_VIEW.find((v) => v.n === n);
  if (!view) return null;
  const phase = FLOW_VIEW_PHASES[view.phase];
  return { index: view.phase, name: phase.name, tone: phase.tone };
}

/**
 * "Bước 9 — Storyboard": a step named with its number in the 21-step flow,
 * for text that stands alone (the AI chain's progress, the video list). A
 * screen's own title is just the name (flowStepName): the line above it
 * already says "<nhóm> · Bước n/21". Both use the step rail's names.
 */
export function flowTitle(step: number): string {
  // A step outside the flow (a stale or hand-edited ?step=) keeps its number
  // rather than printing "undefined".
  if (!Number.isInteger(step)) return "Bước";
  const view = viewOfProject(step);
  return view ? `Bước ${view.n} — ${view.label}` : `Bước ${step}`;
}

/** "Storyboard": the name a screen of running step `step` carries as its title. */
export function flowStepName(step: number): string {
  const view = viewStepOf(step);
  return view ? (view.title ?? view.label) : (FLOW_LABELS[step - 1] ?? `Bước ${step}`);
}

/**
 * The name of a logged event's step as the step rail shows it. The server's
 * `step_label` is the fallback for a flow step the web app does not know.
 */
export function eventStepLabel(event: { flow_step: number; step_label: string }): string {
  return FLOW_LABELS[event.flow_step - 1] ?? event.step_label;
}

export type RunState = "idle" | "running" | "failed" | "done";

/**
 * Screen that shows a running step of an existing project. Steps 1-4 open
 * through the resume page; a running step past the storyboard has no screen in
 * the flow, so it opens the step the project stands at. Always opened only to look.
 */
export function flowRoute(step: number, projectId: string): string {
  if (step > LAST_VIEWED_RUNNING_STEP) return comingRoute(VIEW_FIRST_COMING, projectId);
  return `/projects/${projectId}/resume?step=${step}&view=1`;
}

/**
 * Wizard route for authoring steps 1-6 (the screens that hold a draft). Steps
 * 5 and 6 have no wizard screen: both routes open the not-developed page of
 * step 13, where a project past the storyboard stands.
 */
export function authoringRoute(step: number): string {
  if (step <= 1) return "/";
  if (step === 2) return "/create/script/brief";
  if (step === 3) return "/create/script/outline";
  if (step === 4) return "/create/script/storyboard";
  if (step === 5) return "/create/script/illustrations";
  return "/create/script/code";
}


/** Steps a worker runs with nothing for the Creator to do. */
export const AUTO_STEPS: ReadonlySet<number> = new Set([FLOW_VALIDATE, FLOW_TTS, FLOW_TTS + 1, FLOW_TTS + 2]);

/** A phase of the flow with its position (0-based) in FLOW_VIEW_PHASES. */
export interface FlowPhase {
  index: number;
  name: string;
  tone: PhaseTone;
}

/** The phase that holds running step `step`, or null for a step outside the flow. */
export function phaseOf(step: number): FlowPhase | null {
  const view = viewStepOf(step);
  return view ? phaseOfView(view.n) : null;
}

/** Hiển thị của một bước trong thanh bước / menu dọc. */
export type StepStatus = "done" | "waiting" | "running" | "failed" | "cancelled" | "pending";

/**
 * Trạng thái của bước `step` cho dự án ở (flowStep, runState). Bước trước bước
 * hiện tại là xong, bước hiện tại mang trạng thái chạy của nó, các bước sau
 * chưa tới.
 */
export function stepStatus(step: number, flowStep: number, runState: string | undefined): StepStatus {
  if (!flowStep || step > flowStep) return "pending";
  if (step < flowStep) return "done";
  switch (runState) {
    case "running":
      return "running";
    case "failed":
      return "failed";
    case "cancelled":
      return "cancelled";
    case "done":
      return "done";
    default:
      return "waiting";
  }
}

/**
 * The read-only preview of a step the project has not reached. Under /projects/:id when a project exists, so the
 * step menu keeps following that project.
 */
export function previewRoute(step: number, projectId: string): string {
  return projectId ? `/projects/${projectId}/preview/${step}` : `/create/preview/${step}`;
}

/**
 * Whether the authoring inputs (steps 1-5) of a project can still be changed.
 * Mirrors the server's own lock (domain.IsAuthoringEditable): a draft, or a
 * project that failed at some step. Anything else — validating, waiting at
 * review, rendering, done — is view-only, so the UI says so up front instead of
 * letting an edit through to a refusal.
 */
export function isAuthoringEditable(status: string | undefined): boolean {
  if (!status) return true; // not loaded yet / no project yet: nothing to lock
  return status === "draft" || status.startsWith("failed_at_");
}

/** Why the inputs are read-only, in words for the banner. */
export function readOnlyReason(status: string): string {
  if (status === "awaiting_review") {
    return "Dự án đang chờ duyệt, chỉ có thể xem. Muốn sửa, chọn “Quay lại sửa script” ở bước Review.";
  }
  if (status === "ready_to_publish" || status === "publishing" || status === "published") {
    return "Video đã hoàn tất, các bước trước chỉ để xem. Muốn thay đổi, hãy tạo bản mới.";
  }
  return "Dự án đang chạy, các bước trước chỉ để xem cho đến khi hoàn tất.";
}

/** Bước nào có worker để dừng (khớp runningStatusToStep của orchestrator). */
export function isCancellableStep(step: number): boolean {
  return step === FLOW_VALIDATE || step === FLOW_TTS || step === FLOW_TTS + 1 || step === FLOW_TTS + 2;
}

/** Điều gì được giữ / mất khi hủy bước này — nói thật, không hứa hơn hệ thống làm. */
export function cancelExplain(step: number): string {
  switch (step) {
    case FLOW_VALIDATE:
      return "Kiểm tra kịch bản sẽ dừng ngay, không mất chi phí.";
    case FLOW_TTS:
      return "Tạo giọng đọc sẽ dừng ngay. Khi chạy tiếp, bước này bắt đầu lại từ đầu.";
    case FLOW_TTS + 1:
      return "Render sẽ dừng ngay. Phần đã dựng được giữ lại nên lần chạy tiếp sẽ nhanh hơn.";
    default:
      return "Merge + QC sẽ dừng ngay. Khi chạy tiếp, bước này bắt đầu lại từ đầu.";
  }
}

/**
 * Các bước có thể "làm lại từ đây" khi tạo bản mới (khớp ForkProjectUseCase).
 * Bước 5 (Hình minh hoạ) không vào danh sách này: ForkProjectUseCase chưa có
 * cách sao chép hình đã vẽ (file ảnh + trạng thái vẽ) sang dự án mới — làm
 * nửa vời (cho chọn rồi báo lỗi ở backend) còn tệ hơn không cho chọn. Dừng ở
 * bước 6 (Code).
 */
export const FORK_STEPS: { step: number; keeps: string }[] = [
  { step: 2, keeps: "Giữ chủ đề" },
  { step: 3, keeps: "Giữ chủ đề và cấu hình" },
  { step: 4, keeps: "Giữ chủ đề, cấu hình, kịch bản" },
  { step: 6, keeps: "Giữ chủ đề, cấu hình, kịch bản, visual" },
];
