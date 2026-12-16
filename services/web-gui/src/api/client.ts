import type {
  Project,
  ProgressMessage,
  ProjectSummary,
  ProjectListFilter,
  ProjectPage,
  PublishMetadata,
  YoutubeAccount,
  YoutubeApp,
  RenderInput,
  SagaStartedResponse,
  Voice,
  VideoFormat,
} from "../types";

const GATEWAY_URL = import.meta.env.VITE_API_BASE_URL;

export const GENERIC_CONNECTION_ERROR = "Không thể kết nối máy chủ, thử lại sau";

export class ApiError extends Error {
  /**
   * Mã lỗi đọc được bằng máy, khi máy chủ gửi kèm. Publish trả 409 cho cả
   * "project sai trạng thái" lẫn "QC có lỗi chặn", và chỉ cái
   * thứ hai mới có đường đi tiếp — dò theo câu chữ sẽ vỡ ngay khi đổi từ ngữ.
   */
  readonly code?: string;
  /** Lỗi code của một hình minh hoạ, kèm số dòng để trình sửa chỉ ra. */
  readonly diagnostics?: CodeDiagnostic[];
  /** HTTP status of the refusal, when there was a response at all. */
  readonly status?: number;
  /** Hình và tài sản còn dùng thứ bị xoá, khi máy chủ từ chối xoá vật liệu (409). */
  readonly usedBy?: MaterialUsage[];
  /** Lệnh AI đang giữ phần việc, khi bước từ chối vì phần đó đang chạy (409 `unit_running`). */
  readonly running?: RunningWork;

  constructor(
    message: string,
    code?: string,
    diagnostics?: CodeDiagnostic[],
    status?: number,
    usedBy?: MaterialUsage[],
    running?: RunningWork,
  ) {
    super(message);
    this.code = code;
    this.diagnostics = diagnostics;
    this.status = status;
    this.usedBy = usedBy;
    this.running = running;
  }
}

/** Một phần việc đang có lệnh AI chạy ở visual-service. */
export interface RunningWork {
  /** Bước giữ phần việc: concept, plan, sequence hay storyboard. */
  scope: string;
  key: string;
  /** Lượt chạy của lệnh; rỗng khi lệnh không đi qua lượt chạy. */
  run_id: string;
  started_at: string;
}

export interface CodeDiagnostic {
  message: string;
  line: number | null;
}

/** Mã 409 mà `acknowledge_qc: true` đi qua được. */
export const ERROR_CODE_QC_BLOCKED = "qc_blocked";

/** Duyệt dàn ý, cho Saga chạy tiếp. */
export async function approveOutline(projectId: string): Promise<void> {
  await postDecision(`${GATEWAY_URL}/v1/projects/${projectId}/approve`);
}

/** Từ chối dàn ý — Saga kết thúc để Creator quay lại sửa script. */
export async function rejectOutline(projectId: string): Promise<void> {
  await postDecision(`${GATEWAY_URL}/v1/projects/${projectId}/reject`);
}

/**
 * Sửa một câu lời thoại ngay tại màn duyệt.
 *
 * Server có thể từ chối với 422 khi câu này không truy ngược được về đúng một
 * chỗ trong script — lời thoại sinh trong vòng lặp hoặc bằng f-string. Thông
 * báo kèm theo nói rõ lý do, nên hiển thị nguyên văn thay vì nuốt đi.
 */
export async function editNarration(
  projectId: string,
  sceneIndex: number,
  narrationText: string,
): Promise<void> {
  const response = await fetch(`${GATEWAY_URL}/v1/projects/${projectId}/narration`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ scene_index: sceneIndex, narration_text: narrationText }),
  });
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new ApiError(body?.error ?? "Không sửa được lời thoại");
  }
}

async function postDecision(url: string): Promise<void> {
  const response = await fetch(url, { method: "POST" });
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new ApiError(body?.error ?? GENERIC_CONNECTION_ERROR);
  }
}

/** Các hình dạng video Creator chọn được. */
export async function fetchVideoFormats(): Promise<VideoFormat[]> {
  const response = await fetch(`${GATEWAY_URL}/v1/formats`);
  if (!response.ok) return [];
  const body = await response.json();
  return Array.isArray(body?.formats) ? (body.formats as VideoFormat[]) : [];
}

export function getProjectVideoUrl(projectId: string): string {
  return `${GATEWAY_URL}/v1/projects/${projectId}/video`;
}

export function getProjectThumbnailUrl(projectId: string): string {
  return `${GATEWAY_URL}/v1/projects/${projectId}/thumbnail`;
}

export interface ThumbnailInfo {
  exists: boolean;
  thumbnail_path: string | null;
  /** True when the image is the frame Video Assembly extracted, not the
   * Creator's own upload. */
  auto_generated?: boolean;
}

export function getThumbnailInfo(projectId: string): Promise<ThumbnailInfo> {
  return apiFetch<ThumbnailInfo>(`/v1/projects/${projectId}/thumbnail/info`);
}

export interface ThumbnailUploadResult {
  thumbnail_path: string;
}

export async function uploadThumbnail(
  projectId: string,
  file: File,
  onProgress?: (loaded: number, total: number) => void,
): Promise<ThumbnailUploadResult> {
  const formData = new FormData();
  formData.append("thumbnail", file);
  if (onProgress && typeof XMLHttpRequest !== "undefined") {
    return uploadWithProgress<ThumbnailUploadResult>(`/v1/projects/${projectId}/thumbnail`, formData, onProgress);
  }
  return apiFetch<ThumbnailUploadResult>(`/v1/projects/${projectId}/thumbnail`, {
    method: "POST",
    body: formData,
  });
}

export function getProjectMusicUrl(projectId: string): string {
  return `${GATEWAY_URL}/v1/projects/${projectId}/music`;
}

export interface MusicInfo {
  exists: boolean;
  background_music_path: string | null;
}

export function getMusicInfo(projectId: string): Promise<MusicInfo> {
  return apiFetch<MusicInfo>(`/v1/projects/${projectId}/music/info`);
}

export interface MusicUploadResult {
  background_music_path: string;
}

export async function uploadMusic(projectId: string, file: File): Promise<MusicUploadResult> {
  const formData = new FormData();
  formData.append("music", file);
  return apiFetch<MusicUploadResult>(`/v1/projects/${projectId}/music`, {
    method: "POST",
    body: formData,
  });
}

async function parseError(
  response: Response,
): Promise<{ message: string; code?: string; diagnostics?: CodeDiagnostic[]; usedBy?: MaterialUsage[]; running?: RunningWork }> {
  try {
    const body = await response.json();
    const code = typeof body?.code === "string" ? body.code : undefined;
    const diagnostics = Array.isArray(body?.diagnostics) ? (body.diagnostics as CodeDiagnostic[]) : undefined;
    const usedBy = Array.isArray(body?.used_by) ? (body.used_by as MaterialUsage[]) : undefined;
    const running = body?.running && typeof body.running.key === "string" ? (body.running as RunningWork) : undefined;
    if (typeof body?.error === "string") return { message: body.error, code, diagnostics, usedBy, running };
    return {
      message: body?.error?.message ?? body?.error_message ?? GENERIC_CONNECTION_ERROR,
      code,
    };
  } catch {
    return { message: GENERIC_CONNECTION_ERROR };
  }
}

const NO_EXTERNAL_PROMPT = "Mục này không gọi AI nên không có prompt để copy.";

async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  if ((init?.headers as Record<string, string> | undefined)?.[EXTERNAL_AI_HEADER] === "describe") {
    throw new ExternalRequestDescribed({
      gateway: GATEWAY_URL,
      method: init?.method ?? "GET",
      path,
      body: typeof init?.body === "string" ? init.body : undefined,
    });
  }
  let response: Response;
  try {
    response = await fetch(`${GATEWAY_URL}${path}`, init);
  } catch {
    if (init?.signal?.aborted) throw new RequestCancelledError();
    throw new ApiError(GENERIC_CONNECTION_ERROR);
  }
  if (!response.ok) {
    if (init?.signal?.aborted) throw new RequestCancelledError();
    const { message, code, diagnostics, usedBy, running } = await parseError(response);
    throw new ApiError(message, code, diagnostics, response.status, usedBy, running);
  }
  // 202 (a job accepted) carries no body either.
  if (response.status === 204 || response.status === 202) {
    return undefined as T;
  }
  if ((init?.headers as Record<string, string> | undefined)?.[EXTERNAL_AI_HEADER] === "prompt") {
    const { external_prompt: prompt } = (await response.json()) as { external_prompt?: string };
    if (!prompt) throw new ApiError(NO_EXTERNAL_PROMPT);
    throw new ExternalPromptReady(prompt);
  }
  return response.json() as Promise<T>;
}

/** POST multipart bằng XHR — fetch chưa báo được số byte đã gửi (tải ảnh lên). */
function uploadWithProgress<T>(
  path: string,
  body: FormData,
  onProgress: (loaded: number, total: number) => void,
): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", `${GATEWAY_URL}${path}`);
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) onProgress(e.loaded, e.total);
    };
    xhr.onerror = () => reject(new ApiError(GENERIC_CONNECTION_ERROR));
    xhr.onload = () => {
      let parsed: unknown;
      try {
        parsed = xhr.responseText ? JSON.parse(xhr.responseText) : undefined;
      } catch {
        parsed = undefined;
      }
      if (xhr.status >= 200 && xhr.status < 300) {
        resolve(parsed as T);
        return;
      }
      const err = (parsed as { message?: string; error?: string } | undefined) ?? {};
      reject(new ApiError(err.message ?? err.error ?? GENERIC_CONNECTION_ERROR, err.error));
    };
    xhr.send(body);
  });
}

export function startRenderSaga(input: RenderInput): Promise<SagaStartedResponse> {
  return apiFetch<SagaStartedResponse>("/v1/sagas/render", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
}

export interface VideoFontList {
  fonts: string[];
  default: string;
}

/** Fonts the rendering service can draw inside a video, and the one it falls back to. */
export async function listVideoFonts(): Promise<VideoFontList> {
  const list = await apiFetch<VideoFontList>("/v1/fonts");
  if (!Array.isArray(list?.fonts)) throw new ApiError("The font list answer is malformed");
  return list;
}

export function listVoices(): Promise<Voice[]> {
  return apiFetch<Voice[]>("/v1/voices");
}

export function getProject(id: string): Promise<Project> {
  return apiFetch<Project>(`/v1/projects/${id}`);
}

/** One row of the project's project_errors trace. */
export interface ProjectErrorEntry {
  at: string;
  source: string;
  step?: string;
  kind?: string;
  provider?: string;
  message: string;
  detail?: string;
  partial_chars?: number;
  elapsed_seconds?: number;
  usage?: { model?: string; prompt_tokens: number; completion_tokens: number; reasoning_tokens: number };
}

export function listProjectErrors(id: string): Promise<ProjectErrorEntry[]> {
  return apiFetch<ProjectErrorEntry[]>(`/v1/projects/${id}/errors`);
}

export function retryProject(id: string): Promise<SagaStartedResponse> {
  return apiFetch<SagaStartedResponse>(`/v1/projects/${id}/retry`, { method: "POST" });
}

export async function listProjects(): Promise<ProjectSummary[]> {
  const result = await apiFetch<{ projects: ProjectSummary[] }>("/v1/projects");
  return result.projects;
}

export interface ProjectPageQuery {
  page: number;
  pageSize: number;
  filter: ProjectListFilter;
  /** Các bước (1-13) cần lọc; rỗng = mọi bước. */
  steps: number[];
}

/** Một trang danh sách video, đã lọc và đếm ở server. */
export function listProjectsPage(query: ProjectPageQuery): Promise<ProjectPage> {
  const params = new URLSearchParams({
    page: String(query.page),
    page_size: String(query.pageSize),
    filter: query.filter,
  });
  if (query.steps.length > 0) params.set("steps", query.steps.join(","));
  return apiFetch<ProjectPage>(`/v1/projects?${params}`);
}

export async function deleteProject(id: string): Promise<void> {
  await apiFetch<undefined>(`/v1/projects/${id}`, { method: "DELETE" });
}

export function startPublishSaga(
  id: string,
  metadata: PublishMetadata,
  /**
   * Chỉ gửi `true` sau khi Creator đã đọc báo cáo QC và chủ
   * động chọn đăng bất chấp lỗi chặn. Không bao giờ gửi ở lần bấm đầu: bỏ qua
   * phải là một hành động có ý thức, và máy chủ ghi lại lần bỏ qua đó.
   */
  acknowledgeQC = false,
): Promise<SagaStartedResponse> {
  return apiFetch<SagaStartedResponse>("/v1/sagas/publish", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      project_id: id,
      ...metadata,
      ...(acknowledgeQC ? { acknowledge_qc: true } : {}),
    }),
  });
}

/** Một phát hiện QC, kèm mốc thời gian để tua tới chỗ đó. */
export interface QCFinding {
  rule: string;
  severity: "blocking" | "warning";
  message: string;
  timestamp_seconds: number;
}

export interface QCReport {
  project_id: string;
  status: "passed" | "has_findings" | "not_scored";
  reason: string | null;
  findings: QCFinding[];
  created_at: string;
  overridden_at?: string;
}

/**
 * Báo cáo QC của project.
 *
 * Máy chủ luôn trả 200: chưa chấm thì `status: "not_scored"` với danh sách
 * rỗng, không phải 404 — một cổng chưa chạy không phải một lỗi.
 */
export function getQCReport(id: string): Promise<QCReport> {
  return apiFetch<QCReport>(`/v1/projects/${id}/qc-report`);
}

export interface SuggestedMetadata {
  title: string;
  description: string;
  tags: string[];
}

/** Id do GUI tự cấp cho một lượt gọi chạy lâu để poll tiến độ trong lúc request còn mở. */
export function newOperationId(): string {
  return globalThis.crypto?.randomUUID?.() ?? `op-${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

const OPERATION_ID_HEADER = "X-Operation-Id";

/** A long call as the GUI follows and can stop it: the id to poll and the signal that cancels the request. */
export interface OperationCall {
  id: string;
  signal: AbortSignal;
}

/** The Creator stopped the request; the server drops the model call when the connection closes. */
export class RequestCancelledError extends Error {
  constructor() {
    super("Request cancelled");
    this.name = "RequestCancelledError";
  }
}

/** True when `err` is the Creator cancelling a call, which is not a failure to report. */
export function isRequestCancelled(err: unknown): boolean {
  return err instanceof RequestCancelledError;
}

/**
 * How a step's AI call runs through an AI outside the system: ask for the prompt to copy, hand back
 * the reply, or only describe the request so it can be made later (nothing is sent).
 */
export type ExternalAi = { mode: "prompt" } | { mode: "paste"; reply: string } | { mode: "describe" };

/** The plain HTTP request of a step's AI call, enough to make it again later with an external-AI mode. */
export interface ExternalRequest {
  /** Base URL of the gateway the request goes to. */
  gateway: string;
  method: string;
  /** Path after the gateway, e.g. `/v1/projects/p1/beats/generate`. */
  path: string;
  /** The step's own JSON fields as a string; absent when the call has none. */
  body?: string;
}

/** The request of an external-AI call was described and not sent; carries what was described. */
export class ExternalRequestDescribed extends Error {
  constructor(readonly request: ExternalRequest) {
    super("External request described");
    this.name = "ExternalRequestDescribed";
  }
}

/** A step's AI call made through an AI outside the system instead of the model. */
export interface ExternalAiCall {
  external: ExternalAi;
}

/** How a step's AI call is made: followed and stoppable, or through an AI outside the system. */
export type AiCall = OperationCall | ExternalAiCall;

const EXTERNAL_AI_HEADER = "X-External-AI";

/** The prompt of an external-AI run was built and no model was asked; it is what the Creator copies. */
export class ExternalPromptReady extends Error {
  constructor(readonly prompt: string) {
    super("External prompt ready");
    this.name = "ExternalPromptReady";
  }
}

function externalOf(call?: AiCall): ExternalAi | undefined {
  return call && "external" in call ? call.external : undefined;
}

/** Headers and signal of a request that carries an operation id or an external-AI mode; empty otherwise. */
function operationInit(call?: AiCall): { headers: Record<string, string>; signal?: AbortSignal } {
  if (!call) return { headers: {} };
  if ("external" in call) return { headers: { [EXTERNAL_AI_HEADER]: call.external.mode } };
  return { headers: { [OPERATION_ID_HEADER]: call.id }, signal: call.signal };
}

/** The JSON body of an AI call: the step's own fields, plus the pasted reply when the call is a paste. */
function operationBody(body: object | undefined, call?: AiCall): string | undefined {
  const external = externalOf(call);
  if (external?.mode === "paste") return JSON.stringify({ ...body, external_reply: external.reply });
  return body === undefined ? undefined : JSON.stringify(body);
}

export function suggestPublishMetadata(id: string, operation?: OperationCall): Promise<SuggestedMetadata> {
  return apiFetch<SuggestedMetadata>(`/v1/projects/${id}/suggest-metadata`, {
    method: "POST",
    ...operationInit(operation),
  });
}

export function getYoutubeAuthStartUrl(projectId: string, clientId?: string): string {
  const params = new URLSearchParams({ state: projectId });
  // Omitted when there is only one configured client — the Publisher picks
  // it, so the Creator never sees a one-option chooser.
  if (clientId) params.set("app", clientId);
  return `${GATEWAY_URL}/v1/auth/youtube/start?${params.toString()}`;
}

export async function getYoutubeConnectionStatus(): Promise<boolean> {
  const result = await apiFetch<{ connected: boolean }>("/v1/auth/youtube/status");
  return result.connected;
}

export function listYoutubeApps(): Promise<YoutubeApp[]> {
  return apiFetch<YoutubeApp[]>("/v1/auth/youtube/apps");
}

export function listYoutubeAccounts(): Promise<YoutubeAccount[]> {
  return apiFetch<YoutubeAccount[]>("/v1/auth/youtube/accounts");
}

export async function disconnectYoutubeAccount(channelId: string): Promise<void> {
  await apiFetch<undefined>(`/v1/auth/youtube/accounts/${encodeURIComponent(channelId)}`, {
    method: "DELETE",
  });
}

export function makeYoutubeAccountDefault(channelId: string): Promise<YoutubeAccount> {
  return apiFetch<YoutubeAccount>(
    `/v1/auth/youtube/accounts/${encodeURIComponent(channelId)}/default`,
    { method: "POST" },
  );
}

export interface YoutubeAuthCallbackResult {
  connected: boolean;
  error: string | null;
  state: string | null;
  channel_id: string | null;
  channel_title: string | null;
}

export async function completeYoutubeAuthCallback(
  code: string,
  state: string | null,
): Promise<YoutubeAuthCallbackResult> {
  const params = new URLSearchParams({ code });
  if (state) params.set("state", state);
  let response: Response;
  try {
    response = await fetch(`${GATEWAY_URL}/v1/auth/youtube/callback?${params.toString()}`);
  } catch {
    throw new ApiError(GENERIC_CONNECTION_ERROR);
  }
  return response.json() as Promise<YoutubeAuthCallbackResult>;
}

export type PromptRole =
  // Ý tưởng: viết câu hỏi trung tâm, vì sao thú vị, đã biết và chưa biết từ đề tài.
  | "idea"
  // Creative brief: viết định hướng sáng tạo từ ý tưởng đã duyệt (AI chạy ở server, không chép ra ngoài).
  | "creative_brief"
  // Nghiên cứu: AI đặt câu hỏi từ brief, và prompt chép sang công cụ nghiên cứu bên ngoài.
  | "research_questions"
  | "research_prompt"
  // Câu chuyện: AI gợi ý góc tiếp cận và viết khung câu chuyện.
  | "story_frame"
  | "story_angles"
  | "beat_sheet"
  // Viết kịch bản: AI viết lời thoại từng beat và gợi ý sửa câu.
  | "script_writer"
  | "script_polish"
  // Rà soát và chốt: rà soát cả kịch bản, viết ghi chú bàn giao một beat.
  | "script_review"
  | "script_handoff"
  // Ngôn ngữ hình ảnh (visual-service): tám phần và rà soát; prompt đọc link YouTube
  // chép sang AI ngoài để tạo một dòng thư viện tham chiếu.
  | "visual_concept_creative_direction"
  | "visual_concept_color_system"
  | "visual_concept_visual_language"
  | "visual_concept_representation_rules"
  | "visual_concept_typography"
  | "visual_concept_motion_language"
  | "visual_concept_do_not_use"
  | "visual_concept_feasibility"
  | "visual_concept_review"
  | "reference_style_youtube";

/**
 * Một dòng trong thư viện prompt. Mỗi vai trò có một danh sách; tại
 * một thời điểm chỉ MỘT dòng `is_active` và đó là dòng pipeline chạy.
 *
 * `is_system` là bản mặc định đi kèm hệ thống: chỉ xem và copy được, không
 * sửa/xóa. Mọi dòng khác do người dùng tạo. Không có version, không có ngôn
 * ngữ: prompt cần lời thoại bằng ngôn ngữ nào thì tự ghi trong nội dung.
 */
export interface Prompt {
  id: string;
  role: PromptRole;
  name: string;
  template_text: string;
  is_system: boolean;
  is_active: boolean;
  created_at?: string;
  updated_at?: string;
}

/** Prompt đang chạy của một vai trò (wizard đọc lúc runtime, không hardcode). */
export function getPromptTemplate(role: PromptRole): Promise<Prompt> {
  return apiFetch<Prompt>(`/v1/prompts/${role}`);
}

/** Toàn bộ thư viện prompt (mọi vai trò) cho màn cài đặt. */
export async function listPrompts(): Promise<Prompt[]> {
  const result = await apiFetch<{ prompts: Prompt[] }>("/v1/admin/prompts");
  return result.prompts;
}

const JSON_HEADERS = { "Content-Type": "application/json" };

/** Tạo prompt mới của người dùng (không tự bật). */
export function createPrompt(role: PromptRole, name: string, templateText: string): Promise<Prompt> {
  return apiFetch<Prompt>("/v1/admin/prompts", {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({ role, name, template_text: templateText }),
  });
}

/** Copy một dòng (kể cả dòng hệ thống) thành dòng mới của người dùng. */
export function copyPrompt(id: string): Promise<Prompt> {
  return apiFetch<Prompt>(`/v1/admin/prompts/${id}/copy`, { method: "POST" });
}

/** Sửa prompt của người dùng. Dòng hệ thống trả 403. */
export function updatePrompt(id: string, name: string, templateText: string): Promise<Prompt> {
  return apiFetch<Prompt>(`/v1/admin/prompts/${id}`, {
    method: "PUT",
    headers: JSON_HEADERS,
    body: JSON.stringify({ name, template_text: templateText }),
  });
}

/** Bật một dòng làm prompt chạy của vai trò — dòng đang bật trước đó tự tắt. */
export function activatePrompt(id: string): Promise<Prompt> {
  return apiFetch<Prompt>(`/v1/admin/prompts/${id}/activate`, { method: "POST" });
}

/** Xóa prompt của người dùng. Xóa dòng đang bật thì vai trò quay về bản hệ thống. */
export async function deletePrompt(id: string): Promise<void> {
  await apiFetch<undefined>(`/v1/admin/prompts/${id}`, { method: "DELETE" });
}

/** Một ngăn của thư viện hình minh hoạ. */
export interface IllustrationFolder {
  id: string;
  name: string;
  description: string;
  position: number;
  is_system: boolean;
}

export type IllustrationStatus = "draft" | "approved";

/** Một hình của thư viện: có sẵn trong bộ minh hoạ, hoặc do AI/Creator vẽ. */
/** A figure placed in a shot, or a whole-frame place a Scene is drawn in. */
export type IllustrationKind = "figure" | "backdrop";

export interface Illustration {
  id: string;
  /** "backdrop" for a whole-frame place; absent or "figure" for a figure. */
  kind?: IllustrationKind;
  /** Tên component (PascalCase) mà Kỹ sư Remotion gọi. */
  name: string;
  title: string;
  folder_id: string;
  tags: string[];
  description: string;
  /** Một dòng API: tham số và tỉ lệ khung. */
  usage: string;
  code?: string;
  builtin: boolean;
  /** Hình mẫu AI vẽ học theo: nằm ở thư mục "hinh-mau", chỉ xem, không xoá. */
  exemplar: boolean;
  /** Bản Hình mẫu chép từ hình này (id hình gốc); trống khi hình gốc đã bị xoá. */
  source_id?: string;
  /** Hình mẫu gốc: thư mục nó quay về khi "Bỏ làm mẫu". */
  home_folder_id?: string;
  /** Cảnh báo style của phiên bản hiện tại — không chặn lưu. */
  warnings: CodeDiagnostic[];
  status: IllustrationStatus;
  version: number;
  has_preview: boolean;
  /** Phong cách tham chiếu (R12…) hình được vẽ theo; hình có sẵn không có. */
  ref_id?: string;
  /** Mức chi tiết của bản vẽ: kỹ, vừa hay bóng. Hạng chính/phụ/phông là vai trong từng video nên không lưu ở đây. */
  detail_level?: DetailLevel;
}

/** Mức chi tiết của một hình trong thư viện. */
export type DetailLevel = "rich" | "medium" | "silhouette";

/** Hạng của hình trong một video: vai của nó trong chuyện đó. */
export type IllustrationTier = "hero" | "support" | "background";

export const DETAIL_LABEL: Record<DetailLevel, string> = { rich: "Kỹ", medium: "Vừa", silhouette: "Bóng" };
export const TIER_LABEL: Record<IllustrationTier, string> = { hero: "Chính", support: "Phụ", background: "Phông" };

/**
 * Hình thư viện có mức chi tiết `detail` có đủ cho tài sản cần mức `needed` (`detail_level` của tài
 * sản, do máy tính từ hạng và cỡ cảnh) không: kỹ dùng cho mọi mức, vừa cho vừa và bóng, bóng chỉ
 * cho bóng.
 */
export function detailEnough(detail: DetailLevel | undefined, needed: DetailLevel): boolean {
  if (detail === "rich") return true;
  if (detail === "medium") return needed !== "rich";
  if (detail === "silhouette") return needed === "silhouette";
  return false;
}

export interface IllustrationInput {
  /** Mức chi tiết hình mới được vẽ (mặc định "medium"). */
  detail_level?: DetailLevel;
  name: string;
  title: string;
  folder_id: string;
  tags: string[];
  description: string;
  usage: string;
  code: string;
  /** Phong cách tham chiếu hình được vẽ theo; chỉ nhận khi hình chưa có phong cách. */
  ref_id?: string;
}

/** Ảnh xem trước dạng base64, cho nút "Xem trước" trong trình sửa (chưa lưu gì). */
export interface IllustrationTry {
  png: string;
  gif: string;
  warnings?: CodeDiagnostic[];
}

/** Thư mục chỉ nhận hình qua "Đặt làm mẫu". */
export const EXEMPLAR_FOLDER_ID = "hinh-mau";

/** Id các Hình mẫu (cũ nhất trước) và số Hình mẫu tối đa. */
export interface IllustrationStyle {
  exemplar_ids: string[];
  max_exemplars: number;
}

export function getIllustrationStyle(): Promise<IllustrationStyle> {
  return apiFetch<IllustrationStyle>("/v1/illustration-style");
}

/** AI vẽ một hình mới theo luật style; lưu ở "Chờ duyệt". Có thể mất vài phút. */
export function drawIllustration(input: {
  description: string;
  folder_id: string;
  name?: string;
  model?: string;
  /** Mức chi tiết: "rich" vẽ như vật chính, "silhouette" như phông (mặc định "medium"). */
  detail_level?: DetailLevel;
  /** Phong cách tham chiếu có bộ thông số vẽ mà hình được vẽ theo. */
  ref_id: string;
}): Promise<Illustration> {
  return apiFetch<Illustration>("/v1/admin/illustrations/draw", {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify(input),
  });
}

/** AI vẽ lại một hình của bạn theo ghi chú; giữ tên, ra phiên bản mới ở "Chờ duyệt". */
export function redrawIllustration(id: string, note: string, refId: string, model?: string): Promise<Illustration> {
  return apiFetch<Illustration>(`/v1/admin/illustrations/${id}/redraw`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({ note, ref_id: refId, ...(model ? { model } : {}) }),
  });
}

export async function listIllustrationFolders(): Promise<IllustrationFolder[]> {
  return (await apiFetch<{ folders: IllustrationFolder[] }>("/v1/illustration-folders")).folders;
}

export function createIllustrationFolder(input: { id: string; name: string; description?: string }): Promise<IllustrationFolder> {
  return apiFetch<IllustrationFolder>("/v1/admin/illustration-folders", {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify(input),
  });
}

export async function deleteIllustrationFolder(id: string): Promise<void> {
  await apiFetch<undefined>(`/v1/admin/illustration-folders/${id}`, { method: "DELETE" });
}

export async function listIllustrations(filter: { folder?: string; q?: string; status?: IllustrationStatus } = {}): Promise<Illustration[]> {
  const params = new URLSearchParams();
  for (const [k, v] of Object.entries(filter)) if (v) params.set(k, v);
  const qs = params.toString();
  return (await apiFetch<{ illustrations: Illustration[] }>(`/v1/illustrations${qs ? `?${qs}` : ""}`)).illustrations;
}

/**
 * URL ảnh xem trước; có số phiên bản để trình duyệt cache đúng bản. Hình có sẵn
 * chưa có ảnh được dựng theo phong cách `refId`, nên luôn gửi kèm.
 */
export function illustrationPreviewUrl(ill: Pick<Illustration, "id" | "version">, kind: "png" | "gif" = "png", refId = ""): string {
  const ref = refId ? `&ref_id=${encodeURIComponent(refId)}` : "";
  return `${GATEWAY_URL}/v1/illustrations/${ill.id}/preview.${kind}?v=${ill.version}${ref}`;
}

/** Dựng thử code mà không lưu. Code hỏng → ApiError có `diagnostics`. */
export function tryIllustration(name: string, code: string, refId: string): Promise<IllustrationTry> {
  return apiFetch<IllustrationTry>("/v1/illustration-tries", {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({ name, code, ref_id: refId }),
  });
}

/**
 * Dựng thử một hình mẫu cố định (không lưu) để xem một vật liệu trông ra sao.
 * Code hỏng → ApiError có `diagnostics`.
 */
export function tryIllustrationSample(name: string, code: string, refId: string): Promise<IllustrationTry> {
  return apiFetch<IllustrationTry>("/v1/illustration-tries", {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({ name, code, kind: "figure", detail_level: "rich", ref_id: refId }),
  });
}

// --- Vật liệu và hướng dẫn bộ vẽ (rendering, docs/contracts/illustration-library-v1.md) ---

export const MATERIAL_GROUPS = ["surface", "metal", "transparent", "living", "material", "nature", "light"] as const;
export type MaterialGroup = (typeof MATERIAL_GROUPS)[number];
export const SPECULAR_CHANNELS = ["none", "glossy", "metal", "glass"] as const;
export type SpecularChannel = (typeof SPECULAR_CHANNELS)[number];
export const TEXTURE_CHANNELS = ["none", "fur", "fabric", "wood", "stone", "organic", "leaf"] as const;
export type TextureChannel = (typeof TEXTURE_CHANNELS)[number];

/** Tên nhóm vật liệu hiện cho Creator, theo thứ tự cố định của bộ vẽ. */
export const MATERIAL_GROUP_TITLES: Record<MaterialGroup, string> = {
  surface: "bề mặt",
  metal: "kim loại",
  transparent: "trong suốt",
  living: "sinh vật",
  material: "vật liệu",
  nature: "tự nhiên",
  light: "phát sáng",
};

/** Hồ sơ một vật liệu của `<Shape material="…">`. */
export interface Material {
  name: string;
  label: string;
  group: MaterialGroup;
  ai_description: string;
  specular_channel: SpecularChannel;
  specular_scale: number;
  texture_channel: TextureChannel;
  texture_scale: number;
  grain_frequency: number;
  thin: boolean;
  emissive: boolean;
  softness: number;
  position: number;
  is_system: boolean;
  is_modified: boolean;
}

/** Phần Creator sửa được của một vật liệu; `PUT` thay cả hồ sơ nên luôn gửi đủ. */
export type MaterialInput = Omit<Material, "position" | "is_system" | "is_modified"> & { position?: number };

/** Một hình hoặc tài sản còn dùng vật liệu. */
export interface MaterialUsage {
  id: string;
  name: string;
}

export async function listMaterials(): Promise<Material[]> {
  return (await apiFetch<{ materials: Material[] }>("/v1/materials")).materials;
}

export function createMaterial(input: MaterialInput): Promise<Material> {
  return apiFetch<Material>("/v1/admin/materials", { method: "POST", headers: JSON_HEADERS, body: JSON.stringify(input) });
}

export function updateMaterial(name: string, input: MaterialInput): Promise<Material> {
  return apiFetch<Material>(`/v1/admin/materials/${encodeURIComponent(name)}`, {
    method: "PUT",
    headers: JSON_HEADERS,
    body: JSON.stringify(input),
  });
}

/** Xoá vật liệu của Creator; còn dùng → ApiError 409 có `usedBy`. */
export async function deleteMaterial(name: string): Promise<void> {
  await apiFetch<undefined>(`/v1/admin/materials/${encodeURIComponent(name)}`, { method: "DELETE" });
}

export function resetMaterial(name: string): Promise<Material> {
  return apiFetch<Material>(`/v1/admin/materials/${encodeURIComponent(name)}/reset`, { method: "POST" });
}

export type DrawerGuideKind = "figure" | "backdrop";

/** Câu chữ hướng dẫn linh kiện chèn vào `{{helpers}}` của prompt bộ vẽ. */
export interface DrawerGuide {
  kind: DrawerGuideKind;
  template_text: string;
  system_text: string;
  is_default: boolean;
  variables: string[];
}

export async function listDrawerGuides(): Promise<DrawerGuide[]> {
  return (await apiFetch<{ guides: DrawerGuide[] }>("/v1/drawer-guides")).guides;
}

export function updateDrawerGuide(kind: DrawerGuideKind, templateText: string): Promise<DrawerGuide> {
  return apiFetch<DrawerGuide>(`/v1/admin/drawer-guides/${kind}`, {
    method: "PUT",
    headers: JSON_HEADERS,
    body: JSON.stringify({ template_text: templateText }),
  });
}

export function resetDrawerGuide(kind: DrawerGuideKind): Promise<DrawerGuide> {
  return apiFetch<DrawerGuide>(`/v1/admin/drawer-guides/${kind}/reset`, { method: "POST" });
}

export function createIllustration(input: IllustrationInput): Promise<Illustration> {
  return apiFetch<Illustration>("/v1/admin/illustrations", {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify(input),
  });
}

/** Sửa code thì hình quay về "chờ duyệt" với phiên bản mới. Hình có sẵn trả 403. */
export function updateIllustration(id: string, input: IllustrationInput): Promise<Illustration> {
  return apiFetch<Illustration>(`/v1/admin/illustrations/${id}`, {
    method: "PUT",
    headers: JSON_HEADERS,
    body: JSON.stringify(input),
  });
}

export function setIllustrationStatus(id: string, status: IllustrationStatus): Promise<Illustration> {
  return apiFetch<Illustration>(`/v1/admin/illustrations/${id}/status`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({ status }),
  });
}

export function rerenderIllustration(id: string, refId: string): Promise<IllustrationTry> {
  return apiFetch<IllustrationTry>(`/v1/admin/illustrations/${id}/rerender?ref_id=${encodeURIComponent(refId)}`, { method: "POST" });
}

/** Xoá hình (không phải hình có sẵn hay Hình mẫu). */
export async function deleteIllustration(id: string): Promise<void> {
  await apiFetch<undefined>(`/v1/admin/illustrations/${id}`, { method: "DELETE" });
}

/** Chép một hình đã duyệt vào thư mục Hình mẫu (tên mới <Tên>Mau). Trả bản chép. */
export function makeExemplar(id: string): Promise<Illustration> {
  return apiFetch<Illustration>(`/v1/admin/illustrations/${id}/exemplar`, { method: "POST" });
}

/**
 * Bỏ một hình khỏi Hình mẫu. Bản chép bị xoá (trả undefined); Hình mẫu gốc
 * về lại thư mục chủ đề của nó và được trả về.
 */
export function unmakeExemplar(id: string): Promise<Illustration | undefined> {
  return apiFetch<Illustration | undefined>(`/v1/admin/illustrations/${id}/exemplar`, { method: "DELETE" });
}

/** Kết quả nhập lại một hình từ file sao lưu. */
export interface IllustrationImportItem {
  name: string;
  folder_id: string;
  /** created: thêm mới · replaced: ghi đè hình cùng tên · skipped: để nguyên · failed: không nhập được. */
  result: "created" | "replaced" | "skipped" | "failed";
  reason?: string;
  diagnostics?: CodeDiagnostic[];
}

/** Báo cáo một lần khôi phục thư viện hình. */
export interface IllustrationImportReport {
  exported_at: string;
  folders_created: string[];
  folder_errors: string[];
  items: IllustrationImportItem[];
  /** Có khi bộ dựng/cơ sở dữ liệu hỏng giữa chừng: các hình từ đó trở đi chưa được thử. */
  aborted?: string;
  not_processed: number;
}

/** Giới hạn file sao lưu, khớp với api-gateway và rendering. */
export const ILLUSTRATION_BACKUP_MAX_BYTES = 256 * 1024 * 1024;

/** Tải toàn bộ thư viện hình (thư mục, code, ảnh PNG/GIF) về một file ZIP. */
export async function exportIllustrationLibrary(): Promise<Blob> {
  let response: Response;
  try {
    response = await fetch(`${GATEWAY_URL}/v1/admin/illustrations/export`);
  } catch {
    throw new ApiError(GENERIC_CONNECTION_ERROR);
  }
  if (!response.ok) {
    const { message, code } = await parseError(response);
    throw new ApiError(message, code);
  }
  return response.blob();
}

/**
 * Khôi phục thư viện hình từ file ZIP đã xuất. Mỗi hình được kiểm tra và dựng
 * lại, nên có thể mất vài phút. `replace`: ghi đè hình cùng tên đang có.
 */
export function importIllustrationLibrary(file: Blob, replace: boolean, refId: string): Promise<IllustrationImportReport> {
  return apiFetch<IllustrationImportReport>(
    `/v1/admin/illustrations/import?on_conflict=${replace ? "replace" : "skip"}&ref_id=${encodeURIComponent(refId)}`,
    { method: "POST", headers: { "Content-Type": "application/zip" }, body: file },
  );
}

/**
 * Một model trong danh mục Hive máy chủ cho phép chọn (mỗi bước một model)
 * — `id` là chuỗi gửi thẳng cho Hive, `label` là tên hiển thị.
 * "" luôn là một lựa chọn hợp lệ, nghĩa là "dùng mặc định máy chủ".
 */
export type AuthoringModelOption = {
  id: string;
  label: string;
  /** True = model chạy trên máy này (Ollama); bước Code và Hình minh hoạ có thể hết giờ. */
  local?: boolean;
};

export type LlmStatus = {
  enabled: boolean;
  provider: string;
  reason?: string;
  /** Danh mục model cho picker ở bước 1 — rỗng khi chế độ AI chưa khả dụng. */
  models?: AuthoringModelOption[];
  /** Model mặc định của từng bước, được chọn sẵn ở chỗ chọn model của bước đó. */
  step_defaults?: Record<string, string>;
};

export function getLlmStatus(): Promise<LlmStatus> {
  return apiFetch<LlmStatus>("/v1/llm/status");
}

/**
 * Cách làm bước 1, theo đúng hai giá trị server nhận. Kiểu nằm ở
 * đây vì đây là hợp đồng trên đường truyền; ProjectDraftContext export lại nó
 * kèm ý nghĩa nghiệp vụ.
 */
export type AuthoringMode = "manual" | "ai";

/** Bước 1 — lưu dàn ý câu chuyện (Story Architect) Creator dán vào. */
export async function saveAuthoringStory(
  projectId: string,
  content: string,
  topic: string,
): Promise<void> {
  await apiFetch<undefined>(`/v1/projects/${projectId}/authoring/story`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ content, topic }),
  });
}

/** Bước 2 — lưu storyboard (Visual Director) Creator dán vào. */
export async function saveAuthoringStoryboard(projectId: string, content: string): Promise<void> {
  await apiFetch<undefined>(`/v1/projects/${projectId}/authoring/storyboard`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ content }),
  });
}

/** Bước Code — lưu code Remotion Creator dán vào. */
export async function saveAuthoringCode(projectId: string, content: string): Promise<void> {
  await apiFetch<undefined>(`/v1/projects/${projectId}/authoring/code`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ content }),
  });
}

/**
 * Cả ba kết quả đã lưu của pipeline soạn kịch bản — dùng để nạp
 * lại trạng thái khi Creator tải lại trang hoặc quay lại một bước trước đó,
 * thay vì chỉ dựa vào draft ở client (localStorage có thể đã mất khi mở lại
 * bằng một trình duyệt/máy khác dùng chung project_id).
 */
export interface AuthoringState {
  /**
   * Cách làm bước 1 đã lưu cho project này: "manual" hoặc "ai".
   * Server luôn trả một trong hai (project cũ đọc ra "manual"), nhưng để
   * optional để một orchestrator chưa nâng cấp không làm vỡ phần rehydrate.
   */
  mode?: AuthoringMode;
  /** "" khi project chưa lưu chủ đề. */
  topic: string;
  story: string;
  storyboard: string;
  code: string;
  /** Model-per-step picker's đã lưu cho project này — "" nghĩa là mặc định. */
  brief_model?: string;
  publish_model?: string;
  research_model?: string;
  story_frame_model?: string;
  beat_sheet_model?: string;
  story_model?: string;
  storyboard_model?: string;
  code_model?: string;
}

export function getAuthoringState(projectId: string): Promise<AuthoringState> {
  return apiFetch<AuthoringState>(`/v1/projects/${projectId}/authoring`);
}

/**
 * Lưu cách làm bước 1 cho project này.
 *
 * Nằm ở server, không chỉ trong localStorage: lựa chọn này áp cho cả 4 tab và
 * một project có thể được mở lại ở bất cứ tab nào, từ trình duyệt khác hoặc
 * sau khi stack restart. PUT nên bấm qua lại nhiều lần cũng chỉ là một giá trị.
 */
export async function saveAuthoringMode(projectId: string, mode: AuthoringMode): Promise<void> {
  await apiFetch<undefined>(`/v1/projects/${projectId}/authoring/mode`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ mode }),
  });
}

/** Model-per-step picker's cho từng tab — "" nghĩa là dùng mặc định máy chủ. */
export interface AuthoringStepModels {
  /** Model of the idea step's creative brief; missing or "" reads as the default. */
  brief?: string;
  /** Model that suggests the publish title, description and tags. */
  publish?: string;
  /** Model that writes the research questions; missing or "" reads as the default. */
  research?: string;
  /** Model that proposes the story approaches and writes the story frame; missing or "" reads as the default. */
  story_frame?: string;
  /** Model that writes the beat sheet; missing or "" reads as the default. */
  beat_sheet?: string;
  story: string;
  storyboard: string;
  code: string;
}

/**
 * Lưu model Hive cho cả ba tab 1a/1b/1c trong một lượt — một picker ở bước 1
 * quyết định cho cả ba, giống hệt cách saveAuthoringMode lưu cách làm.
 */
export async function saveAuthoringModels(projectId: string, models: AuthoringStepModels): Promise<void> {
  await apiFetch<undefined>(`/v1/projects/${projectId}/authoring/models`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(models),
  });
}

/**
 * The default model of every step, as set in Cài đặt: the model a step is
 * pre-selected on and runs on until the Creator picks another.
 */
export interface AiModelSetting {
  /** Model mặc định của từng bước (bước chưa đặt là model đầu danh mục). */
  stepModels: Record<string, string>;
  /** Các bước cấu hình được model, theo thứ tự hiển thị. */
  steps: string[];
}

export async function getAiModelSetting(): Promise<AiModelSetting> {
  const wire = await apiFetch<{ step_models: Record<string, string>; steps: string[] }>("/v1/settings/ai-model");
  return { stepModels: wire.step_models ?? {}, steps: wire.steps ?? [] };
}

/** Sets the default model of one step. 400 for an unknown step or a model that is not listed. */
export async function setAiModelStepDefault(step: string, model: string): Promise<void> {
  await apiFetch<undefined>(`/v1/settings/ai-model/steps/${encodeURIComponent(step)}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ model }),
  });
}

