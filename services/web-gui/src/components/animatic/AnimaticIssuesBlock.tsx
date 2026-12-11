import { useEffect, useState } from "react";
import {
  ANIMATIC_CATEGORIES,
  ANIMATIC_FIX_STEPS,
  ANIMATIC_SEVERITIES,
  animaticReviewRunPath,
  describeAiRequest,
  reviewAnimatic,
  type AnimaticCategory,
  type AnimaticFixStep,
  type AnimaticIssue,
  type AnimaticIssueInput,
  type AnimaticReviewPreview,
  type AnimaticSeverity,
  type AnimaticState,
} from "../../api/client";
import type { AnimaticReviewControls } from "../../hooks/useAnimaticReview";
import { FLOW_VIEW } from "../../utils/flow";
import { AiRunDialog, AiRunPill } from "../airun/AiRunDialog";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Dialog, Dropdown, FormField, Select, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import {
  CATEGORY_LABELS,
  SEVERITY_LABELS,
  defaultSelection,
  filteredReviewReply,
  issueRowId,
  reviewBlocker,
  type ReviewSelection,
} from "./animaticModel";
import styles from "./animatic.module.css";

/** The props of AnimaticIssuesBlock. */
export interface AnimaticIssuesBlockProps {
  animatic: AnimaticReviewControls;
  state: AnimaticState;
  projectId: string;
  readOnly: boolean;
  /** Opens the screen of an earlier step where an issue is fixed. */
  onOpenStep: (step: AnimaticFixStep) => void;
}

/** The name of a step of the 21-step flow, for "Mở bước n" and the fix-step choice. */
function stepName(step: number): string {
  return FLOW_VIEW[step - 1]?.label ?? `Bước ${step}`;
}

/**
 * Block 3 of step 14: the summary of the animatic, the run bar (model, "AI rà animatic" with
 * its AI run, "+ Thêm vấn đề") and the issues table. Each issue can be edited, deleted after a
 * confirmation, and opens the step where it is fixed.
 */
