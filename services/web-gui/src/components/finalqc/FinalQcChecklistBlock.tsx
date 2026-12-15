import { useState, type ReactNode } from "react";
import type {
  FinalQcContentReview,
  FinalQcItem,
  FinalQcIssueFields,
  FinalQcResult,
  FinalQcState,
} from "../../api/client";
import type { FinalQcControls } from "../../hooks/useFinalQc";
import { seconds } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { FinalQcIssueForm } from "./FinalQcIssueForm";
import {
  GROUPS,
  busy,
  emptyIssueFields,
  factsText,
  issueFieldsValid,
  itemElementId,
  itemsOf,
  outdated,
  seekFinalVideo,
} from "./finalQcModel";
import styles from "./finalQc.module.css";

const RESULT: Record<FinalQcResult, { text: string; tone: "ok" | "wait" | "bad" | "todo" }> = {
  pass: { text: "Đạt", tone: "ok" },
  accepted: { text: "Đạt kèm ghi chú", tone: "ok" },
  fail: { text: "Không đạt", tone: "bad" },
  pending: { text: "chờ", tone: "wait" },
};

const KIND = { machine: "máy kiểm", ai: "AI gợi ý", creator: "Creator tick" } as const;

interface Transition {
  from: string;
  to: string;
  type: string;
  at_seconds: number;
  duration_seconds: number;
}

interface Clarity {
  line_id: string;
  start_seconds: number;
  diff_lu: number | null;
}

/** The list under `key` of an item's evidence, when it is one. */
function listOf<T>(item: FinalQcItem, key: string): T[] {
  const v = item.evidence?.[key];
  return Array.isArray(v) ? (v as T[]) : [];
}

const textOf = (item: FinalQcItem, key: string): string => {
  const v = item.evidence?.[key];
  return typeof v === "string" ? v : "";
};

/** What the Creator sees under an item before ticking it. */
function Evidence({ item, review }: { item: FinalQcItem; review: FinalQcContentReview | null }): ReactNode {
  if (item.item_id === "C-01") {
    const objectives = listOf<string>(item, "learning_objectives");
    return (
      <div className={styles.sub} data-testid="fq-evidence-C-01">
        <span>
          <strong>Câu hỏi:</strong> {textOf(item, "question") || "—"}
        </span>
        <span>
          <strong>Câu trả lời cốt lõi:</strong> {textOf(item, "payoff") || "—"}
        </span>
        {objectives.length > 0 && <span className={researchStyles.hint}>Mục tiêu học: {objectives.join("; ")}</span>}
        {review && (
          <span className={researchStyles.hint} data-testid="fq-suggest-C-01">
            AI gợi ý: {review.central_question.verdict === "answered" ? "đã trả lời" : review.central_question.verdict === "partial" ? "trả lời một phần" : "chưa trả lời"}
            {review.central_question.reason ? ` · ${review.central_question.reason}` : ""}
          </span>
        )}
      </div>
    );
  }
  if (item.item_id === "C-02" && review) {
    const claims = review.claims ?? [];
    const look = claims.filter((c) => c.verdict !== "match");
    return (
      <div className={styles.sub} data-testid="fq-suggest-C-02">
        <span className={researchStyles.hint}>
          AI đối chiếu {claims.length} claim: {review.counts.match} khớp, {look.length} cần bạn xem. Đây chỉ là gợi ý; tick khi đã đọc.
        </span>
        {look.map((c) => (
          <span key={c.claim_id}>
            <span className={chip("wait")}>{c.verdict === "check" ? "cần xem" : "không có dữ kiện"}</span>{" "}
            <span className={storyboardStyles.mono}>{c.claim_id}</span> {c.text}
            {c.reason ? <span className={researchStyles.hint}> · {c.reason}</span> : null}
          </span>
        ))}
      </div>
    );
  }
  if (item.item_id === "P-03") {
    const transitions = listOf<Transition>(item, "transitions");
    return (
      <div className={styles.sub} data-testid="fq-evidence-P-03">
        {transitions.length === 0 ? (
          <span className={researchStyles.hint}>Timeline không có chuyển cảnh fade hay dissolve.</span>
        ) : (
          transitions.map((t, i) => (
            <span key={i} className={motionStyles.row}>
              <span className={storyboardStyles.mono}>
                {t.from} → {t.to}
              </span>
              <span className={researchStyles.hint}>
                {t.type} · {seconds(t.duration_seconds)} · ở {seconds(t.at_seconds)}
              </span>
              <Button variant="view" onClick={() => seekFinalVideo(t.at_seconds)} data-testid={`fq-seek-P-03-${i}`}>
                Đến {seconds(t.at_seconds)}
              </Button>
            </span>
          ))
        )}
      </div>
    );
  }
  if (item.item_id === "A-01") {
    const clarity = listOf<Clarity>(item, "clarity").slice(0, 5);
    return (
      <div className={styles.sub} data-testid="fq-evidence-A-01">
        {clarity.length === 0 ? (
          <span className={researchStyles.hint}>Bản mix không có số đo độ rõ của lời đọc.</span>
        ) : (
          <>
            <span className={researchStyles.hint}>Câu lời đọc át nhất trước (lời đọc cao hơn nền bao nhiêu LU):</span>
            {clarity.map((c) => (
              <span key={c.line_id} className={motionStyles.row}>
                <span className={storyboardStyles.mono}>{c.line_id}</span>
                <span className={researchStyles.hint}>
                  {c.diff_lu === null ? "không đo được" : `${c.diff_lu.toLocaleString("vi-VN", { maximumFractionDigits: 1 })} LU`}
                </span>
                <Button variant="view" onClick={() => seekFinalVideo(c.start_seconds)} data-testid={`fq-seek-A-01-${c.line_id}`}>
                  Đến {seconds(c.start_seconds)}
                </Button>
              </span>
            ))}
          </>
        )}
      </div>
    );
  }
  return null;
}

