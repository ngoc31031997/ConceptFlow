import { useState } from "react";
import {
  describeAiRequest,
  finalQcContentPath,
  reviewFinalQcContent,
  type FinalQcCentralQuestion,
  type FinalQcClaim,
  type FinalQcContentPreview,
  type FinalQcContentReview,
  type FinalQcState,
} from "../../api/client";
import type { FinalQcControls } from "../../hooks/useFinalQc";
import { AiRunDialog, AiRunPill, CHANNEL_LABEL } from "../airun/AiRunDialog";
import { useAiRuns } from "../airun/AiRunsContext";
import { when } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Dialog, Dropdown } from "../ui";
import { aiBlocker, hasCheck } from "./finalQcModel";
import styles from "./finalQc.module.css";

const QUESTION: Record<FinalQcCentralQuestion["verdict"], { text: string; tone: "ok" | "wait" | "bad" }> = {
  answered: { text: "đã trả lời", tone: "ok" },
  partial: { text: "trả lời một phần", tone: "wait" },
  not_answered: { text: "chưa trả lời", tone: "bad" },
};

const CLAIM: Record<FinalQcClaim["verdict"], { text: string; tone: "ok" | "wait" | "bad" }> = {
  match: { text: "khớp", tone: "ok" },
  check: { text: "cần xem", tone: "wait" },
  unsupported: { text: "không có dữ kiện", tone: "bad" },
};

/** The question's verdict and the claims with theirs; read-only, shared by the preview and the applied result. */
function ReviewBody({
  question,
  claims,
  counts,
  testId,
}: {
  question: FinalQcCentralQuestion;
  claims: FinalQcClaim[];
  counts: FinalQcContentReview["counts"];
  testId: string;
}) {
  return (
    <div className={researchStyles.body} data-testid={testId}>
      <div className={styles.sub}>
        <div>
          <span className={chip(QUESTION[question.verdict].tone)}>{QUESTION[question.verdict].text}</span>{" "}
          <strong>Câu hỏi trung tâm:</strong> {question.question}
        </div>
        {question.reason && <span className={researchStyles.hint}>{question.reason}</span>}
        {(question.line_ids ?? []).length > 0 && (
          <span className={researchStyles.hint}>Câu trả lời ở: {(question.line_ids ?? []).join(", ")}</span>
        )}
      </div>
      <p className={researchStyles.hint}>
        {claims.length} claim: {counts.match} khớp · {counts.check} cần xem · {counts.unsupported} không có dữ kiện.
      </p>
      {claims.map((c) => (
        <div key={c.claim_id} className={motionStyles.checkRow} data-testid={`${testId}-claim-${c.claim_id}`}>
          <span className={chip(CLAIM[c.verdict].tone)}>{CLAIM[c.verdict].text}</span>
          <span className={motionStyles.grow}>
            <span className={storyboardStyles.mono}>{c.claim_id}</span> {c.text}{" "}
            <span className={researchStyles.hint}>
              {(c.fact_ids ?? []).length > 0 ? `· ${(c.fact_ids ?? []).join(", ")}` : ""}
              {c.reason ? ` · ${c.reason}` : ""}
            </span>
          </span>
        </div>
      ))}
    </div>
  );
}

/**
 * Block 2 of step 20: the AI reads the narration of the locked script and sets each scientific claim
 * against the research facts. It only suggests; ticking C-01 and C-02 stays with the Creator. Needs
 * an AiRunsProvider above it.
 */