export function AnimaticIssuesBlock({
  animatic,
  state,
  projectId,
  readOnly,
  onOpenStep,
}: AnimaticIssuesBlockProps) {
  const [aiOpen, setAiOpen] = useState(false);
  const [editing, setEditing] = useState<AnimaticIssue | "new" | null>(null);
  const [deleting, setDeleting] = useState<AnimaticIssue | null>(null);
  const [summaryOpen, setSummaryOpen] = useState(false);
  const [selection, setSelection] = useState<{ key: string; value: ReviewSelection } | null>(null);
  const draft = state.status === "draft";
  const canEdit = draft && !readOnly;
  const built = state.document?.animatic ?? null;
  const issues = state.document?.issues ?? [];
  const currentSummary = built?.summary ?? "";
  const blocker = reviewBlocker(state);
  const runPath = animaticReviewRunPath(projectId);
  const shotIds = (built?.shots ?? []).map((s) => s.shot_id);
  const modelOptions = [
    { value: "", label: `Theo mặc định của bước (${state.default_model || "chưa đặt"})` },
    ...state.models.map((m) => ({
      value: m.id,
      label: m.label || m.id,
      hint: m.local ? "chạy trên máy" : undefined,
    })),
  ];

  /** The Creator's choice on a preview; a new preview (another run or reply) starts from its default. */
  function selectionOf(preview: AnimaticReviewPreview): ReviewSelection {
    const key = JSON.stringify(preview);
    return selection?.key === key ? selection.value : defaultSelection(preview);
  }

  function choose(preview: AnimaticReviewPreview, value: ReviewSelection) {
    setSelection({ key: JSON.stringify(preview), value });
  }

  async function confirmDelete() {
    if (!deleting) return;
    const ok = await animatic.deleteIssue(deleting.issue_id);
    if (ok) setDeleting(null);
  }

  return (
    <>
      <div className={styles.summary} data-testid="an-summary">
        <div className={motionStyles.row}>
          <strong>Tóm tắt animatic</strong>
          <span className={motionStyles.grow} />
          <Button
            variant="primary"
            disabled={!canEdit || !built}
            title={built ? undefined : "Dựng animatic trước khi viết tóm tắt."}
            onClick={() => setSummaryOpen(true)}
            data-testid="an-summary-edit"
          >
            Sửa tóm tắt
          </Button>
        </div>
        <p className={researchStyles.hint} data-testid="an-summary-text">
          {built ? currentSummary || "Chưa có tóm tắt." : "Chưa có animatic để tóm tắt."}
        </p>
      </div>
      <div className={motionStyles.bar} data-testid="an-review-bar">
        <Dropdown
          aria-label="Model của bước"
          value={state.model}
          options={modelOptions}
          onChange={(m) => void animatic.setModel(m)}
          disabled={readOnly || !draft || animatic.isPending("model")}
          data-testid="an-model"
        />
        <span className={motionStyles.grow} />
        <AiRunPill runPath={runPath} onOpen={() => setAiOpen(true)} testId="an-review-pill" />
        <Button
          variant="primary"
          disabled={!canEdit}
          onClick={() => setEditing("new")}
          data-testid="an-issue-add"
        >
          + Thêm vấn đề
        </Button>
        <Button
          variant="run"
          disabled={readOnly || blocker !== ""}
          onClick={() => setAiOpen(true)}
          data-testid="an-review"
        >
          AI rà animatic
        </Button>
      </div>
      {blocker && draft && (
        <p className={researchStyles.hint} data-testid="an-review-blocker">
          {blocker}
        </p>
      )}
      {animatic.errorFor("model") && (
        <p className={researchStyles.error} role="alert">
          {animatic.errorFor("model")}
        </p>
      )}
      {issues.length === 0 ? (
        <p className={researchStyles.hint} data-testid="an-issues-empty">
          Chưa có vấn đề. Ghi tay hoặc nhờ AI rà animatic.
        </p>
      ) : (
        <div className={researchStyles.scroll}>
          <table className={researchStyles.table} data-testid="an-issues">
            <thead>
              <tr>
                <th>ID</th>
                <th>Mức</th>
                <th>Loại</th>
                <th>Shot</th>
                <th>Mô tả</th>
                <th>Đề xuất</th>
                <th>Trạng thái</th>
                <th aria-label="Thao tác" />
              </tr>
            </thead>
            <tbody>
              {issues.map((issue) => (
                <IssueRow
                  key={issue.issue_id}
                  issue={issue}
                  canEdit={canEdit}
                  deleteError={animatic.errorFor(`delete:${issue.issue_id}`)}
                  onEdit={() => setEditing(issue)}
                  onDelete={() => setDeleting(issue)}
                  onOpenStep={onOpenStep}
                />
              ))}
            </tbody>
          </table>
        </div>
      )}
      <IssueDialog
        issue={editing}
        shotIds={shotIds}
        onClose={() => setEditing(null)}
        onAdd={animatic.addIssue}
        onUpdate={animatic.updateIssue}
      />
      <SummaryDialog
        open={summaryOpen}
        summary={currentSummary}
        onClose={() => setSummaryOpen(false)}
        onSave={animatic.saveSummary}
      />
      <Dialog
        open={deleting !== null}
        onClose={() => setDeleting(null)}
        title={`Xoá vấn đề ${deleting?.issue_id ?? ""}?`}
        hasInput={false}
        size="sm"
        testId="an-issue-delete-dialog"
        footer={
          <>
            <Button
              variant="ghost"
              onClick={() => setDeleting(null)}
              data-testid="an-issue-delete-cancel"
            >
              Huỷ
            </Button>
            <Button
              variant="danger"
              disabled={!!deleting && animatic.isPending(`delete:${deleting.issue_id}`)}
              onClick={() => void confirmDelete()}
              data-testid="an-issue-delete-confirm"
            >
              Xoá vấn đề
            </Button>
          </>
        }
      >
        {deleting && (
          <div className={storyboardStyles.notice}>
            <strong>Ảnh hưởng:</strong>
            <ul className={storyboardStyles.noticeList}>
              <li>
                Bỏ {deleting.issue_id} “{deleting.description}” khỏi bản nháp; không khôi phục được.
              </li>
              <li>Các vấn đề khác và animatic giữ nguyên.</li>
            </ul>
          </div>
        )}
        {deleting && animatic.errorFor(`delete:${deleting.issue_id}`) && (
          <p className={researchStyles.error} role="alert" data-testid="an-issue-delete-error">
            {animatic.errorFor(`delete:${deleting.issue_id}`)}
          </p>
        )}
      </Dialog>
      <AiRunDialog
        open={aiOpen}
        onClose={() => setAiOpen(false)}
        title="AI rà animatic"
        runPath={runPath}
        describe={(note) =>
          describeAiRequest((external) => reviewAnimatic(projectId, note, { external }))
        }
        impact={
          <p className={researchStyles.hint} data-testid="an-review-impact">
            AI đọc storyboard, motion-spec, lời đọc và thời điểm từng câu trong animatic (không xem
            video) rồi đề xuất vấn đề theo shot và tóm tắt mới. Bạn chọn đề xuất muốn áp dụng; vấn
            đề đang có giữ nguyên.
          </p>
        }
        renderPreview={(p) => {
          const preview = p as AnimaticReviewPreview;
          return (
            <ReviewPreview
              preview={preview}
              selection={selectionOf(preview)}
              currentSummary={currentSummary}
              onChange={(value) => choose(preview, value)}
            />
          );
        }}
        replyBeforeApply={(run) => {
          const preview = run.preview as AnimaticReviewPreview;
          return filteredReviewReply(preview, selectionOf(preview), currentSummary);
        }}
        onApplied={animatic.reload}
        testId="an-review-dialog"
      />
    </>
  );
}

