import {
  ANCHOR_LABELS,
  ASSET_VIEW_LABELS,
  CLOSEST_VIEW_LABELS,
  FACING_LABELS,
  HORIZON_LABELS,
  INTERACTION_VERB_LABELS,
  LAYER_LABELS,
  ZONE_LABELS,
  type AssetDrawError,
  type AssetDrawErrorKind,
  type StoryboardAssetKind,
} from "../../api/client";
import styles from "../airun/AiRun.module.css";
import { ASSET_KIND_LABELS, ASSET_TIER_LABELS, CAMERA_LABELS, POSITION_LABELS, labelText } from "./storyboardModel";

/** The AI actions of step 11 whose result is previewed before it is stored. */
export type StoryboardRunKind = "assets" | "asset_detail" | "unit" | "review" | "asset_draw" | "shot_fix" | "finding_fix";

/** How each kind of drawing error is named to the Creator. */
export const DRAW_ERROR_LABEL: Record<AssetDrawErrorKind, string> = {
  no_code: "Không tìm thấy code",
  wrong_name: "Sai tên component",
  syntax: "Lỗi cú pháp TSX",
  render: "Lỗi khi dựng hình",
  kit: "Sai kit/luật style",
};

/**
 * Why the code an AI drew was refused: the kind of error, the message, the line when there is one
 * and the numbered lines around it with the error line marked `>`.
 */
export function AssetDrawErrorView({ error, testId }: { error: AssetDrawError; testId: string }) {
  return (
    <div data-testid={testId}>
      <p className={styles.previewHead} data-testid={`${testId}-kind`}>
        {DRAW_ERROR_LABEL[error.kind] ?? error.kind}
        {error.line !== null && ` · dòng ${error.line}`}
      </p>
      <p data-testid={`${testId}-message`}>{error.message}</p>
      {error.snippet && (
        <pre className={styles.snippet} data-testid={`${testId}-snippet`}>
          {error.snippet}
        </pre>
      )}
    </div>
  );
}