/** Một project khác (cùng ngôn ngữ) có chủ đề trùng sau khi chuẩn hoá. */
export interface SimilarProject {
  projectId: string;
  topic: string;
  status: string;
  createdAt: string;
}

interface similarProjectsWire {
  project_id: string;
  topic: string;
  status: string;
  created_at: string;
}

function fromWireSimilarProjects(wire: similarProjectsWire[]): SimilarProject[] {
  return wire.map((p) => ({
    projectId: p.project_id,
    topic: p.topic,
    status: p.status,
    createdAt: p.created_at,
  }));
}

/**
 * Tạo hàng project ngay khi Creator gõ xong chủ đề (bước 1),
 * thay vì đợi tới POST /v1/sagas/render. `projectId` là id đã sinh sẵn ở
 * client (ProjectDraftContext) — gửi lên để mọi endpoint authoring đã và sẽ
 * gọi với id đó vẫn trỏ đúng một project, không đổi kiến trúc id ở client.
 */
export async function createProjectDraft(
  projectId: string,
  topic: string,
  contentLanguage: "vi" | "en",
  // Optional: the long video this new draft is the vertical short of. The
  // server then creates it as a short, linked to that video both ways.
  shortOf?: string,
): Promise<{ similarProjects: SimilarProject[] }> {
  const res = await apiFetch<{ project_id: string; similar_projects: similarProjectsWire[] }>(
    "/v1/projects",
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        project_id: projectId,
        topic,
        content_language: contentLanguage,
        ...(shortOf ? { short_of: shortOf } : {}),
      }),
    },
  );
  return { similarProjects: fromWireSimilarProjects(res.similar_projects ?? []) };
}

/**
 * Cấu hình của project. Bước 2 lưu ngôn ngữ, giọng, định dạng, kiểu đầu
 * ra; chất lượng, font, phụ đề, nhạc nền được lưu ở màn Review hoặc khi bước
 * đọc chúng lỗi (ProductionSettingsPanel).
 */
export interface WizardSettingsInput {
  voiceLanguage: "vi" | "en";
  videoFont: string;
  ttsEnabled: boolean;
  voiceId: string | null;
  subtitleMode: string;
  subtitleStyle?: { font_family?: string; font_size: string; text_color: string; background_opacity: number; position: string };
  renderQuality: string;
  videoFormatId: string;
  videoOutputMode: string;
  /** "" xoá nhạc nền. */
  backgroundMusicPath: string;
  backgroundMusicVolume: number;
}

/** Chỉ các field vừa đổi; `confirm` = Creator bấm "Tiếp tục" (sang bước 3). */
export type WizardSettingsPatch = Partial<WizardSettingsInput> & { confirm?: boolean };

const WIZARD_PATCH_WIRE_KEYS: Record<keyof WizardSettingsPatch, string> = {
  voiceLanguage: "voice_language",
  videoFont: "video_font",
  ttsEnabled: "tts_enabled",
  voiceId: "voice_id",
  subtitleMode: "subtitle_mode",
  subtitleStyle: "subtitle_style",
  renderQuality: "render_quality",
  videoFormatId: "video_format_id",
  videoOutputMode: "video_output_mode",
  backgroundMusicPath: "background_music_path",
  backgroundMusicVolume: "background_music_volume",
  confirm: "confirm",
};

/**
 * Lưu cấu hình lên server từng field ngay khi Creator đổi — nằm trong hàng
 * project chứ không chỉ trong localStorage, nên mở lại ở máy khác vẫn còn.
 * 409 nếu bước đọc field đó đã chạy (hoặc đang chạy).
 */
export async function patchWizardSettings(projectId: string, patch: WizardSettingsPatch): Promise<void> {
  const body: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(patch)) {
    if (value !== undefined) body[WIZARD_PATCH_WIRE_KEYS[key as keyof WizardSettingsPatch]] = value;
  }
  await apiFetch<undefined>(`/v1/projects/${projectId}/settings`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}

/**
 * Creator quay lại bước 1 và sửa chủ đề của draft đã tạo.
 * 409 nếu render đã bắt đầu (cùng khoá với authoring saves).
 */
export async function updateProjectTopic(
  projectId: string,
  topic: string,
): Promise<{ similarProjects: SimilarProject[] }> {
  const res = await apiFetch<{ similar_projects: similarProjectsWire[] }>(
    `/v1/projects/${projectId}/topic`,
    {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ topic }),
    },
  );
  return { similarProjects: fromWireSimilarProjects(res.similar_projects ?? []) };
}

export function subscribeProgress(
  projectId: string,
  onMessage: (msg: ProgressMessage) => void,
): () => void {
  const source = new EventSource(`${GATEWAY_URL}/v1/progress/${projectId}`);
  source.onmessage = (event) => {
    onMessage(JSON.parse(event.data) as ProgressMessage);
  };
  return () => source.close();
}

/** One line of a project's journey through the 13-step flow (project_events). */
export interface ProjectEvent {
  id: number;
  project_id: string;
  at: string;
  flow_step: number;
  step_label: string;
  run_state: "idle" | "running" | "done" | "failed" | "cancelled";
  /** "illustrations" = bước Hình minh hoạ, ghi dưới số bước của Code. */
  source: "authoring" | "saga" | "illustrations";
  from_status?: string;
  to_status?: string;
  /** Bước dự án vừa rời; với dòng saga, duration_ms là thời gian ở bước này. */
  from_flow_step?: number;
  /** authoring: how long the run took; saga: time spent in from_status. */
  duration_ms?: number;
  detail?: string;
  content_chars?: number;
  prompt_tokens?: number;
  completion_tokens?: number;
}

export function listProjectEvents(id: string): Promise<ProjectEvent[]> {
  return apiFetch<ProjectEvent[]>(`/v1/projects/${id}/events`);
}

export function listRecentEvents(limit = 500): Promise<ProjectEvent[]> {
  return apiFetch<ProjectEvent[]>(`/v1/events?limit=${limit}`);
}

/** Một dòng nhật ký cuộc gọi AI của llm-service: phản hồi thô, chi phí và cỡ prompt; prompt đầy đủ lấy bằng `getLlmCall`. */
export interface LlmCall {
  call_id: string;
  created_at: string;
  provider: string;
  model: string;
  role: string;
  step: string;
  phase: string;
  project_id: string;
  response: string;
  ok: boolean;
  error_kind: string;
  error_message: string;
  prompt_tokens: number;
  completion_tokens: number;
  reasoning_tokens: number;
  cached_tokens: number;
  reasoning_chars: number;
  usage_reported: boolean;
  duration_ms: number;
  /** Số ký tự của system + user prompt đã gửi. */
  prompt_chars: number;
  /** Cửa sổ ngữ cảnh gửi cho Ollama; 0 khi nhà cung cấp tự đặt. */
  num_ctx: number;
}

/** Một cuộc gọi kèm prompt đã gửi. */
export interface LlmCallDetail extends LlmCall {
  system_prompt: string;
  user_prompt: string;
}

export interface LlmCallsFilter {
  project_id?: string;
  role?: string;
  ok?: boolean;
  /** Chỉ lấy các dòng cũ hơn mốc này (`next_before` của trang trước). */
  before?: string;
  limit?: number;
}

export interface LlmCallsPage {
  calls: LlmCall[];
  /** Mốc của trang kế tiếp; null khi đã hết. */
  next_before: string | null;
}

export function listLlmCalls(filter: LlmCallsFilter = {}): Promise<LlmCallsPage> {
  const q = new URLSearchParams();
  if (filter.project_id) q.set("project_id", filter.project_id);
  if (filter.role) q.set("role", filter.role);
  if (filter.ok !== undefined) q.set("ok", String(filter.ok));
  if (filter.before) q.set("before", filter.before);
  q.set("limit", String(filter.limit ?? 100));
  return apiFetch<LlmCallsPage>(`/v1/llm/calls?${q.toString()}`);
}

export function getLlmCall(callId: string): Promise<LlmCallDetail> {
  return apiFetch<LlmCallDetail>(`/v1/llm/calls/${encodeURIComponent(callId)}`);
}

/** Chọn đúng một cách: các dòng đã chọn, các dòng cũ hơn N ngày, hoặc tất cả. */
export type LlmCallsDeletion = { ids: string[] } | { older_than_days: number } | { all: true };

export function deleteLlmCalls(selection: LlmCallsDeletion): Promise<{ deleted: number }> {
  return apiFetch<{ deleted: number }>("/v1/llm/calls/delete", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(selection),
  });
}

/** Dừng bước đang chạy; dự án ở lại bước đó (đã hủy) để thử lại. */
export function cancelProject(id: string): Promise<{ step: string; status: string }> {
  return apiFetch<{ step: string; status: string }>(`/v1/projects/${id}/cancel`, { method: "POST" });
}

export interface ForkResult {
  project_id: string;
  from_step: number;
  /** Nhạc nền không được mang sang bản mới — chọn lại ở bước Cấu hình. */
  needs_music_reselect: boolean;
}

/** Tạo project mới từ project này, làm lại từ bước `fromStep` (2, 3, 4 hoặc 6 — xem FORK_STEPS). Bản gốc không đổi. */
export function forkProject(id: string, fromStep: number): Promise<ForkResult> {
  return apiFetch<ForkResult>(`/v1/projects/${id}/fork`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ from_step: fromStep }),
  });
}

/** Tiến độ chung của một lượt gọi chạy lâu. */
export interface OperationProgress {
  kind: string;
  phase: string;
  reasoning_chars: number;
  content_chars: number;
  done: number | null;
  total: number | null;
  elapsed_ms: number;
  status: "pending" | "running" | "succeeded" | "failed" | "cancelled";
  error: string | null;
}

/** A call still running for a project, with the id it is polled and cancelled by. */
export interface RunningOperation extends OperationProgress {
  id: string;
}

/** The calls a project still has running, so a page opened again can pick up a call it did not start. */
export async function listRunningOperations(projectId: string): Promise<RunningOperation[]> {
  const res = await apiFetch<{ operations: RunningOperation[] | null }>(`/v1/projects/${projectId}/operations`);
  return res.operations ?? [];
}

/** Stops a running call by its id; 404 when it already ended. */
export function cancelOperation(operationId: string): Promise<void> {
  return apiFetch<void>(`/v1/operations/${operationId}/cancel`, { method: "POST" });
}

export function getOperation(operationId: string): Promise<OperationProgress> {
  return apiFetch<OperationProgress>(`/v1/operations/${operationId}`);
}

/** Review state of one unit: waiting for the Creator, or approved. See ADR-0035. */
export type UnitStatus = "pending" | "approved";

/**
 * One reviewable piece of a step (the brief, later a beat or a scene): its
 * content, the fields the Creator wrote by hand (an AI redo keeps them), and
 * how many times the AI redid it.
 */
export interface ReviewUnit<C> {
  projectId: string;
  kind: string;
  key: string;
  status: UnitStatus;
  content: C;
  creatorFields: string[];
  redoCount: number;
  updatedAt: string;
  /** Written from a unit that has changed since (the brief after its idea). */
  stale: boolean;
}

/** Names one unit and reads its content from the wire. */
export interface UnitRef<C> {
  kind: string;
  key: string;
  parse: (content: unknown) => C;
}

interface reviewUnitWire {
  project_id: string;
  kind: string;
  key: string;
  status: UnitStatus;
  content: unknown;
  creator_fields: string[] | null;
  redo_count: number;
  updated_at: string;
  stale?: boolean;
}

function fromWireUnit<C>(wire: reviewUnitWire, parse: (content: unknown) => C): ReviewUnit<C> {
  return {
    projectId: wire.project_id,
    kind: wire.kind,
    key: wire.key,
    status: wire.status,
    content: parse(wire.content),
    creatorFields: wire.creator_fields ?? [],
    redoCount: wire.redo_count,
    updatedAt: wire.updated_at,
    stale: wire.stale === true,
  };
}

/** Which unit, without how to read it. */
export type UnitAddress = Pick<UnitRef<unknown>, "kind" | "key">;

function unitPath(projectId: string, ref: UnitAddress): string {
  return `/v1/projects/${projectId}/units/${encodeURIComponent(ref.kind)}/${encodeURIComponent(ref.key)}`;
}

/** Saves the Creator's hand edit of some fields; a changed field becomes the Creator's. */
export async function editUnit<C>(
  projectId: string,
  ref: UnitRef<C>,
  fields: Record<string, string>,
): Promise<ReviewUnit<C>> {
  const wire = await apiFetch<reviewUnitWire>(unitPath(projectId, ref), {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ fields }),
  });
  return fromWireUnit(wire, ref.parse);
}

/** Has the AI redo the unit with the Creator's note; the unit goes back to review. */
export async function redoUnit<C>(
  projectId: string,
  ref: UnitRef<C>,
  note: string,
  operation?: AiCall,
): Promise<ReviewUnit<C>> {
  const wire = await apiFetch<reviewUnitWire>(`${unitPath(projectId, ref)}/redo`, {
    method: "POST",
    headers: { "Content-Type": "application/json", ...operationInit(operation).headers },
    signal: operationInit(operation).signal,
    body: operationBody({ note }, operation),
  });
  return fromWireUnit(wire, ref.parse);
}

/** Approves the unit. 400 while the unit is incomplete. */
export async function approveUnit<C>(projectId: string, ref: UnitRef<C>): Promise<ReviewUnit<C>> {
  const wire = await apiFetch<reviewUnitWire>(`${unitPath(projectId, ref)}/approve`, { method: "POST" });
  return fromWireUnit(wire, ref.parse);
}

/** Takes the approval back; the unit waits for review again. */
export async function unapproveUnit<C>(projectId: string, ref: UnitRef<C>): Promise<ReviewUnit<C>> {
  const wire = await apiFetch<reviewUnitWire>(`${unitPath(projectId, ref)}/unapprove`, { method: "POST" });
  return fromWireUnit(wire, ref.parse);
}

/**
 * What a change to the unit sends back in later steps, as the server's
 * dependency tracking says, one line per item. Empty when nothing depends on it yet.
 */
export async function getUnitImpact(projectId: string, ref: UnitAddress): Promise<string[]> {
  const res = await apiFetch<{ items: string[] | null }>(`${unitPath(projectId, ref)}/impact`);
  return res.items ?? [];
}

/** Where an idea stands in review. */
export type ProjectIdeaStatus = "pending" | "approved";

/** The idea the AI made of the Creator's text, with what review needs around it. */
export interface ProjectIdea {
  centralQuestion: string;
  curiosityPoints: string[];
  scope: string;
  /** Fields the Creator wrote or changed; the AI keeps them when it writes again. */
  creatorFields: ProjectIdeaField[];
  status: ProjectIdeaStatus;
  redoCount: number;
  approvedAt: string | null;
  updatedAt: string;
}

/** The idea's fields, in the order the screen shows them. */
export const PROJECT_IDEA_FIELDS = ["central_question", "curiosity_points", "scope"] as const;
export type ProjectIdeaField = (typeof PROJECT_IDEA_FIELDS)[number];

export type IdeaRating = "good" | "fair" | "weak";

export interface IdeaAspect {
  rating: IdeaRating;
  comment: string;
}

/** The AI's reading of an idea before approval; advice only. */
export interface IdeaReview {
  clarity: IdeaAspect;
  researchability: IdeaAspect;
  scopeFit: IdeaAspect;
  unclear: string[];
  suggestions: string[];
  createdAt: string;
}

/** Everything the idea screen shows. */
export interface IdeaScreen {
  idea: ProjectIdea | null;
  /** The text the Creator typed, kept with the project. */
  subject: string;
  language: "vi" | "en" | "";
  /** The text or language changed after the idea was written. */
  inputChanged: boolean;
  review: IdeaReview | null;
  /** The idea changed after the review read it. */
  reviewStale: boolean;
}

interface ideaWire {
  central_question: string;
  curiosity_points: string[] | null;
  scope: string;
  creator_fields: string[] | null;
  status: ProjectIdeaStatus;
  redo_count: number;
  approved_at: string | null;
  updated_at: string;
}

interface ideaReviewWire {
  clarity: IdeaAspect;
  researchability: IdeaAspect;
  scope_fit: IdeaAspect;
  unclear: string[] | null;
  suggestions: string[] | null;
  created_at: string;
}

function fromWireIdea(w: ideaWire): ProjectIdea {
  return {
    centralQuestion: w.central_question,
    curiosityPoints: w.curiosity_points ?? [],
    scope: w.scope,
    creatorFields: (w.creator_fields ?? []).filter((f): f is ProjectIdeaField =>
      (PROJECT_IDEA_FIELDS as readonly string[]).includes(f),
    ),
    status: w.status,
    redoCount: w.redo_count,
    approvedAt: w.approved_at,
    updatedAt: w.updated_at,
  };
}

function fromWireIdeaReview(w: ideaReviewWire): IdeaReview {
  return {
    clarity: w.clarity,
    researchability: w.researchability,
    scopeFit: w.scope_fit,
    unclear: w.unclear ?? [],
    suggestions: w.suggestions ?? [],
    createdAt: w.created_at,
  };
}

/** Reads the first step: the idea, the text it was written from and the AI's review. */
export async function getIdeaScreen(projectId: string): Promise<IdeaScreen> {
  const w = await apiFetch<{
    idea: ideaWire | null;
    subject: string;
    language: string;
    input_changed: boolean;
    review: ideaReviewWire | null;
    review_stale: boolean;
  }>(`/v1/projects/${projectId}/idea`);
  return {
    idea: w.idea ? fromWireIdea(w.idea) : null,
    subject: w.subject,
    language: w.language === "vi" || w.language === "en" ? w.language : "",
    inputChanged: w.input_changed,
    review: w.review ? fromWireIdeaReview(w.review) : null,
    reviewStale: w.review_stale,
  };
}

/**
 * Has the AI write the idea from the Creator's text, keeping the fields the
 * Creator wrote (a model call: pass an operation id to follow it). 503 when no
 * language model is configured, 502 when the reply could not be read.
 */
export async function generateProjectIdea(projectId: string, note: string, operation?: AiCall): Promise<ProjectIdea> {
  const wire = await apiFetch<ideaWire>(`/v1/projects/${projectId}/idea/generate`, {
    method: "POST",
    headers: { "Content-Type": "application/json", ...operationInit(operation).headers },
    signal: operationInit(operation).signal,
    body: operationBody({ note }, operation),
  });
  return fromWireIdea(wire);
}

/** A hand edit: only the fields given change. */
export interface ProjectIdeaPatch {
  centralQuestion?: string;
  curiosityPoints?: string[];
  scope?: string;
}