interface IssueRowProps {
  issue: AnimaticIssue;
  canEdit: boolean;
  deleteError: string | null;
  onEdit: () => void;
  onDelete: () => void;
  onOpenStep: (step: AnimaticFixStep) => void;
}

/** One row of the issues table, with "Mở bước n ở <shot>" when the issue names its fix step. */
function IssueRow({ issue, canEdit, deleteError, onEdit, onDelete, onOpenStep }: IssueRowProps) {
  const open = issue.status === "open";
  const testId = `an-issue-${issue.issue_id}`;
  return (
    <tr id={issueRowId(issue.issue_id)} data-testid={testId}>
      <td className={storyboardStyles.mono}>{issue.issue_id}</td>
      <td>
        <span
          className={`${researchStyles.chip} ${issue.severity === "major" ? storyboardStyles.tagBad : researchStyles.chipWait}`}
        >
          {SEVERITY_LABELS[issue.severity]}
        </span>
      </td>
      <td>{CATEGORY_LABELS[issue.category]}</td>
      <td className={storyboardStyles.mono}>{issue.shot_ids.join(", ")}</td>
      <td>{issue.description}</td>
      <td>{issue.recommended_action}</td>
      <td>
        <span
          className={`${researchStyles.chip} ${open ? researchStyles.chipWait : researchStyles.chipOk}`}
          data-testid={`${testId}-status`}
        >
          {open ? "mở" : "đã xử lý"}
        </span>
      </td>
      <td>
        <div className={motionStyles.row}>
          {issue.fix_step !== null && (
            <Button
              variant="view"
              title={`Bước ${issue.fix_step} · ${stepName(issue.fix_step)}`}
              onClick={() => issue.fix_step !== null && onOpenStep(issue.fix_step)}
              data-testid={`${testId}-open-step`}
            >
              Mở bước {issue.fix_step} ở {issue.shot_ids.join(", ")}
            </Button>
          )}
          <Button
            variant="primary"
            disabled={!canEdit}
            onClick={onEdit}
            data-testid={`${testId}-edit`}
          >
            Sửa
          </Button>
          <Button
            variant="dangerGhost"
            disabled={!canEdit}
            onClick={onDelete}
            data-testid={`${testId}-delete`}
          >
            Xoá
          </Button>
        </div>
        {deleteError && (
          <p className={researchStyles.error} role="alert">
            {deleteError}
          </p>
        )}
      </td>
    </tr>
  );
}

interface IssueForm {
  severity: AnimaticSeverity;
  category: AnimaticCategory;
  shot_ids: string[];
  description: string;
  recommended_action: string;
  fix_step: AnimaticFixStep | null;
  status: AnimaticIssue["status"];
}

const EMPTY_FORM: IssueForm = {
  severity: "major",
  category: "clarity",
  shot_ids: [],
  description: "",
  recommended_action: "",
  fix_step: null,
  status: "open",
};

/** The value of the fix-step select for "no step named". */
const NO_FIX_STEP = "";

interface IssueDialogProps {
  /** "new" adds an issue; an issue edits it; null keeps the dialog closed. */
  issue: AnimaticIssue | "new" | null;
  /** The shots of the animatic the issue can name. */
  shotIds: string[];
  onClose: () => void;
  onAdd: (issue: AnimaticIssueInput) => Promise<void>;
  onUpdate: (
    issueId: string,
    issue: AnimaticIssueInput & { status: AnimaticIssue["status"] },
  ) => Promise<void>;
}