/**
 * One checklist item: a mark for the machine's, a checkbox for the Creator's. A machine item that
 * fails can be accepted with a note, and the acceptance taken back.
 */
function ItemRow({
  qc,
  state,
  item,
  locked,
  onFail,
  onAccept,
}: {
  qc: FinalQcControls;
  state: FinalQcState;
  item: FinalQcItem;
  /** Nothing of the draft may be written now. */
  locked: boolean;
  onFail: (item: FinalQcItem) => void;
  onAccept: (item: FinalQcItem) => void;
}) {
  const review = state.document?.content_review ?? null;
  const id = item.item_id;
  const machine = item.kind === "machine";
  const suggested = item.kind === "ai" && item.result === "pending" && !!review;
  const result = RESULT[item.result];
  const waiting = machine && item.result === "pending";
  const measured = factsText(item.measured);
  const expected = factsText(item.expected);
  const error = qc.errorFor(`tick:${id}`);
  const ticked = item.result === "pass" || item.result === "accepted";

  return (
    <div
      id={itemElementId(id)}
      className={`${styles.item} ${item.result === "fail" ? styles.itemFail : suggested ? styles.itemSuggest : ""}`}
      data-testid={`fq-item-${id}`}
    >
      <div className={styles.tick}>
        {machine ? (
          <span aria-hidden="true">{ticked ? "✓" : item.result === "fail" ? "✕" : "–"}</span>
        ) : (
          <input
            type="checkbox"
            checked={ticked}
            disabled={locked || qc.isPending(`tick:${id}`)}
            onChange={(e) => void qc.tick(id, e.target.checked ? "pass" : "pending")}
            aria-label={`Đã kiểm ${id}`}
            data-testid={`fq-tick-${id}`}
          />
        )}
      </div>
      <div>
        <div>
          <span className={storyboardStyles.mono}>{id}</span> {item.text}{" "}
          {!item.required && <span className={chip("todo")}>không bắt buộc</span>}
        </div>
        {machine && (measured || expected) && (
          <div className={researchStyles.hint} data-testid={`fq-measured-${id}`}>
            {measured && <>Đo được: {measured}</>}
            {measured && expected && " · "}
            {expected && <>Yêu cầu: {expected}</>}
          </div>
        )}
        {machine && item.message && (
          <div className={item.result === "accepted" ? researchStyles.hint : researchStyles.error} data-testid={`fq-message-${id}`}>
            {item.message}
          </div>
        )}
        {item.note && (
          <div className={researchStyles.hint} data-testid={`fq-note-${id}`}>
            Ghi chú: {item.note}
          </div>
        )}
        <Evidence item={item} review={review} />
        {error && (
          <span className={researchStyles.error} role="alert" data-testid={`fq-tick-error-${id}`}>
            {error}
          </span>
        )}
      </div>
      <div className={styles.chips}>
        <span className={chip("todo")}>{KIND[item.kind]}</span>
        <span className={chip(suggested ? "run" : result.tone)} data-testid={`fq-result-${id}`}>
          {suggested ? "gợi ý · chờ tick" : waiting ? "chưa đo" : result.text}
        </span>
        {!machine && (
          <Button
            variant="ghost"
            disabled={locked || qc.isPending(`tick:${id}`) || item.result === "fail"}
            onClick={() => onFail(item)}
            data-testid={`fq-fail-${id}`}
          >
            Không đạt
          </Button>
        )}
        {machine && item.result === "fail" && (
          <Button variant="ghost" disabled={locked} onClick={() => onAccept(item)} data-testid={`fq-accept-${id}`}>
            Chấp nhận…
          </Button>
        )}
        {machine && item.result === "accepted" && (
          <Button
            variant="ghost"
            disabled={locked}
            loading={qc.isPending(`tick:${id}`)}
            onClick={() => void qc.unacceptItem(id)}
            data-testid={`fq-unaccept-${id}`}
          >
            Bỏ chấp nhận
          </Button>
        )}
      </div>
    </div>
  );
}