/** Saves a hand edit. 400 when the list holds more than the server allows. */
export async function editProjectIdea(projectId: string, patch: ProjectIdeaPatch): Promise<ProjectIdea> {
  const body: Record<string, unknown> = {};
  if (patch.centralQuestion !== undefined) body.central_question = patch.centralQuestion;
  if (patch.curiosityPoints !== undefined) body.curiosity_points = patch.curiosityPoints;
  if (patch.scope !== undefined) body.scope = patch.scope;
  const wire = await apiFetch<ideaWire>(`/v1/projects/${projectId}/idea`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  return fromWireIdea(wire);
}

/** Approves the idea; 400 while a field is empty. */
export async function approveProjectIdea(projectId: string): Promise<ProjectIdea> {
  return fromWireIdea(await apiFetch<ideaWire>(`/v1/projects/${projectId}/idea/approve`, { method: "POST" }));
}

/** Takes the approval back. */
export async function unapproveProjectIdea(projectId: string): Promise<ProjectIdea> {
  return fromWireIdea(await apiFetch<ideaWire>(`/v1/projects/${projectId}/idea/unapprove`, { method: "POST" }));
}

/** Has the AI read the idea for clarity, researchability and scope (a model call). */
export async function reviewProjectIdea(projectId: string, operation?: AiCall): Promise<IdeaReview> {
  const wire = await apiFetch<ideaReviewWire>(`/v1/projects/${projectId}/idea/review`, {
    method: "POST",
    headers: { ...JSON_HEADERS, ...operationInit(operation).headers },
    signal: operationInit(operation).signal,
    body: operationBody(undefined, operation),
  });
  return fromWireIdeaReview(wire);
}

/** Where a brief stands in review. */
export type ProjectBriefStatus = "pending" | "approved";

/** The brief's fields, in the order the screen shows them. */
export const PROJECT_BRIEF_FIELDS = ["audience", "duration_seconds", "tone", "learning_objectives", "avoid"] as const;
export type ProjectBriefField = (typeof PROJECT_BRIEF_FIELDS)[number];

/** The brief the AI made of the approved idea, with what review needs around it. */
export interface ProjectBrief {
  audience: string;
  /** Target length in seconds; the screen shows it as h:mm:ss. */
  durationSeconds: number;
  tone: string;
  learningObjectives: string[];
  avoid: string[];
  /** Fields the Creator wrote or changed; the AI keeps them when it writes again. */
  creatorFields: ProjectBriefField[];
  status: ProjectBriefStatus;
  redoCount: number;
  approvedAt: string | null;
  updatedAt: string;
}

/** The AI's reading of a brief before approval; advice only. */
export interface BriefReview {
  audienceFit: IdeaAspect;
  durationFit: IdeaAspect;
  objectives: IdeaAspect;
  avoidList: IdeaAspect;
  unclear: string[];
  suggestions: string[];
  createdAt: string;
}

/** The approved idea a brief is written from. */
export interface BriefIdea {
  centralQuestion: string;
  curiosityPoints: string[];
  scope: string;
}

/** Everything the brief screen shows. */
export interface BriefScreen {
  brief: ProjectBrief | null;
  /** The approved idea from step 1; null while it is not approved. */
  idea: BriefIdea | null;
  subject: string;
  language: "vi" | "en" | "";
  videoMode: "long" | "short";
  /** The lengths, in seconds, a brief may set for this video form. */
  minDurationSeconds: number;
  maxDurationSeconds: number;
  /** The approved idea is not the one the brief was written from. */
  ideaChanged: boolean;
  review: BriefReview | null;
  /** The brief changed after the review read it. */
  reviewStale: boolean;
}

interface projectBriefWire {
  audience: string;
  duration_seconds: number;
  tone: string;
  learning_objectives: string[] | null;
  avoid: string[] | null;
  creator_fields: string[] | null;
  status: ProjectBriefStatus;
  redo_count: number;
  approved_at: string | null;
  updated_at: string;
}

interface briefReviewWire {
  audience_fit: IdeaAspect;
  duration_fit: IdeaAspect;
  objectives: IdeaAspect;
  avoid_list: IdeaAspect;
  unclear: string[] | null;
  suggestions: string[] | null;
  created_at: string;
}

function fromWireProjectBrief(w: projectBriefWire): ProjectBrief {
  return {
    audience: w.audience,
    durationSeconds: w.duration_seconds,
    tone: w.tone,
    learningObjectives: w.learning_objectives ?? [],
    avoid: w.avoid ?? [],
    creatorFields: (w.creator_fields ?? []).filter((f): f is ProjectBriefField =>
      (PROJECT_BRIEF_FIELDS as readonly string[]).includes(f),
    ),
    status: w.status,
    redoCount: w.redo_count,
    approvedAt: w.approved_at,
    updatedAt: w.updated_at,
  };
}

function fromWireBriefReview(w: briefReviewWire): BriefReview {
  return {
    audienceFit: w.audience_fit,
    durationFit: w.duration_fit,
    objectives: w.objectives,
    avoidList: w.avoid_list,
    unclear: w.unclear ?? [],
    suggestions: w.suggestions ?? [],
    createdAt: w.created_at,
  };
}

/** Reads the second step: the brief, the approved idea it comes from and the AI's review. */
export async function getBriefScreen(projectId: string): Promise<BriefScreen> {
  const w = await apiFetch<{
    brief: projectBriefWire | null;
    idea: { central_question: string; curiosity_points: string[] | null; scope: string } | null;
    subject: string;
    language: string;
    video_mode: string;
    min_duration_seconds: number;
    max_duration_seconds: number;
    idea_changed: boolean;
    review: briefReviewWire | null;
    review_stale: boolean;
  }>(`/v1/projects/${projectId}/creative-brief`);
  return {
    brief: w.brief ? fromWireProjectBrief(w.brief) : null,
    idea: w.idea
      ? { centralQuestion: w.idea.central_question, curiosityPoints: w.idea.curiosity_points ?? [], scope: w.idea.scope }
      : null,
    subject: w.subject,
    language: w.language === "vi" || w.language === "en" ? w.language : "",
    videoMode: w.video_mode === "short" ? "short" : "long",
    minDurationSeconds: w.min_duration_seconds,
    maxDurationSeconds: w.max_duration_seconds,
    ideaChanged: w.idea_changed,
    review: w.review ? fromWireBriefReview(w.review) : null,
    reviewStale: w.review_stale,
  };
}

/**
 * Has the AI write the brief from the approved idea, keeping the fields the
 * Creator wrote (a model call: pass an operation id to follow it). 409 while
 * the idea is not approved, 503 when no language model is configured, 502 when
 * the reply could not be read.
 */
export async function generateProjectBrief(projectId: string, note: string, operation?: AiCall): Promise<ProjectBrief> {
  const wire = await apiFetch<projectBriefWire>(`/v1/projects/${projectId}/creative-brief/generate`, {
    method: "POST",
    headers: { "Content-Type": "application/json", ...operationInit(operation).headers },
    signal: operationInit(operation).signal,
    body: operationBody({ note }, operation),
  });
  return fromWireProjectBrief(wire);
}

/** A hand edit: only the fields given change. */
export interface ProjectBriefPatch {
  audience?: string;
  durationSeconds?: number;
  tone?: string;
  learningObjectives?: string[];
  avoid?: string[];
}

/** Saves a hand edit. 400 when a list holds more lines than the server allows. */
export async function editProjectBrief(projectId: string, patch: ProjectBriefPatch): Promise<ProjectBrief> {
  const body: Record<string, unknown> = {};
  if (patch.audience !== undefined) body.audience = patch.audience;
  if (patch.durationSeconds !== undefined) body.duration_seconds = patch.durationSeconds;
  if (patch.tone !== undefined) body.tone = patch.tone;
  if (patch.learningObjectives !== undefined) body.learning_objectives = patch.learningObjectives;
  if (patch.avoid !== undefined) body.avoid = patch.avoid;
  const wire = await apiFetch<projectBriefWire>(`/v1/projects/${projectId}/creative-brief`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  return fromWireProjectBrief(wire);
}

/** Approves the brief; 400 while a field is empty or the length is outside the video form's range. */
export async function approveProjectBrief(projectId: string): Promise<ProjectBrief> {
  return fromWireProjectBrief(await apiFetch<projectBriefWire>(`/v1/projects/${projectId}/creative-brief/approve`, { method: "POST" }));
}

/** Takes the approval back. */
export async function unapproveProjectBrief(projectId: string): Promise<ProjectBrief> {
  return fromWireProjectBrief(await apiFetch<projectBriefWire>(`/v1/projects/${projectId}/creative-brief/unapprove`, { method: "POST" }));
}

/** Has the AI read the brief for audience, length, objectives and the avoid list (a model call). */
export async function reviewProjectBrief(projectId: string, operation?: AiCall): Promise<BriefReview> {
  const wire = await apiFetch<briefReviewWire>(`/v1/projects/${projectId}/creative-brief/review`, {
    method: "POST",
    headers: { ...JSON_HEADERS, ...operationInit(operation).headers },
    signal: operationInit(operation).signal,
    body: operationBody(undefined, operation),
  });
  return fromWireBriefReview(wire);
}

/** What a fact is worth: settled, still argued, not known, or a common mistaken belief. */
export type FactType = "fact" | "hypothesis" | "unknown" | "misconception";
export const FACT_TYPES: readonly FactType[] = ["fact", "hypothesis", "unknown", "misconception"];

/** What a fact does in the story: explains, or gives a real case, an everyday example, a surprising number or an analogy. */
export type FactUse = "explain" | "case" | "everyday" | "surprising_number" | "analogy";
export const FACT_USES: readonly FactUse[] = ["explain", "case", "everyday", "surprising_number", "analogy"];

/** Reads a use from the server; a fact saved before the field existed explains. */
function factUseOf(raw: string | undefined): FactUse {
  return FACT_USES.find((u) => u === raw) ?? "explain";
}

/** How the check of a fact's source link stands: found, not found, unreadable, no link, or running. */
export type LinkState = "ok" | "bad" | "na" | "none" | "run";

/** One research question; `mine` is a question the Creator wrote (a regeneration keeps it). */
export interface ResearchQuestion {
  id: string;
  text: string;
  mine: boolean;
  /** Written by the AI from a brief that has changed since. */
  stale: boolean;
}

export interface FactLinkCheck {
  state: LinkState;
  why: string;
  /** The page sentence closest to a quote that was not found. */
  nearest: string;
  checkedAt: string;
}

/** One fact of the table with its source. `mine` lists the fields the Creator wrote. */
export interface ResearchFact {
  id: string;
  question: string;
  claimVi: string;
  type: FactType;
  /** Absent on a fact read before the field existed, which explains. */
  use?: FactUse;
  /** Code of the earlier fact this one probably repeats; empty when it repeats none. */
  duplicateOf?: string;
  sourceTitle: string;
  publisher: string;
  year: string;
  url: string;
  quote: string;
  confidence: string;
  note: string;
  must: boolean;
  keep: boolean;
  link: FactLinkCheck;
  mine: string[];
}

/** One answer the Creator pasted: what was read from it and what was left out. */
export interface PasteLog {
  n: number;
  at: string;
  added: string[];
  updated: string[];
  rejected: { row: number; reason: string }[];
}

export interface QuestionCoverage {
  question: string;
  sources: number;
  badFacts: string[];
  /** Needs another round: under two independent sources, or a fact whose quote was not found. */
  weak: boolean;
}

export interface ResearchGate {
  status: UnitStatus;
  skipped: boolean;
  /** The step no longer holds the flow back: the table is approved or the step skipped. */
  resolved: boolean;
}

/** The whole research screen as the server holds it. */
/** The approved idea (step 1) the research is planned from. */
export interface ResearchIdea {
  centralQuestion: string;
  curiosityPoints: string[];
  scope: string;
}

/** The approved brief (step 2) the research is planned from. */
export interface ResearchBrief {
  audience: string;
  durationSeconds: number;
  tone: string;
  learningObjectives: string[];
  avoid: string[];
}

export interface ResearchState {
  gate: ResearchGate;
  questions: ResearchQuestion[];
  facts: ResearchFact[];
  pastes: PasteLog[];
  coverage: QuestionCoverage[];
  briefApproved: boolean;
  questionsStale: boolean;
  /** Null while the idea is not approved. */
  idea: ResearchIdea | null;
  /** Null while the brief is not approved. */
  brief: ResearchBrief | null;
}

interface researchFactWire {
  id: string;
  question: string;
  claim_vi: string;
  type: FactType;
  use?: string;
  duplicate_of?: string;
  source_title: string;
  publisher: string;
  year: string;
  url: string;
  quote: string;
  confidence: string;
  note: string;
  must: boolean;
  keep: boolean;
  link: { state: LinkState; why?: string; nearest?: string; checked_at?: string };
  mine: string[] | null;
}

interface pasteLogWire {
  n: number;
  at: string;
  added: string[] | null;
  updated: string[] | null;
  rejected: { row: number; reason: string }[] | null;
}

interface researchStateWire {
  gate: ResearchGate;
  questions: ResearchQuestion[] | null;
  facts: researchFactWire[] | null;
  pastes: pasteLogWire[] | null;
  coverage: { question: string; sources: number; bad_facts: string[] | null; weak: boolean }[] | null;
  brief_approved: boolean;
  questions_stale: boolean;
  idea: { central_question: string; curiosity_points: string[] | null; scope: string } | null;
  brief: {
    audience: string;
    duration_seconds: number;
    tone: string;
    learning_objectives: string[] | null;
    avoid: string[] | null;
  } | null;
}

function fromWireFact(w: researchFactWire): ResearchFact {
  return {
    id: w.id,
    question: w.question,
    claimVi: w.claim_vi,
    type: w.type,
    use: factUseOf(w.use),
    duplicateOf: w.duplicate_of ?? "",
    sourceTitle: w.source_title,
    publisher: w.publisher,
    year: w.year,
    url: w.url,
    quote: w.quote,
    confidence: w.confidence,
    note: w.note,
    must: w.must,
    keep: w.keep,
    link: { state: w.link.state, why: w.link.why ?? "", nearest: w.link.nearest ?? "", checkedAt: w.link.checked_at ?? "" },
    mine: w.mine ?? [],
  };
}

function fromWirePaste(w: pasteLogWire): PasteLog {
  return { n: w.n, at: w.at, added: w.added ?? [], updated: w.updated ?? [], rejected: w.rejected ?? [] };
}

/** Reads the research step: questions, facts with their link checks, paste log, coverage. */
export async function getResearch(projectId: string): Promise<ResearchState> {
  const w = await apiFetch<researchStateWire>(`/v1/projects/${projectId}/research`);
  return {
    gate: w.gate,
    questions: w.questions ?? [],
    facts: (w.facts ?? []).map(fromWireFact),
    pastes: (w.pastes ?? []).map(fromWirePaste),
    coverage: (w.coverage ?? []).map((c) => ({ question: c.question, sources: c.sources, badFacts: c.bad_facts ?? [], weak: c.weak })),
    briefApproved: w.brief_approved,
    questionsStale: w.questions_stale,
    idea: w.idea
      ? { centralQuestion: w.idea.central_question, curiosityPoints: w.idea.curiosity_points ?? [], scope: w.idea.scope }
      : null,
    brief: w.brief
      ? {
          audience: w.brief.audience,
          durationSeconds: w.brief.duration_seconds,
          tone: w.brief.tone,
          learningObjectives: w.brief.learning_objectives ?? [],
          avoid: w.brief.avoid ?? [],
        }
      : null,
  };
}

/**
 * Has the AI write the research questions from the approved brief (a model
 * call: pass an operation id to follow it). The Creator's own questions stay
 * unless `replaceEdited`. 409 without a brief, 503 without a language model.
 */
export async function generateResearchQuestions(
  projectId: string,
  options: { replaceEdited: boolean; note?: string },
  operation?: AiCall,
): Promise<ResearchQuestion[]> {
  const res = await apiFetch<{ questions: ResearchQuestion[] | null }>(`/v1/projects/${projectId}/research/questions/generate`, {
    method: "POST",
    headers: { ...JSON_HEADERS, ...operationInit(operation).headers },
    signal: operationInit(operation).signal,
    body: operationBody({ replace_edited: options.replaceEdited, note: options.note ?? "" }, operation),
  });
  return res.questions ?? [];
}

/** Adds a question the Creator wrote. */
export async function addResearchQuestion(projectId: string, text: string): Promise<ResearchQuestion> {
  return apiFetch<ResearchQuestion>(`/v1/projects/${projectId}/research/questions`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({ text }),
  });
}

/** Removes a question; the facts that answered it stay. */
export async function deleteResearchQuestion(projectId: string, id: string): Promise<void> {
  await apiFetch<undefined>(`/v1/projects/${projectId}/research/questions/${encodeURIComponent(id)}`, { method: "DELETE" });
}

/** The unit a research question is saved through. */
function researchQuestionUnit(id: string): UnitRef<unknown> {
  return { kind: "research_question", key: id, parse: (c) => c };
}

/** Saves the Creator's wording of a question; the question becomes theirs. */
export async function editResearchQuestion(projectId: string, id: string, text: string): Promise<void> {
  await editUnit(projectId, researchQuestionUnit(id), { text });
}

/** The request that reads a pasted research answer (`{raw}`), for the extension to make once it has the answer. */
export function researchPasteRequest(projectId: string): ExternalRequest {
  return { gateway: GATEWAY_URL, method: "POST", path: `/v1/projects/${projectId}/research/paste` };
}

/** The prompt to copy into an outside research tool. */
export async function getResearchPrompt(projectId: string): Promise<string> {
  return (await apiFetch<{ prompt: string }>(`/v1/projects/${projectId}/research/prompt`)).prompt;
}

/** The prompt for another round: only the questions still short of sources. 409 when none is. */
export async function getFollowUpPrompt(projectId: string): Promise<string> {
  return (await apiFetch<{ prompt: string }>(`/v1/projects/${projectId}/research/follow-up-prompt`)).prompt;
}

/** What reading a pasted answer did. 400 when the answer holds no research JSON block. */
export interface PasteResult {
  added: string[];
  updated: string[];
  rejected: { row: number; reason: string }[];
  log: PasteLog;
}

export async function pasteResearch(projectId: string, raw: string): Promise<PasteResult> {
  const w = await apiFetch<{
    added: string[] | null;
    updated: string[] | null;
    rejected: { row: number; reason: string }[] | null;
    log: pasteLogWire;
  }>(`/v1/projects/${projectId}/research/paste`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({ raw }),
  });
  return { added: w.added ?? [], updated: w.updated ?? [], rejected: w.rejected ?? [], log: fromWirePaste(w.log) };
}

/** A fact the Creator adds by hand. */
export interface FactInput {
  question: string;
  claimVi: string;
  type: FactType;
  /** Defaults to "explain". */
  use?: FactUse;
  sourceTitle?: string;
  publisher?: string;
  year?: string;
  url?: string;
  quote?: string;
}

export async function addFact(projectId: string, input: FactInput): Promise<ResearchFact> {
  const w = await apiFetch<researchFactWire>(`/v1/projects/${projectId}/research/facts`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({
      question: input.question,
      claim_vi: input.claimVi,
      type: input.type,
      use: input.use ?? "explain",
      source_title: input.sourceTitle ?? "",
      publisher: input.publisher ?? "",
      year: input.year ?? "",
      url: input.url ?? "",
      quote: input.quote ?? "",
    }),
  });
  return fromWireFact(w);
}

/** Changes a fact's type, use, must-say mark or kept/dropped state straight in the table. */
export async function setFactFlags(
  projectId: string,
  id: string,
  flags: { type?: FactType; use?: FactUse; must?: boolean; keep?: boolean },
): Promise<ResearchFact> {
  const w = await apiFetch<researchFactWire>(`/v1/projects/${projectId}/research/facts/${encodeURIComponent(id)}`, {
    method: "PUT",
    headers: JSON_HEADERS,
    body: JSON.stringify(flags),
  });
  return fromWireFact(w);
}

/** The fields of a fact the Creator can edit in the dialog, by the names the server uses; `use` holds a FactUse. */
export type FactTextField = "claim_vi" | "source_title" | "publisher" | "year" | "url" | "quote" | "note" | "question" | "use";

function factUnit(id: string): UnitRef<unknown> {
  return { kind: "fact", key: id, parse: (c) => c };
}

/**
 * Saves the Creator's changes to a fact; a new link or quote is checked again.
 * The use is kept through the flags route, every other field through the unit edit.
 */
export async function editFact(projectId: string, id: string, fields: Partial<Record<FactTextField, string>>): Promise<void> {
  const { use, ...text } = fields;
  if (Object.keys(text).length > 0) await editUnit(projectId, factUnit(id), text as Record<string, string>);
  if (use !== undefined) await setFactFlags(projectId, id, { use: factUseOf(use) });
}

/** What changing or dropping a fact sends back in later steps. Empty while no later step uses it. */
export async function getFactImpact(projectId: string, id: string): Promise<string[]> {
  return getUnitImpact(projectId, factUnit(id));
}

/** Checks the links of the given facts again (every kept fact with a link when none is named). */
export async function verifyFacts(projectId: string, factIds: string[]): Promise<void> {
  await apiFetch<undefined>(`/v1/projects/${projectId}/research/verify`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({ fact_ids: factIds }),
  });
}

/** Skips the research step, or comes back to do it. */
export async function setResearchSkipped(projectId: string, skipped: boolean): Promise<ResearchGate> {
  return apiFetch<ResearchGate>(`/v1/projects/${projectId}/research/skip`, {
    method: "PUT",
    headers: JSON_HEADERS,
    body: JSON.stringify({ skipped }),
  });
}

const RESEARCH_GATE_UNIT: UnitRef<unknown> = { kind: "research", key: "main", parse: (c) => c };

/** Approves the fact table. 400 when it holds no kept fact. */
export async function approveResearch(projectId: string): Promise<void> {
  await approveUnit(projectId, RESEARCH_GATE_UNIT);
}

/** Takes the approval of the fact table back. */
export async function unapproveResearch(projectId: string): Promise<void> {
  await unapproveUnit(projectId, RESEARCH_GATE_UNIT);
}

/** The fields of the story, in the order the screen shows them. */
export const STORY_FIELD_KEYS = ["central_question", "core_answer", "narrative_arc"] as const;
export type StoryFieldKey = (typeof STORY_FIELD_KEYS)[number];

/** The fields of the chosen angle the Creator can write; the AI keeps them when it writes the arc again. */
export const STORY_ANGLE_FIELD_KEYS = ["angle", "promise", "through_line"] as const;
export type StoryAngleFieldKey = (typeof STORY_ANGLE_FIELD_KEYS)[number];

/** The most characters one field of an angle may hold. */
export const MAX_ANGLE_FIELD_CHARS = 600;

/** One angle the AI proposed, to choose from. */
export interface AngleOption {
  /** "a1", "a2", "a3": assigned by the server each time options are proposed. */
  id: string;
  angle: string;
  /** The situation the video opens on. */
  hook: string;
  /** The image or thread that runs through every beat. */
  throughLine: string;
  /** What the viewer is promised. */
  promise: string;
  /** The turn of the story. */
  turn: string;
  /** Research facts the angle rests on. */
  facts: string[];
}

/** The most beats the narrative arc may hold, and the fewest. */
export const MAX_ARC_BEATS = 12;
export const MIN_ARC_BEATS = 3;

/** One beat of the narrative arc: its role in the telling, what it says, and the research facts it rests on. */
export interface ArcBeat {
  beat: string;
  text: string;
  facts: string[];
}

/** The story the AI or the Creator wrote. */
export interface Story {
  centralQuestion: string;
  coreAnswer: string;
  narrativeArc: ArcBeat[];
  /** The fields the Creator wrote or edited; an AI run keeps them. */
  creatorFields: (StoryFieldKey | StoryAngleFieldKey)[];
  /** The chosen angle; empty strings in a story written without one. */
  angle: string;
  angleHook: string;
  angleTurn: string;
  promise: string;
  throughLine: string;
  /** The angles the AI proposed last. */
  angleOptions: AngleOption[];
  /** The arc was written before the angle was last chosen or edited. */
  arcBeforeAngle: boolean;
  status: UnitStatus;
  updatedAt: string;
}

/** One kept research fact as the story step lists it. */
export interface StoryFact {
  id: string;
  claimVi: string;
  type: FactType;
  /** The script has to state it. */
  must: boolean;
  /** A beat of the arc rests on it. */
  cited: boolean;
  link: LinkState;
}

/** Everything the story screen shows. */
export interface StoryState {
  /** The story's status; "pending" while there is no story. */
  status: UnitStatus;
  /** null until the AI or the Creator wrote one. */
  story: Story | null;
  /** The kept research facts the AI reads. */
  facts: StoryFact[];
  /** The approved brief the AI reads; null while the brief step is not approved. */
  brief: ResearchBrief | null;
  briefApproved: boolean;
  researchResolved: boolean;
  researchSkipped: boolean;
  /** The approved brief or the kept facts differ from the ones the story was written from. */
  briefStale: boolean;
  researchStale: boolean;
}

interface storyWire {
  central_question: string;
  core_answer: string;
  narrative_arc: { beat: string; text: string; facts: string[] | null }[] | null;
  creator_fields: (StoryFieldKey | StoryAngleFieldKey)[] | null;
  angle?: string;
  angle_hook?: string;
  angle_turn?: string;
  promise?: string;
  through_line?: string;
  angle_options?:
    | { id: string; angle: string; hook: string; through_line: string; promise: string; turn: string; facts: string[] | null }[]
    | null;
  arc_before_angle?: boolean;
  status: UnitStatus;
  updated_at: string;
}

interface storyStateWire {
  story: storyWire | null;
  facts: { id: string; claim_vi: string; type: FactType; must: boolean; cited: boolean; link: LinkState }[] | null;
  brief: {
    audience: string;
    duration_seconds: number;
    tone: string;
    learning_objectives: string[] | null;
    avoid: string[] | null;
  } | null;
  brief_approved: boolean;
  research_resolved: boolean;
  research_skipped: boolean;
  brief_stale: boolean;
  research_stale: boolean;
}

function fromWireStoryBody(w: storyWire): Story {
  return {
    centralQuestion: w.central_question,
    coreAnswer: w.core_answer,
    narrativeArc: (w.narrative_arc ?? []).map((b) => ({ beat: b.beat, text: b.text, facts: b.facts ?? [] })),
    creatorFields: w.creator_fields ?? [],
    angle: w.angle ?? "",
    angleHook: w.angle_hook ?? "",
    angleTurn: w.angle_turn ?? "",
    promise: w.promise ?? "",
    throughLine: w.through_line ?? "",
    angleOptions: (w.angle_options ?? []).map((o) => ({
      id: o.id,
      angle: o.angle,
      hook: o.hook,
      throughLine: o.through_line,
      promise: o.promise,
      turn: o.turn,
      facts: o.facts ?? [],
    })),
    arcBeforeAngle: w.arc_before_angle ?? false,
    status: w.status,
    updatedAt: w.updated_at,
  };
}

function fromWireStory(w: storyStateWire): StoryState {
  return {
    status: w.story?.status ?? "pending",
    story: w.story ? fromWireStoryBody(w.story) : null,
    facts: (w.facts ?? []).map((f) => ({
      id: f.id,
      claimVi: f.claim_vi,
      type: f.type,
      must: f.must,
      cited: f.cited,
      link: f.link,
    })),
    brief: w.brief
      ? {
          audience: w.brief.audience,
          durationSeconds: w.brief.duration_seconds,
          tone: w.brief.tone,
          learningObjectives: w.brief.learning_objectives ?? [],
          avoid: w.brief.avoid ?? [],
        }
      : null,
    briefApproved: w.brief_approved,
    researchResolved: w.research_resolved,
    researchSkipped: w.research_skipped,
    briefStale: w.brief_stale,
    researchStale: w.research_stale,
  };
}

/** Reads the story step: the story, the kept facts and brief the AI reads, and what the step waits for. */
export async function getStory(projectId: string): Promise<StoryState> {
  return fromWireStory(await apiFetch<storyStateWire>(`/v1/projects/${projectId}/story`));
}

/**
 * Has the AI write the story from the approved brief and the kept facts,
 * keeping the fields the Creator wrote (a model call: pass an operation id to
 * follow it). The story goes to review. 409 while the brief or the research
 * step is not done, 503 without a language model, 502 when the reply could
 * not be read.
 */
export async function generateStory(projectId: string, note: string, operation?: AiCall): Promise<Story> {
  return fromWireStoryBody(
    await apiFetch<storyWire>(`/v1/projects/${projectId}/story/generate`, {
      method: "POST",
      headers: { ...JSON_HEADERS, ...operationInit(operation).headers },
      signal: operationInit(operation).signal,
      body: operationBody({ note }, operation),
    }),
  );
}

/**
 * Has the AI propose two or three angles to tell the story from (a model call: pass an operation
 * id to follow it). Applying the run stores the options only; the chosen angle and the approval
 * stay as they are. 409 while the brief or the research step is not done, 503 without a language
 * model, 502 when the reply could not be read.
 */
export async function proposeStoryAngles(projectId: string, note: string, operation?: AiCall): Promise<StoryState> {
  return fromWireStory(
    await apiFetch<storyStateWire>(`/v1/projects/${projectId}/story/angles`, {
      method: "POST",
      headers: { ...JSON_HEADERS, ...operationInit(operation).headers },
      signal: operationInit(operation).signal,
      body: operationBody({ note }, operation),
    }),
  );
}

/** The fields of an angle the Creator wrote by hand; a blank field clears it. */
export interface StoryAngleFields {
  angle: string;
  hook: string;
  throughLine: string;
  promise: string;
  turn: string;
}

/** Either an option the AI proposed, or the fields of an angle written by hand. */
export type StoryAngleChoice = { option: string } | { fields: StoryAngleFields };

/**
 * Chooses one proposed angle or stores a hand-written one, and answers with the whole story
 * screen. A story that was approved goes back to review and the beats written from it show as
 * out of date. 404 for an option that no longer exists.
 */