/** "Thêm vấn đề" / "Sửa vấn đề ANI-nnn": the issue's fields, and its status when editing. */
function IssueDialog({ issue, shotIds, onClose, onAdd, onUpdate }: IssueDialogProps) {
  const [form, setForm] = useState<IssueForm>(EMPTY_FORM);
  const editing = issue !== null && issue !== "new" ? issue : null;

  // Opening fills the form from the issue, or empties it for a new one.
  useEffect(() => {
    if (issue === null) return;
    setForm(issue === "new" ? EMPTY_FORM : { ...issue, shot_ids: [...issue.shot_ids] });
  }, [issue]);

  // Shots an issue already names stay choosable even when the animatic no longer has them.
  const choices = [...shotIds, ...form.shot_ids.filter((s) => !shotIds.includes(s))];
  const set = <K extends keyof IssueForm>(key: K, value: IssueForm[K]) =>
    setForm((f) => ({ ...f, [key]: value }));
  const toggleShot = (shot: string) =>
    set(
      "shot_ids",
      form.shot_ids.includes(shot)
        ? form.shot_ids.filter((s) => s !== shot)
        : choices.filter((s) => s === shot || form.shot_ids.includes(s)),
    );
  const complete =
    form.shot_ids.length > 0 &&
    form.description.trim() !== "" &&
    form.recommended_action.trim() !== "";

  async function save() {
    const fields: AnimaticIssueInput = {
      severity: form.severity,
      category: form.category,
      shot_ids: form.shot_ids,
      description: form.description.trim(),
      recommended_action: form.recommended_action.trim(),
      fix_step: form.fix_step,
    };
    if (editing) await onUpdate(editing.issue_id, { ...fields, status: form.status });
    else await onAdd(fields);
  }

  return (
    <FormDialog
      open={issue !== null}
      onClose={onClose}
      title={editing ? `Sửa vấn đề ${editing.issue_id}` : "Thêm vấn đề"}
      confirmLabel="Lưu"
      confirmDisabled={!complete}
      onConfirm={save}
      size="lg"
      testId="an-issue-dialog"
    >
      <div className={styles.form}>
        <FormField label="Mức">
          <Select
            value={form.severity}
            onChange={(e) => set("severity", e.target.value as AnimaticSeverity)}
            data-testid="an-issue-severity"
          >
            {ANIMATIC_SEVERITIES.map((s) => (
              <option key={s} value={s}>
                {SEVERITY_LABELS[s]}
              </option>
            ))}
          </Select>
        </FormField>
        <FormField label="Loại">
          <Select
            value={form.category}
            onChange={(e) => set("category", e.target.value as AnimaticCategory)}
            data-testid="an-issue-category"
          >
            {ANIMATIC_CATEGORIES.map((c) => (
              <option key={c} value={c}>
                {CATEGORY_LABELS[c]}
              </option>
            ))}
          </Select>
        </FormField>
        <FormField label="Sửa ở bước">
          <Select
            value={form.fix_step === null ? NO_FIX_STEP : String(form.fix_step)}
            onChange={(e) =>
              set(
                "fix_step",
                e.target.value === NO_FIX_STEP ? null : (Number(e.target.value) as AnimaticFixStep),
              )
            }
            data-testid="an-issue-fix-step"
          >
            <option value={NO_FIX_STEP}>Không chỉ bước</option>
            {ANIMATIC_FIX_STEPS.map((n) => (
              <option key={n} value={String(n)}>
                Bước {n} · {stepName(n)}
              </option>
            ))}
          </Select>
        </FormField>
        {editing && (
          <FormField label="Trạng thái">
            <Select
              value={form.status}
              onChange={(e) => set("status", e.target.value as AnimaticIssue["status"])}
              data-testid="an-issue-status"
            >
              <option value="open">mở</option>
              <option value="resolved">đã xử lý</option>
            </Select>
          </FormField>
        )}
      </div>
      <fieldset className={styles.shotPick} data-testid="an-issue-shots">
        <legend>Shot</legend>
        {choices.length === 0 ? (
          <span className={researchStyles.hint}>
            Chưa có shot để chọn: dựng animatic trước khi ghi vấn đề.
          </span>
        ) : (
          choices.map((shot) => (
            <label key={shot} className={styles.check}>
              <input
                type="checkbox"
                checked={form.shot_ids.includes(shot)}
                onChange={() => toggleShot(shot)}
                data-testid={`an-issue-shot-${shot}`}
              />
              <span className={storyboardStyles.mono}>{shot}</span>
            </label>
          ))
        )}
      </fieldset>
      <FormField label="Mô tả">
        <TextArea
          value={form.description}
          onChange={(e) => set("description", e.target.value)}
          rows={3}
          data-testid="an-issue-description"
        />
      </FormField>
      <FormField label="Cách sửa đề xuất">
        <TextArea
          value={form.recommended_action}
          onChange={(e) => set("recommended_action", e.target.value)}
          rows={3}
          data-testid="an-issue-action"
        />
      </FormField>
      {!complete && (
        <p className={researchStyles.hint}>Chọn ít nhất một shot, viết mô tả và cách sửa.</p>
      )}
    </FormDialog>
  );
}