/** Dialog that marks an item as failed and writes the issue that says where to fix it. */
function FailDialog({ qc, item, onClose }: { qc: FinalQcControls; item: FinalQcItem; onClose: () => void }) {
  const [note, setNote] = useState(item.note);
  const [fields, setFields] = useState<FinalQcIssueFields>(emptyIssueFields());
  return (
    <FormDialog
      open
      onClose={onClose}
      title={`${item.item_id} không đạt`}
      confirmLabel="Ghi không đạt và vấn đề"
      confirmDisabled={!issueFieldsValid(fields)}
      onConfirm={() => qc.failItem(item.item_id, note.trim(), fields)}
      size="lg"
      testId="fq-fail-dialog"
    >
      <p>{item.text}</p>
      <FinalQcIssueForm fields={fields} onChange={setFields} note={note} onNote={setNote} noteLabel="Ghi chú cho mục" testPrefix="fq-fail" />
      <p className={storyboardStyles.notice}>
        <strong>Ảnh hưởng:</strong> mục về “Không đạt” và vấn đề mới được ghi, nối với mục này. Vấn đề còn mở thì QC không đạt
        và bước 21 khoá. Sửa xong ở bước được chọn, quay lại đánh dấu “đã xử lý” rồi tick lại mục.
      </p>
    </FormDialog>
  );
}