export async function chooseStoryAngle(projectId: string, choice: StoryAngleChoice): Promise<StoryState> {
  const body =
    "option" in choice
      ? { option: choice.option }
      : {
          angle: choice.fields.angle,
          hook: choice.fields.hook,
          through_line: choice.fields.throughLine,
          promise: choice.fields.promise,
          turn: choice.fields.turn,
        };
  return fromWireStory(
    await apiFetch<storyStateWire>(`/v1/projects/${projectId}/story/angle`, {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  );
}

/** A hand edit: only the fields given change. */
export interface StoryPatch {
  centralQuestion?: string;
  coreAnswer?: string;
  narrativeArc?: ArcBeat[];
}

/** Saves a hand edit. 400 for a beat citing a fact the table does not hold, or more beats than allowed. */
export async function editStory(projectId: string, patch: StoryPatch): Promise<Story> {
  const body: Record<string, unknown> = {};
  if (patch.centralQuestion !== undefined) body.central_question = patch.centralQuestion;
  if (patch.coreAnswer !== undefined) body.core_answer = patch.coreAnswer;
  if (patch.narrativeArc !== undefined) body.narrative_arc = patch.narrativeArc;
  return fromWireStoryBody(
    await apiFetch<storyWire>(`/v1/projects/${projectId}/story`, {
      method: "PUT",
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  );
}

/** Approves the story; 400 while a field is empty or the arc has fewer than three beats. */
export async function approveStory(projectId: string): Promise<Story> {
  return fromWireStoryBody(await apiFetch<storyWire>(`/v1/projects/${projectId}/story/approve`, { method: "POST" }));
}

/** Takes the approval back. */
export async function unapproveStory(projectId: string): Promise<Story> {
  return fromWireStoryBody(await apiFetch<storyWire>(`/v1/projects/${projectId}/story/unapprove`, { method: "POST" }));
}

/** The functions a beat can have, in the order a video usually runs them. */
export const BEAT_FNS = ["Hook", "Đặt vấn đề", "Giải thích cơ chế", "Cao trào", "Mở rộng hệ quả", "Payoff"] as const;
export type BeatFn = (typeof BEAT_FNS)[number];

/** How far the duration buttons move a beat, in seconds. */
export const BEAT_DURATION_STEP = 5;

/** The shortest a beat may be, in seconds. */
export const BEAT_MIN_SECONDS = 5;

/** The fields of a beat the Creator edits as text in the dialog. */
export type BeatTextField = "title" | "goal" | "content" | "next" | "viewer_question";

/** One beat of the sheet. `mine` names the fields the Creator wrote; an AI run keeps them. */
export interface Beat {
  key: string;
  fn: BeatFn;
  title: string;
  goal: string;
  content: string;
  facts: string[];
  /** Target length in seconds. */
  dur: number;
  /** How the beat joins the one after it; "" for the last beat. */
  next: string;
  /** The question the viewer carries into the next beat; "" for a beat without one. */
  viewer_question: string;
  status: UnitStatus;
  mine: string[];
  stale: boolean;
  /** Facts the script must state that no other beat holds, so deleting this beat drops them. */
  onlyMust: string[];
  /** The beat is not the hook and cites no fact, so nothing backs what it says. */
  noFact: boolean;
  /** The story line the beat was built from; "" for a beat the Creator added. */
  step: string;
}

/** One kept fact the beats can use. */
export interface BeatFact {
  id: string;
  claimVi: string;
  type: FactType;
  must: boolean;
  link: LinkState;
}

/** What the AI reads besides the kept facts, as the prompt gets it. */
export interface BeatInput {
  topic: string;
  /** The approved brief; "" while the brief step is not approved. */
  brief: string;
  briefApproved: boolean;
  /** The approved story in the fields the beats are built from; "" while the story is not approved. */
  story: string;
}

/** One line of the structure check. */
export interface BeatCheck {
  ok: boolean;
  text: string;
}

/** Where the step stands: no beat yet, reviewing the skeleton, or writing and reviewing the content. */
export type BeatPhase = "empty" | "skeleton" | "content";

/** Everything the beat sheet screen shows. */
export interface BeatState {
  /** Approved when the sheet has beats and every one is approved. */
  status: UnitStatus;
  storyApproved: boolean;
  beats: Beat[];
  facts: BeatFact[];
  input: BeatInput;
  checks: BeatCheck[];
  totalSeconds: number;
  targetLabel: string;
  phase: BeatPhase;
  /** Beats whose goal and content are not written yet. */
  unwritten: number;
  /** Beats the last content run resized so the total fits the target. */
  rebalanced: number;
  /** How many beats have approved dialogue; moving a beat changes how it joins its neighbours. */
  scriptApproved: number;
}

interface beatStateWire {
  status: UnitStatus;
  story_approved: boolean;
  beats:
    | {
        key: string;
        fn: BeatFn;
        title: string;
        goal: string;
        content: string;
        facts: string[] | null;
        dur: number;
        next: string;
        viewer_question: string | null;
        status: UnitStatus;
        mine: string[] | null;
        stale: boolean;
        only_must: string[] | null;
        no_fact: boolean | null;
        step: string | null;
      }[]
    | null;
  facts: { id: string; claim_vi: string; type: FactType; must: boolean; link: LinkState }[] | null;
  input: { topic: string; brief: string; brief_approved: boolean; story: string } | null;
  checks: BeatCheck[] | null;
  total_seconds: number;
  target_label: string;
  phase: BeatPhase;
  unwritten: number;
  rebalanced: number;
  script_approved: number;
}

function fromWireBeats(w: beatStateWire): BeatState {
  return {
    status: w.status,
    storyApproved: w.story_approved,
    beats: (w.beats ?? []).map((b) => ({ ...b, viewer_question: b.viewer_question ?? "", facts: b.facts ?? [], mine: b.mine ?? [], onlyMust: b.only_must ?? [], noFact: b.no_fact ?? false, step: b.step ?? "" })),
    facts: (w.facts ?? []).map((f) => ({ id: f.id, claimVi: f.claim_vi, type: f.type, must: f.must, link: f.link })),
    input: { topic: w.input?.topic ?? "", brief: w.input?.brief ?? "", briefApproved: w.input?.brief_approved ?? false, story: w.input?.story ?? "" },
    checks: w.checks ?? [],
    totalSeconds: w.total_seconds,
    targetLabel: w.target_label,
    phase: w.phase,
    unwritten: w.unwritten,
    rebalanced: w.rebalanced,
    scriptApproved: w.script_approved ?? 0,
  };
}

/** Reads the beat sheet step: the beats in order, the kept facts, the structure checks and whether the story is approved. */
export async function getBeats(projectId: string): Promise<BeatState> {
  return fromWireBeats(await apiFetch<beatStateWire>(`/v1/projects/${projectId}/beats`));
}

/**
 * Has the AI write the whole sheet from the approved story (a model call: pass
 * an operation id to follow it). Beats the Creator wrote any part of keep that
 * part; the others are replaced and every beat goes to review.
 */
export async function generateBeats(projectId: string, note: string, operation?: AiCall, onlyUnwritten = false): Promise<BeatState> {
  return fromWireBeats(
    await apiFetch<beatStateWire>(`/v1/projects/${projectId}/beats/generate`, {
      method: "POST",
      headers: { ...JSON_HEADERS, ...operationInit(operation).headers },
      signal: operationInit(operation).signal,
      body: operationBody({ note, only_unwritten: onlyUnwritten }, operation),
    }),
  );
}

const beatPath = (projectId: string, key: string) => `/v1/projects/${projectId}/beats/${key}`;

/** Saves the Creator's edit of some fields of one beat; the beat goes back to review. */
export async function editBeat(projectId: string, key: string, fields: Record<string, string>): Promise<BeatState> {
  return fromWireBeats(
    await apiFetch<beatStateWire>(beatPath(projectId, key), { method: "PUT", headers: JSON_HEADERS, body: JSON.stringify({ fields }) }),
  );
}

/** Has the AI write one beat again with the Creator's note (a model call: pass an operation id to follow it). */
export async function redoBeat(projectId: string, key: string, note: string, operation?: AiCall): Promise<BeatState> {
  return fromWireBeats(
    await apiFetch<beatStateWire>(`${beatPath(projectId, key)}/redo`, {
      method: "POST",
      headers: { ...JSON_HEADERS, ...operationInit(operation).headers },
      signal: operationInit(operation).signal,
      body: operationBody({ note }, operation),
    }),
  );
}

/** Approves one beat; the server refuses a beat without a goal. */
export async function approveBeat(projectId: string, key: string): Promise<BeatState> {
  return fromWireBeats(await apiFetch<beatStateWire>(`${beatPath(projectId, key)}/approve`, { method: "POST" }));
}

/** Takes the approval of one beat back; it waits for review again. */
export async function unapproveBeat(projectId: string, key: string): Promise<BeatState> {
  return fromWireBeats(await apiFetch<beatStateWire>(`${beatPath(projectId, key)}/unapprove`, { method: "POST" }));
}

/** What a change to the beat sends back in later steps (the dialogue written for it), one line per item. */
export async function getBeatImpact(projectId: string, ref: UnitAddress): Promise<string[]> {
  const res = await apiFetch<{ items: string[] | null }>(`${beatPath(projectId, ref.key)}/impact`);
  return res.items ?? [];
}

/**
 * Adds a beat after the beat `after` ("" on an empty sheet). With `blank` the
 * server adds an empty beat for the Creator to fill in, which works without a
 * language model; otherwise the AI writes it (a model call).
 */
export async function addBeat(
  projectId: string,
  after: string,
  blank: boolean,
  note: string,
  operation?: AiCall,
): Promise<BeatState> {
  return fromWireBeats(
    await apiFetch<beatStateWire>(`/v1/projects/${projectId}/beats`, {
      method: "POST",
      headers: { ...JSON_HEADERS, ...operationInit(operation).headers },
      signal: operationInit(operation).signal,
      body: operationBody({ after, blank, note }, operation),
    }),
  );
}

/**
 * Builds the skeleton of the sheet from the approved story, with no model: a
 * hook, one beat per step of the chain of cause and effect, and a payoff. It
 * replaces the beats now on the sheet; the server refuses once the skeleton is
 * approved.
 */
export async function buildBeatSkeleton(projectId: string): Promise<BeatState> {
  return fromWireBeats(await apiFetch<beatStateWire>(`/v1/projects/${projectId}/beats/skeleton`, { method: "POST" }));
}

/** Approves the functions and facts of the beats, so the AI may write their content. */
export async function approveBeatSkeleton(projectId: string): Promise<BeatState> {
  return fromWireBeats(await apiFetch<beatStateWire>(`/v1/projects/${projectId}/beats/skeleton/approve`, { method: "POST" }));
}

/** Sets the order of the beats; `order` names every beat once. */
export async function reorderBeats(projectId: string, order: string[]): Promise<BeatState> {
  return fromWireBeats(
    await apiFetch<beatStateWire>(`/v1/projects/${projectId}/beats/order`, {
      method: "PUT",
      headers: JSON_HEADERS,
      body: JSON.stringify({ order }),
    }),
  );
}

/** Removes a beat from the sheet. */
export async function deleteBeat(projectId: string, key: string): Promise<BeatState> {
  return fromWireBeats(await apiFetch<beatStateWire>(`/v1/projects/${projectId}/beats/${encodeURIComponent(key)}`, { method: "DELETE" }));
}

/** The unit the dialogue of one beat is saved, redone and approved through; the key is the beat's key. */
export function scriptBeatUnit(key: string): UnitRef<unknown> {
  return { kind: "script_beat", key, parse: (c) => c };
}

/** The reading of one line: none (never asked, or the wording changed since), pending, running, ready or failed. */
export type ScriptAudioState = "none" | "pending" | "running" | "ready" | "failed";

export interface ScriptAudio {
  state: ScriptAudioState;
  /** Name of the voice file under /v1/projects/{id}/audio/; set when ready. */
  file?: string;
  error?: string;
}

/** A flag over one line: too long to say in one breath, or hard for a voice to read. */
export interface ScriptLineFlag {
  kind: "Câu dài" | "Khó nghe";
  msg: string;
}

export interface ScriptLine {
  /** `<beat key>.<n>`, never reused inside its beat. */
  id: string;
  text: string;
  /** What the voice reads when it differs from `text` (a formula said in words); absent when the text is read as written. */
  spoken?: string;
  facts: string[];
  /** The Creator wrote or edited this line by hand; a read-through never changes it. */
  mine: boolean;
  /** Length in seconds: the voice file's when there is one for the current wording, else an estimate. */
  seconds: number;
  estimated: boolean;
  flag: ScriptLineFlag | null;
  audio: ScriptAudio;
}

export interface ScriptJoin {
  ok: boolean;
  msg: string;
}

/** The dialogue of one beat as the script screen shows it. */
export interface ScriptBeat {
  key: string;
  /** Position in the sheet from 1. */
  number: number;
  fn: BeatFn;
  title: string;
  goal: string;
  /** The length the beat sheet gave the beat. */
  targetSeconds: number;
  /** The beat has dialogue. */
  written: boolean;
  status: UnitStatus;
  mine: string[];
  /** The beat changed since its dialogue was written. */
  stale: boolean;
  lines: ScriptLine[];
  seconds: number;
  /** How the beat joins the one before it; null for the first beat and when there is nothing to join. */
  join: ScriptJoin | null;
}

export interface ScriptCheck {
  ok: boolean;
  text: string;
}

export interface ScriptStats {
  lines: number;
  beats: number;
  written: number;
  /** Lines with no voice file for their current wording. */
  estimated: number;
  totalSeconds: number;
  openFlags: number;
  openJoins: number;
}

/** Everything the script screen shows. */
export interface ScriptState {
  /** Approved when every beat has dialogue and every beat is approved. */
  status: UnitStatus;
  beatsApproved: boolean;
  beats: ScriptBeat[];
  checks: ScriptCheck[];
  stats: ScriptStats;
  targetLabel: string;
  inRange: boolean;
  /** The voice the lines are read with; "" is the default voice. */
  voiceId: string;
}

interface scriptStateWire {
  status: UnitStatus;
  beats_approved: boolean;
  beats:
    | {
        key: string;
        number: number;
        fn: BeatFn;
        title: string;
        goal: string;
        target_seconds: number;
        written: boolean;
        status: UnitStatus;
        mine: string[] | null;
        stale: boolean;
        lines: { id: string; text: string; mine?: boolean; facts: string[] | null; seconds: number; estimated: boolean; flag: ScriptLineFlag | null; audio: ScriptAudio }[] | null;
        seconds: number;
        join: ScriptJoin | null;
      }[]
    | null;
  checks: ScriptCheck[] | null;
  stats: {
    lines: number;
    beats: number;
    written: number;
    estimated: number;
    total_seconds: number;
    open_flags: number;
    open_joins: number;
  };
  target_label: string;
  in_range: boolean;
  voice_id: string;
}

function fromWireScript(w: scriptStateWire): ScriptState {
  return {
    status: w.status,
    beatsApproved: w.beats_approved,
    beats: (w.beats ?? []).map((b) => ({
      key: b.key,
      number: b.number,
      fn: b.fn,
      title: b.title,
      goal: b.goal,
      targetSeconds: b.target_seconds,
      written: b.written,
      status: b.status,
      mine: b.mine ?? [],
      stale: b.stale,
      lines: (b.lines ?? []).map((l) => ({ ...l, mine: l.mine ?? false, facts: l.facts ?? [] })),
      seconds: b.seconds,
      join: b.join,
    })),
    checks: w.checks ?? [],
    stats: {
      lines: w.stats.lines,
      beats: w.stats.beats,
      written: w.stats.written,
      estimated: w.stats.estimated,
      totalSeconds: w.stats.total_seconds,
      openFlags: w.stats.open_flags,
      openJoins: w.stats.open_joins,
    },
    targetLabel: w.target_label,
    inRange: w.in_range,
    voiceId: w.voice_id,
  };
}

/** Reads the script step: the dialogue of every beat, its flags, the checks and the reading of each line. */
export async function getScript(projectId: string): Promise<ScriptState> {
  return fromWireScript(await apiFetch<scriptStateWire>(`/v1/projects/${projectId}/script`));
}

/**
 * Has the AI write the dialogue of the beats that have none, one beat after
 * another (a model call: pass an operation id to follow it). With `beat` only
 * that beat, which must have no dialogue yet.
 */
export async function generateScript(projectId: string, beat: string, note: string, operation?: AiCall): Promise<ScriptState> {
  return fromWireScript(
    await apiFetch<scriptStateWire>(`/v1/projects/${projectId}/script/generate`, {
      method: "POST",
      headers: { ...JSON_HEADERS, ...operationInit(operation).headers },
      signal: operationInit(operation).signal,
      body: operationBody({ beat, note }, operation),
    }),
  );
}

/** One change a read-through of the whole script proposes, with the check's verdict. */
export interface ScriptPolishChange {
  lineId: string;
  beat: string;
  before: string;
  /** The new text; "" for a line that is removed. */
  after: string;
  /** What the voice reads for the new text when it differs; "" otherwise. */
  spoken: string;
  why: string;
  action: "edit" | "remove";
  /** The check refused the change: it is shown with `dropReason` and cannot be applied. */
  dropped: boolean;
  dropReason: string;
}

/** What a read-through of the whole script would change; nothing is stored until it is applied. */
export interface ScriptPolishPreview {
  changes: ScriptPolishChange[];
}

/** Reads the preview a read-through run holds, tolerating a missing or malformed one. */
export function parseScriptPolishPreview(preview: unknown): ScriptPolishPreview {
  const raw = (preview as { changes?: unknown } | null)?.changes;
  const rows = Array.isArray(raw) ? raw : [];
  return {
    changes: rows
      .filter((c): c is Record<string, unknown> => !!c && typeof c === "object")
      .map((c) => ({
        lineId: String(c.line_id ?? ""),
        beat: String(c.beat ?? ""),
        before: String(c.before ?? ""),
        after: String(c.after ?? ""),
        spoken: String(c.spoken ?? ""),
        why: String(c.why ?? ""),
        action: c.action === "remove" ? "remove" : "edit",
        dropped: c.dropped === true,
        dropReason: String(c.drop_reason ?? ""),
      })),
  };
}

/**
 * Has the AI read the whole script and propose line changes (a model call run through an AI run:
 * describe it with `describeAiRequest`). Nothing is stored; the Creator applies a chosen subset
 * with `applyScriptPolish`.
 */
export async function polishScript(projectId: string, note: string, operation?: AiCall): Promise<ScriptPolishPreview> {
  return parseScriptPolishPreview(
    await apiFetch<unknown>(`/v1/projects/${projectId}/script/polish`, {
      method: "POST",
      headers: { ...JSON_HEADERS, ...operationInit(operation).headers },
      signal: operationInit(operation).signal,
      body: operationBody({ note }, operation),
    }),
  );
}

/** What applying the chosen changes of a read-through did. */
export interface ScriptPolishResult {
  applied: number;
  skipped: { lineId: string; reason: string }[];
  state: ScriptState;
}

/** Applies the chosen lines of a read-through run; a line that changed since the AI read it is skipped with its reason. */
export async function applyScriptPolish(projectId: string, runId: string, lineIds: string[]): Promise<ScriptPolishResult> {
  const w = await apiFetch<{ applied: number; skipped: { line_id: string; reason: string }[] | null; state: scriptStateWire }>(
    `/v1/projects/${projectId}/script/polish/apply`,
    { method: "POST", headers: JSON_HEADERS, body: JSON.stringify({ run_id: runId, line_ids: lineIds }) },
  );
  return {
    applied: w.applied,
    skipped: (w.skipped ?? []).map((k) => ({ lineId: k.line_id, reason: k.reason })),
    state: fromWireScript(w.state),
  };
}

/**
 * Asks the AI for one replacement sentence for a flagged line (`line`) or for
 * the first line of a beat that joins badly with the one before it (`join`).
 * Nothing is stored: the Creator applies the text with an edit of the line.
 */
export async function suggestScriptLine(projectId: string, kind: "line" | "join", lineId: string, operation?: AiCall): Promise<string> {
  const reply = await apiFetch<{ text: string }>(`/v1/projects/${projectId}/script/suggest/${kind}/${lineId}`, {
    method: "POST",
    headers: { ...JSON_HEADERS, ...operationInit(operation).headers },
    signal: operationInit(operation).signal,
    body: operationBody({}, operation),
  });
  return reply.text;
}

/** Puts the lines in the queue to be read in the project's voice; lines that already have a current file are left alone. */
export async function speakScriptLines(projectId: string, lineIds: string[]): Promise<ScriptState> {
  return fromWireScript(
    await apiFetch<scriptStateWire>(`/v1/projects/${projectId}/script/speak`, {
      method: "POST",
      headers: JSON_HEADERS,
      body: JSON.stringify({ line_ids: lineIds }),
    }),
  );
}

/** Where a find-and-replace over the dialogue writes: the wording the voice reads, or the text on screen. */
export type ScriptReplaceField = "spoken" | "text";

/** One line a find-and-replace changes, as it reads before and after. */
export interface ScriptReplaceMatch {
  beat: string;
  line: string;
  before: string;
  after: string;
}

/** What a find-and-replace changes, or would change: approved beats are never touched and only counted. */
export interface ScriptReplaceResult {
  matches: ScriptReplaceMatch[];
  skippedApproved: { beat: string; lines: number }[];
  applied: boolean;
}

/** Previews (`apply` false) or applies a whole-word replace over the dialogue of the beats not yet approved. */
export async function replaceInScript(
  projectId: string,
  options: { find: string; replace: string; field: ScriptReplaceField; matchCase: boolean; apply: boolean },
): Promise<ScriptReplaceResult> {
  const wire = await apiFetch<{
    matches: ScriptReplaceMatch[] | null;
    skipped_approved: { beat: string; lines: number }[] | null;
    applied: boolean;
  }>(`/v1/projects/${projectId}/script/replace`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({
      find: options.find,
      replace: options.replace,
      field: options.field,
      match_case: options.matchCase,
      apply: options.apply,
    }),
  });
  return { matches: wire.matches ?? [], skippedApproved: wire.skipped_approved ?? [], applied: wire.applied };
}

/** Where the browser plays a line's voice file from. */
export function scriptAudioUrl(projectId: string, file: string): string {
  return `${GATEWAY_URL}/v1/projects/${projectId}/audio/${encodeURIComponent(file)}`;
}

/** The unit the handoff note of one beat is saved, redone and approved through; the key is the beat's key. */
export function handoffBeatUnit(key: string): UnitRef<unknown> {
  return { kind: "handoff_beat", key, parse: (c) => c };
}

/** Where a review finding stands: still to deal with, a passed check, information, dealt with, or accepted with a reason. */
export type FindingState = "open" | "ok" | "info" | "fixed" | "accepted";

/** One line of the review of the whole script. */
export interface ReviewFinding {
  id: string;
  source: "machine" | "ai";
  group: string;
  groupLabel: string;
  state: FindingState;
  title: string;
  detail: string;
  /** The line the finding is about, if any. */
  line: string;
  /** A replacement for `line` the Creator can apply. */
  fix: string;
  /** A line to add to the handoff note of a beat. */
  handoff: { beat: string; section: string; text: string } | null;
  /** The finding is dealt with at the research step. */
  research: boolean;
  why: string;
}

export interface HandoffSection {
  key: string;
  label: string;
  /** The roles that read this section, by key. */
  roles: string[];
}

export interface HandoffNote {
  must: string[];
  terms: string[];
  exact: string[];
  free: string[];
  unsure: string[];
}

export interface LockBeat {
  key: string;
  number: number;
  fn: string;
  title: string;
  goal: string;
  written: boolean;
  status: UnitStatus;
  mine: string[];
  /** The dialogue the note was written from has changed since. */
  stale: boolean;
  note: HandoffNote;
  lines: number;
}

export interface GlossaryTerm {
  term: string;
  say: string;
  draw: string;
  avoid: string;
  mine: boolean;
}

export interface LockCondition {
  ok: boolean;
  text: string;
}

export interface LockFact {
  id: string;
  type: string;
  link: string;
}

export interface LockPackage {
  topic: string;
  audience: string;
  targetLabel: string;
  totalSeconds: number;
  lines: number;
  beats: number;
  chain: { fn: string; title: string; next: string }[];
  facts: LockFact[];
  hypotheses: number;
  unmatched: number;
  noSource: boolean;
}

export interface LockVersion {
  version: number;
  lockedAt: string;
  note: string;
}

/** Everything the lock screen shows. */
export interface ScriptLockState {
  scriptReady: boolean;
  /** The AI has reviewed the script at least once. */
  reviewed: boolean;
  findings: ReviewFinding[];
  openCount: number;
  aiNotes: string[];
  myNotes: string[];
  glossary: GlossaryTerm[];
  beats: LockBeat[];
  conditions: LockCondition[];
  canLock: boolean;
  package: LockPackage;
  handoff: { beats: number; sections: Record<string, number>; glossary: number };
  sections: HandoffSection[];
  versions: LockVersion[];
  lockedVersion: number;
  nextVersion: number;
  /** What changed since the latest locked version. */
  draft: string[];
  skippedResearch: boolean;
}

interface lockStateWire {
  script_ready: boolean;
  reviewed: boolean;
  findings:
    | {
        id: string;
        source: "machine" | "ai";
        group: string;
        group_label: string;
        state: FindingState;
        title: string;
        detail: string;
        line?: string;
        fix?: string;
        handoff?: { beat: string; section: string; text: string } | null;
        research?: boolean;
        why?: string;
      }[]
    | null;
  open_count: number;
  ai_notes: string[] | null;
  my_notes: string[] | null;
  glossary: GlossaryTerm[] | null;
  beats:
    | {
        key: string;
        number: number;
        fn: string;
        title: string;
        goal: string;
        written: boolean;
        status: UnitStatus;
        mine: string[] | null;
        stale: boolean;
        note: Partial<HandoffNote> | null;
        lines: number;
      }[]
    | null;
  conditions: LockCondition[] | null;
  can_lock: boolean;
  package: {
    topic: string;
    audience: string;
    target_label: string;
    total_seconds: number;
    lines: number;
    beats: number;
    chain: { fn: string; title: string; next: string }[] | null;
    facts: LockFact[] | null;
    hypotheses: number;
    unmatched: number;
    no_source: boolean;
  } | null;
  handoff: { beats: number; sections: Record<string, number> | null; glossary: number } | null;
  sections: HandoffSection[] | null;
  versions: { version: number; locked_at: string; note: string }[] | null;
  locked_version: number;
  next_version: number;
  draft: string[] | null;
  skipped_research: boolean;
}

function fromWireLock(w: lockStateWire): ScriptLockState {
  const p = w.package;
  return {
    scriptReady: w.script_ready,
    reviewed: w.reviewed ?? false,
    findings: (w.findings ?? []).map((f) => ({
      id: f.id,
      source: f.source,
      group: f.group,
      groupLabel: f.group_label,
      state: f.state,
      title: f.title,
      detail: f.detail,
      line: f.line ?? "",
      fix: f.fix ?? "",
      handoff: f.handoff ?? null,
      research: f.research ?? false,
      why: f.why ?? "",
    })),
    openCount: w.open_count,
    aiNotes: w.ai_notes ?? [],
    myNotes: w.my_notes ?? [],
    glossary: w.glossary ?? [],
    beats: (w.beats ?? []).map((b) => ({
      ...b,
      mine: b.mine ?? [],
      note: {
        must: b.note?.must ?? [],
        terms: b.note?.terms ?? [],
        exact: b.note?.exact ?? [],
        free: b.note?.free ?? [],
        unsure: b.note?.unsure ?? [],
      },
    })),
    conditions: w.conditions ?? [],
    canLock: w.can_lock,
    package: {
      topic: p?.topic ?? "",
      audience: p?.audience ?? "",
      targetLabel: p?.target_label ?? "",
      totalSeconds: p?.total_seconds ?? 0,
      lines: p?.lines ?? 0,
      beats: p?.beats ?? 0,
      chain: p?.chain ?? [],
      facts: p?.facts ?? [],
      hypotheses: p?.hypotheses ?? 0,
      unmatched: p?.unmatched ?? 0,
      noSource: p?.no_source ?? false,
    },
    handoff: { beats: w.handoff?.beats ?? 0, sections: w.handoff?.sections ?? {}, glossary: w.handoff?.glossary ?? 0 },
    sections: w.sections ?? [],
    versions: (w.versions ?? []).map((v) => ({ version: v.version, lockedAt: v.locked_at, note: v.note })),
    lockedVersion: w.locked_version,
    nextVersion: w.next_version,
    draft: w.draft ?? [],
    skippedResearch: w.skipped_research,
  };
}

async function lockCall(projectId: string, path: string, body?: unknown, operation?: AiCall): Promise<ScriptLockState> {
  const init = operationInit(operation);
  return fromWireLock(
    await apiFetch<lockStateWire>(`/v1/projects/${projectId}/script-lock${path}`, {
      method: "POST",
      headers: { ...JSON_HEADERS, ...init.headers },
      signal: init.signal,
      body: operationBody(body as object | undefined, operation),
    }),
  );
}

/** Reads the lock step: the review, the handoff notes, the glossary and the locked versions. */
export async function getScriptLock(projectId: string): Promise<ScriptLockState> {
  return fromWireLock(await apiFetch<lockStateWire>(`/v1/projects/${projectId}/script-lock`));
}

/** Has the AI read the whole script and report what to deal with (a model call: pass an operation to follow it). */
export function reviewScript(projectId: string, operation?: AiCall): Promise<ScriptLockState> {
  return lockCall(projectId, "/review", undefined, operation);
}

/** Replaces the finding's line with the fix it carries; the beat goes back to review. */
export function applyFinding(projectId: string, findingId: string): Promise<ScriptLockState> {
  return lockCall(projectId, `/findings/${encodeURIComponent(findingId)}/apply`);
}

/** Adds the line a finding proposes to its beat's handoff note. */
export function addFindingToHandoff(projectId: string, findingId: string): Promise<ScriptLockState> {
  return lockCall(projectId, `/findings/${encodeURIComponent(findingId)}/handoff`);
}

/** Accepts a finding as it stands, with the reason. */
export function acceptFinding(projectId: string, findingId: string, why: string): Promise<ScriptLockState> {
  return lockCall(projectId, `/findings/${encodeURIComponent(findingId)}/accept`, { why });
}

export function addReviewNote(projectId: string, text: string): Promise<ScriptLockState> {
  return lockCall(projectId, "/notes", { text });
}

export function addGlossaryTerm(projectId: string, term: { term: string; say: string; draw: string; avoid: string }): Promise<ScriptLockState> {
  return lockCall(projectId, "/glossary", term);
}

/** Has the AI write the handoff note of every beat that has none, or only of `beat` (a model call). */
export function generateHandoff(projectId: string, beat: string, operation?: AiCall): Promise<ScriptLockState> {
  return lockCall(projectId, "/handoff/generate", { beat }, operation);
}

/** Keeps a note as it is after the dialogue it was written from changed, and approves it. */
export function confirmHandoff(projectId: string, beat: string): Promise<ScriptLockState> {
  return lockCall(projectId, `/handoff/${encodeURIComponent(beat)}/confirm`);
}

/** Freezes the script and its handoff as the next version. */
export function lockScript(projectId: string, note: string): Promise<ScriptLockState> {
  return lockCall(projectId, "/lock", { note });
}

// --- Step 8 · Ngôn ngữ hình ảnh (visual-service, docs/contracts/visual-concept-v1.md) ---

/** Keys of the eight parts of the visual concept, in the order the AI writes them. */
export type VisualConceptUnitKey =
  | "creative_direction"
  | "color_system"
  | "visual_language"
  | "representation_rules"
  | "typography"
  | "motion_language"
  | "do_not_use"
  | "feasibility";

/** One part of the visual concept as the screen shows it. */
export interface VisualConceptUnit {
  key: VisualConceptUnitKey;
  number: number;
  title: string;
  status: "pending" | "approved" | "running";
  written: boolean;
  /** The part's JSON as the document holds it; null until written. */
  content: Record<string, unknown> | null;
  /** Top-level fields the Creator wrote; the AI keeps them. */
  creator_fields: string[];
  /** Names of the inputs the part is written from. */
  reads: string[];
  /** An input the part reads changed since it was written. */
  stale: boolean;
  stale_sources: string[];
  /** What fails the part's checks; a part with problems cannot be approved. */
  problems: string[];
  redo_count: number;
}

/** A description of the shared reference library, and whether this video picked it. */
export interface VisualReference extends ReferenceStyleInput {
  ref_id: string;
  picked: boolean;
}

/** One machine check of the whole concept, with the Creator's acceptance. */
export interface VisualConceptCheck {
  id: string;
  label: string;
  ok: boolean;
  detail: string;
  accepted: boolean;
  why: string;
}

/** One issue the AI found in the concept. */
export interface VisualConceptFinding {
  id: string;
  group: "accuracy" | "consistency" | "clarity" | "feasibility";
  group_label: string;
  unit_key: VisualConceptUnitKey;
  unit_number: number;
  unit_title: string;
  field: string;
  text: string;
  detail: string;
  fix: string;
  /** The fix can be written into its field as it is; otherwise the AI rewrites the part. */
  direct: boolean;
  state: "open" | "fixed" | "applied" | "accepted";
  why: string;
}

/** A locked version of the visual concept (`document` only when asked for one version). */
export interface VisualConceptVersion {
  version: number;
  script_version: number;
  note: string;
  locked_at: string;
  document?: Record<string, unknown>;
}

/** The whole screen of step 8. */
export interface VisualConceptState {
  input: {
    script_version: number;
    facts_count: number;
    research_skipped: boolean;
    beats: { key: string; number: number; fn: string; title: string; dur: number }[];
    terms_count: number;
    refs_count: number;
  };
  /** Each input as the AI reads it. */
  input_view: { key: string; label: string; text: string }[];
  refs: VisualReference[];
  units: VisualConceptUnit[];
  approved_count: number;
  checks: VisualConceptCheck[];
  /** Why rendering could not list its fonts ("" when it did); the typography part cannot be approved or locked meanwhile. */
  fonts_error: string;
  /** The fonts rendering draws text in. */
  fonts: string[];
  review: {
    reviewed: boolean;
    rounds: number;
    running: boolean;
    findings: VisualConceptFinding[];
    notes: string[];
    open_count: number;
  };
  criteria: { label: string; ok: boolean; detail: string }[];
  blockers: string[];
  can_lock: boolean;
  versions: VisualConceptVersion[];
  locked_version: number;
  next_version: number;
  /** What differs from the latest locked version. */
  draft: string[];
  /** The video's model; "" = the step default. */
  model: string;
  default_model: string;
  models: { id: string; label: string; local: boolean }[];
}

const visualConceptPath = (projectId: string) => `/v1/projects/${projectId}/visual-concept`;

/** The screen of step 8; rejects with code `script_not_locked` before the script is locked. */
export function getVisualConcept(projectId: string): Promise<VisualConceptState> {
  return apiFetch<VisualConceptState>(visualConceptPath(projectId));
}

function sendVisualConcept(projectId: string, method: string, sub: string, body?: object, call?: AiCall): Promise<VisualConceptState> {
  const init = operationInit(call);
  return apiFetch<VisualConceptState>(`${visualConceptPath(projectId)}${sub}`, {
    method,
    headers: { ...JSON_HEADERS, ...init.headers },
    signal: init.signal,
    body: operationBody(body ?? {}, call),
  });
}

/** Replaces the reference descriptions the video's step 8 reads. */
export function setVisualConceptRefs(projectId: string, refIds: string[]): Promise<VisualConceptState> {
  return sendVisualConcept(projectId, "PUT", "/refs", { ref_ids: refIds });
}

/** Saves the model step 8 runs on for this video; "" = the step default. */
export function setVisualConceptModel(projectId: string, model: string): Promise<VisualConceptState> {
  return sendVisualConcept(projectId, "PUT", "/model", { model });
}

/** The AI writes the empty parts one after another, or with `rewriteAll` every part. */
export function generateVisualConcept(projectId: string, note: string, rewriteAll: boolean, call?: OperationCall): Promise<VisualConceptState> {
  return sendVisualConcept(projectId, "POST", "/generate", { note, rewrite_all: rewriteAll }, call);
}

/** The AI writes or rewrites one part, with the Creator's note; can run through an AI outside the system. */
export function generateVisualConceptUnit(projectId: string, key: VisualConceptUnitKey, note: string, call?: AiCall, findingId?: string): Promise<VisualConceptState> {
  return sendVisualConcept(projectId, "POST", `/units/${key}/generate`, findingId ? { note, finding_id: findingId } : { note }, call);
}

/** Saves the Creator's fields of one part; they become the Creator's and the part goes back to review. */
export function editVisualConceptUnit(projectId: string, key: VisualConceptUnitKey, fields: Record<string, unknown>): Promise<VisualConceptState> {
  return sendVisualConcept(projectId, "PUT", `/units/${key}`, { fields });
}

/** Approves one part. */
export function approveVisualConceptUnit(projectId: string, key: VisualConceptUnitKey): Promise<VisualConceptState> {
  return sendVisualConcept(projectId, "POST", `/units/${key}/approve`);
}

/** Puts one approved part back to review. */
export function unapproveVisualConceptUnit(projectId: string, key: VisualConceptUnitKey): Promise<VisualConceptState> {
  return sendVisualConcept(projectId, "POST", `/units/${key}/unapprove`);
}

/** Approves every written part that passes its checks and whose inputs did not change. */
export function approveAllVisualConcept(projectId: string): Promise<VisualConceptState> {
  return sendVisualConcept(projectId, "POST", "/approve-all");
}

/** The AI reviews the whole concept; can run through an AI outside the system. */
export function reviewVisualConcept(projectId: string, note: string, call?: AiCall): Promise<VisualConceptState> {
  return sendVisualConcept(projectId, "POST", "/review", { note }, call);
}

/** Writes a finding's fix into its field. */
export function applyVisualConceptFinding(projectId: string, findingId: string): Promise<VisualConceptState> {
  return sendVisualConcept(projectId, "POST", `/findings/${findingId}/apply`);
}

/** Accepts a finding or a failing machine check with a reason. */
export function acceptVisualConceptFinding(projectId: string, findingId: string, why: string): Promise<VisualConceptState> {
  return sendVisualConcept(projectId, "POST", `/findings/${findingId}/accept`, { why });
}

/** Locks the next version of the visual concept. */
export function lockVisualConcept(projectId: string, note: string): Promise<VisualConceptState> {
  return sendVisualConcept(projectId, "POST", "/lock", { note });
}

/** One locked version with its document. */
export function getVisualConceptVersion(projectId: string, version: number): Promise<VisualConceptVersion> {
  return apiFetch<VisualConceptVersion>(`${visualConceptPath(projectId)}/versions/${version}`);
}

/** Where a reference style was read from; every field may be empty. */
export interface ReferenceSource {
  url: string;
  title: string;
  /** "video", "image", "site", "other" or "". */
  kind: string;
}

/** How a reference style is drawn; every field may be empty. */
export interface ReferenceDrawing {
  medium: string;
  shape: string;
  outline: string;
  fill: string;
  shading: string;
  light: string;
  depth: string;
  perspective: string;
  texture: string;
}

/** Colour as relations between background, subject and accents; every field may be empty. */
export interface ReferenceColorRules {
  background: string;
  subject: string;
  accents: string;
  note: string;
}

/** How a reference style organises the frame; every field may be empty. */
export interface ReferenceComposition {
  structure: string;
  optional_devices: string[];
  layering: string;
}

/** Depth layer a kit's preview look keeps sharp. */
export type KitFocus = "sky" | "far" | "mid" | "near" | "figures";

/** The neutral look a kit previews one illustration with; a video brings its own look per scene. */
export interface ReferenceKitLook {
  light: { x: number; y: number; color: string; intensity: number };
  ambient: string;
  atmosphere: { color: string; density: number };
  focus: KitFocus;
  grade: { warmth: number; contrast: number; saturation: number };
}

/**
 * The drawing numbers rendering paints a style with. Every number is 0..1
 * except dof (a blur radius in px, 0 or more); colours are #RRGGBB.
 */
export interface ReferenceKit {
  outline: number;
  radius: number;
  rimWidth: number;
  rimStrength: number;
  shadowStrength: number;
  aoStrength: number;
  specular: { glossy: number; metal: number; glass: number };
  texture: {
    fur: number;
    fabric: number;
    wood: number;
    stone: number;
    organic: number;
    leaf: number;
  };
  sss: number;
  glowBlur: number;
  bloom: number;
  haze: { far: number; mid: number };
  dof: { sky: number; far: number; mid: number; near: number };
  grain: number;
  vignette: number;
  ink: string;
  previewLook: ReferenceKitLook;
}

/** Hai cảnh mẫu dựng một khung bằng bộ thông số vẽ, khung ngang 16:9. */
export const KIT_TRIAL_SCENES = [
  { composition: "sample-fig-wide", label: "Trong lòng quả sung" },
  { composition: "sample-space-wide", label: "Vũ trụ" },
] as const;

/** Một khung mẫu đã dựng: tên file trong thư mục ảnh tĩnh dùng chung. */
export interface KitTrialStill {
  file: string;
  cache_hit: boolean;
}

/** Dựng thử một khung của cảnh mẫu bằng bộ thông số `kit` đang sửa (chưa lưu). */
export function renderKitStill(composition: string, kit: ReferenceKit): Promise<KitTrialStill> {
  return apiFetch<KitTrialStill>("/v1/stills", {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({ composition, kit }),
  });
}

/** Đường dẫn ảnh mẫu do gateway phát từ thư mục ảnh tĩnh dùng chung. */
export function kitTrialStillUrl(still: Pick<KitTrialStill, "file">): string {
  return `${GATEWAY_URL}/v1/stills/${still.file}`;
}

/** What the Creator writes when adding or editing a description; only style_name and intent are required. */
export interface ReferenceStyleInput {
  style_name: string;
  intent: string;
  tags: string[];
  source: ReferenceSource;
  /** Short, checkable rules the style always follows. */
  core_rules: string[];
  drawing: ReferenceDrawing;
  color_rules: ReferenceColorRules;
  composition: ReferenceComposition;
  /** What breaks the style. */
  avoid: string[];
  /** An image-generation prompt with {subject} and {setting} slots. */
  prompt_template: string;
  negative_prompt: string;
  /** The drawing numbers rendering paints the style with; null while the style has none. */
  kit?: ReferenceKit | null;
}

/** A structured description of a visual style in the shared reference library. */
export interface ReferenceStyle extends ReferenceStyleInput {
  /** R01, R02…; a deleted id is never reused. */
  id: string;
  created_at: string;
  updated_at: string;
}

/** Every description, in the order they were added. */
export async function listReferenceStyles(): Promise<ReferenceStyle[]> {
  const result = await apiFetch<{ styles: ReferenceStyle[] }>("/v1/reference-styles");
  return result.styles;
}

export function createReferenceStyle(input: ReferenceStyleInput): Promise<ReferenceStyle> {
  return apiFetch<ReferenceStyle>("/v1/reference-styles", {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify(input),
  });
}

export function updateReferenceStyle(id: string, input: ReferenceStyleInput): Promise<ReferenceStyle> {
  return apiFetch<ReferenceStyle>(`/v1/reference-styles/${encodeURIComponent(id)}`, {
    method: "PUT",
    headers: JSON_HEADERS,
    body: JSON.stringify(input),
  });
}

export async function deleteReferenceStyle(id: string): Promise<void> {
  await apiFetch<undefined>(`/v1/reference-styles/${encodeURIComponent(id)}`, { method: "DELETE" });
}

/** The ids of the videos that picked a description, so an edit or delete can name them. */
export async function getReferenceStyleUsage(id: string): Promise<string[]> {
  const result = await apiFetch<{ projects: { project_id: string }[] }>(
    `/v1/reference-styles/${encodeURIComponent(id)}/usage`,
  );
  return result.projects.map((p) => p.project_id);
}

/**
 * Has the server check a pasted description (JSON text) and return it cleaned,
 * without storing it. Rejects with the server's reason naming the wrong field.
 */
export async function importReferenceStyle(pastedJson: string): Promise<ReferenceStyleInput> {
  const result = await apiFetch<{ style: ReferenceStyleInput }>("/v1/reference-styles/import", {
    method: "POST",
    headers: JSON_HEADERS,
    body: pastedJson,
  });
  return result.style;
}

// --- Step 9 · Kế hoạch hình (visual-service, docs/contracts/visual-plan-v1.md) ---

export type PlanMethod =
  | "spatial_composition"
  | "split_perspective_comparison"
  | "diagram"
  | "analogy"
  | "process_sequence"
  | "scale_comparison"
  | "data_visual"
  | "character_action"
  | "text_emphasis"
  | "timeline"
  | "cross_section";

export type PlanRelationship = "direct_illustration" | "contrast" | "complement" | "metaphor";

export interface PlanEssentialInfo {
  item: string;
  priority: "must" | "nice";
}

export interface PlanRiskNote {
  fact_id: string;
  note: string;
}

export interface PlanOpenQuestion {
  id: string;
  question: string;
  answer: string;
}

/** One visual unit of step 9 as the screen shows it. */
export interface VisualPlanUnit {
  unit_id: string;
  script_refs: string[];
  narration_summary: string;
  communication_goal: string;
  essential_visual_info: PlanEssentialInfo[];
  on_screen_text: string[];
  visual_approach: { method: PlanMethod; description: string; concept_rule_refs: string[] };
  narration_relationship: PlanRelationship;
  risk_notes: PlanRiskNote[];
  open_questions: PlanOpenQuestion[];
  duration: { planned_s: number; extra_reason: string };
  status: "pending" | "approved";
  beat_key: string;
  number: number;
  lines: { id: string; text: string; facts: string[] }[];
  fact_refs: string[];
  /** The least the narration needs; computed, nobody edits it. */
  narration_min_s: number;
  effective_planned_s: number;
  problems: string[];
  creator_fields: string[];
}

export interface VisualPlanBeatTiming {
  narration_min_s: number;
  planned_s: number;
  beat_sheet_s: number;
  delta_s: number;
}

export interface VisualPlanBeat {
  key: string;
  number: number;
  fn: string;
  title: string;
  dur: number;
  lines_count: number;
  written: boolean;
  stale: boolean;
  stale_sources: string[];
  timing: VisualPlanBeatTiming | null;
  units: VisualPlanUnit[];
}

export interface VisualPlanCheck {
  id: string;
  label: string;
  ok: boolean;
  detail: string;
  accepted: boolean;
  why: string;
}

export interface VisualPlanFinding {
  id: string;
  group: "accuracy" | "consistency" | "clarity" | "feasibility";
  group_label: string;
  /** The unit id (`VP-002`). */
  unit_key: string;
  field: string;
  text: string;
  detail: string;
  fix: string;
  state: "open" | "fixed" | "applied" | "accepted";
  why: string;
}

export interface VisualPlanVersion {
  version: number;
  script_version: number;
  concept_version: number;
  note: string;
  locked_at: string;
  document?: Record<string, unknown>;
}

/** The whole screen of step 9. */
export interface VisualPlanState {
  input: {
    script_version: number;
    concept_version: number;
    facts_count: number;
    terms_count: number;
    rule_refs_count: number;
    seconds_per_word: number;
  };
  beats: VisualPlanBeat[];
  units_total: number;
  units_approved: number;
  coverage: { lines_total: number; lines_covered: number; uncovered: string[]; duplicated: string[] };
  timing: { beats: Record<string, VisualPlanBeatTiming>; planned_s: number; brief_s: number; over_brief: boolean };
  checks: VisualPlanCheck[];
  review: {
    reviewed: boolean;
    rounds: number;
    findings: VisualPlanFinding[];
    notes: string[];
    open_count: number;
  };
  blockers: string[];
  can_lock: boolean;
  versions: VisualPlanVersion[];
  locked_version: number;
  next_version: number;
  draft: string[];
  model: string;
  default_model: string;
  models: { id: string; label: string; local: boolean }[];
  /** What the last auto-fix changed; empty on every other answer. */
  auto_fixes: string[];
}

const visualPlanPath = (projectId: string) => `/v1/projects/${projectId}/visual-plan`;

/** The screen of step 9; rejects with code `concept_not_locked` or `script_not_locked` while step 8 or 7 is not locked. */
export function getVisualPlan(projectId: string): Promise<VisualPlanState> {
  return apiFetch<VisualPlanState>(visualPlanPath(projectId));
}

function sendVisualPlan(projectId: string, method: string, sub: string, body?: object, call?: AiCall): Promise<VisualPlanState> {
  const init = operationInit(call);
  return apiFetch<VisualPlanState>(`${visualPlanPath(projectId)}${sub}`, {
    method,
    headers: { ...JSON_HEADERS, ...init.headers },
    signal: init.signal,
    body: operationBody(body ?? {}, call),
  });
}

/** Sets the model of step 9 for this video; "" is the step default. */
export function setVisualPlanModel(projectId: string, model: string): Promise<VisualPlanState> {
  return sendVisualPlan(projectId, "PUT", "/model", { model });
}

/** The AI plans every beat that has no unit yet, one after another. */
export function generateVisualPlan(projectId: string, note: string, call?: OperationCall): Promise<VisualPlanState> {
  return sendVisualPlan(projectId, "POST", "/generate", { note }, call);
}

/** The AI plans (or replans) one beat. */
export function generateVisualPlanBeat(projectId: string, beatKey: string, note: string, call?: AiCall): Promise<VisualPlanState> {
  return sendVisualPlan(projectId, "POST", `/beats/${beatKey}/generate`, { note }, call);
}

/** The AI reviews the whole plan. */
export function reviewVisualPlan(projectId: string, note: string, call?: AiCall): Promise<VisualPlanState> {
  return sendVisualPlan(projectId, "POST", "/review", { note }, call);
}

/** Saves a hand edit of one unit; only the fields listed in the contract. */
export function editVisualPlanUnit(projectId: string, unitId: string, fields: Record<string, unknown>): Promise<VisualPlanState> {
  return sendVisualPlan(projectId, "PUT", `/units/${unitId}`, { fields });
}

export function answerVisualPlanQuestion(projectId: string, unitId: string, questionId: string, answer: string): Promise<VisualPlanState> {
  return sendVisualPlan(projectId, "PUT", `/units/${unitId}/questions/${questionId}`, { answer });
}

/** Cuts the unit before the line `atLine`. */
export function splitVisualPlanUnit(projectId: string, unitId: string, atLine: string): Promise<VisualPlanState> {
  return sendVisualPlan(projectId, "POST", `/units/${unitId}/split`, { at_line: atLine });
}

/** Merges the unit that follows (`withId`) into this one. */
export function mergeVisualPlanUnit(projectId: string, unitId: string, withId: string): Promise<VisualPlanState> {
  return sendVisualPlan(projectId, "POST", `/units/${unitId}/merge`, { with: withId });
}

export function approveVisualPlanUnit(projectId: string, unitId: string): Promise<VisualPlanState> {
  return sendVisualPlan(projectId, "POST", `/units/${unitId}/approve`);
}

export function unapproveVisualPlanUnit(projectId: string, unitId: string): Promise<VisualPlanState> {
  return sendVisualPlan(projectId, "POST", `/units/${unitId}/unapprove`);
}

/** Repairs the units refused for a time below the narration minimum or a risk note off their lines. */
export function autoFixVisualPlan(projectId: string): Promise<VisualPlanState> {
  return sendVisualPlan(projectId, "POST", "/auto-fix");
}

export function approveAllVisualPlan(projectId: string): Promise<VisualPlanState> {
  return sendVisualPlan(projectId, "POST", "/approve-all");
}

export function applyVisualPlanFinding(projectId: string, findingId: string): Promise<VisualPlanState> {
  return sendVisualPlan(projectId, "POST", `/findings/${findingId}/apply`);
}

export function acceptVisualPlanFinding(projectId: string, findingId: string, why: string): Promise<VisualPlanState> {
  return sendVisualPlan(projectId, "POST", `/findings/${findingId}/accept`, { why });
}

export function lockVisualPlan(projectId: string, note: string): Promise<VisualPlanState> {
  return sendVisualPlan(projectId, "POST", "/lock", { note });
}

/** One locked version with its document. */
export function getVisualPlanVersion(projectId: string, version: number): Promise<VisualPlanVersion> {
  return apiFetch<VisualPlanVersion>(`${visualPlanPath(projectId)}/versions/${version}`);
}

// --- Step 10 · Chuỗi hình (visual-service, docs/contracts/visual-sequence-v1.md) ---

/** How fast a unit moves; the only fixed list of step 10. */
export type SequenceTempo = "slow" | "medium" | "fast" | "calm";

export interface SequencePacing {
  name: string;
  tempo: SequenceTempo | "";
  description: string;
}

export interface SequenceTransition {
  type: string;
  description: string;
  /** The motif both units share that carries the passage; "" for none. */
  via_motif: string;
}

/** What step 10 adds to one unit of the locked visual plan. */
export interface SequenceItem {
  unit_id: string;
  purpose_in_flow: string;
  pacing: SequencePacing;
  /** null only on the unit that opens the video. */
  transition_from_previous: SequenceTransition | null;
  motif_refs: string[];
  status: "pending" | "approved";
}

/** One unit of the locked plan with its sequence item. */
export interface SequenceUnit {
  unit_id: string;
  order: number;
  script_refs: string[];
  planned_s: number;
  communication_goal: string;
  visual_approach: { method: PlanMethod; description: string; concept_rule_refs: string[] };
  narration_relationship: PlanRelationship;
  /** The unit right before this one in the video; "" on the first. */
  previous_unit: string;
  item: SequenceItem | null;
  problems: string[];
  creator_fields: string[];
}

export interface SequenceBeat {
  key: string;
  number: number;
  fn: string;
  title: string;
  /** The motion speed step 8 locked for the beat; "" when none. */
  pace: string;
  written: boolean;
  approved: boolean;
  stale: boolean;
  stale_sources: string[];
  units: SequenceUnit[];
}

export interface SequenceMotif {
  motif_id: string;
  name: string;
  description: string;
  anchor_ref: string;
  role: string;
  planned_units: string[];
  /** What step 8 locked on how to draw the anchor; "" when the anchor does not exist. */
  anchor_text: string;
  /** The units whose items carry the motif, gathered by the machine. */
  unit_refs: string[];
  problems: string[];
  creator_fields: string[];
}

export interface SequenceVersion {
  version: number;
  plan_version: number;
  concept_version: number;
  script_version: number;
  note: string;
  locked_at: string;
  document?: Record<string, unknown>;
}

/** The whole screen of step 10. */
export interface VisualSequenceState {
  input: { plan_version: number; concept_version: number; script_version: number; units_count: number; outdated: string[] };
  motifs: {
    status: "pending" | "approved";
    stale: boolean;
    stale_sources: string[];
    motifs: SequenceMotif[];
    /** The representation rules a motif can anchor to, with their text. */
    anchors: Record<string, string>;
  };
  beats: SequenceBeat[];
  items_approved: number;
  coverage: { units_total: number; units_sequenced: number; missing: string[]; extra: string[] };
  checks: VisualPlanCheck[];
  review: {
    reviewed: boolean;
    rounds: number;
    /** `unit_key` is a unit (`VP-002`) or a motif (`MOTIF-01`). */
    findings: VisualPlanFinding[];
    notes: string[];
    open_count: number;
  };
  blockers: string[];
  can_lock: boolean;
  versions: SequenceVersion[];
  locked_version: number;
  next_version: number;
  draft: string[];
  /** The units whose item waits for review, in plan order. */
  pending_units: string[];
  model: string;
  default_model: string;
  models: { id: string; label: string; local: boolean }[];
}

const visualSequencePath = (projectId: string) => `/v1/projects/${projectId}/visual-sequence`;

/**
 * The screen of step 10; rejects with code `plan_not_locked`, `concept_not_locked`
 * or `script_not_locked` while an earlier step is not locked.
 */
export function getVisualSequence(projectId: string): Promise<VisualSequenceState> {
  return apiFetch<VisualSequenceState>(visualSequencePath(projectId));
}

function sendVisualSequence(
  projectId: string,
  method: string,
  sub: string,
  body?: object,
  call?: AiCall,
): Promise<VisualSequenceState> {
  const init = operationInit(call);
  return apiFetch<VisualSequenceState>(`${visualSequencePath(projectId)}${sub}`, {
    method,
    headers: { ...JSON_HEADERS, ...init.headers },
    signal: init.signal,
    body: operationBody(body ?? {}, call),
  });
}

/** Sets the model of step 10 for this video; "" is the step default. */
export function setVisualSequenceModel(projectId: string, model: string): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "PUT", "/model", { model });
}

/** Has the AI set the video's motifs; the motifs go back to review. */
export function generateSequenceMotifs(projectId: string, note: string, call?: AiCall): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "POST", "/motifs/generate", { note }, call);
}