interface SummaryDialogProps {
  open: boolean;
  summary: string;
  onClose: () => void;
  onSave: (summary: string) => Promise<void>;
}

/** "Sửa tóm tắt animatic": the summary of the animatic the draft uses. */
function SummaryDialog({ open, summary, onClose, onSave }: SummaryDialogProps) {
  const [text, setText] = useState(summary);
  useEffect(() => {
    if (open) setText(summary);
    // Only on opening, so a refresh behind the dialog keeps what is being typed.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);
  return (
    <FormDialog
      open={open}
      onClose={onClose}
      title="Sửa tóm tắt animatic"
      confirmLabel="Lưu"
      confirmDisabled={text.trim() === ""}
      onConfirm={() => onSave(text.trim())}
      testId="an-summary-dialog"
    >
      <FormField label="Tóm tắt">
        <TextArea
          value={text}
          onChange={(e) => setText(e.target.value)}
          rows={5}
          data-testid="an-summary-input"
        />
      </FormField>
    </FormDialog>
  );
}

interface ReviewPreviewProps {
  preview: AnimaticReviewPreview;
  selection: ReviewSelection;
  currentSummary: string;
  onChange: (selection: ReviewSelection) => void;
}

/**
 * "Xem đề xuất của AI": each proposed issue with a checkbox (one naming a shot the motion-spec
 * does not have is flagged and starts unchecked) and the new summary with "Dùng tóm tắt mới".
 * Only what is checked is stored when the run is applied.
 */
function ReviewPreview({ preview, selection, currentSummary, onChange }: ReviewPreviewProps) {
  const noSummary = currentSummary.trim() === "";
  const chosenCount = selection.chosen.filter(Boolean).length;
  const toggle = (i: number) =>
    onChange({ ...selection, chosen: selection.chosen.map((c, j) => (j === i ? !c : c)) });
  return (
    <div className={styles.proposal} data-testid="an-review-preview">
      <p className={researchStyles.hint}>
        Chọn đề xuất muốn áp dụng; bỏ chọn thì không thêm. Đã chọn {chosenCount}/
        {preview.issues.length} vấn đề.
      </p>
      {preview.issues.length === 0 && (
        <p className={researchStyles.hint} data-testid="an-review-preview-none">
          AI không đề xuất vấn đề mới.
        </p>
      )}
      {preview.issues.map((issue, i) => {
        const unknown = issue.unknown_shots ?? [];
        return (
          <label key={i} className={styles.prop} data-testid={`an-review-item-${i}`}>
            <input
              type="checkbox"
              checked={selection.chosen[i] ?? false}
              onChange={() => toggle(i)}
              data-testid={`an-review-item-${i}-check`}
            />
            <span>
              <strong>
                {SEVERITY_LABELS[issue.severity]} · {CATEGORY_LABELS[issue.category]} ·{" "}
                <span className={storyboardStyles.mono}>{issue.shot_ids.join(", ")}</span>
                {issue.fix_step !== null && ` · sửa ở bước ${issue.fix_step}`}
              </strong>
              {unknown.length > 0 && (
                <span
                  className={`${researchStyles.chip} ${researchStyles.chipWait} ${styles.propFlag}`}
                  data-testid={`an-review-item-${i}-unknown`}
                >
                  shot không có: {unknown.join(", ")}
                </span>
              )}
              <br />
              {issue.description}
              <br />
              <span className={researchStyles.hint}>Cách sửa: {issue.recommended_action}</span>
            </span>
          </label>
        );
      })}
      <label className={styles.prop} data-testid="an-review-summary">
        <input
          type="checkbox"
          checked={selection.useSummary || noSummary}
          disabled={noSummary}
          onChange={() => onChange({ ...selection, useSummary: !selection.useSummary })}
          data-testid="an-review-summary-check"
        />
        <span>
          <strong>Dùng tóm tắt mới</strong>
          <br />
          {preview.summary}
          {noSummary ? (
            <>
              <br />
              <span className={researchStyles.hint} data-testid="an-review-summary-forced">
                Animatic chưa có tóm tắt nên tóm tắt mới luôn được dùng.
              </span>
            </>
          ) : (
            <>
              <br />
              <span className={researchStyles.hint}>Tóm tắt đang có: {currentSummary}</span>
            </>
          )}
        </span>
      </label>
    </div>
  );
}