/** The preview of a ready asset drawing: the trial render and what the drawer warned about. */
function AssetDrawPreview({ preview }: { preview: unknown }) {
  const p = (preview ?? {}) as {
    png_base64?: string;
    warnings?: { message: string; line: number | null }[];
    own_background?: boolean;
    coverage?: number | null;
  };
  const warnings = Array.isArray(p.warnings) ? p.warnings : [];
  return (
    <div className={styles.preview} data-testid="ai-run-preview">
      <p className={styles.previewHead}>Hình dựng thử. Chưa lưu gì cho tới khi bạn bấm Áp dụng kết quả.</p>
      {p.png_base64 ? (
        <img
          className={styles.drawImage}
          src={`data:image/png;base64,${p.png_base64}`}
          alt="Hình dựng thử của tài sản"
          data-testid="ai-run-draw-image"
        />
      ) : (
        <p className={styles.previewSub}>Không có hình dựng thử.</p>
      )}
      {p.own_background && (
        <p className={styles.previewHead} data-testid="ai-run-draw-own-background">
          <strong>Hình tự vẽ nền riêng</strong>
          {typeof p.coverage === "number" ? `, phủ ${Math.round(p.coverage * 100)}% hộp bao` : ""}: nền này
          sẽ che các tài sản khác trong shot. Nên vẽ lại không có nền trước khi áp dụng.
        </p>
      )}
      {warnings.length > 0 && (
        <ul className={styles.previewList} data-testid="ai-run-draw-warnings">
          {warnings.map((w, i) => (
            <li key={`${w.line ?? ""}-${i}`}>
              {w.message}
              {w.line !== null && w.line !== undefined ? ` (dòng ${w.line})` : ""}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

type Row = Record<string, unknown>;

/** The fields of a shot's layout the AI fix may rewrite, as the Creator names them. */
const FIX_FIELD_LABEL: Record<string, string> = { composition: "Bố cục", asset_refs: "Tài sản" };

/** The layout of a shot before or after the fix, as the rows of the comparison. */
interface LayoutView {
  subject: string;
  main: string;
  camera: string;
  assets: string;
}

function placed(name: unknown, position: unknown): string {
  const n = typeof name === "string" ? name : "";
  const p = typeof position === "string" ? position : "";
  if (n === "") return "(không có)";
  return p === "" ? n : `${n} @ ${POSITION_LABELS[p] ?? p}`;
}

function layoutView(side: unknown): LayoutView {
  const v = (side ?? {}) as Row;
  const c = (v.composition ?? {}) as Row;
  const camera = typeof c.camera_view === "string" ? c.camera_view : "";
  return {
    subject: placed(c.subject, c.subject_position),
    main: placed(c.main_object, c.main_object_position),
    camera: CAMERA_LABELS[camera] ?? camera,
    assets: refsText(v.asset_refs) || "(không có)",
  };
}

/** The Creator's path of a kept field ("SH-001.composition") named as the field ("Bố cục"). */
function keptLabel(path: string): string {
  const field = path.slice(path.lastIndexOf(".") + 1);
  return FIX_FIELD_LABEL[field] ?? field;
}

/**
 * What the AI's layout fix would store for one shot: the subject, the main object, the camera
 * view and the assets before and after, the frame error that was sent to the AI, and which fields
 * the Creator wrote by hand and were therefore kept.
 */
function ShotFixPreview({ preview, frameError }: { preview: unknown; frameError: string }) {
  const p = (preview ?? {}) as Row;
  const before = layoutView(p.before);
  const after = layoutView(p.after);
  const kept = Array.isArray(p.creator_kept)
    ? p.creator_kept.filter((x): x is string => typeof x === "string").map(keptLabel)
    : [];
  const rows: [string, string, string][] = [
    ["Đối tượng chính", before.subject, after.subject],
    ["Vật chính", before.main, after.main],
    ["Góc máy", before.camera, after.camera],
    ["Tài sản", before.assets, after.assets],
  ];
  return (
    <div className={styles.preview} data-testid="ai-run-preview">
      <p className={styles.previewHead}>
        Bố cục mới của shot. Chỉ bố cục và tài sản đổi; shot về “Chưa duyệt” và khung được vẽ lại một lần khi áp dụng.
      </p>
      <table className={styles.diff} data-testid="ai-run-fix-table">
        <thead>
          <tr>
            <th scope="col">Trường</th>
            <th scope="col">Trước</th>
            <th scope="col">Sau</th>
          </tr>
        </thead>
        <tbody>
          {rows.map(([label, was, now]) => (
            <tr key={label} className={was !== now ? styles.diffChanged : undefined}>
              <th scope="row">{label}</th>
              <td>{was}</td>
              <td>{now}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {frameError !== "" && (
        <p className={styles.previewSub} data-testid="ai-run-fix-frame-error">
          Lỗi dựng khung đã gửi cho AI: {frameError}
        </p>
      )}
      {kept.length > 0 && (
        <p className={styles.previewSub} data-testid="ai-run-fix-kept">
          Bạn đã tự sửa {kept.join(" và ")} của shot này nên AI giữ nguyên phần đó, không ghi đè.
        </p>
      )}
    </div>
  );
}

/** The fields of a shot the AI fix of a review finding may rewrite, as the Creator names them. */
const FINDING_FIELD_LABEL: Record<string, string> = {
  shot_purpose: "Mục đích shot",
  composition: "Bố cục",
  action_summary: "Hành động",
  on_screen_text: "Nhãn chữ trên vật",
  asset_refs: "Tài sản",
};

/** One field of a shot before or after the fix as a readable line. */
function fieldText(field: string, side: unknown): string {
  const v = (side ?? {}) as Row;
  if (field === "composition") {
    const c = (v.composition ?? {}) as Row;
    const camera = typeof c.camera_view === "string" ? c.camera_view : "";
    return [
      `Đối tượng chính: ${placed(c.subject, c.subject_position)}`,
      `Vật chính: ${placed(c.main_object, c.main_object_position)}`,
      `Góc máy: ${CAMERA_LABELS[camera] ?? (camera || "(không có)")}`,
    ].join("; ");
  }
  if (field === "asset_refs") return refsText(v.asset_refs) || "(trống)";
  if (field === "on_screen_text") {
    const labels = list(v.on_screen_text).map(labelText);
    return labels.length > 0 ? labels.join("; ") : "(trống)";
  }
  return text(v[field]) || "(trống)";
}

/**
 * What the AI's fix of one review finding would store for a shot: only the fields that change,
 * before and after, and the fields the Creator wrote by hand and were therefore kept.
 */
function FindingFixPreview({ preview }: { preview: unknown }) {
  const p = (preview ?? {}) as Row;
  const shotId = typeof p.shot_id === "string" ? p.shot_id : "";
  const changed = Array.isArray(p.changed) ? p.changed.filter((x): x is string => typeof x === "string") : [];
  const kept = Array.isArray(p.creator_kept)
    ? p.creator_kept
        .filter((x): x is string => typeof x === "string")
        .map((k) => {
          const field = k.slice(k.lastIndexOf(".") + 1);
          return FINDING_FIELD_LABEL[field] ?? field;
        })
    : [];
  return (
    <div className={styles.preview} data-testid="ai-run-preview">
      <p className={styles.previewHead}>
        {changed.length === 0
          ? `AI không đổi trường nào của ${shotId || "shot"}.`
          : `${shotId || "Shot"}: ${changed.length} trường sẽ đổi. Shot về “Chưa duyệt” và vấn đề này được đánh dấu đã sửa khi áp dụng.`}
      </p>
      {changed.length > 0 && (
        <table className={styles.diff} data-testid="ai-run-finding-table">
          <thead>
            <tr>
              <th scope="col">Trường</th>
              <th scope="col">Trước</th>
              <th scope="col">Sau</th>
            </tr>
          </thead>
          <tbody>
            {changed.map((field) => (
              <tr key={field} className={styles.diffChanged}>
                <th scope="row">{FINDING_FIELD_LABEL[field] ?? field}</th>
                <td>{fieldText(field, p.before)}</td>
                <td>{fieldText(field, p.after)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {kept.length > 0 && (
        <p className={styles.previewSub} data-testid="ai-run-finding-kept">
          Bạn đã tự sửa {kept.join(", ")} của shot này nên AI giữ nguyên phần đó, không ghi đè.
        </p>
      )}
    </div>
  );
}

function list(v: unknown): Row[] {
  return Array.isArray(v) ? (v.filter((x) => x && typeof x === "object") as Row[]) : [];
}

function text(v: unknown): string {
  if (Array.isArray(v)) return v.filter((x) => typeof x === "string" && x.trim() !== "").join(", ");
  return typeof v === "string" ? v : "";
}

/**
 * The assets a shot uses as one line: each asset id, then its state in brackets when it names one.
 * Reads the object form `{asset_id, state}` and a plain asset id.
 */
function refsText(v: unknown): string {
  if (!Array.isArray(v)) return "";
  return v
    .map((r) => {
      if (typeof r === "string") return r;
      if (r && typeof r === "object") {
        const ref = r as Row;
        const id = text(ref.asset_id);
        const state = text(ref.state);
        return state === "" ? id : `${id} [${state}]`;
      }
      return "";
    })
    .filter((x) => x !== "")
    .join(", ");
}

/** The states of an asset as "id: description" separated by semicolons, each with its angles when the reply names them. */
function statesText(v: unknown): string {
  return list(v)
    .map((st) => {
      const views = text(st.views) === "" ? "" : ` (góc: ${viewNames(st.views)})`;
      return `${text(st.state_id)}: ${text(st.description)}${views}`;
    })
    .join("; ");
}

/** The size of an asset next to another as "cao bằng 3.5 lần HandBlue"; "" when the reply compares it with nothing. */
function scaleName(v: unknown): string {
  const sc = (v ?? {}) as Row;
  const ref = text(sc.ref);
  return ref === "" ? "" : `cao bằng ${String(sc.ratio)} lần ${ref}`;
}

/** The fixed text on a drawing as "slot: text" lines; "" when the reply has none. */
function contentText(v: unknown): string {
  return list(v)
    .map((c) => `${text(c.slot)}: ${text(c.text)}`)
    .join("; ");
}

/** The layout of a backdrop as its layers, horizon and free cells; "" when the reply has none. */
function layoutText(v: unknown): string {
  const l = (v ?? {}) as Row;
  const layers = list(l.layers);
  if (layers.length === 0) return "";
  const parts = layers.map((x) => `${text(x.layer)} · ${LAYER_LABELS[text(x.layer)] ?? text(x.layer)}: ${text(x.description)}`);
  const zones = Array.isArray(l.free_zones) ? l.free_zones.map((z) => named(ZONE_LABELS, z)).join(", ") : "";
  return `${parts.join("; ")}. Chân trời: ${named(HORIZON_LABELS, l.horizon)}. Vùng trống: ${zones || "không có"}`;
}

/** The Vietnamese name of a closed-list value of an AI reply; the value itself when it is outside the list. */
function named(labels: Record<string, string>, v: unknown): string {
  const value = text(v);
  return labels[value] ?? value;
}

function kindName(v: unknown): string {
  return named(ASSET_KIND_LABELS, v);
}

function tierName(kind: unknown, tier: unknown): string {
  return named(ASSET_TIER_LABELS[text(kind) as StoryboardAssetKind] ?? {}, tier);
}

function closestName(v: unknown): string {
  return named(CLOSEST_VIEW_LABELS, v);
}

function verbName(v: unknown): string {
  return named(INTERACTION_VERB_LABELS, v);
}

function viewNames(v: unknown): string {
  return Array.isArray(v) ? v.map((x) => named(ASSET_VIEW_LABELS, x)).join(", ") : "";
}

/**
 * What applying a run would store, read from the run's preview: the shots of a unit, the asset
 * list, one asset's detail, an asset's drawing, or the review's findings. Only what the Creator needs to judge the
 * reply is shown; the whole reply stays one tab away.
 */
export function StoryboardRunPreview({
  kind,
  preview,
  frameError = "",
}: {
  kind: StoryboardRunKind;
  preview: unknown;
  /** The frame error stored on the shot, shown with a shot fix. */
  frameError?: string;
}) {
  if (kind === "shot_fix") return <ShotFixPreview preview={preview} frameError={frameError} />;
  if (kind === "finding_fix") return <FindingFixPreview preview={preview} />;
  if (kind === "asset_draw") return <AssetDrawPreview preview={preview} />;
  if (kind === "unit") {
    const shots = list(preview);
    return (
      <div className={styles.preview} data-testid="ai-run-preview">
        <p className={styles.previewHead}>{shots.length} shot sẽ được lưu cho unit này, rồi vẽ khung từng shot.</p>
        <ol className={styles.previewList}>
          {shots.map((s) => (
            <li key={String(s.shot_id)}>
              <b>{String(s.shot_id)}</b> · {text(s.shot_purpose) || "(chưa có mục đích)"}
              {text(s.action_summary) && <div className={styles.previewSub}>{text(s.action_summary)}</div>}
              {refsText(s.asset_refs) && <div className={styles.previewSub}>Tài sản: {refsText(s.asset_refs)}</div>}
            </li>
          ))}
        </ol>
      </div>
    );
  }
  if (kind === "assets") {
    const assets = list(preview);
    return (
      <div className={styles.preview} data-testid="ai-run-preview">
        <p className={styles.previewHead}>
          Danh sách gồm {assets.length} tài sản. Tài sản AI bỏ đi mà không shot nào dùng sẽ bị xoá khi áp dụng.
        </p>
        <ul className={styles.previewList}>
          {assets.map((a, i) => (
            <li key={`${String(a.name)}-${i}`}>
              <b>{String(a.name)}</b> · {kindName(a.kind)} · {tierName(a.kind, a.tier)} · {closestName(a.closest_view)}
              {text(a.same_as) && <span className={styles.previewSub}> (giữ {text(a.same_as)})</span>}
              {text(a.type) && (
                <div className={styles.previewSub} data-testid="ai-run-preview-type">
                  Loại: {[text(a.group), text(a.type)].filter((x) => x !== "").join(" · ")}
                  {text(a.parent) && ` · gắn vào ${text(a.parent)}`}
                </div>
              )}
              {text(a.views) && <div className={styles.previewSub}>Góc: {viewNames(a.views)}</div>}
              {scaleName(a.scale) && (
                <div className={styles.previewSub} data-testid="ai-run-preview-scale">
                  Cỡ: {scaleName(a.scale)}
                </div>
              )}
              {(text(a.anchor) !== "" || text(a.facing) !== "") && (
                <div className={styles.previewSub} data-testid="ai-run-preview-place">
                  Điểm đặt: {named(ANCHOR_LABELS, a.anchor) || "chưa có"} · Hướng mặt:{" "}
                  {named(FACING_LABELS, a.facing) || "chưa có"}
                </div>
              )}
              {list(a.interactions).map((i, n) => (
                <div key={n} className={styles.previewSub}>
                  Thao tác: {verbName(i.verb)}
                  {text(i.target) && ` ${text(i.target)}`} bằng {text(i.part)}
                </div>
              ))}
              {text(a.units) && <div className={styles.previewSub}>Unit: {text(a.units)}</div>}
            </li>
          ))}
        </ul>
      </div>
    );
  }
  if (kind === "asset_detail") {
    const d = (preview ?? {}) as Row;
    return (
      <dl className={styles.preview} data-testid="ai-run-preview">
        <dt>Mô tả</dt>
        <dd>{text(d.portrayal)}</dd>
        <dt>Hình dáng</dt>
        <dd data-testid="ai-run-preview-appearance">{text(d.appearance) || "(không có)"}</dd>
        <dt>Màu</dt>
        <dd>{text(d.palette_tokens) || "(không có)"}</dd>
        <dt>Không được gợi</dt>
        <dd>{text(d.must_not_imply) || "(không có)"}</dd>
        <dt>Quy tắc áp dụng</dt>
        <dd data-testid="ai-run-preview-rules">{text(d.visual_rule_refs) || "(không có)"}</dd>
        <dt>Trạng thái</dt>
        <dd data-testid="ai-run-preview-states">{statesText(d.states) || "(không có)"}</dd>
        <dt>Nội dung trên hình</dt>
        <dd data-testid="ai-run-preview-content">{contentText(d.content) || "(không có)"}</dd>
        <dt>Bố cục phông</dt>
        <dd data-testid="ai-run-preview-layout">{layoutText(d.backdrop_layout) || "(không có)"}</dd>
        <dt>Bộ phận cử động</dt>
        <dd data-testid="ai-run-preview-articulation">
          {list(d.articulation).length > 0
            ? list(d.articulation)
                .map((a) => `${text(a.part)} (${text(a.pivot)})`)
                .join(", ")
            : "(không có)"}
        </dd>
      </dl>
    );
  }
  const r = (preview ?? {}) as Row;
  const findings = list(r.findings);
  const notes = text(r.notes);
  return (
    <div className={styles.preview} data-testid="ai-run-preview">
      <p className={styles.previewHead}>
        {findings.length === 0 ? "AI không báo vấn đề nào." : `AI báo ${findings.length} vấn đề.`} Vấn đề cũ của beat này
        mà AI không báo lại sẽ được đánh dấu đã sửa khi áp dụng.
      </p>
      <ul className={styles.previewList}>
        {findings.map((f, i) => (
          <li key={i}>
            <b>{text(f.unit_key)}</b> · {text(f.text)}
            {text(f.fix) && <div className={styles.previewSub}>Gợi ý: {text(f.fix)}</div>}
          </li>
        ))}
      </ul>
      {notes && <p className={styles.previewSub}>Ghi chú: {notes}</p>}
    </div>
  );
}