/** Has the AI write every unit with no item yet, one turn per unit in plan order. */
export function generateVisualSequence(projectId: string, note: string, call?: OperationCall): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "POST", "/generate", { note }, call);
}

/** Has the AI write or rewrite one unit's item in one turn; needs approved motifs (`motifs_not_approved`). */
export function generateSequenceUnit(projectId: string, unitId: string, note: string, call?: AiCall): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "POST", `/units/${unitId}/generate`, { note }, call);
}

/** Has the AI rewrite every unit of one beat, one turn per unit, on the system's AI. */
export function generateSequenceBeat(projectId: string, beatKey: string, note: string, call?: OperationCall): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "POST", `/beats/${beatKey}/generate`, { note }, call);
}

/** Has the AI review the whole sequence. */
export function reviewVisualSequence(projectId: string, note: string, call?: AiCall): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "POST", "/review", { note }, call);
}

/** Writes the Creator's fields into a unit's item; they become the Creator's. */
export function editSequenceItem(projectId: string, unitId: string, fields: Record<string, unknown>): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "PUT", `/units/${unitId}`, { fields });
}

export function approveSequenceItem(projectId: string, unitId: string): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "POST", `/units/${unitId}/approve`);
}

export function unapproveSequenceItem(projectId: string, unitId: string): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "POST", `/units/${unitId}/unapprove`);
}

/** Approves every item that passes its checks in a beat that is not stale. */
export function approveAllVisualSequence(projectId: string): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "POST", "/approve-all");
}

/** Confirms a stale beat still fits; its items go back to review. */
export function confirmSequenceBeat(projectId: string, beatKey: string): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "POST", `/beats/${beatKey}/confirm`);
}

/** Adds a motif the Creator wrote. */
export function addSequenceMotif(projectId: string, fields: Record<string, unknown>): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "POST", "/motifs", { fields });
}

export function editSequenceMotif(projectId: string, motifId: string, fields: Record<string, unknown>): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "PUT", `/motifs/${motifId}`, { fields });
}

/** Deletes a motif and takes it out of every item; its number is not used again. */
export function deleteSequenceMotif(projectId: string, motifId: string): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "DELETE", `/motifs/${motifId}`);
}

export function approveSequenceMotifs(projectId: string): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "POST", "/motifs/approve");
}

export function unapproveSequenceMotifs(projectId: string): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "POST", "/motifs/unapprove");
}

export function applyVisualSequenceFinding(projectId: string, findingId: string): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "POST", `/findings/${findingId}/apply`);
}

export function acceptVisualSequenceFinding(projectId: string, findingId: string, why: string): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "POST", `/findings/${findingId}/accept`, { why });
}

export function lockVisualSequence(projectId: string, note: string): Promise<VisualSequenceState> {
  return sendVisualSequence(projectId, "POST", "/lock", { note });
}

/** One locked version with its document. */
export function getVisualSequenceVersion(projectId: string, version: number): Promise<SequenceVersion> {
  return apiFetch<SequenceVersion>(`${visualSequencePath(projectId)}/versions/${version}`);
}

// --- Step 11 · Storyboard (visual-service, docs/contracts/storyboard-v1.md) ---

/** What an asset is: a character, a prop, an on-screen graphic, or a backdrop behind the frame. */
export type StoryboardAssetKind = "character" | "prop" | "graphic" | "backdrop";

/** How near the camera comes to an asset, from a part filling the frame to a speck in the distance. */
export type StoryboardClosestView = "extreme_close" | "close" | "medium" | "wide" | "extreme_wide";

/** The closed list of closest views, nearest first. */
export const STORYBOARD_CLOSEST_VIEWS: StoryboardClosestView[] = ["extreme_close", "close", "medium", "wide", "extreme_wide"];

/** The Vietnamese name of each closest view. */
export const CLOSEST_VIEW_LABELS: Record<StoryboardClosestView, string> = {
  extreme_close: "Cận đặc tả",
  close: "Cận cảnh",
  medium: "Trung cảnh",
  wide: "Toàn cảnh",
  extreme_wide: "Viễn cảnh",
};

/** The angles an asset is drawn from. */
export type StoryboardAssetView = "front" | "three_quarter" | "side" | "back" | "top";

/** The closed list of asset angles, in the order a turnaround sheet shows them. */
export const STORYBOARD_ASSET_VIEWS: StoryboardAssetView[] = ["front", "three_quarter", "side", "back", "top"];

/** The Vietnamese name of each asset angle. */
export const ASSET_VIEW_LABELS: Record<StoryboardAssetView, string> = {
  front: "Chính diện",
  three_quarter: "Ba phần tư",
  side: "Cạnh bên",
  back: "Phía sau",
  top: "Từ trên",
};

/** What an asset does to another one (or to nothing). */
export type StoryboardInteractionVerb =
  | "grip" | "pinch" | "press" | "turn" | "insert" | "lift"
  | "pull" | "push" | "open" | "close" | "point" | "carry";

/** The closed list of interaction verbs. */
export const STORYBOARD_INTERACTION_VERBS: StoryboardInteractionVerb[] = [
  "grip", "pinch", "press", "turn", "insert", "lift", "pull", "push", "open", "close", "point", "carry",
];

/** The Vietnamese name of each interaction verb. */
export const INTERACTION_VERB_LABELS: Record<StoryboardInteractionVerb, string> = {
  grip: "Nắm",
  pinch: "Cầm bằng hai ngón",
  press: "Ấn",
  turn: "Xoay",
  insert: "Cắm vào",
  lift: "Nâng",
  pull: "Kéo",
  push: "Đẩy",
  open: "Mở",
  close: "Đóng",
  point: "Chỉ vào",
  carry: "Mang",
};

/** One thing an asset does: `verb` with its `part`, aimed at the asset `target` ("" for none). */
export interface StoryboardInteraction {
  verb: StoryboardInteractionVerb;
  /** The asset id of another asset of the project, or "". */
  target: string;
  /** The English lowercase name of the part doing it, such as "thumb". */
  part: string;
}

/** One part of an asset that moves, with the Vietnamese description of its pivot. */
export interface StoryboardArticulation {
  part: string;
  pivot: string;
}

/** How much detail an asset is drawn with and how large it is placed. */
export type StoryboardAssetTier = "hero" | "support" | "background";

/** Where an asset stands: described, drawn, or approved for use in shots. */
export type StoryboardAssetStatus = "planned" | "drawn" | "approved";

/** One group of the asset type catalog, such as "prop" (Đạo cụ). */
export interface AssetGroup {
  group_id: string;
  label: string;
}

/** One type of asset in the catalog with the drawer kind it fixes and what an asset of it needs before drawing. */
export interface AssetType {
  type_id: string;
  group_id: string;
  kind: StoryboardAssetKind;
  label: string;
  /** An asset of this type declares its moving parts before it is drawn. */
  needs_articulation: boolean;
  /** An asset of this type is expected to have states. */
  needs_states: boolean;
  layer_hints: string;
}

/** The asset groups and types rendering offers, in display order. */
export interface AssetTypeCatalog {
  groups: AssetGroup[];
  types: AssetType[];
}

/** Reads the asset type catalog through the gateway. */
export async function listAssetTypes(): Promise<AssetTypeCatalog> {
  const catalog = await apiFetch<AssetTypeCatalog>("/v1/asset-types");
  if (!Array.isArray(catalog?.groups) || !Array.isArray(catalog?.types)) {
    throw new ApiError("The asset type answer is malformed");
  }
  return catalog;
}

/** One visible state of an asset: a snake_case id and a sentence saying how the asset looks in it. The first state is the default. */
export interface StoryboardAssetState {
  state_id: string;
  description: string;
  /**
   * The angles the state is drawn from, always explicit as the server answers. The first state
   * has every angle of the asset; another state with none sent is drawn from the first angle only.
   */
  views: StoryboardAssetView[];
}

/** Where a whole drawing is placed from: on a surface, floating, hanging or attached to an edge. */
export type StoryboardAnchor = "bottom_center" | "center" | "top_center" | "left_center" | "right_center";

/** The closed list of anchors. */
export const STORYBOARD_ANCHORS: StoryboardAnchor[] = ["bottom_center", "center", "top_center", "left_center", "right_center"];

/** The Vietnamese name of each anchor. */
export const ANCHOR_LABELS: Record<StoryboardAnchor, string> = {
  bottom_center: "Đáy giữa · đứng trên mặt",
  center: "Giữa · lơ lửng, đồ hoạ",
  top_center: "Đỉnh giữa · treo",
  left_center: "Cạnh trái · gắn mép",
  right_center: "Cạnh phải · gắn mép",
};

/** Where an asset looks in its first angle. */
export type StoryboardFacing = "left" | "right" | "viewer" | "none";

/** The closed list of facings. */
export const STORYBOARD_FACINGS: StoryboardFacing[] = ["left", "right", "viewer", "none"];

/** The Vietnamese name of each facing. */
export const FACING_LABELS: Record<StoryboardFacing, string> = {
  left: "Quay trái",
  right: "Quay phải",
  viewer: "Nhìn thẳng",
  none: "Không có hướng",
};

/** How high the horizon of a backdrop sits. */
export type BackdropHorizon = "high" | "middle" | "low" | "none";

/** The closed list of horizons. */
export const BACKDROP_HORIZONS: BackdropHorizon[] = ["high", "middle", "low", "none"];

/** The Vietnamese name of each horizon. */
export const HORIZON_LABELS: Record<BackdropHorizon, string> = {
  high: "Cao",
  middle: "Giữa",
  low: "Thấp",
  none: "Không có",
};

/** The cells of the 3x3 grid of the frame a backdrop keeps clear for other assets. */
export const BACKDROP_ZONES = [
  "upper_left", "upper_center", "upper_right",
  "center_left", "center", "center_right",
  "lower_left", "lower_center", "lower_right",
] as const;

/** One cell of the 3x3 grid. */
export type BackdropZone = (typeof BACKDROP_ZONES)[number];

/** The Vietnamese name of each grid cell. */
export const ZONE_LABELS: Record<BackdropZone, string> = {
  upper_left: "Trên-trái",
  upper_center: "Trên-giữa",
  upper_right: "Trên-phải",
  center_left: "Giữa-trái",
  center: "Giữa",
  center_right: "Giữa-phải",
  lower_left: "Dưới-trái",
  lower_center: "Dưới-giữa",
  lower_right: "Dưới-phải",
};

/** The depth layers the backdrop drawer separates, far to near. */
export const BACKDROP_LAYERS = ["sky", "far", "mid", "near"] as const;

/** The Vietnamese name of each backdrop layer. */
export const LAYER_LABELS: Record<string, string> = { sky: "Trời", far: "Xa", mid: "Giữa", near: "Gần" };

/** How tall an asset is next to another one: `ratio` times the height of the asset `ref` ("" and 0 for no comparison). */
export interface StoryboardAssetScale {
  /** The asset id of another asset of the project, or "". */
  ref: string;
  ratio: number;
}

/** A piece of fixed text drawn on an asset; the `slot` is also a part of the drawing. */
export interface StoryboardAssetContent {
  slot: string;
  text: string;
}

/** One depth layer of a backdrop and what it holds. */
export interface BackdropLayer {
  layer: string;
  description: string;
}

/** The layout of a backdrop: its layers far to near, the horizon and the cells kept clear. */
export interface BackdropLayout {
  layers: BackdropLayer[];
  horizon: BackdropHorizon;
  free_zones: BackdropZone[];
}

/** The names of the new description fields the server found missing on an asset (`spec_missing`). */
export const SPEC_MISSING_LABELS: Record<string, string> = {
  appearance: "hình dáng",
  anchor: "điểm đặt",
  facing: "hướng mặt",
  content: "nội dung trên hình",
  backdrop_layout: "bố cục phông",
};

/** An asset a shot uses and the state it is in; an empty `state` means the asset's first state, or that it has none. */
export interface ShotAssetRef {
  asset_id: string;
  state: string;
}

/** One asset of the video as rendering holds it, with its place in the Creator's list and the shots using it. */
export interface StoryboardAsset {
  asset_id: string;
  concept_id: string;
  name: string;
  kind: StoryboardAssetKind;
  /** The group of the asset's type; "" for an asset with no type. */
  group: string;
  /** The asset's type from the catalog; "" for an asset with no type. */
  type: string;
  /** The asset this one is attached to; "" when none. */
  parent_asset_id: string;
  /** The entries of the locked visual concept the asset follows. */
  visual_rule_refs: string[];
  /** The states the asset is drawn in; empty for an asset drawn in one form. */
  states: StoryboardAssetState[];
  tier: StoryboardAssetTier;
  /** The nearest the camera comes to the asset; sets how much detail it needs. */
  closest_view: StoryboardClosestView;
  /** What the asset does to others, each with the part doing it. */
  interactions: StoryboardInteraction[];
  /** The angles the asset is drawn from (never empty); the preview is a turnaround sheet when there are several. */
  views: StoryboardAssetView[];
  /** The parts that move, one `<Part>` each in the drawing. */
  articulation: StoryboardArticulation[];
  /** Computed by rendering from the tier and the closest view; never sent. */
  detail_level: DetailLevel;
  portrayal: string;
  /** What the asset looks like to draw it (shape, parts, material, marks); "" until written. */
  appearance: string;
  /** How tall the asset is next to another asset; `{ref: "", ratio: 0}` for none. */
  scale: StoryboardAssetScale;
  /** Where the whole drawing is placed from; "" until set. */
  anchor: StoryboardAnchor | "";
  /** Where the asset looks in its first angle; "" until set. */
  facing: StoryboardFacing | "";
  /** Fixed text drawn on the asset (groups infographic and interface only); [] otherwise. */
  content: StoryboardAssetContent[];
  /** The layout of a backdrop; null for an asset that is not a backdrop or has none yet. */
  backdrop_layout: BackdropLayout | null;
  /** The new description fields still missing, as the server names them (a warning, never a block). */
  spec_missing: string[];
  must_not_imply: string[];
  palette_tokens: string[];
  /** Free-text expressions of an asset written before states existed; shown only when the asset has no states. */
  expressions: string[];
  /** The library illustration the AI starts from; "" for none. */
  base_illustration_id: string;
  /** The plan units (VP ids) the asset appears in; the Creator can edit them. */
  units: string[];
  /** Whether the asset has its detail (a portrayal); it cannot be drawn before. */
  has_detail: boolean;
  version: number;
  /** Where the preview PNG is; "" until the asset is drawn. */
  preview_path: string;
  status: StoryboardAssetStatus;
  /** Whether approving also puts the drawing in the illustration library. */
  to_library: boolean;
  /** The library folder it goes to; "" is the system folder "Từ dự án". */
  library_folder_id: string;
  library_illustration_id: string;
  warnings: { message: string; line: number | null }[];
  /** Whether the Creator approved the list with this asset in it. */
  list_status: string;
  creator_fields: string[];
  /** The shots that use the asset. */
  used_by: string[];
}

/** The closed positions of a subject or main object in a frame. */
export const SHOT_POSITIONS = [
  "upper_left", "upper_center", "upper_right",
  "center_left", "center", "center_right",
  "lower_left", "lower_center", "lower_right",
  "split_left", "split_right", "full",
] as const;

/** The closed camera views of a shot. */
export const SHOT_CAMERA_VIEWS = ["wide", "medium", "close", "comparison"] as const;

/** How a label is drawn on its object: a sign attached to it, print on its body or a callout with a leader line. */
export const SHOT_LABEL_STYLES = ["sign", "print", "callout"] as const;

/** A short name drawn on an object of the frame; `target` is the shot's subject or main object. */
export interface ShotLabel {
  text: string;
  /** The asset id of the object the label names. */
  target: string;
  style: (typeof SHOT_LABEL_STYLES)[number];
}

/** What is where in a frame; the positions and the camera view come from the closed lists. */
export interface ShotComposition {
  /** An asset id or a free name. */
  subject: string;
  subject_position: string;
  /** Empty together with its position when the frame has no main object. */
  main_object: string;
  main_object_position: string;
  /** An angle of the subject asset's `views`; "" means its first view. Ignored when the subject is a free name. */
  subject_angle: StoryboardAssetView | "";
  /** An angle of the main object asset's `views`; "" means its first view. Ignored when there is no asset main object. */
  main_object_angle: StoryboardAssetView | "";
  camera_view: string;
}

/** The frame last drawn for a shot. */
export interface ShotFrame {
  drawn: boolean;
  /** The shot or an asset it uses changed since the frame was drawn. */
  stale: boolean;
  /** Relative to `/shared/{project}`; "" when none. */
  path: string;
  /** Why the last drawing failed; "" when it did not. */
  error: string;
}

/** One shot of a unit with its machine problems and its frame. */
export interface StoryboardShot {
  shot_id: string;
  script_refs: string[];
  shot_purpose: string;
  composition: ShotComposition;
  action_summary: string;
  on_screen_text: ShotLabel[];
  asset_refs: ShotAssetRef[];
  notes: string[];
  status: "pending" | "approved";
  unit_id: string;
  beat_id: string;
  creator_fields: string[];
  problems: { check: string; detail: string }[];
  /** Assets the shot names that are not approved or do not exist. */
  missing_assets: string[];
  frame: ShotFrame;
}

/** One unit of the locked sequence with its shots. */
export interface StoryboardUnit {
  unit_id: string;
  order: number;
  beat_id: string;
  script_refs: string[];
  lines: { id: string; text: string; facts: string[] }[];
  planned_s: number;
  communication_goal: string;
  visual_approach: { method: string; description: string; concept_rule_refs: string[] };
  planned_text: string[];
  purpose_in_flow: string;
  written: boolean;
  approved: boolean;
  stale: boolean;
  stale_sources: string[];
  shots: StoryboardShot[];
  creator_fields: string[];
}

/** One beat with its units. */
export interface StoryboardBeat {
  key: string;
  number: number;
  fn: string;
  title: string;
  written: boolean;
  approved: boolean;
  units: StoryboardUnit[];
}

/** The whole screen of step 11. */
export interface StoryboardState {
  input: {
    sequence_version: number;
    plan_version: number;
    concept_version: number;
    script_version: number;
    units_count: number;
    outdated: string[];
  };
  kit: { ref_id: string; missing: boolean; message: string };
  assets: {
    approved: boolean;
    items: StoryboardAsset[];
    approved_count: number;
    /** How many assets have their detail, and how many wait for it. */
    with_detail: number;
    without_detail: number;
  };
  beats: StoryboardBeat[];
  shots_approved: number;
  shots_total: number;
  checks: VisualPlanCheck[];
  review: {
    /** Every beat with shots has been reviewed. */
    reviewed: boolean;
    /** The beats that have shots, in viewing order. */
    beats: { key: string; shots: number; reviewed: boolean }[];
    rounds: number;
    /** `unit_key` is a shot (`SH-003`), a unit (`VP-002`) or an asset (`AST-HERO-001`). */
    findings: VisualPlanFinding[];
    notes: string[];
    open_count: number;
  };
  blockers: string[];
  can_lock: boolean;
  locked_version: number;
  locked_note: string;
  locked_at: string | null;
  next_version: number;
  /** What changed since the locked version; empty when nothing did or another reason blocks the lock. */
  draft: string[];
  pending_units: string[];
  empty_units: string[];
  model: string;
  default_model: string;
  models: { id: string; label: string; local: boolean }[];
}

/** One locked storyboard with its document. */
export interface StoryboardVersion {
  version: number;
  sequence_version: number;
  note: string;
  locked_at: string;
  document?: Record<string, unknown>;
}

const storyboardPath = (projectId: string) => `/v1/projects/${projectId}/storyboard`;

/** The URL of the frame last drawn for a shot (a PNG; 404 when none). */
export function storyboardFrameUrl(projectId: string, shotId: string): string {
  return `${GATEWAY_URL}${storyboardPath(projectId)}/frames/${shotId}`;
}

/** The URL of an asset's preview PNG; `version` busts the browser cache after a redraw. */
export function storyboardAssetPreviewUrl(projectId: string, assetId: string, version: number): string {
  return `${GATEWAY_URL}${storyboardPath(projectId)}/assets/${assetId}/preview?v=${version}`;
}

/**
 * The screen of step 11; rejects with code `sequence_not_locked`, `plan_not_locked`,
 * `concept_not_locked` or `script_not_locked` while an earlier step is not locked.
 */
export function getStoryboard(projectId: string): Promise<StoryboardState> {
  return apiFetch<StoryboardState>(storyboardPath(projectId));
}

function sendStoryboard(
  projectId: string,
  method: string,
  sub: string,
  body?: object,
  call?: AiCall,
): Promise<StoryboardState> {
  const init = operationInit(call);
  return apiFetch<StoryboardState>(`${storyboardPath(projectId)}${sub}`, {
    method,
    headers: { ...JSON_HEADERS, ...init.headers },
    signal: init.signal,
    body: operationBody(body ?? {}, call),
  });
}

/** Sets the model of step 11 for this video; "" is the step default. */
export function setStoryboardModel(projectId: string, model: string): Promise<StoryboardState> {
  return sendStoryboard(projectId, "PUT", "/model", { model });
}

/** Has the AI list the assets the video needs. */
export function generateStoryboardAssets(projectId: string, note: string, call?: AiCall): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", "/assets/generate", { note }, call);
}

/** Has the AI write the detail (portrayal, what it must not imply, colours, rules, states, moving parts) of one asset. */
export function generateStoryboardAssetDetail(
  projectId: string,
  assetId: string,
  note: string,
  call?: AiCall,
): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", `/assets/${assetId}/detail`, { note }, call);
}

/** Has the AI write the detail of every asset that has none, one asset per turn. */
export function generateStoryboardAssetDetails(
  projectId: string,
  note: string,
  call?: OperationCall,
): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", "/assets/detail", { note }, call);
}

/** Adds an asset by hand. */
export function addStoryboardAsset(projectId: string, fields: Record<string, unknown>): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", "/assets", { fields });
}

/** Edits the given fields of an asset. */
export function editStoryboardAsset(projectId: string, assetId: string, fields: Record<string, unknown>): Promise<StoryboardState> {
  return sendStoryboard(projectId, "PUT", `/assets/${assetId}`, { fields });
}

/** Deletes an asset no shot uses. */
export function deleteStoryboardAsset(projectId: string, assetId: string): Promise<StoryboardState> {
  return sendStoryboard(projectId, "DELETE", `/assets/${assetId}`);
}

/** The kinds of structured error the asset drawer reports for code the AI drew. */
export type AssetDrawErrorKind = "no_code" | "wrong_name" | "syntax" | "render" | "kit";