/** Dialog that accepts a failing machine item with the Creator's note. */
function AcceptDialog({ qc, item, onClose }: { qc: FinalQcControls; item: FinalQcItem; onClose: () => void }) {
  const [note, setNote] = useState("");
  const measured = factsText(item.measured);
  const expected = factsText(item.expected);
  return (
    <FormDialog
      open
      onClose={onClose}
      title={`Chấp nhận ${item.item_id} kèm ghi chú`}
      confirmLabel="Chấp nhận"
      confirmDisabled={note.trim() === ""}
      onConfirm={() => qc.acceptItem(item.item_id, note.trim())}
      hasInput
      size="md"
      testId="fq-accept-dialog"
    >
      <p>{item.text}</p>
      {(measured || expected) && (
        <p className={researchStyles.hint}>
          {measured && <>Đo được: {measured}</>}
          {measured && expected && " · "}
          {expected && <>Yêu cầu: {expected}</>}
        </p>
      )}
      {item.message && <p className={researchStyles.error}>{item.message}</p>}
      <label className={styles.field} htmlFor="fq-accept-item-note">
        Ghi chú (bắt buộc)
        <TextArea
          id="fq-accept-item-note"
          value={note}
          rows={3}
          onChange={(e) => setNote(e.target.value)}
          data-testid="fq-accept-item-note"
        />
      </label>
      <ul className={storyboardStyles.noticeList}>
        <li>Mục thành “Đạt kèm ghi chú”; vấn đề máy của mục (nếu có) chuyển “chấp nhận kèm ghi chú”.</li>
        <li>Ghi chú đi vào final-qc.json và final-qc-report.md.</li>
        <li>Đo lại ra kết quả khác hoặc video cuối đổi thì mục về “Không đạt”.</li>
      </ul>
    </FormDialog>
  );
}

/** Block 3 of step 20: the four groups of the checklist. */
export function FinalQcChecklistBlock({
  qc,
  state,
  readOnly,
}: {
  qc: FinalQcControls;
  state: FinalQcState;
  readOnly: boolean;
}) {
  const [failing, setFailing] = useState<FinalQcItem | null>(null);
  const [accepting, setAccepting] = useState<FinalQcItem | null>(null);
  const draft = state.status === "draft";
  const locked = readOnly || !draft || busy(state) || outdated(state);
  const spec = state.platform_spec;

  if (!state.document) return null;
  return (
    <>
      {GROUPS.map(({ id, title }) => {
        const items = itemsOf(state, id);
        const ok = items.filter((i) => i.result === "pass" || i.result === "accepted").length;
        return (
          <div key={id} className={styles.group} data-testid={`fq-group-${id}`}>
            <div className={styles.groupHead}>
              <h4>{title}</h4>
              <span className={chip(ok === items.length ? "ok" : "wait")}>
                {ok}/{items.length} đạt
              </span>
            </div>
            {items.map((item) => (
              <ItemRow
                key={item.item_id}
                qc={qc}
                state={state}
                item={item}
                locked={locked}
                onFail={setFailing}
                onAccept={setAccepting}
              />
            ))}
          </div>
        );
      })}
      {spec && (
        <p className={researchStyles.hint} data-testid="fq-spec">
          Nền tảng: {spec.platform === "youtube" ? "YouTube" : spec.platform} · {spec.width}×{spec.height} · {spec.fps} fps (
          {spec.render_quality}) · {spec.video_codec}/{spec.audio_codec} {spec.audio_sample_rate} Hz · độ to{" "}
          {spec.loudness_target_lufs.toLocaleString("vi-VN")} LUFS ± {spec.loudness_tolerance_lu.toLocaleString("vi-VN")} LU
          · true peak ≤ {spec.true_peak_max_dbtp.toLocaleString("vi-VN")} dBTP
          {spec.format_name ? ` · định dạng “${spec.format_name}”` : ""}. Đổi ở Cài đặt dự án. Quyền sử dụng tài nguyên hình
          (sổ quyền) chưa được kiểm ở bước này; chỉ giấy phép audio của bước 19 được kiểm ở A-04.
        </p>
      )}
      {failing && <FailDialog qc={qc} item={failing} onClose={() => setFailing(null)} />}
      {accepting && <AcceptDialog qc={qc} item={accepting} onClose={() => setAccepting(null)} />}
    </>
  );
}