export function FinalQcContentBlock({
  qc,
  state,
  projectId,
  readOnly,
}: {
  qc: FinalQcControls;
  state: FinalQcState;
  projectId: string;
  readOnly: boolean;
}) {
  const ai = useAiRuns();
  const [aiOpen, setAiOpen] = useState(false);
  const [all, setAll] = useState(false);
  const review = state.document?.content_review ?? null;
  const draft = state.status === "draft";
  const blocker = aiBlocker(state);
  const runPath = finalQcContentPath(projectId);
  const claims = review?.claims ?? [];
  const error = qc.errorFor("model");

  return (
    <>
      {state.status !== "empty" && (
        <div className={motionStyles.bar} data-testid="fq-run-bar">
          <span className={researchStyles.hint}>
            AI chỉ đọc chữ (lời đọc và tài liệu nghiên cứu), không xem video. Kênh mặc định: {CHANNEL_LABEL[ai.defaultChannel]}{" "}
            (Cài đặt · Kênh chạy AI).
          </span>
          <span className={motionStyles.grow} />
          {draft && (
            <Dropdown
              aria-label="Model của bước"
              value={state.model}
              options={[
                { value: "", label: `Theo mặc định của bước (${state.default_model || "chưa đặt"})` },
                ...state.models.map((m) => ({
                  value: m.id,
                  label: m.label || m.id,
                  hint: m.local ? "chạy trên máy" : undefined,
                })),
              ]}
              onChange={(m) => void qc.setModel(m)}
              disabled={readOnly || qc.isPending("model") || state.content_running}
              data-testid="fq-model"
            />
          )}
          <AiRunPill runPath={runPath} onOpen={() => setAiOpen(true)} testId="fq-ai-pill" />
          {state.content_running && (
            <span className={chip("run")} data-testid="fq-ai-running">
              AI đang đối chiếu…
            </span>
          )}
          <Button
            variant={review ? "impact" : "run"}
            disabled={readOnly || !draft || blocker !== "" || state.content_running}
            onClick={() => setAiOpen(true)}
            data-testid="fq-ai"
          >
            ▶ {review ? "Chạy lại AI" : "Chạy AI"} · đối chiếu nội dung
          </Button>
        </div>
      )}
      {blocker && state.status !== "empty" && (
        <p className={researchStyles.hint} data-testid="fq-ai-blocker">
          Chưa chạy được AI: {blocker}.
        </p>
      )}
      {error && (
        <p className={researchStyles.error} role="alert" data-testid="fq-model-error">
          {error}
        </p>
      )}
      {review ? (
        <div className={researchStyles.body} data-testid="fq-review">
          <div className={motionStyles.row}>
            <span className={chip("ok")}>Đã áp dụng · {when(review.applied_at)}</span>
            <span className={researchStyles.hint}>
              theo kịch bản v{review.script_version}
              {review.note ? ` · ghi chú: ${review.note}` : ""}
            </span>
            {hasCheck(state, "FQ-AI-STALE") && <span className={chip("wait")}>gợi ý cũ</span>}
          </div>
          <ReviewBody
            question={review.central_question}
            claims={claims.slice(0, 4)}
            counts={review.counts}
            testId="fq-review-body"
          />
          {claims.length > 4 && (
            <div>
              <Button variant="view" onClick={() => setAll(true)} data-testid="fq-review-all">
                Xem toàn bộ {claims.length} claim
              </Button>
            </div>
          )}
        </div>
      ) : (
        state.status !== "empty" && (
          <p className={researchStyles.hint} data-testid="fq-review-none">
            Chưa có gợi ý của AI. Bạn vẫn tick C-01 và C-02 được sau khi tự xem video.
          </p>
        )
      )}
      <Dialog
        open={all}
        onClose={() => setAll(false)}
        title={`${claims.length} claim đối chiếu`}
        size="lg"
        testId="fq-claims-dialog"
        footer={
          <Button variant="ghost" onClick={() => setAll(false)} data-testid="fq-claims-close">
            Đóng
          </Button>
        }
      >
        {review && (
          <ReviewBody question={review.central_question} claims={claims} counts={review.counts} testId="fq-claims-all" />
        )}
      </Dialog>
      <AiRunDialog
        open={aiOpen}
        onClose={() => {
          setAiOpen(false);
          void qc.reload();
        }}
        title="AI đối chiếu nội dung · QC cuối"
        runPath={runPath}
        describe={(note) => describeAiRequest((external) => reviewFinalQcContent(projectId, note, { external }))}
        renderPreview={(p) => {
          const preview = p as FinalQcContentPreview;
          return (
            <ReviewBody
              question={preview.central_question}
              claims={preview.claims ?? []}
              counts={preview.counts}
              testId="fq-run-preview"
            />
          );
        }}
        impact={
          <ul className={storyboardStyles.noticeList}>
            <li>
              Chỉ ghi gợi ý cho C-01 và C-02 (thay gợi ý cũ); kết quả tick của hai mục này không đổi, bạn vẫn tự tick.
            </li>
            <li>AI chỉ nhận chữ và JSON (câu hỏi trung tâm, lời đọc, dữ kiện nghiên cứu), không thấy hình hay nghe tiếng.</li>
            <li>Chưa lưu gì cho tới khi bạn bấm “Áp dụng kết quả”.</li>
          </ul>
        }
        onApplied={qc.reload}
        testId="fq-ai-dialog"
      />
    </>
  );
}