/** Why the code an AI drew was refused: what went wrong, where, and the lines around it. */
export interface AssetDrawError {
  kind: AssetDrawErrorKind;
  message: string;
  /** Line in the AI's code; null when the error has no line. */
  line: number | null;
  /** A few numbered lines around `line` with the error line marked `>`; null without a line. */
  snippet: string | null;
}

/** The code an AI drew, sent back to it with the error it got. */
export interface AssetDrawFix {
  /** The broken code; empty when the reply had none. */
  code: string;
  error: AssetDrawError;
  /** The failed turn was a redraw, so the asset's current code stays part of the context. */
  redraw: boolean;
}

/** Has the AI draw an asset from its description; always made in an external-AI mode, which the AI run replays. */
export function drawStoryboardAsset(projectId: string, assetId: string, call: ExternalAiCall): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", `/assets/${assetId}/draw`, undefined, call);
}

/** Has the AI draw an asset again from its code, with a note; always made in an external-AI mode. */
export function redrawStoryboardAsset(projectId: string, assetId: string, note: string, call: ExternalAiCall): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", `/assets/${assetId}/redraw`, { note }, call);
}

/** Sends the code the AI drew back to it with the error it got, as a new turn; always made in an external-AI mode. */
export function fixStoryboardAsset(projectId: string, assetId: string, fix: AssetDrawFix, call: ExternalAiCall): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", `/assets/${assetId}/fix`, fix, call);
}

/** Approves a drawn asset; `projectName` goes into the description of the library illustration. */
export function approveStoryboardAsset(projectId: string, assetId: string, projectName: string): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", `/assets/${assetId}/approve`, { project_name: projectName });
}

/** Approves every drawn asset in one call; `projectName` goes into the library descriptions. */
export function approveDrawnStoryboardAssets(projectId: string, projectName: string): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", "/assets/approve-drawn", { project_name: projectName });
}

/** Takes an asset back to "drawn". */
export function unapproveStoryboardAsset(projectId: string, assetId: string): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", `/assets/${assetId}/unapprove`);
}

/** Approves the list of assets as a whole. */
export function approveStoryboardAssetList(projectId: string): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", "/assets/approve");
}

/** Reopens the list of assets. */
export function unapproveStoryboardAssetList(projectId: string): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", "/assets/unapprove");
}

/** Has the AI write the shots of one unit. */
export function generateStoryboardUnit(projectId: string, unitId: string, note: string, call?: AiCall): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", `/units/${unitId}/generate`, { note }, call);
}

/** Has the AI fix the layout (composition and asset references) of one shot. */
export function fixStoryboardShot(
  projectId: string,
  unitId: string,
  shotId: string,
  note: string,
  call?: AiCall,
): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", `/units/${unitId}/shots/${shotId}/fix`, { note }, call);
}

/** Has the AI fix one open review finding on a shot, rewriting only the fields that finding is about. */
export function fixStoryboardFinding(
  projectId: string,
  findingId: string,
  note: string,
  call?: AiCall,
): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", `/findings/${findingId}/ai-fix`, { note }, call);
}

/** Adds a shot at the end of a unit. */
export function addStoryboardShot(projectId: string, unitId: string, fields: Record<string, unknown>): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", `/units/${unitId}/shots`, { fields });
}

/** Edits the given fields of a shot. */
export function editStoryboardShot(projectId: string, unitId: string, shotId: string, fields: Record<string, unknown>): Promise<StoryboardState> {
  return sendStoryboard(projectId, "PUT", `/units/${unitId}/shots/${shotId}`, { fields });
}

/** Deletes a shot; the last shot of a unit cannot be deleted. */
export function deleteStoryboardShot(projectId: string, unitId: string, shotId: string): Promise<StoryboardState> {
  return sendStoryboard(projectId, "DELETE", `/units/${unitId}/shots/${shotId}`);
}

/** Draws the frame of a shot again from the shot as it is. */
export function redrawStoryboardFrame(projectId: string, unitId: string, shotId: string, call?: OperationCall): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", `/units/${unitId}/shots/${shotId}/frame`, undefined, call);
}

/** Approves a shot; rejects with the reasons when a blocking check fails. */
export function approveStoryboardShot(projectId: string, unitId: string, shotId: string): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", `/units/${unitId}/shots/${shotId}/approve`);
}

/** Takes a shot back to pending. */
export function unapproveStoryboardShot(projectId: string, unitId: string, shotId: string): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", `/units/${unitId}/shots/${shotId}/unapprove`);
}

/** Approves every pending shot that passes the checks. */
export function approveAllStoryboard(projectId: string): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", "/approve-all");
}

/** Has the AI review the shots of one beat of the storyboard. */
export function reviewStoryboardBeat(projectId: string, beatKey: string, note: string, call?: AiCall): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", `/review/${beatKey}`, { note }, call);
}

/** Writes a finding's suggested fix into the field it points to. */
export function applyStoryboardFinding(projectId: string, findingId: string): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", `/findings/${findingId}/apply`);
}

/** Accepts a finding or a warning of a machine check with a reason. */
export function acceptStoryboardFinding(projectId: string, findingId: string, why: string): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", `/findings/${findingId}/accept`, { why });
}

/** Locks the storyboard as the next version. */
export function lockStoryboard(projectId: string, note: string): Promise<StoryboardState> {
  return sendStoryboard(projectId, "POST", "/lock", { note });
}

/** One locked version with its document. */
export function getStoryboardVersion(projectId: string, version: number): Promise<StoryboardVersion> {
  return apiFetch<StoryboardVersion>(`${storyboardPath(projectId)}/versions/${version}`);
}

/** The locked versions an asset manifest is built from. */
export interface ManifestSources {
  visual_concept: number;
  visual_plan: number;
  storyboard: number;
}

/** One source that was locked again after the manifest was built. */
export interface ManifestStaleSource {
  source: string;
  built_version: number;
  current_version: number;
}

/** What the code check of the rendering service found for one asset. */
export interface ManifestAssetCode {
  asset_id: string;
  status: string;
  parts: { found: number; required: number };
  states: { found: number; required: number };
  /** The angle × state cells the code has of those the manifest declares. */
  pairs?: { found: number; required: number };
  pairs_missing?: { view: string; state: string }[];
  layers_missing?: string[];
  errors: string[];
}

/** One state of an asset and the shots that use it. */
export interface ManifestAssetState {
  state_id: string;
  description: string;
  /** The angles the state is drawn from; empty in a manifest locked before angles were declared per state. */
  views?: string[];
  used_by_shots: string[];
}

/** A warning or blocking error of the manifest checks. */
export interface ManifestFinding {
  id: string;
  check: string;
  level: "blocking" | "warning";
  asset_id: string;
  text: string;
  label: string;
  accepted: boolean;
  why: string;
}

/** One asset of the manifest draft. */
export interface ManifestAsset {
  asset_id: string;
  concept_id: string;
  name: string;
  group: string;
  type: string;
  kind: string;
  tier: string;
  parent_asset_id: string;
  visual_rule_refs: string[];
  palette_tokens: string[];
  must_not_imply: string[];
  parts: { name: string; pivot: string }[];
  states: ManifestAssetState[];
  /** The angles of the asset, the first being the main one; absent in a draft read from an older server. */
  views?: string[];
  appearance?: string;
  scale?: StoryboardAssetScale;
  anchor?: string;
  facing?: string;
  content?: StoryboardAssetContent[];
  backdrop_layout?: BackdropLayout | null;
  used_by: { shot_id: string; unit_id: string; state: string }[];
  render: { format: string; code_version: number; status: string };
  /** null when the rendering service has not checked the asset's code. */
  code: ManifestAssetCode | null;
  findings: ManifestFinding[];
}

/** One locked asset manifest in the list of versions. */
export interface ManifestVersionRow {
  version: number;
  concept_version?: number;
  plan_version?: number;
  storyboard_version?: number;
  note?: string;
  locked_at: string;
}

/** The whole screen of step 12 (docs/contracts/asset-manifest-v1.md). */
export interface ManifestState {
  sources: ManifestSources;
  built: boolean;
  built_from: ManifestSources | null;
  stale: boolean;
  stale_sources: ManifestStaleSource[];
  assets: ManifestAsset[];
  findings: ManifestFinding[];
  blocking_count: number;
  warning_count: number;
  accepted_count: number;
  blockers: string[];
  can_lock: boolean;
  versions: ManifestVersionRow[];
  locked_version: number;
}

/** One locked asset manifest with its document. */
export interface ManifestVersion {
  version: number;
  concept_version: number;
  plan_version: number;
  storyboard_version: number;
  document: Record<string, unknown>;
  note: string;
  locked_at: string;
}

/** One AI proposal for a new asset or for a new state of an asset. */
export interface AssetProposal {
  proposal_id: string;
  kind: "asset" | "state";
  status: "pending" | "approved" | "dropped";
  status_label: string;
  type_label: string;
  reason: string;
  name?: string;
  concept_id?: string;
  type?: string;
  parent?: string;
  tier?: string;
  closest_view?: string;
  views?: string[];
  related_asset_id?: string;
  held_in?: string[];
  states?: { state_id: string; description: string }[];
  created_asset_id?: string;
  asset_id?: string;
  state_id?: string;
  description?: string;
  shots?: { shot_id: string; state?: string }[];
  units?: string[];
}

/** The proposals of step 12. */
export interface ProposalsView {
  proposals: AssetProposal[];
  pending_count: number;
  storyboard_reopened: boolean;
  reopened_from: number;
  detail_notes: Record<string, string>;
}

/** What approving a proposal changes in step 11. */
export interface ProposalImpact {
  proposal_id: string;
  assets: { asset_id: string; name: string; action: "draw" | "redraw"; why: string }[];
  shots_to_draft: { shot_id: string; unit_id: string; change: string }[];
  storyboard_reopened: boolean;
  storyboard_version: number;
  manifest_stale: boolean;
}

const manifestPath = (projectId: string) => `/v1/projects/${projectId}/asset-manifest`;

function postManifest<T>(projectId: string, sub: string, body: object = {}, call?: AiCall): Promise<T> {
  const init = operationInit(call);
  return apiFetch<T>(`${manifestPath(projectId)}${sub}`, {
    method: "POST",
    headers: { ...JSON_HEADERS, ...init.headers },
    signal: init.signal,
    body: operationBody(body, call),
  });
}

/** The screen of step 12; rejects with code `storyboard_not_locked` while step 11 has no locked version. */
export function getAssetManifest(projectId: string): Promise<ManifestState> {
  return apiFetch<ManifestState>(manifestPath(projectId));
}

/** Builds the draft again from the locked concept, plan and storyboard. */
export function rebuildAssetManifest(projectId: string): Promise<ManifestState> {
  return postManifest(projectId, "/rebuild");
}

/** Accepts a warning; a blocking error is refused with code `finding_blocking`. */
export function acceptManifestFinding(projectId: string, findingId: string): Promise<ManifestState> {
  return postManifest(projectId, `/findings/${encodeURIComponent(findingId)}/accept`);
}

/** Accepts every warning the draft has now; blocking errors stay open. */
export function acceptAllManifestWarnings(projectId: string): Promise<ManifestState> {
  return postManifest(projectId, "/findings/accept-all");
}

/** Locks the manifest as the next version. */
export function lockAssetManifest(projectId: string, note: string): Promise<ManifestState> {
  return postManifest(projectId, "/lock", { note });
}

/** One locked version with its document. */
export function getAssetManifestVersion(projectId: string, version: number): Promise<ManifestVersion> {
  return apiFetch<ManifestVersion>(`${manifestPath(projectId)}/versions/${version}`);
}

/** The AI proposals of the step. */
export function getAssetProposals(projectId: string): Promise<ProposalsView> {
  return apiFetch<ProposalsView>(`${manifestPath(projectId)}/proposals`);
}

/** Has the AI propose the assets and states the manifest lacks; an AI run replays this request. */
export function generateAssetProposals(projectId: string, note: string, call?: AiCall): Promise<ProposalsView> {
  return postManifest(projectId, "/proposals/generate", { note }, call);
}

/** What approving a proposal changes in step 11. */
export function getProposalImpact(projectId: string, proposalId: string): Promise<ProposalImpact> {
  return apiFetch<ProposalImpact>(`${manifestPath(projectId)}/proposals/${encodeURIComponent(proposalId)}/impact`);
}

/** Drops a pending proposal. */
export function dropAssetProposal(projectId: string, proposalId: string): Promise<ProposalsView> {
  return postManifest(projectId, `/proposals/${encodeURIComponent(proposalId)}/drop`);
}

/** Approves a pending proposal: it is written to step 11, which is reopened. */
export function approveAssetProposal(projectId: string, proposalId: string): Promise<ProposalsView> {
  return postManifest(projectId, `/proposals/${encodeURIComponent(proposalId)}/approve`);
}

/** Where an AI turn's reply comes from: the system's model, the AI Bridge extension, or a paste. */
export type AiChannel = "api" | "extension" | "manual";

/** Where an AI run stands (docs/contracts/ai-runs-v1.md). */
export type AiRunStatus = "waiting" | "running" | "ready" | "unreadable" | "failed" | "applied" | "cancelled";

/** The service that owns a step's AI routes: steps 1–7 are authoring-service's, steps 8–11 visual-service's. */
export type AiRunService = "authoring" | "visual";

/** One AI turn of a step run with a preview: the step's own request, replayed; the reply is shown before it is stored. */
export interface AiRun {
  id: string;
  project_id: string;
  /** Names the action ("Viết shot cho VP-001"); also the extension queue item's name. */
  label: string;
  channel: AiChannel;
  status: AiRunStatus;
  /** The step's own AI request the run replays; `path` is also the run's key: one AI action, one open run. */
  method: string;
  path: string;
  body: string;
  prompt: string;
  reply: string;
  /** What applying stores, once the reply was read; its shape is the step's. */
  preview: unknown;
  error: string;
  /** The structured reason a reply was refused (asset drawing); null or absent for any other error. */
  error_detail?: AssetDrawError | null;
  created_at: string;
  updated_at: string;
}

function aiRunsPath(service: AiRunService, projectId: string): string {
  return `/v1/projects/${projectId}/${service === "visual" ? "visual/" : ""}ai-runs`;
}

/**
 * The request a step's AI call would send, built by calling it in "describe" mode, which sends nothing.
 * `call` is the step's own client function with its external-AI argument.
 */
export async function describeAiRequest(call: (external: ExternalAi) => Promise<unknown>): Promise<ExternalRequest> {
  try {
    await call({ mode: "describe" });
  } catch (err) {
    if (err instanceof ExternalRequestDescribed) return err.request;
    throw err;
  }
  throw new Error("Lời gọi AI này không dựng được yêu cầu để chạy.");
}

/** Starts a run of the step's request: builds its prompt now; on "api" the system's model is asked in the background. */
export function startAiRun(
  service: AiRunService,
  projectId: string,
  run: { label: string; request: ExternalRequest; channel: AiChannel },
): Promise<AiRun> {
  return apiFetch<AiRun>(aiRunsPath(service, projectId), {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({
      label: run.label,
      method: run.request.method,
      path: run.request.path,
      body: run.request.body ?? "",
      channel: run.channel,
    }),
  });
}

/** The newest run of every AI action (request path) of the video. */
export async function listAiRuns(service: AiRunService, projectId: string): Promise<AiRun[]> {
  return (await apiFetch<{ runs: AiRun[] }>(aiRunsPath(service, projectId))).runs ?? [];
}

/** Hands a reply to a run; the answer says whether it could be read (`ready`) or not (`unreadable`). */
export function replyAiRun(service: AiRunService, projectId: string, runId: string, raw: string): Promise<AiRun> {
  return apiFetch<AiRun>(`${aiRunsPath(service, projectId)}/${runId}/reply`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({ raw }),
  });
}

/** Stores a ready run's reply through the step's own request; `state` is what that request answered. */
export function applyAiRun(service: AiRunService, projectId: string, runId: string): Promise<{ run: AiRun; state: unknown }> {
  return apiFetch<{ run: AiRun; state: unknown }>(`${aiRunsPath(service, projectId)}/${runId}/apply`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: "{}",
  });
}

/** Drops a run that was not applied. */
/**
 * Drops a run. On visual-service a run still running is stopped too; `stopped` says whether its work
 * let go within the server's wait (absent on services that do not report it).
 */
export function cancelAiRun(service: AiRunService, projectId: string, runId: string): Promise<AiRun & { stopped?: boolean }> {
  return apiFetch<AiRun & { stopped?: boolean }>(`${aiRunsPath(service, projectId)}/${runId}/cancel`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: "{}",
  });
}

/** Stops the visual-service AI command holding one part; `stopped` says whether it let go within the server's wait. */
export function cancelRunningWork(projectId: string, work: Pick<RunningWork, "scope" | "key">): Promise<{ stopped: boolean }> {
  return apiFetch<{ stopped: boolean }>(
    `/v1/projects/${projectId}/visual/running/${encodeURIComponent(work.scope)}/${encodeURIComponent(work.key)}/cancel`,
    { method: "POST", headers: JSON_HEADERS, body: "{}" },
  );
}

/** The request the AI Bridge extension posts a fixed-prompt item's answer to, as `{raw}`. */
export function aiRunReplyRequest(service: AiRunService, projectId: string, runId: string): ExternalRequest {
  return { gateway: GATEWAY_URL, method: "POST", path: `${aiRunsPath(service, projectId)}/${runId}/reply` };
}

/** The default AI channel for all steps and each step's own choice. */
export interface AiChannelSetting {
  defaultChannel: AiChannel;
  /** Steps with their own channel; a step not listed follows `defaultChannel`. */
  stepChannels: Record<string, AiChannel>;
  /** The channel each step runs on now. */
  effective: Record<string, AiChannel>;
}

export async function getAiChannelSetting(): Promise<AiChannelSetting> {
  const wire = await apiFetch<{
    default: AiChannel;
    step_channels: Record<string, AiChannel>;
    effective: Record<string, AiChannel>;
  }>("/v1/settings/ai-channel");
  return { defaultChannel: wire.default, stepChannels: wire.step_channels ?? {}, effective: wire.effective ?? {} };
}

/** Sets the channel every step without its own runs on. */
export async function setAiChannelDefault(channel: AiChannel): Promise<void> {
  await apiFetch<undefined>("/v1/settings/ai-channel", {
    method: "PUT",
    headers: JSON_HEADERS,
    body: JSON.stringify({ channel }),
  });
}

/** Sets a step's own channel; "" makes it follow the default again. */
export async function setAiChannelStep(step: string, channel: AiChannel | ""): Promise<void> {
  await apiFetch<undefined>(`/v1/settings/ai-channel/steps/${encodeURIComponent(step)}`, {
    method: "PUT",
    headers: JSON_HEADERS,
    body: JSON.stringify({ channel }),
  });
}

// --- Step 13 "Thiết kế chuyển động" (docs/contracts/motion-spec-v1.md) -------------------

/** The kinds of action a shot's timeline holds. */
export const MOTION_ACTION_TYPES = ["translate", "scale", "rotate", "fade_in", "fade_out", "deform", "state_change"] as const;
export type MotionActionType = (typeof MOTION_ACTION_TYPES)[number];

/** How an action speeds up and slows down. */
export const MOTION_EASINGS = ["linear", "ease-in", "ease-out", "ease-in-out"] as const;
export type MotionEasing = (typeof MOTION_EASINGS)[number];

/** How a shot hands over to the next one. */
export const MOTION_TRANSITIONS = ["cut", "fade", "dissolve"] as const;
export type MotionTransitionType = (typeof MOTION_TRANSITIONS)[number];

/** A start or end state: flat snake_case keys to a string, number or bool. */
export type MotionStateMap = Record<string, string | number | boolean>;

/** One action on a shot's timeline; the server gives `action_id` to a new action. */
export interface MotionAction {
  action_id?: string;
  target_asset_id: string;
  type: MotionActionType;
  description: string;
  start_time_seconds: number;
  end_time_seconds: number;
  easing: MotionEasing;
  /** A part of the asset (`parts[].name`); "" moves the whole asset. */
  part: string;
  /** The target `state_id` of a `state_change`; "" for every other type. */
  to_state: string;
  /**
   * What the shot builder draws with, keys by type and part as step 16's parameter table; `{}`
   * while the action has none (an older project, or an AI reply the server could not use).
   */
  params: Record<string, unknown>;
}

/** An asset the frame does not place, put in the shot at a frame position. */
export interface MotionExtraPlacement {
  asset_id: string;
  position: string;
  /** An angle of the asset; "" for its main one. */
  angle: string;
  /** A `state_id` of the asset; "" for its first. */
  state: string;
}

/** A narration line (`b1.2`) that starts at `sync_point_seconds` from the start of the shot. */
export interface MotionSyncMark {
  script_ref: string;
  sync_point_seconds: number;
  purpose: string;
}

/** How the shot hands over to the next; null on the last shot of the video. */
export interface MotionTransition {
  type: MotionTransitionType;
  target_shot_id: string;
  /** 0 for a cut, > 0 for a fade or a dissolve. */
  duration_seconds: number;
  /** The next shot's unit when it is another unit; "" inside one unit. */
  sequence_ref: string;
}

/** One shot of motion-spec.json. */
export interface MotionShot {
  shot_id: string;
  beat_id: string;
  unit_id: string;
  frame_path: string;
  script_refs: string[];
  is_static: boolean;
  duration_seconds: number;
  start_state: MotionStateMap;
  actions: MotionAction[];
  end_state: MotionStateMap;
  narration_sync: MotionSyncMark[];
  transition_out: MotionTransition | null;
  technical_risks: string[];
  /** The assets the actions move that the frame does not place; `[]` when none. */
  extra_placements: MotionExtraPlacement[];
}

/** One finding of the deterministic checks of step 13. */
export interface MotionCheck {
  code: string;
  level: "error" | "warning";
  shot_id: string;
  beat_id: string;
  unit_id: string;
  text: string;
}

/** A shot on the screen: the document's fields, the fields the Creator edited, and its findings. */
export interface MotionShotView extends MotionShot {
  creator_fields: string[] | null;
  checks: MotionCheck[] | null;
  /** The assets the storyboard puts in this shot, the ones its actions may move; empty on a locked version. */
  shot_asset_ids: string[] | null;
}

/** One beat of the screen. */
export interface MotionBeatView {
  beat_id: string;
  state: "empty" | "applied" | "stale" | "running";
  shots: MotionShotView[];
}

/** One unit's durations: the shots' sum against the visual plan. */
export interface MotionUnitTiming {
  unit_id: string;
  beat_id: string;
  shot_ids: string[];
  narration_min_s: number;
  planned_s: number;
  duration_seconds: number;
}

/** The durations of the whole video and of each unit, computed by the server. */
export interface MotionTiming {
  total_duration_seconds: number;
  total_planned_seconds: number;
  units: MotionUnitTiming[];
}

/** One input of step 13 and the version the draft uses. */
export interface MotionInputView {
  input: string;
  file: string;
  step: number;
  version: number;
  latest_version: number;
  state: "locked" | "missing" | "stale";
}

/** The whole screen of step 13. */
export interface MotionState {
  inputs: MotionInputView[];
  can_run: boolean;
  run_blocker: string;
  status: "empty" | "draft" | "locked";
  version: number;
  revision: number;
  beats: MotionBeatView[];
  timing: MotionTiming | null;
  checks: MotionCheck[];
  error_count: number;
  warning_count: number;
  blockers: string[];
  can_lock: boolean;
  locked_version: number;
  locked_at: string | null;
  versions: { version: number; note: string; locked_at: string | null }[];
  model: string;
  default_model: string;
  models: { id: string; label: string; local: boolean }[];
}

/** What "Dùng bản mới" of the inputs changes in the draft. */
export interface MotionInputsImpact {
  changes: { input: string; from: number; to: number }[];
  beats: string[];
  shots_added: string[];
  shots_removed: string[];
  units_retimed: {
    unit_id: string;
    from_planned_s: number;
    to_planned_s: number;
    from_narration_min_s: number;
    to_narration_min_s: number;
  }[];
}

/** One error of the shot builder that keeps a still from being drawn. */
export interface MotionRenderError {
  /** `params_missing`, `kit_missing`, or a code of rendering's timeline check. */
  code: string;
  action_id: string;
  text: string;
}

/** The last frame of one previewed shot as a base64 PNG, or what kept it from being drawn; never both. */
export interface MotionShotStill {
  shot_id: string;
  still_png_base64?: string;
  render_errors?: MotionRenderError[];
}

/** What applying a beat's AI run would store. */
export interface MotionBeatPreview {
  beat_id: string;
  shots: MotionShot[];
  checks: MotionCheck[] | null;
  /** Why the AI's parameters of an action were dropped, by action id. */
  param_issues?: Record<string, string> | null;
  /** The last frame of each shot of `shots`, in order; empty when the run stores at once. */
  stills?: MotionShotStill[] | null;
  /** The fields of each shot the Creator edited, which the run kept. */
  creator_kept: Record<string, string[]> | null;
  /** The fields the Creator edited that a shot fix replaces; absent on a beat run. */
  creator_replaced?: Record<string, string[] | null>;
  revision: number;
}

/** The fields of a shot the Creator can edit. */
export type MotionShotFields = Pick<
  MotionShot,
  | "duration_seconds"
  | "is_static"
  | "start_state"
  | "actions"
  | "end_state"
  | "narration_sync"
  | "transition_out"
  | "technical_risks"
  | "extra_placements"
>;

const motionPath = (projectId: string) => `/v1/projects/${projectId}/motion-spec`;

function sendMotion(projectId: string, method: string, sub: string, body: object = {}, call?: AiCall): Promise<MotionState> {
  const init = operationInit(call);
  return apiFetch<MotionState>(`${motionPath(projectId)}${sub}`, {
    method,
    headers: { ...JSON_HEADERS, ...init.headers },
    signal: init.signal,
    body: operationBody(body, call),
  });
}

/** The screen of step 13. */
export function getMotionSpec(projectId: string): Promise<MotionState> {
  return apiFetch<MotionState>(motionPath(projectId));
}

/** What moving the draft to the newest locked inputs would change. */
export function getMotionInputsImpact(projectId: string): Promise<MotionInputsImpact> {
  return apiFetch<MotionInputsImpact>(`${motionPath(projectId)}/inputs/impact`);
}

/** Moves the draft to the newest locked inputs; with no version yet it creates draft v1. */
export function refreshMotionInputs(projectId: string): Promise<MotionState> {
  return sendMotion(projectId, "POST", "/inputs/refresh");
}

/** Sets the model of step 13 for this video; "" is the step default. */
export function setMotionModel(projectId: string, model: string): Promise<MotionState> {
  return sendMotion(projectId, "PUT", "/model", { model });
}

/** The path of a beat's AI request, which is also the key of its AI run. */
export function motionBeatGeneratePath(projectId: string, beatId: string): string {
  return `${motionPath(projectId)}/beats/${encodeURIComponent(beatId)}/generate`;
}

/** Has the AI write the motion of one beat; an AI run replays this request and previews it. */
export function generateMotionBeat(projectId: string, beatId: string, note: string, call?: AiCall): Promise<MotionState> {
  return sendMotion(projectId, "POST", `/beats/${encodeURIComponent(beatId)}/generate`, { note }, call);
}

/** The path of the AI request that fixes one shot, which is also the key of its AI run. */
export function motionShotFixPath(projectId: string, shotId: string): string {
  return `${motionPath(projectId)}/shots/${encodeURIComponent(shotId)}/fix`;
}

/** Has the AI rewrite one shot so its failed checks pass; an AI run replays this request and previews it. */
export function fixMotionShot(projectId: string, shotId: string, note: string, call?: AiCall): Promise<MotionState> {
  return sendMotion(projectId, "POST", `/shots/${encodeURIComponent(shotId)}/fix`, { note }, call);
}

/** Keeps a beat written from older inputs as it is: the beat takes the current inputs' hash. */
export function confirmMotionBeat(projectId: string, beatId: string): Promise<MotionState> {
  return sendMotion(projectId, "POST", `/beats/${encodeURIComponent(beatId)}/confirm`);
}

/** Saves the Creator's version of a shot; every field sent becomes the Creator's. */
export function saveMotionShot(projectId: string, shotId: string, fields: MotionShotFields): Promise<MotionState> {
  return sendMotion(projectId, "PUT", `/shots/${encodeURIComponent(shotId)}`, { fields });
}

/** Locks the draft as the next version. */
export function lockMotionSpec(projectId: string, note: string): Promise<MotionState> {
  return sendMotion(projectId, "POST", "/lock", { note });
}

/** Opens a new draft copied from the latest locked version. */
export function unlockMotionSpec(projectId: string): Promise<MotionState> {
  return sendMotion(projectId, "POST", "/unlock");
}

/** motion-spec.json: the latest locked version, or the current draft with `draft`. */
export function getMotionSpecDocument(projectId: string, draft: boolean): Promise<Record<string, unknown>> {
  return apiFetch<Record<string, unknown>>(
    `/v1/projects/${projectId}/documents/motion-spec.json${draft ? "?draft=true" : ""}`,
  );
}

// --- Step 14 "Animatic & duyệt tiền kỳ" (docs/contracts/animatic-review-v1.md) -------------

/** How much an animatic issue weighs; an open `major` blocks approving. */
export const ANIMATIC_SEVERITIES = ["major", "minor"] as const;
/** One of ANIMATIC_SEVERITIES. */
export type AnimaticSeverity = (typeof ANIMATIC_SEVERITIES)[number];

/** What kind of problem an animatic issue is. */
export const ANIMATIC_CATEGORIES = [
  "clarity",
  "pacing",
  "transition",
  "duration",
  "audio_sync",
  "missing_visual",
] as const;
/** One of ANIMATIC_CATEGORIES. */
export type AnimaticCategory = (typeof ANIMATIC_CATEGORIES)[number];

/** The earlier steps an issue can name as the place to fix it. */
export const ANIMATIC_FIX_STEPS = [7, 11, 12, 13] as const;
/** One of ANIMATIC_FIX_STEPS. */
export type AnimaticFixStep = (typeof ANIMATIC_FIX_STEPS)[number];

/** The pre-production decision of the review. */
export type AnimaticDecision = "approve" | "revise";

/** When a shot is on screen in the animatic, in seconds from its start. */
export interface AnimaticShotSpan {
  shot_id: string;
  start_seconds: number;
  end_seconds: number;
}

/**
 * The build an animatic-review uses. Paths are relative to the project's shared folder
 * (`animatic/animatic-v3.mp4`); `animaticFileUrl` turns them into a playable URL.
 */
export interface AnimaticInfo {
  animatic_path: string;
  voiceover_temp_path: string;
  /** Measured from the built file. */
  duration_seconds: number;
  /** The motion-spec's planned total. */
  target_duration_seconds: number;
  built_at: string;
  build_no: number;
  voice_id: string;
  shots: AnimaticShotSpan[] | null;
  /** Written by the AI review or the Creator. */
  summary: string;
}

/** An issue as the Creator or the AI writes it; the machine gives the id and the source. */
export interface AnimaticIssueInput {
  severity: AnimaticSeverity;
  category: AnimaticCategory;
  shot_ids: string[];
  description: string;
  recommended_action: string;
  /** The step to fix it in; null when none is named. */
  fix_step: AnimaticFixStep | null;
}

/** One problem a viewer of the animatic meets, as stored in animatic-review.json. */
export interface AnimaticIssue extends AnimaticIssueInput {
  /** `ANI-nnn`, given by the machine and never given again. */
  issue_id: string;
  status: "open" | "resolved";
  source: "ai" | "creator";
}

/** Who locked the review, when, and the lock note. */
export interface AnimaticApproval {
  approved_by: string;
  approved_at: string;
  note: string;
}

/** The versions of the inputs an animatic-review pins. */
export interface AnimaticSourceVersions {
  motion_spec: number;
  storyboard: number;
  script: number;
  visual_concept: number;
}

/** The animatic-review.json document (schema "1.0"). */
export interface AnimaticReview {
  schema_version: string;
  project_id: string;
  document_id: string;
  status: "in_review" | "locked";
  version: number;
  locked_at: string | null;
  source_versions: AnimaticSourceVersions;
  /** null until a build is ready. */
  animatic: AnimaticInfo | null;
  issues: AnimaticIssue[] | null;
  decision: AnimaticDecision | null;
  approval: AnimaticApproval | null;
}

/** One finding of the step 14 checks; `issue_id` and `shot_id` are "" when it is not about one. */
export interface AnimaticCheck {
  code: string;
  level: "error" | "warning";
  issue_id: string;
  shot_id: string;
  text: string;
}

/** The inputs of step 14. */
export type AnimaticInputName =
  "motion_spec" | "storyboard" | "script" | "visual_concept" | "voiceover_temp";

/**
 * One input box of the step 14 screen. The `voiceover_temp` box is `ready`, `reading` or
 * `missing` and adds how many lines have a voice file and the voice they are read with.
 */
export interface AnimaticInputView {
  input: AnimaticInputName;
  file: string;
  step: number;
  version: number;
  latest_version: number;
  state: "locked" | "missing" | "stale" | "ready" | "reading";
  lines_ready?: number;
  lines_total?: number;
  voice_id?: string;
}

/** The status of an animatic build. */
export type AnimaticBuildStatus = "pending" | "running" | "ready" | "failed";

/** The newest build; one with no result after ten minutes shows as `failed`. */
export interface AnimaticBuildView {
  build_no: number;
  status: AnimaticBuildStatus;
  error: string;
  requested_at: string;
  finished_at: string | null;
}

/** One locked version; `decision` is set only on the newest. */
export interface AnimaticVersionView {
  version: number;
  note: string;
  locked_at: string | null;
  decision: AnimaticDecision | null;
}

/** The whole screen of step 14; every write answers with it. */
export interface AnimaticState {
  inputs: AnimaticInputView[];
  can_build: boolean;
  /** Why a build cannot start now; "" when it can. */
  build_blocker: string;
  build: AnimaticBuildView | null;
  status: "empty" | "draft" | "locked";
  version: number;
  revision: number;
  document: AnimaticReview | null;
  checks: AnimaticCheck[];
  error_count: number;
  warning_count: number;
  blockers: string[];
  can_lock: boolean;
  /** The newest locked version approves pre-production. */
  can_continue: boolean;
  review_running: boolean;
  locked_version: number;
  locked_at: string | null;
  versions: AnimaticVersionView[];
  model: string;
  default_model: string;
  models: { id: string; label: string; local: boolean }[];
}

/** One locked version with its document and the inputs it pinned. */
export interface AnimaticVersionDetail {
  version: number;
  status: string;
  note: string;
  locked_at: string | null;
  input_refs: AnimaticSourceVersions;
  document: AnimaticReview;
}

/** A proposed issue of an AI review and the shots it names that the motion-spec does not have. */
export interface AnimaticIssuePreview extends AnimaticIssueInput {
  unknown_shots: string[];
}

/** What applying an AI review would store: its summary and the issues it adds. */
export interface AnimaticReviewPreview {
  summary: string;
  issues: AnimaticIssuePreview[];
  /** The draft revision the review was made on. */
  revision: number;
  /** The build the review watched. */
  build_no: number;
}

/** An issue as the Creator edits it: its fields and whether it is still open. */
export type AnimaticIssueUpdate = AnimaticIssueInput & { status: AnimaticIssue["status"] };

const animaticPath = (projectId: string) => `/v1/projects/${projectId}/animatic-review`;

function sendAnimatic(
  projectId: string,
  method: string,
  sub: string,
  body: object = {},
  call?: AiCall,
): Promise<AnimaticState> {
  const init = operationInit(call);
  return apiFetch<AnimaticState>(`${animaticPath(projectId)}${sub}`, {
    method,
    headers: { ...JSON_HEADERS, ...init.headers },
    signal: init.signal,
    body: operationBody(body, call),
  });
}

/** The screen of step 14. */
export function getAnimaticReview(projectId: string): Promise<AnimaticState> {
  return apiFetch<AnimaticState>(animaticPath(projectId));
}

/** Pins the draft to the newest locked inputs; with no version yet it creates draft v1. */
export function refreshAnimaticInputs(projectId: string): Promise<AnimaticState> {
  return sendAnimatic(projectId, "POST", "/inputs/refresh");
}

/** Has the lines without a temporary voice read; `force` reads every line again. */
export function readAnimaticVoice(projectId: string, force: boolean): Promise<AnimaticState> {
  return sendAnimatic(projectId, "POST", "/voice", { force });
}

/** Starts a build of the animatic from the pinned motion-spec and the temporary voice. */
export function buildAnimatic(projectId: string): Promise<AnimaticState> {
  return sendAnimatic(projectId, "POST", "/build");
}

/** Replaces the summary of the draft's animatic. */
export function saveAnimaticSummary(projectId: string, summary: string): Promise<AnimaticState> {
  return sendAnimatic(projectId, "PUT", "/summary", { summary });
}

/** Adds a Creator issue; the server gives it the next `ANI-nnn` and opens it. */
export function addAnimaticIssue(
  projectId: string,
  issue: AnimaticIssueInput,
): Promise<AnimaticState> {
  return sendAnimatic(projectId, "POST", "/issues", issue);
}

/** Saves an issue's fields and status; its id and source stay. */
export function updateAnimaticIssue(
  projectId: string,
  issueId: string,
  issue: AnimaticIssueUpdate,
): Promise<AnimaticState> {
  return sendAnimatic(projectId, "PUT", `/issues/${encodeURIComponent(issueId)}`, issue);
}

/** Removes an issue from the draft. */
export function deleteAnimaticIssue(projectId: string, issueId: string): Promise<AnimaticState> {
  return apiFetch<AnimaticState>(
    `${animaticPath(projectId)}/issues/${encodeURIComponent(issueId)}`,
    { method: "DELETE" },
  );
}

/** The path of the AI review request, which is also the key of its AI run. */
export function animaticReviewRunPath(projectId: string): string {
  return `${animaticPath(projectId)}/review`;
}

/**
 * Has the AI review the built animatic with the Creator's note. An AI run replays this request
 * (described with `describeAiRequest` and `{ external }`) and previews an `AnimaticReviewPreview`.
 */
export function reviewAnimatic(
  projectId: string,
  note: string,
  call?: AiCall,
): Promise<AnimaticState> {
  return sendAnimatic(projectId, "POST", "/review", { note }, call);
}

/** Sets the pre-production decision; null clears it. */
export function setAnimaticDecision(
  projectId: string,
  decision: AnimaticDecision | null,
): Promise<AnimaticState> {
  return sendAnimatic(projectId, "PUT", "/decision", { decision });
}

/** Locks the draft as the next version. */
export function lockAnimaticReview(projectId: string, note: string): Promise<AnimaticState> {
  return sendAnimatic(projectId, "POST", "/lock", { note });
}

/** Opens a new draft copied from the latest locked version, with no decision. */
export function unlockAnimaticReview(projectId: string): Promise<AnimaticState> {
  return sendAnimatic(projectId, "POST", "/unlock");
}

/** One locked version of animatic-review.json with the inputs it pinned. */
export function getAnimaticReviewVersion(
  projectId: string,
  version: number,
): Promise<AnimaticVersionDetail> {
  return apiFetch<AnimaticVersionDetail>(`${animaticPath(projectId)}/versions/${version}`);
}

/** Sets the model of step 14 for this video; "" is the step default. */
export function setAnimaticModel(projectId: string, model: string): Promise<AnimaticState> {
  return sendAnimatic(projectId, "PUT", "/model", { model });
}

/** Which animatic-review.json: the latest locked (default), one locked `version`, or the draft. */
export interface AnimaticDocumentChoice {
  version?: number;
  draft?: boolean;
}

function animaticDocumentPath(projectId: string, choice: AnimaticDocumentChoice): string {
  const query = new URLSearchParams();
  if (choice.version !== undefined) query.set("version", String(choice.version));
  if (choice.draft) query.set("draft", "true");
  const qs = query.toString();
  return `/v1/projects/${projectId}/documents/animatic-review.json${qs ? `?${qs}` : ""}`;
}

/** The download URL of animatic-review.json, which the gateway serves as an attachment. */
export function animaticReviewDocumentUrl(
  projectId: string,
  choice: AnimaticDocumentChoice = {},
): string {
  return `${GATEWAY_URL}${animaticDocumentPath(projectId, choice)}`;
}

/** animatic-review.json as data; a missing version is a 404 ApiError. */
export function getAnimaticReviewDocument(
  projectId: string,
  choice: AnimaticDocumentChoice = {},
): Promise<AnimaticReview> {
  return apiFetch<AnimaticReview>(animaticDocumentPath(projectId, choice));
}

/** The folder, relative to the project's shared folder, that builds write their files to. */
const ANIMATIC_FOLDER = "animatic/";

/**
 * The URL the browser plays an animatic file from. `path` is the document's path relative to
 * the project folder (`animatic/animatic-v3.mp4`); the gateway serves the file name from the
 * project's animatic folder.
 */
export function animaticFileUrl(projectId: string, path: string): string {
  const file = path.startsWith(ANIMATIC_FOLDER) ? path.slice(ANIMATIC_FOLDER.length) : path;
  return `${GATEWAY_URL}/v1/projects/${projectId}/animatic/${encodeURIComponent(file)}`;
}

// --- Step 15 "Sản xuất hình" (docs/contracts/asset-production-v1.md) -----------------------

/** The inputs of step 15, in screen order. */
export type AssetProductionInputName =
  "asset_manifest" | "motion_spec" | "visual_concept" | "storyboard" | "animatic_review";

/** One input box: the file, its step, the pinned and the newest locked version, and its state. */
export interface AssetProductionInputView {
  input: AssetProductionInputName;
  file: string;
  step: number;
  version: number;
  latest_version: number;
  state: "locked" | "missing" | "stale";
}

/** The status of one asset of step 15. */
export type AssetProductionStatus = "not_started" | "needs_fix" | "completed";

/** The value of one of the three check boxes of an asset card. */
export type AssetCheckValue = "passed" | "failed" | "pending";

/** One finding of the checks; `asset_id` is "" when it concerns the whole step. */
export interface AssetProductionCheck {
  code: string;
  level: "error" | "warning";
  asset_id: string;
  text: string;
}

/** What the Creator marked done: the code version, when and the note. */
export interface AssetProductionCompletion {
  version: number;
  completed_at: string;
  note: string;
}

/** One asset card of the step 15 screen. */
export interface AssetProductionAsset {
  asset_id: string;
  name: string;
  type: string;
  file_path: string;
  preview_path: string;
  format: string;
  /** The code version at rendering that the checks read. */
  version: number;
  /** Part names from the manifest. */
  layers: string[];
  /** State ids from the manifest. */
  states: string[];
  used_in: string[];
  status: AssetProductionStatus;
  checks: {
    visual_concept: AssetCheckValue;
    layer_structure: AssetCheckValue;
    animation_ready: AssetCheckValue;
  };
  completion: AssetProductionCompletion | null;
  checks_items: AssetProductionCheck[];
  /** The gateway path of the asset's current preview PNG. */
  preview_url: string;
  /** The step "Sửa ở bước …" leads to: 11 redraws, 12 locks the manifest again. */
  fix_step: 11 | 12;
}

/** One locked version in the history. */
export interface AssetProductionVersionView {
  version: number;
  note: string;
  locked_at: string | null;
}

/** The whole screen of step 15; every write answers with it. */
export interface AssetProductionState {
  inputs: AssetProductionInputView[];
  can_run: boolean;
  /** Why the step cannot run on the latest inputs; "" when it can. */
  run_blocker: string;
  status: "empty" | "draft" | "locked";
  version: number;
  revision: number;
  assets: AssetProductionAsset[];
  completed_count: number;
  total: number;
  checks: AssetProductionCheck[];
  error_count: number;
  warning_count: number;
  blockers: string[];
  can_lock: boolean;
  locked_version: number;
  locked_at: string | null;
  versions: AssetProductionVersionView[];
}

/** An asset's current code and its version, read from rendering. */
export interface AssetProductionCode {
  asset_id: string;
  version: number;
  code: string;
}

const assetProductionPath = (projectId: string) => `/v1/projects/${projectId}/asset-production`;

function sendAssetProduction(
  projectId: string,
  sub: string,
  body: object = {},
): Promise<AssetProductionState> {
  return apiFetch<AssetProductionState>(`${assetProductionPath(projectId)}${sub}`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify(body),
  });
}

/** The screen of step 15; the server reads every asset's code again. */
export function getAssetProduction(projectId: string): Promise<AssetProductionState> {
  return apiFetch<AssetProductionState>(assetProductionPath(projectId));
}

/** Pins the draft to the newest locked inputs; with no version yet it creates draft v1. */
export function refreshAssetProductionInputs(projectId: string): Promise<AssetProductionState> {
  return sendAssetProduction(projectId, "/inputs/refresh");
}

/** Marks an asset done at code version `version` (the one the Creator saw). */
export function completeProductionAsset(
  projectId: string,
  assetId: string,
  version: number,
  note: string,
): Promise<AssetProductionState> {
  return sendAssetProduction(projectId, `/assets/${encodeURIComponent(assetId)}/complete`, {
    version,
    note,
  });
}

/** Takes an asset's "done" mark back. */
export function uncompleteProductionAsset(
  projectId: string,
  assetId: string,
): Promise<AssetProductionState> {
  return sendAssetProduction(projectId, `/assets/${encodeURIComponent(assetId)}/uncomplete`);
}

/** An asset's current code at rendering. */
export function getProductionAssetCode(
  projectId: string,
  assetId: string,
): Promise<AssetProductionCode> {
  return apiFetch<AssetProductionCode>(
    `${assetProductionPath(projectId)}/assets/${encodeURIComponent(assetId)}/code`,
  );
}

/** The URL of an asset's current preview PNG; `version` keeps the browser from showing an older drawing. */
export function productionAssetPreviewUrl(previewUrl: string, version: number): string {
  return `${GATEWAY_URL}${previewUrl}?v=${version}`;
}

/** Locks the draft: rendering copies each asset's code and preview into the version's files. */
export function lockAssetProduction(
  projectId: string,
  note: string,
): Promise<AssetProductionState> {
  return sendAssetProduction(projectId, "/lock", { note });
}

/** Opens the locked version as draft version + 1, keeping the completions. */
export function unlockAssetProduction(projectId: string): Promise<AssetProductionState> {
  return sendAssetProduction(projectId, "/unlock");
}

/** Which asset-production.json: the latest locked (default), one locked `version`, or the draft. */
export interface AssetProductionDocumentChoice {
  version?: number;
  draft?: boolean;
}

/** The download URL of asset-production.json, which the gateway serves as an attachment. */
export function assetProductionDocumentUrl(
  projectId: string,
  choice: AssetProductionDocumentChoice = {},
): string {
  const query = new URLSearchParams();
  if (choice.version !== undefined) query.set("version", String(choice.version));
  if (choice.draft) query.set("draft", "true");
  const qs = query.toString();
  return `${GATEWAY_URL}/v1/projects/${projectId}/documents/asset-production.json${qs ? `?${qs}` : ""}`;
}

// --- Step 16 "Sản xuất animation" (docs/contracts/animation-production-v1.md) ----------------

/** One input of step 16. */
export type AnimationInputName = "asset_production" | "motion_spec" | "storyboard" | "kit" | "render_settings";

/**
 * One input box. The kit and the render settings have no document version: they show `value` and
 * `latest_value`. `step` is 0 for an input that no step of the flow makes (the project settings).
 */
export interface AnimationInputView {
  input: AnimationInputName;
  file: string;
  step: number;
  version: number;
  latest_version: number;
  value: string;
  latest_value: string;
  state: "locked" | "missing" | "stale";
}

/** The size, frame rate and encoding every shot is rendered at. */
export interface AnimationRenderSettings {
  quality: string;
  width: number;
  height: number;
  fps: number;
  container: string;
  codec: string;
}

/** Where a shot of step 16 stands. */
export type AnimationShotStatus = "not_started" | "timeline_ready" | "rendering" | "ready_for_review" | "needs_fix";

/** One finding of the checks; `shot_id` and `action_id` are "" for a finding about more than one. */
export interface AnimationCheck {
  code: string;
  level: "error" | "warning";
  shot_id: string;
  action_id: string;
  text: string;
}

/** An asset the timeline puts in the shot beside those the storyboard frame places. */
export interface AnimationExtraPlacement {
  asset_id: string;
  position: string;
  angle: string;
  state: string;
}

/** The parameters written for one action of the motion spec. */
export interface AnimationTrackParams {
  action_id: string;
  params: Record<string, unknown> | null;
}

/** One action of a shot with the parameters written for it (null until written). */
export interface AnimationTrack extends AnimationTrackParams {
  target_asset_id: string;
  part: string;
  type: string;
  start_time_seconds: number;
  end_time_seconds: number;
  easing: string;
  to_state: string;
}

/** One shot of the screen of step 16. */
/** The latest render of a shot of step 16. */
export interface AnimationBuildView {
  build_no: number;
  /** pending = waiting in rendering's queue; running = rendering is building it; cancelled = the Creator dropped it. */
  status: "pending" | "running" | "ready" | "failed" | "cancelled";
  requested_at: string;
  /** When rendering began building it; null while it waits. */
  started_at: string | null;
  finished_at: string | null;
  /** Shot renders (of any video) waiting or running ahead of a pending one; 0 otherwise. */
  queue_ahead: number;
}

export interface AnimationShot {
  shot_id: string;
  asset_ids: string[];
  render_path: string;
  status: AnimationShotStatus;
  review_note: string;
  /** The version of the render; 0 before the first one. */
  version: number;
  is_static: boolean;
  duration_seconds: number;
  rendered_duration_seconds: number;
  used_assets: { asset_id: string; version: number }[];
  timeline: { extra_placements: AnimationExtraPlacement[]; tracks: AnimationTrack[] };
  error: string;
  creator_fields: string[];
  checks: AnimationCheck[] | null;
  build: AnimationBuildView | null;
  video_url: string;
  preview_url: string;
  /** The step that fixes the shot's errors, null when they are fixed here. */
  fix_step: number | null;
  /** Where each action's params came from, keyed by action id; only actions that have params are listed. */
  param_sources: Record<string, AnimationParamSource>;
  /** Where the extra placements came from; "" when the shot has none. */
  extra_placements_source: AnimationParamSource | "";
}

/**
 * Who wrote a set of step 16 parameters: "motion_spec" is step 13's value as pinned, "creator" is
 * the Creator's edit on this screen, "ai" is what the step 16 AI wrote.
 */
export type AnimationParamSource = "motion_spec" | "creator" | "ai";

/** The screen of step 16. */
export interface AnimationProductionState {
  inputs: AnimationInputView[];
  can_run: boolean;
  run_blocker: string;
  render_settings: AnimationRenderSettings | null;
  status: "empty" | "draft" | "locked";
  version: number;
  revision: number;
  shots: AnimationShot[];
  rendered_count: number;
  total: number;
  checks: AnimationCheck[];
  error_count: number;
  warning_count: number;
  blockers: string[];
  can_lock: boolean;
  locked_version: number;
  locked_at: string | null;
  versions: { version: number; note: string; locked_at: string | null }[];
  model: string;
  default_model: string;
  models: { id: string; label: string; local: boolean }[];
}

/** A shot a batch render left out, and why. */
export interface AnimationRenderSkip {
  shot_id: string;
  code: string;
}

/**
 * What applying a shot's AI run would store. Either `still_png_base64` (the shot's last frame) or
 * `render_errors` (what the shot builder cannot build) is present.
 */
export interface AnimationShotPreview {
  shot_id: string;
  timeline: { extra_placements: AnimationExtraPlacement[]; tracks: AnimationTrackParams[] };
  checks: AnimationCheck[] | null;
  creator_kept: string[] | null;
  /** Fields kept from step 13 (`ACT-x.params`, `extra_placements`) instead of the new AI reply. */
  motion_kept?: string[] | null;
  still_png_base64?: string;
  render_errors?: { code: string; action_id: string; text: string }[];
  revision: number;
}

/** What the Creator changes on a shot; every field sent replaces the stored one. */
export interface AnimationTimelineFields {
  tracks?: AnimationTrackParams[];
  extra_placements?: AnimationExtraPlacement[];
  review_note?: string;
}

const animationPath = (projectId: string) => `/v1/projects/${projectId}/animation-production`;

const animationShotPath = (projectId: string, shotId: string) =>
  `${animationPath(projectId)}/shots/${encodeURIComponent(shotId)}`;

function sendAnimation<T = AnimationProductionState>(
  path: string,
  method: string,
  body: object = {},
  call?: AiCall,
): Promise<T> {
  const init = operationInit(call);
  return apiFetch<T>(path, {
    method,
    headers: { ...JSON_HEADERS, ...init.headers },
    signal: init.signal,
    body: operationBody(body, call),
  });
}

/** The screen of step 16. */
export function getAnimationProduction(projectId: string): Promise<AnimationProductionState> {
  return apiFetch<AnimationProductionState>(animationPath(projectId));
}

/** Pins the draft to the newest locked inputs; with no version yet it creates draft v1. */
export function refreshAnimationInputs(projectId: string): Promise<AnimationProductionState> {
  return sendAnimation(`${animationPath(projectId)}/inputs/refresh`, "POST");
}

/** Sets the model of step 16 for this video; "" is the step default. */
export function setAnimationModel(projectId: string, model: string): Promise<AnimationProductionState> {
  return sendAnimation(`${animationPath(projectId)}/model`, "PUT", { model });
}

/** The path of a shot's AI request, which is also the key of its AI run. */
export function animationShotGeneratePath(projectId: string, shotId: string): string {
  return `${animationShotPath(projectId, shotId)}/generate`;
}

/** Has the AI fill one shot's timeline; an AI run replays this request and previews it. */
export function generateAnimationShot(
  projectId: string,
  shotId: string,
  note: string,
  call?: AiCall,
): Promise<AnimationProductionState> {
  return sendAnimation(animationShotGeneratePath(projectId, shotId), "POST", { note }, call);
}

/** Saves the Creator's version of a shot's timeline or review note. */
export function saveAnimationTimeline(
  projectId: string,
  shotId: string,
  fields: AnimationTimelineFields,
): Promise<AnimationProductionState> {
  return sendAnimation(`${animationShotPath(projectId, shotId)}/timeline`, "PUT", { fields });
}

/** Keeps a timeline written from older inputs as it is. */
export function confirmAnimationShot(projectId: string, shotId: string): Promise<AnimationProductionState> {
  return sendAnimation(`${animationShotPath(projectId, shotId)}/confirm`, "POST");
}

/** Sends one shot to render. */
export function renderAnimationShot(projectId: string, shotId: string): Promise<AnimationProductionState> {
  return sendAnimation(`${animationShotPath(projectId, shotId)}/render`, "POST");
}

/** Drops a shot render that waits or is being built; rendering may still finish it, its outcome is ignored. */
export function cancelAnimationRender(projectId: string, buildNo: number): Promise<AnimationProductionState> {
  return sendAnimation(`${animationPath(projectId)}/builds/${buildNo}/cancel`, "POST");
}

/** Sends several shots to render; the answer lists those it left out. */
export function renderAnimationShots(
  projectId: string,
  shots: string[],
): Promise<AnimationProductionState & { skipped: AnimationRenderSkip[] }> {
  return sendAnimation(`${animationPath(projectId)}/render`, "POST", { shots });
}

/** Locks the draft as a fixed version. */
export function lockAnimationProduction(projectId: string, note: string): Promise<AnimationProductionState> {
  return sendAnimation(`${animationPath(projectId)}/lock`, "POST", { note });
}

/** Opens the locked version as draft version + 1. */
export function unlockAnimationProduction(projectId: string): Promise<AnimationProductionState> {
  return sendAnimation(`${animationPath(projectId)}/unlock`, "POST");
}

/** The download URL of a file of step 16: the draft's, or the latest locked one's. */
export function animationDocumentUrl(
  projectId: string,
  file: "animation-production.json" | "shot-status.csv",
  draft: boolean,
): string {
  return `${GATEWAY_URL}/v1/projects/${projectId}/documents/${file}${draft ? "?draft=true" : ""}`;
}

/** The URL of a shot's video or last frame, from the path the server gives. */
export function animationFileSrc(path: string): string {
  return `${GATEWAY_URL}${path}`;
}

// --- Step 17 "Review shot & sửa" (docs/contracts/shot-review-v1.md) ----------------

export type ShotDecision = "pending" | "approve" | "revise" | "blocked";
export type ShotIssueSeverity = "critical" | "major" | "minor";
export type ShotIssueStatus = "open" | "fixing" | "closed";

/** One input box of step 17. */
export interface ShotReviewInputView {
  input: "animation_production" | "motion_spec" | "storyboard" | "visual_concept";
  file: string;
  step: number;
  version: number;
  latest_version: number;
  state: "locked" | "missing" | "stale";
}

/** What was measured on a shot's mp4. */
export interface ShotMeasure {
  render_version: number;
  measured_at: string;
  duration_seconds: number;
  fps: number;
  width: number;
  height: number;
  has_video: boolean;
  has_audio: boolean;
  black_segments: { start: number; end: number }[] | null;
  freeze_segments: { start: number; end: number }[] | null;
}

export interface ShotReviewIssueEvent {
  at: string;
  event: string;
  by: string;
  render_version: number;
  note: string;
}

export interface ShotReviewIssue {
  issue_id: string;
  shot_id: string;
  severity: ShotIssueSeverity;
  issue: string;
  action: string;
  status: ShotIssueStatus;
  source: "creator" | "machine" | "ai";
  /** The measuring rule of a machine issue; "" otherwise. */
  rule: string;
  fix_note: string;
  render_version: number;
  created_at: string;
  closed_at: string | null;
  history: ShotReviewIssueEvent[] | null;
}

/** One shot card of step 17. */
export interface ShotReviewShot {
  shot_id: string;
  render_path: string;
  render_version: number;
  decision: ShotDecision;
  reviewed_render_version: number | null;
  note: string;
  decided_at: string | null;
  measure: ShotMeasure | null;
  measure_error: string;
  duration_seconds: number;
  is_static: boolean;
  video_url: string;
  preview_url: string;
  newer_render_version: number | null;
  open_issue_ids: string[] | null;
  can_approve: boolean;
}

export interface ShotReviewApprovalSummary {
  approved_shots: string[] | null;
  decision_counts: Record<ShotDecision, number>;
  open_issue_counts: Record<ShotIssueSeverity, number>;
  approved_by: string | null;
  approved_at: string | null;
  note: string;
}

export interface ShotReviewCheck {
  code: string;
  level: "error" | "pending" | "warning";
  shot_id: string;
  issue_id: string;
  text: string;
}

/** The screen of step 17. */
export interface ShotReviewState {
  inputs: ShotReviewInputView[];
  can_run: boolean;
  run_blocker: string;
  status: "empty" | "draft" | "locked";
  version: number;
  revision: number;
  document: { issues: ShotReviewIssue[] | null; approval_summary: ShotReviewApprovalSummary | null } | null;
  shots: ShotReviewShot[];
  checks: ShotReviewCheck[];
  error_count: number;
  pending_count: number;
  warning_count: number;
  blockers: string[];
  can_lock: boolean;
  can_continue: boolean;
  review_running: string[];
  locked_version: number;
  locked_at: string | null;
  versions: { version: number; note: string; locked_at: string | null; approved_count: number }[];
  model: string;
  default_model: string;
  models: { id: string; label: string; local: boolean }[];
  channel: AiChannel | "";
}

/** What the Creator writes of an issue. */
export interface ShotIssueFields {
  shot_id: string;
  severity: ShotIssueSeverity;
  issue: string;
  action: string;
}

/** What applying a shot's AI review would add. */
export interface ShotReviewPreview {
  shot_id: string;
  render_version: number;
  issues: ShotIssueFields[] | null;
  revision: number;
}

/** Where the Creator goes to fix a shot, with the note to carry. */
export interface ShotReviewFixResult {
  state: ShotReviewState;
  fix: { step: number; shot_id: string; note: string };
}

const shotReviewPath = (projectId: string) => `/v1/projects/${projectId}/shot-review`;

const reviewShotPath = (projectId: string, shotId: string) =>
  `${shotReviewPath(projectId)}/shots/${encodeURIComponent(shotId)}`;

const reviewIssuePath = (projectId: string, issueId: string) =>
  `${shotReviewPath(projectId)}/issues/${encodeURIComponent(issueId)}`;

function sendShotReview<T = ShotReviewState>(
  path: string,
  method: string,
  body: object = {},
  call?: AiCall,
): Promise<T> {
  const init = operationInit(call);
  return apiFetch<T>(path, {
    method,
    headers: { ...JSON_HEADERS, ...init.headers },
    signal: init.signal,
    body: operationBody(body, call),
  });
}

/** The screen of step 17. */
export function getShotReview(projectId: string): Promise<ShotReviewState> {
  return apiFetch<ShotReviewState>(shotReviewPath(projectId));
}

/** Pins the newest locked animation production and measures new renders; creates draft v1 if there is none. */
export function refreshShotReviewInputs(projectId: string): Promise<ShotReviewState> {
  return sendShotReview(`${shotReviewPath(projectId)}/inputs/refresh`, "POST");
}

/** Sets the model of step 17 for this video; "" is the step default. */
export function setShotReviewModel(projectId: string, model: string): Promise<ShotReviewState> {
  return sendShotReview(`${shotReviewPath(projectId)}/model`, "PUT", { model });
}

/** The path of a shot's AI request, which is also the key of its AI run. */
export function shotReviewAiPath(projectId: string, shotId: string): string {
  return `${reviewShotPath(projectId, shotId)}/review`;
}

/** Has the AI propose issues of one shot; an AI run replays this request and previews it. */
export function reviewShotWithAi(projectId: string, shotId: string, note: string, call?: AiCall): Promise<ShotReviewState> {
  return sendShotReview(shotReviewAiPath(projectId, shotId), "POST", { note }, call);
}

export function setShotDecision(
  projectId: string,
  shotId: string,
  decision: ShotDecision,
  note: string,
  revision: number,
): Promise<ShotReviewState> {
  return sendShotReview(`${reviewShotPath(projectId, shotId)}/decision`, "PUT", { decision, note, revision });
}

/** Measures a shot's mp4 again. */
export function measureShot(projectId: string, shotId: string, revision: number): Promise<ShotReviewState> {
  return sendShotReview(`${reviewShotPath(projectId, shotId)}/measure`, "POST", { revision });
}

/** Marks issues as being fixed at step 16. */
export function requestShotFix(
  projectId: string,
  shotId: string,
  issueIds: string[],
  note: string,
  revision: number,
): Promise<ShotReviewFixResult> {
  return sendShotReview<ShotReviewFixResult>(`${reviewShotPath(projectId, shotId)}/fix`, "POST", {
    issue_ids: issueIds,
    note,
    revision,
  });
}

export function addShotIssue(projectId: string, fields: ShotIssueFields, revision: number): Promise<ShotReviewState> {
  return sendShotReview(`${shotReviewPath(projectId)}/issues`, "POST", { ...fields, revision });
}

export function editShotIssue(
  projectId: string,
  issueId: string,
  fields: Partial<ShotIssueFields>,
  revision: number,
): Promise<ShotReviewState> {
  return sendShotReview(reviewIssuePath(projectId, issueId), "PUT", { ...fields, revision });
}

export function closeShotIssue(projectId: string, issueId: string, note: string, revision: number): Promise<ShotReviewState> {
  return sendShotReview(`${reviewIssuePath(projectId, issueId)}/close`, "POST", { note, revision });
}

export function reopenShotIssue(projectId: string, issueId: string, note: string, revision: number): Promise<ShotReviewState> {
  return sendShotReview(`${reviewIssuePath(projectId, issueId)}/reopen`, "POST", { note, revision });
}

export function deleteShotIssue(projectId: string, issueId: string, revision: number): Promise<ShotReviewState> {
  return sendShotReview(reviewIssuePath(projectId, issueId), "DELETE", { revision });
}

export function lockShotReview(projectId: string, note: string): Promise<ShotReviewState> {
  return sendShotReview(`${shotReviewPath(projectId)}/lock`, "POST", { note });
}

export function unlockShotReview(projectId: string): Promise<ShotReviewState> {
  return sendShotReview(`${shotReviewPath(projectId)}/unlock`, "POST");
}

/** The download URL of a file of step 17: the draft's, or the latest locked one's. */
export function shotReviewDocumentUrl(
  projectId: string,
  file: "shot-review.json" | "shot-review-log.csv",
  draft: boolean,
): string {
  return `${GATEWAY_URL}/v1/projects/${projectId}/documents/${file}${draft ? "?draft=true" : ""}`;
}

// --- Step 18 "Dựng & compositing" (docs/contracts/edit-manifest-v1.md) -------------

export type EditInputName = "shot_review" | "animation_production" | "motion_spec" | "script";

/** One input box of step 18. */
export interface EditInputView {
  input: EditInputName;
  file: string;
  step: number;
  version: number;
  latest_version: number;
  state: "locked" | "missing" | "stale";
}

export type EditTransitionType = "cut" | "fade" | "dissolve";

/** How a clip passes into the next one. */
export interface EditTransition {
  type: EditTransitionType;
  duration_seconds: number;
  target_shot_id: string;
  source: "motion_spec" | "creator";
}

/** One clip of the timeline. */
export interface EditClip {
  position: number;
  shot_id: string;
  render_path: string;
  render_version: number;
  approved: boolean;
  duration_seconds: number;
  record_in_seconds: number;
  record_out_seconds: number;
  /** null on the last clip. */
  transition_out: EditTransition | null;
  revision: number;
  video_url: string;
  /** Whether the clip is in the latest ready build as it is now. */
  built: "none" | "current" | "changed";
  motion_spec_transition: EditTransition | null;
}

/** One finding of the checks of step 18. */
export interface EditCheck {
  code: string;
  level: "error" | "pending" | "warning";
  shot_id: string;
  line_id: string;
  text: string;
}

/** The newest build of the shown version. */
export interface EditBuild {
  build_no: number;
  status: "pending" | "running" | "ready" | "failed" | "cancelled";
  error: string;
  note: string;
  requested_at: string;
  finished_at: string | null;
  picture_lock_url: string;
  voiceover_url: string;
  duration_seconds: number;
}

/** The parts of edit-manifest.json the screen shows. */
export interface EditDocument {
  picture_lock_path: string;
  edit_project_path: string;
  timeline: { total_seconds: number };
  approval: { approved_at: string; build_no: number; note: string } | null;
  narration: {
    voice_id: string;
    script_version: number;
    voiceover_path: string;
    lines: { line_id: string; shot_id: string; start_seconds: number; duration_seconds: number }[];
  };
  /** The build picture_lock_path points to. */
  build: { build_no: number; built_at: string; duration_seconds: number } | null;
}

/** The whole screen of step 18. */
export interface EditManifestState {
  inputs: EditInputView[];
  narration_state: {
    state: "ready" | "reading" | "missing";
    lines_ready: number;
    lines_total: number;
    voice_id: string;
    lines: { line_id: string; state: string; error: string }[];
  };
  can_run: boolean;
  run_blocker: string;
  status: "empty" | "draft" | "locked";
  version: number;
  revision: number;
  render_settings: { quality: string; width: number; height: number; fps: number };
  document: EditDocument | null;
  clips: EditClip[];
  build: EditBuild | null;
  checks: EditCheck[];
  error_count: number;
  pending_count: number;
  warning_count: number;
  blockers: string[];
  can_build: boolean;
  can_lock: boolean;
  can_continue: boolean;
  locked_version: number;
  locked_at: string | null;
}

const editPath = (projectId: string) => `/v1/projects/${projectId}/edit-manifest`;

const editTransitionPath = (projectId: string, shotId: string) =>
  `${editPath(projectId)}/clips/${encodeURIComponent(shotId)}/transition`;

function sendEdit(path: string, method: string, body: object = {}): Promise<EditManifestState> {
  return apiFetch<EditManifestState>(path, { method, headers: JSON_HEADERS, body: JSON.stringify(body) });
}

/** The screen of step 18. */
export function getEditManifest(projectId: string): Promise<EditManifestState> {
  return apiFetch<EditManifestState>(editPath(projectId));
}

/** Pins the newest locked shot review and rebuilds the timeline; creates the first draft. */
export function refreshEditInputs(projectId: string, keepTransitions: boolean): Promise<EditManifestState> {
  return sendEdit(`${editPath(projectId)}/inputs/refresh`, "POST", { keep_transitions: keepTransitions });
}

/** Sets the transition out of a clip; `revision` is the clip's. */
export function setEditTransition(
  projectId: string,
  shotId: string,
  type: EditTransitionType,
  durationSeconds: number,
  revision: number,
): Promise<EditManifestState> {
  return sendEdit(editTransitionPath(projectId, shotId), "PUT", { type, duration_seconds: durationSeconds, revision });
}

/** Gives a clip back the transition of the motion spec; `revision` is the clip's. */
export function resetEditTransition(projectId: string, shotId: string, revision: number): Promise<EditManifestState> {
  return sendEdit(`${editTransitionPath(projectId, shotId)}/reset`, "POST", { revision });
}

/** Reads the narration lines that have no current voice file. */
export function readEditNarration(projectId: string): Promise<EditManifestState> {
  return sendEdit(`${editPath(projectId)}/narration`, "POST", { force: false });
}

/** Queues a build of the picture lock. */
export function buildPictureLock(projectId: string, note: string): Promise<EditManifestState> {
  return sendEdit(`${editPath(projectId)}/build`, "POST", { note });
}

/** Drops a running build; its outcome is ignored when it arrives. */
export function cancelPictureLock(projectId: string, buildNo: number): Promise<EditManifestState> {
  return sendEdit(`${editPath(projectId)}/builds/${buildNo}/cancel`, "POST");
}

/** Approves a build, or withdraws the approval with null. */
export function setEditApproval(projectId: string, buildNo: number | null): Promise<EditManifestState> {
  return sendEdit(`${editPath(projectId)}/approval`, "PUT", { build_no: buildNo });
}

/** Locks the draft as the next version of edit-manifest.json. */
export function lockEditManifest(projectId: string, note: string): Promise<EditManifestState> {
  return sendEdit(`${editPath(projectId)}/lock`, "POST", { note });
}

/** Opens a new draft from the locked version. */
export function unlockEditManifest(projectId: string): Promise<EditManifestState> {
  return sendEdit(`${editPath(projectId)}/unlock`, "POST");
}

/** The URL of a project file the gateway serves, from a path starting at /v1. */
export function editFileUrl(path: string): string {
  return `${GATEWAY_URL}${path}`;
}

/** The download URL of edit-manifest.json: the draft's, or the latest locked one's. */
export function editDocumentUrl(projectId: string, draft: boolean): string {
  return `${GATEWAY_URL}/v1/projects/${projectId}/documents/edit-manifest.json${draft ? "?draft=true" : ""}`;
}

// --- Step 19 "Âm thanh & mix" and the licensed audio library (docs/contracts/sound-mix-v1.md) ---

export type SoundInputName = "edit_manifest" | "shot_review" | "animation_production" | "motion_spec" | "script";

/** One input box of step 19. */
export interface SoundInputView {
  input: SoundInputName;
  file: string;
  step: number;
  version: number;
  latest_version: number;
  state: "locked" | "missing" | "stale";
}

export type AudioAssetStatus = "usable" | "expired" | "missing_license" | "uploading";

/** What the Creator writes about a library file; `expires_on` is YYYY-MM-DD or "" for no expiry. */
export interface AudioLicenseFields {
  title: string;
  license_ref: string;
  license_source: string;
  license_url: string;
  expires_on: string;
  conditions: string;
  requires_attribution: boolean;
  attribution_text: string;
}

/** One file of the licensed audio library. */
export interface AudioAsset extends Omit<AudioLicenseFields, "expires_on"> {
  asset_id: string;
  kind: "music" | "sfx";
  original_name: string;
  duration_seconds: number;
  expires_on: string | null;
  status: AudioAssetStatus;
  revision: number;
  /** Empty until the upload is stored. */
  file_url: string;
  used_by: { project_id: string; version: number; status: "draft" | "locked" }[];
}

/** One track of the mix as the screen shows it. */
export interface SoundTrack {
  track_id: string;
  type: "voiceover" | "music" | "sfx";
  source: { kind: "edit_manifest" | "audio_library"; asset_id?: string; file_path: string };
  start_seconds: number;
  source_in_seconds: number;
  duration_seconds: number;
  gain_db: number;
  fade_in_seconds: number;
  fade_out_seconds: number;
  loop: boolean;
  ducking: boolean;
  anchor: { shot_id: string; offset_seconds: number } | null;
  license_ref: string;
  end_seconds: number;
  file_url: string;
  /** Empty for the narration track. */
  asset_status: AudioAssetStatus | "deleted" | "";
}

/** The track fields the Creator can write; a missing one is left as it is. */
export type SoundTrackFields = Partial<
  Pick<
    SoundTrack,
    | "start_seconds"
    | "source_in_seconds"
    | "duration_seconds"
    | "gain_db"
    | "fade_in_seconds"
    | "fade_out_seconds"
    | "loop"
    | "ducking"
    | "anchor"
  >
>;

export interface SoundMixSettings {
  sample_rate: number;
  channels: number;
  loudness_target_lufs: number;
  true_peak_max_dbtp: number;
  ducking_db: number;
  ducking_attack_seconds: number;
  ducking_release_seconds: number;
  voice_highpass_hz: number;
}

/** One finding of the checks of step 19. */
export interface SoundCheck {
  code: string;
  level: "error" | "pending" | "warning";
  track_id: string;
  line_id: string;
  at_seconds: number | null;
  text: string;
}

/** The parts of sound-mix.json the screen shows. */
export interface SoundDocument {
  final_mix_path: string;
  video_with_final_audio_path: string;
  measurements: { integrated_lufs?: number; true_peak_dbtp?: number } | null;
  /** The mix the two paths point to. */
  mix: { mix_no: number; mixed_at: string } | null;
  approval: { approved_at: string; mix_no: number; note: string } | null;
}

/** The whole screen of step 19. */
export interface SoundMixState {
  inputs: SoundInputView[];
  can_run: boolean;
  run_blocker: string;
  status: "empty" | "draft" | "locked";
  version: number;
  revision: number;
  picture_lock: { path: string; url: string; duration_seconds: number; fps: number } | null;
  tracks: SoundTrack[];
  mix_settings: SoundMixSettings | null;
  /** The newest mix of the shown version. */
  mix: { mix_no: number; status: "pending" | "running" | "ready" | "failed" | "cancelled"; error: string } | null;
  document: SoundDocument | null;
  checks: SoundCheck[];
  error_count: number;
  pending_count: number;
  warning_count: number;
  blockers: string[];
  can_mix: boolean;
  can_lock: boolean;
  can_continue: boolean;
  locked_version: number;
  locked_at: string | null;
  thresholds: {
    clarity_error_lu: number;
    clarity_warn_lu: number;
    loudness_tolerance_lu: number;
    av_offset_tolerance_seconds: number;
    license_warn_days: number;
    max_tracks: number;
  };
}

const soundPath = (projectId: string) => `/v1/projects/${projectId}/sound-mix`;

const soundTrackPath = (projectId: string, trackId: string) =>
  `${soundPath(projectId)}/tracks/${encodeURIComponent(trackId)}`;

function sendSound(path: string, method: string, body: object = {}): Promise<SoundMixState> {
  return apiFetch<SoundMixState>(path, { method, headers: JSON_HEADERS, body: JSON.stringify(body) });
}

/** The screen of step 19. */
export function getSoundMix(projectId: string): Promise<SoundMixState> {
  return apiFetch<SoundMixState>(soundPath(projectId));
}

/** Pins the newest locked edit manifest; creates the first draft. */
export function refreshSoundInputs(projectId: string): Promise<SoundMixState> {
  return sendSound(`${soundPath(projectId)}/inputs/refresh`, "POST");
}

/** Adds a track playing a library file; `revision` is the draft's. */
export function addSoundTrack(
  projectId: string,
  assetId: string,
  fields: SoundTrackFields,
  revision: number,
): Promise<SoundMixState> {
  return sendSound(`${soundPath(projectId)}/tracks`, "POST", { asset_id: assetId, ...fields, revision });
}

export function updateSoundTrack(
  projectId: string,
  trackId: string,
  fields: SoundTrackFields,
  revision: number,
): Promise<SoundMixState> {
  return sendSound(soundTrackPath(projectId, trackId), "PUT", { ...fields, revision });
}

export function deleteSoundTrack(projectId: string, trackId: string, revision: number): Promise<SoundMixState> {
  return sendSound(soundTrackPath(projectId, trackId), "DELETE", { revision });
}

export function updateSoundSettings(
  projectId: string,
  settings: SoundMixSettings,
  revision: number,
): Promise<SoundMixState> {
  return sendSound(`${soundPath(projectId)}/settings`, "PUT", { ...settings, revision });
}

/** Queues a mix. */
export function startSoundMix(projectId: string, note: string): Promise<SoundMixState> {
  return sendSound(`${soundPath(projectId)}/mix`, "POST", { note });
}

/** Drops a running mix; its outcome is ignored when it arrives. */
export function cancelSoundMix(projectId: string, mixNo: number): Promise<SoundMixState> {
  return sendSound(`${soundPath(projectId)}/mixes/${mixNo}/cancel`, "POST");
}

/** Approves a mix, or withdraws the approval with null. */
export function setSoundApproval(projectId: string, mixNo: number | null): Promise<SoundMixState> {
  return sendSound(`${soundPath(projectId)}/approval`, "PUT", { mix_no: mixNo });
}

/** Locks the draft as the next version of sound-mix.json. */
export function lockSoundMix(projectId: string, note: string): Promise<SoundMixState> {
  return sendSound(`${soundPath(projectId)}/lock`, "POST", { note });
}

/** Opens a new draft from the locked version. */
export function unlockSoundMix(projectId: string): Promise<SoundMixState> {
  return sendSound(`${soundPath(projectId)}/unlock`, "POST");
}

/** The URL of a file the gateway serves, from a path starting at /v1. */
export function soundFileUrl(path: string): string {
  return `${GATEWAY_URL}${path}`;
}

/** The download URL of sound-mix.json: the draft's, or the latest locked one's. */
export function soundDocumentUrl(projectId: string, draft: boolean): string {
  return `${GATEWAY_URL}/v1/projects/${projectId}/documents/sound-mix.json${draft ? "?draft=true" : ""}`;
}

const AUDIO_LIBRARY_PATH = "/v1/audio-library";

/** Every file of the licensed audio library. */
export async function listAudioLibrary(): Promise<AudioAsset[]> {
  const body = await apiFetch<{ assets: AudioAsset[] }>(AUDIO_LIBRARY_PATH);
  return body.assets;
}

/** Uploads a file with its licence into the library. */
export async function uploadAudioAsset(file: File, kind: AudioAsset["kind"], licence: AudioLicenseFields): Promise<void> {
  const form = new FormData();
  form.append("kind", kind);
  for (const [key, value] of Object.entries(licence)) form.append(key, String(value));
  form.append("file", file);
  await apiFetch<unknown>(AUDIO_LIBRARY_PATH, { method: "POST", body: form });
}

/** Replaces the licence of a library file; `revision` is the row's. */
export async function updateAudioLicense(assetId: string, licence: AudioLicenseFields, revision: number): Promise<void> {
  await apiFetch<unknown>(`${AUDIO_LIBRARY_PATH}/${encodeURIComponent(assetId)}`, {
    method: "PUT",
    headers: JSON_HEADERS,
    body: JSON.stringify({ ...licence, revision }),
  });
}

/** Deletes a library file; `confirm` also drops it from the drafts that use it. */
export function deleteAudioAsset(assetId: string, confirm: boolean): Promise<{ file_left?: boolean }> {
  return apiFetch<{ file_left?: boolean }>(
    `${AUDIO_LIBRARY_PATH}/${encodeURIComponent(assetId)}${confirm ? "?confirm=true" : ""}`,
    { method: "DELETE" },
  );
}

// --- Step 20 "QC cuối" (docs/contracts/final-qc-v1.md) ----------------------------

export type FinalQcInputName =
  | "sound_mix"
  | "edit_manifest"
  | "shot_review"
  | "animation_production"
  | "motion_spec"
  | "script"
  | "platform_spec";

/** One input box of step 20. */
export interface FinalQcInputView {
  input: FinalQcInputName;
  file: string;
  step: number;
  version: number;
  latest_version: number;
  state: "locked" | "missing" | "stale";
}

export type FinalQcGroup = "content" | "picture" | "audio" | "technical";
export type FinalQcGate = "hold" | "pass" | "pass_with_notes" | "fail";
/** A gate the Creator may lock: every gate but hold. */
export type FinalQcDecisionGate = Exclude<FinalQcGate, "hold">;
export type FinalQcResult = "pending" | "pass" | "fail" | "accepted";
export type FinalQcSeverity = "critical" | "major" | "minor";
export type FinalQcIssueStatus = "open" | "resolved" | "accepted";

/** One item of the checklist; a machine item is ticked by the machine, an `ai` or `creator` one by the Creator. */
export interface FinalQcItem {
  item_id: string;
  text: string;
  required: boolean;
  kind: "machine" | "ai" | "creator";
  checked: boolean;
  result: FinalQcResult;
  rule_code: string | null;
  measured: Record<string, unknown> | null;
  expected: Record<string, unknown> | null;
  evidence: Record<string, unknown> | null;
  message: string;
  issue_ids: string[] | null;
  note: string;
  checked_by: string | null;
  checked_at: string | null;
}

export interface FinalQcIssue {
  issue_id: string;
  group: FinalQcGroup;
  item_id: string | null;
  severity: FinalQcSeverity;
  issue: string;
  action: string;
  fix_step: number | null;
  at_seconds: number | null;
  shot_id: string | null;
  source: "machine" | "creator";
  rule_code: string | null;
  status: FinalQcIssueStatus;
  note: string;
  created_at: string;
  updated_at: string;
}

export interface FinalQcClaim {
  claim_id: string;
  line_ids: string[] | null;
  text: string;
  fact_ids: string[] | null;
  verdict: "match" | "check" | "unsupported";
  reason: string;
}

export interface FinalQcCentralQuestion {
  question: string;
  verdict: "answered" | "partial" | "not_answered";
  line_ids: string[] | null;
  reason: string;
}

export interface FinalQcClaimCounts {
  match: number;
  check: number;
  unsupported: number;
}

/** The applied AI suggestion. It never ticks an item. */
export interface FinalQcContentReview {
  run_id: string;
  script_version: number;
  input_hash: string;
  note: string;
  applied_at: string;
  central_question: FinalQcCentralQuestion;
  claims: FinalQcClaim[] | null;
  counts: FinalQcClaimCounts;
}

export interface FinalQcPlatformSpec {
  platform: string;
  render_quality: string;
  width: number;
  height: number;
  fps: number;
  output_mode: string;
  container: string;
  video_codec: string;
  pix_fmt: string;
  audio_codec: string;
  audio_sample_rate: number;
  faststart: boolean;
  format_id: string;
  format_version: number;
  format_name: string;
  min_seconds: number | null;
  max_seconds: number | null;
  loudness_target_lufs: number;
  loudness_tolerance_lu: number;
  true_peak_max_dbtp: number;
}

/** The parts of final-qc.json the screen shows. */
export interface FinalQcDocument {
  status: "in_progress" | "locked";
  video_path: string;
  checklist: Record<FinalQcGroup, FinalQcItem[] | null>;
  issues: FinalQcIssue[] | null;
  /**
   * In a draft `gate` and `machine_gate` are the machine's suggestion; once locked `gate` is the Creator's
   * decision and `machine_gate` what the machine suggested ("" on a version locked without one).
   */
  decision: {
    gate: FinalQcGate;
    machine_gate: FinalQcGate | "";
    text: string;
    note: string;
    decided_by: string | null;
    decided_at: string | null;
  };
  content_review: FinalQcContentReview | null;
}

export interface FinalQcCheck {
  code: string;
  level: "error" | "pending" | "warning";
  item_id: string;
  issue_id: string;
  at_seconds: number | null;
  text: string;
}

/** The whole screen of step 20. */
export interface FinalQcState {
  inputs: FinalQcInputView[];
  can_run: boolean;
  run_blocker: string;
  status: "empty" | "draft" | "locked";
  version: number;
  revision: number;
  video: { path: string; url: string; duration_seconds: number } | null;
  platform_spec: FinalQcPlatformSpec | null;
  document: FinalQcDocument | null;
  measure: {
    measure_no: number;
    status: "pending" | "running" | "ready" | "failed" | "cancelled";
    error: string;
    requested_at: string;
    finished_at: string | null;
  } | null;
  content_running: boolean;
  checks: FinalQcCheck[];
  error_count: number;
  pending_count: number;
  warning_count: number;
  blockers: string[];
  /**
   * On a draft the gate the machine suggests; on a locked version the Creator's decision. Empty while there is
   * no draft.
   */
  gate: FinalQcGate | "";
  /** The latest locked version's gate when the draft equals it on everything else: locking it again changes nothing. */
  unchanged_gate: FinalQcGate | "";
  can_lock: boolean;
  can_continue: boolean;
  continue_blocker: string;
  locked_version: number;
  locked_at: string | null;
  locked_gate: FinalQcGate | "";
  versions: { version: number; gate: FinalQcGate; machine_gate: FinalQcGate | ""; note: string; locked_at: string | null }[];
  model: string;
  default_model: string;
  models: { id: string; label: string; local: boolean }[];
  channel: AiChannel | "";
}

/** What the Creator writes of an issue. `fix_step` and `at_seconds` are null when not given. */
export interface FinalQcIssueFields {
  severity: FinalQcSeverity;
  issue: string;
  action: string;
  fix_step: number | null;
  at_seconds: number | null;
}

/** What applying the AI content review would store. */
export interface FinalQcContentPreview {
  central_question: FinalQcCentralQuestion;
  claims: FinalQcClaim[] | null;
  counts: FinalQcClaimCounts;
  script_version: number;
  input_hash: string;
  revision: number;
}

const finalQcPath = (projectId: string) => `/v1/projects/${projectId}/final-qc`;

const finalQcIssuePath = (projectId: string, issueId: string) =>
  `${finalQcPath(projectId)}/issues/${encodeURIComponent(issueId)}`;

function sendFinalQc(path: string, method: string, body: object = {}, call?: AiCall): Promise<FinalQcState> {
  const init = operationInit(call);
  return apiFetch<FinalQcState>(path, {
    method,
    headers: { ...JSON_HEADERS, ...init.headers },
    signal: init.signal,
    body: operationBody(body, call),
  });
}

/** The screen of step 20. */
export function getFinalQc(projectId: string): Promise<FinalQcState> {
  return apiFetch<FinalQcState>(finalQcPath(projectId));
}

/** Pins the newest locked sound mix and measures the final video; creates draft v1 if there is none. */
export function refreshFinalQcInputs(projectId: string): Promise<FinalQcState> {
  return sendFinalQc(`${finalQcPath(projectId)}/inputs/refresh`, "POST");
}

/** Queues a measurement of the final video. */
export function measureFinalQc(projectId: string): Promise<FinalQcState> {
  return sendFinalQc(`${finalQcPath(projectId)}/measure`, "POST");
}

/** Drops a measurement under way; its outcome is ignored when it arrives. */
export function cancelFinalQcMeasure(projectId: string, measureNo: number): Promise<FinalQcState> {
  return sendFinalQc(`${finalQcPath(projectId)}/measures/${measureNo}/cancel`, "POST");
}

/** Ticks an `ai` or `creator` item; `issue` is written with a `fail`. */
export function setFinalQcItem(
  projectId: string,
  itemId: string,
  result: "pending" | "pass" | "fail",
  note: string,
  revision: number,
  issue?: FinalQcIssueFields,
): Promise<FinalQcState> {
  return sendFinalQc(`${finalQcPath(projectId)}/items/${encodeURIComponent(itemId)}`, "PUT", {
    result,
    note,
    revision,
    ...(issue ? { issue } : {}),
  });
}

/**
 * Accepts, in one step and with no note, a machine item that fails now: its open issues are
 * accepted, or an item that raises no issue keeps the acceptance while the machine reports the same.
 */
export function acceptFinalQcItem(projectId: string, itemId: string, revision: number): Promise<FinalQcState> {
  return sendFinalQc(`${finalQcPath(projectId)}/items/${encodeURIComponent(itemId)}/accept`, "POST", { revision });
}

/** Takes back the acceptance of a machine item; it reads failed again. */
export function unacceptFinalQcItem(projectId: string, itemId: string, revision: number): Promise<FinalQcState> {
  return sendFinalQc(`${finalQcPath(projectId)}/items/${encodeURIComponent(itemId)}/unaccept`, "POST", { revision });
}

export function addFinalQcIssue(
  projectId: string,
  fields: FinalQcIssueFields & { group: FinalQcGroup; item_id?: string },
  revision: number,
): Promise<FinalQcState> {
  return sendFinalQc(`${finalQcPath(projectId)}/issues`, "POST", { ...fields, revision });
}

/** `status` is `open` or `resolved`; a field left out is not changed. */
export function editFinalQcIssue(
  projectId: string,
  issueId: string,
  fields: Partial<FinalQcIssueFields> & { status?: "open" | "resolved" },
  revision: number,
): Promise<FinalQcState> {
  return sendFinalQc(finalQcIssuePath(projectId, issueId), "PUT", { ...fields, revision });
}

/** Accepts an issue, of any severity, in one step with no note. */
export function acceptFinalQcIssue(projectId: string, issueId: string, revision: number): Promise<FinalQcState> {
  return sendFinalQc(`${finalQcIssuePath(projectId, issueId)}/accept`, "POST", { revision });
}

export function deleteFinalQcIssue(projectId: string, issueId: string, revision: number): Promise<FinalQcState> {
  return sendFinalQc(finalQcIssuePath(projectId, issueId), "DELETE", { revision });
}

/** Sets the model of step 20 for this video; "" is the step default. */
export function setFinalQcModel(projectId: string, model: string): Promise<FinalQcState> {
  return sendFinalQc(`${finalQcPath(projectId)}/model`, "PUT", { model });
}

/** The path of the AI content review request, which is also the key of its AI run. */
export function finalQcContentPath(projectId: string): string {
  return `${finalQcPath(projectId)}/content/review`;
}

/** Has the AI check the narration against the research; an AI run replays this request and previews it. */
export function reviewFinalQcContent(projectId: string, note: string, call?: AiCall): Promise<FinalQcState> {
  return sendFinalQc(finalQcContentPath(projectId), "POST", { note }, call);
}

/** Locks the draft with the Creator's decision, whatever the machine suggests. */
export function lockFinalQc(projectId: string, gate: FinalQcDecisionGate, note: string): Promise<FinalQcState> {
  return sendFinalQc(`${finalQcPath(projectId)}/lock`, "POST", { gate, note });
}

/** Opens a new draft from the locked version; step 21 closes again. */
export function unlockFinalQc(projectId: string): Promise<FinalQcState> {
  return sendFinalQc(`${finalQcPath(projectId)}/unlock`, "POST");
}

/** The download URL of final-qc.json or final-qc-report.md: the draft's, or the latest locked one's. */
export function finalQcDocumentUrl(projectId: string, file: "final-qc.json" | "final-qc-report.md", draft: boolean): string {
  return `${GATEWAY_URL}/v1/projects/${projectId}/documents/${file}${draft ? "?draft=true" : ""}`;
}

// --- Step 21 "Xuất & bàn giao" (docs/contracts/delivery-manifest-v1.md) ---

/** One file of the package; `path` is relative to the project folder and "" before an export. */
export interface DeliveryFile {
  path: string;
  sha256: string;
  size_bytes: number;
}

/** One folder of the archive block. */
export interface DeliveryFolder {
  path: string;
  file_count: number;
  size_bytes: number;
}

export interface DeliveryMetadata {
  title: string;
  description: string;
  tags: string[] | null;
  language: string;
  append_credits: boolean;
}

/** The licence of a music or effect track; `expires_on` is YYYY-MM-DD, "" or null for no expiry. */
export interface DeliveryAudioLicense {
  track_id: string;
  type: string;
  title: string;
  license_ref: string;
  license_source: string;
  expires_on: string | null;
  requires_attribution: boolean;
  attribution_text: string;
}

/** delivery-manifest.json, as far as the screen reads it. */
export interface DeliveryManifest {
  document_id: string;
  status: "in_progress" | "locked";
  version: number;
  final_master: DeliveryFile & { width: number; height: number; fps: number; duration_seconds: number };
  captions: (DeliveryFile & { language: string; cue_count: number })[] | null;
  publishing: {
    thumbnail: DeliveryFile & {
      width: number;
      height: number;
      format: string;
      source: { kind: "frame" | "upload"; at_seconds?: number; shot_id?: string; path?: string };
    };
    video_description: DeliveryFile;
    credits: DeliveryFile;
  };
  archive: {
    edit_project: DeliveryFolder;
    audio: DeliveryFolder;
    assets: DeliveryFolder;
    script_final: DeliveryFile;
    final_qc_report: DeliveryFile;
  };
  release_status: { status: string; text: string; final_qc_version: number; final_qc_gate: string };
  platform_outputs: (DeliveryFile & { output_id: string; platform: string; selected: boolean })[] | null;
  metadata: DeliveryMetadata;
  credits: {
    lines: string[] | null;
    audio_licenses: DeliveryAudioLicense[] | null;
    extra_lines: string[] | null;
  };
  package: {
    export_no: number;
    exported_at: string;
    dir: string;
    checksums_path: string;
    checksums_sha256: string;
    zip_path: string;
    zip_sha256: string;
    zip_size_bytes: number;
    total_size_bytes: number;
    file_count: number;
    verified: boolean;
  } | null;
  /** Every file of the package; `path` is relative to the export folder. */
  files: (DeliveryFile & { role: string })[] | null;
}

export interface DeliveryCue {
  index: number;
  line_id: string;
  start_seconds: number;
  end_seconds: number;
  text: string;
  edited: boolean;
}

/** What keeps the draft from being exported; `fix_step` is the step that fixes it, null when it is fixed here. */
export interface DeliveryCheck {
  code: string;
  fix_step: number | null;
  text: string;
}

/** The newest export of the version on screen. */
export interface DeliveryExportView {
  export_no: number;
  status: "pending" | "running" | "ready" | "failed" | "cancelled";
  error: string;
  requested_at: string;
  finished_at: string | null;
  files_url_base: string;
}

export type DeliveryVisibility = "public" | "unlisted" | "private";

/** One attempt to publish a locked version. */
export interface DeliveryPublication {
  publish_no: number;
  manifest_version: number;
  output_id: string;
  channel_id: string;
  visibility: DeliveryVisibility;
  publish_at: string | null;
  status: "pending" | "running" | "published" | "failed" | "cancelled";
  youtube_video_url: string;
  caption_status: string;
  error: string;
  requested_at: string;
  finished_at: string | null;
}

/** The screen of step 21. */
export interface DeliveryState {
  gate: { open: boolean; reason: string; final_qc_version: number; final_qc_gate: string };
  can_run: boolean;
  run_blocker: string;
  status: "empty" | "draft" | "locked";
  version: number;
  revision: number;
  /** The final-qc version the version on screen was built from, and the newer locked one (0 when none). */
  final_qc_version: number;
  newer_final_qc: number;
  video: { path: string; url: string; duration_seconds: number } | null;
  document: DeliveryManifest | null;
  captions_preview: { language: string; cues: DeliveryCue[] | null } | null;
  shots: { shot_id: string; record_in_seconds: number; record_out_seconds: number }[];
  export: DeliveryExportView | null;
  /** What keeps the draft from being exported: only what would break the package or the upload. */
  export_blockers: DeliveryCheck[];
  /** What changed since the last ready export, "" when it is current. */
  package_stale: string;
  can_export: boolean;
  /** A ready export of the draft that was not recorded as the delivery version; recording it is offered. */
  can_lock: boolean;
  can_publish: boolean;
  publish_blocker: string;
  locked_version: number;
  locked_at: string | null;
  versions: {
    version: number;
    note: string;
    locked_at: string | null;
    final_qc_version: number;
    published_urls: string[];
  }[];
  publications: DeliveryPublication[];
  /** The image prompt the AI wrote for the thumbnail, "" when none. */
  thumbnail_prompt: string;
  metadata_running: boolean;
  thumbnail_running: boolean;
  limits: {
    title_max_chars: number;
    description_max_chars: number;
    tags_max_chars: number;
    credits_max_extra_lines: number;
  };
}

/** A change of the metadata; a field left out is not changed. */
export interface DeliveryMetadataPatch {
  title?: string;
  description?: string;
  tags?: string[];
  append_credits?: boolean;
}

/** Where the thumbnail comes from: a frame of the video, or an uploaded image. */
export type DeliveryThumbnailChoice =
  | { kind: "frame"; at_seconds: number }
  | { kind: "frame"; shot_id: string }
  | { kind: "upload"; path: string };

export interface DeliveryPublishRequest {
  output_id: string;
  channel_id?: string;
  visibility: DeliveryVisibility;
  /** RFC 3339; only for a private video. */
  publish_at?: string;
  confirm_republish?: boolean;
}

const deliveryPath = (projectId: string) => `/v1/projects/${projectId}/delivery`;

function sendDelivery(path: string, method: string, body: object = {}, call?: AiCall): Promise<DeliveryState> {
  const init = operationInit(call);
  return apiFetch<DeliveryState>(path, {
    method,
    headers: { ...JSON_HEADERS, ...init.headers },
    signal: init.signal,
    body: operationBody(body, call),
  });
}

/** The screen of step 21. */
export function getDelivery(projectId: string): Promise<DeliveryState> {
  return apiFetch<DeliveryState>(deliveryPath(projectId));
}

/** Pins the newest locked final QC; creates draft v1 if there is none. */
export function refreshDeliveryInputs(projectId: string): Promise<DeliveryState> {
  return sendDelivery(`${deliveryPath(projectId)}/inputs/refresh`, "POST");
}

/**
 * Changes the metadata. On a delivered version (no draft) the server first opens the next draft from
 * it; the delivered version stays as it is until a new package is exported.
 */
export function setDeliveryMetadata(projectId: string, patch: DeliveryMetadataPatch, revision: number): Promise<DeliveryState> {
  return sendDelivery(`${deliveryPath(projectId)}/metadata`, "PUT", { ...patch, revision });
}

/** What applying the AI's metadata writes. */
export interface DeliveryMetadataPreview {
  title: string;
  description: string;
  tags: string[] | null;
}

/** The AI's image prompt for the thumbnail, as applying it saves it. */
export interface DeliveryThumbnailPromptPreview {
  prompt: string;
}

/** The URL the AI writes the title, description and tags at; an AI run replays it. */
export function deliveryMetadataAiPath(projectId: string): string {
  return `${deliveryPath(projectId)}/metadata/ai`;
}

/** Has the AI write the title, description and tags from the locked script; an AI run previews it first. */
export function writeDeliveryMetadata(projectId: string, note: string, call?: AiCall): Promise<DeliveryState> {
  return sendDelivery(deliveryMetadataAiPath(projectId), "POST", { note }, call);
}

/** The URL the AI writes the thumbnail's image prompt at; an AI run replays it. */
export function deliveryThumbnailPromptPath(projectId: string): string {
  return `${deliveryPath(projectId)}/thumbnail/prompt`;
}

/** Has the AI write an image-generation prompt for the thumbnail; an AI run previews it first. */
export function writeDeliveryThumbnailPrompt(projectId: string, note: string, call?: AiCall): Promise<DeliveryState> {
  return sendDelivery(deliveryThumbnailPromptPath(projectId), "POST", { note }, call);
}

/** Replaces the Creator's extra credit lines. */
export function setDeliveryCredits(projectId: string, extraLines: string[], revision: number): Promise<DeliveryState> {
  return sendDelivery(`${deliveryPath(projectId)}/credits`, "PUT", { extra_lines: extraLines, revision });
}

/** Writes the subtitle text of a narration line; null drops the edit. */
export function setDeliveryCaption(projectId: string, lineId: string, text: string | null, revision: number): Promise<DeliveryState> {
  return sendDelivery(`${deliveryPath(projectId)}/captions/${encodeURIComponent(lineId)}`, "PUT", { text, revision });
}

export function setDeliveryThumbnail(projectId: string, choice: DeliveryThumbnailChoice, revision: number): Promise<DeliveryState> {
  return sendDelivery(`${deliveryPath(projectId)}/thumbnail`, "PUT", { ...choice, revision });
}

/** Chooses the platform outputs and whether the package is also zipped. */
export function setDeliveryOutputs(
  projectId: string,
  outputs: { platform_outputs?: Record<string, boolean>; zip?: boolean },
  revision: number,
): Promise<DeliveryState> {
  return sendDelivery(`${deliveryPath(projectId)}/outputs`, "PUT", { ...outputs, revision });
}

/** Queues an export of the whole package; a whole package becomes the delivery version. */
export function exportDelivery(projectId: string): Promise<DeliveryState> {
  return sendDelivery(`${deliveryPath(projectId)}/export`, "POST");
}

/** Drops an export under way; its outcome is ignored when it arrives. */
export function cancelDeliveryExport(projectId: string, exportNo: number): Promise<DeliveryState> {
  return sendDelivery(`${deliveryPath(projectId)}/exports/${exportNo}/cancel`, "POST");
}

/**
 * Records the draft's ready export as the delivery version. An export does this itself; this is for
 * one whose recording failed when it finished.
 */
export function lockDelivery(projectId: string, note: string): Promise<DeliveryState> {
  return sendDelivery(`${deliveryPath(projectId)}/lock`, "POST", { note });
}

/** Publishes the latest locked version to YouTube. */
export function publishDelivery(projectId: string, request: DeliveryPublishRequest): Promise<DeliveryState> {
  return sendDelivery(`${deliveryPath(projectId)}/publish`, "POST", request);
}

/** Cancels a publication that has not reached the publisher yet. */
export function cancelDeliveryPublish(projectId: string, publishNo: number): Promise<DeliveryState> {
  return sendDelivery(`${deliveryPath(projectId)}/publishes/${publishNo}/cancel`, "POST");
}

/** The download URL of delivery-manifest.json or .md: the draft's, or the latest locked one's. */
export function deliveryDocumentUrl(
  projectId: string,
  file: "delivery-manifest.json" | "delivery-manifest.md",
  draft: boolean,
): string {
  return `${GATEWAY_URL}/v1/projects/${projectId}/documents/${file}${draft ? "?draft=true" : ""}`;
}

/** The URL of a file of the package; `path` is relative to the project folder. */
export function deliveryFileUrl(projectId: string, path: string): string {
  return `${GATEWAY_URL}/v1/projects/${projectId}/${path}`;
}

/** Reads a text file the gateway serves, to show it on screen. */
export async function readTextFile(url: string): Promise<string> {
  let response: Response;
  try {
    response = await fetch(url);
  } catch {
    throw new ApiError(GENERIC_CONNECTION_ERROR);
  }
  if (!response.ok) {
    const { message, code } = await parseError(response);
    throw new ApiError(message, code, undefined, response.status);
  }
  return response.text();
}
