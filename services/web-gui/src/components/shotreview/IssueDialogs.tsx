import { useState } from "react";
import type { ShotIssueFields, ShotIssueSeverity, ShotReviewIssue, ShotReviewState } from "../../api/client";
import type { ShotReviewControls } from "../../hooks/useShotReview";
import { when } from "../animationproduction/animationModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Dropdown, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { HISTORY_EVENTS, SEVERITIES, fixNoteOf, issuesOf, unclosed } from "./shotReviewModel";
import styles from "./shotReview.module.css";

/**
 * Adds an issue to a shot, or edits one and shows its history. Mount it per use: it keeps what is
 * typed through reloads of the screen.
 */
export function IssueDialog({
  review,
  state,
  issue,
  shotId,
  onClose,
}: {
  review: ShotReviewControls;
  state: ShotReviewState;
  /** The issue to edit; null adds one. */
  issue: ShotReviewIssue | null;
  /** The shot a new issue starts on. */
  shotId: string;
  onClose: () => void;
}) {
  const [fields, setFields] = useState<ShotIssueFields>(
    issue
      ? { shot_id: issue.shot_id, severity: issue.severity, issue: issue.issue, action: issue.action }
      : { shot_id: shotId, severity: "major", issue: "", action: "" },
  );
  const set = (patch: Partial<ShotIssueFields>) => setFields((f) => ({ ...f, ...patch }));

  async function save() {
    if (!issue) return review.addIssue(fields);
    const changed = Object.fromEntries(
      Object.entries(fields).filter(([k, v]) => issue[k as keyof ShotIssueFields] !== v),
    );
    if (Object.keys(changed).length > 0) await review.editIssue(issue.issue_id, changed);
  }

  return (
    <FormDialog
      open
      onClose={onClose}
      title={issue ? `Sửa issue ${issue.issue_id}` : "Thêm issue"}
      confirmLabel="Lưu issue"
      confirmDisabled={fields.issue.trim() === "" || fields.shot_id === ""}
      onConfirm={save}
      size="lg"
      testId="sr-issue-dialog"
    >
      <div className={styles.field}>
        Shot
        <Dropdown
          aria-label="Shot"
          value={fields.shot_id}
          options={state.shots.map((s) => ({ value: s.shot_id, label: s.shot_id }))}
          onChange={(v) => set({ shot_id: v })}
          data-testid="sr-issue-shot"
        />
      </div>
      <div className={styles.field}>
        Mức
        <Dropdown
          aria-label="Mức"
          value={fields.severity}
          options={SEVERITIES.map((v) => ({ value: v, label: v }))}
          onChange={(v) => set({ severity: v as ShotIssueSeverity })}
          data-testid="sr-issue-severity"
        />
      </div>
      <label className={styles.field} htmlFor="sr-issue-text">
        Issue
        <TextArea
          id="sr-issue-text"
          value={fields.issue}
          rows={3}
          onChange={(e) => set({ issue: e.target.value })}
          placeholder="Điều bạn thấy sai ở shot này"
          data-testid="sr-issue-text"
        />
      </label>
      <label className={styles.field} htmlFor="sr-issue-action">
        Cách sửa
        <TextArea
          id="sr-issue-action"
          value={fields.action}
          rows={3}
          onChange={(e) => set({ action: e.target.value })}
          placeholder="Cần đổi gì ở bước 16 để hết lỗi"
          data-testid="sr-issue-action"
        />
      </label>
      <p className={storyboardStyles.notice}>
        <strong>Ảnh hưởng:</strong> chỉ đổi bản nháp shot-review. Issue critical/major chưa đóng khoá nút “Duyệt” của
        shot và nút Chốt.
      </p>
      {issue && (issue.history ?? []).length > 0 && (
        <ul className={storyboardStyles.noticeList} data-testid="sr-issue-history">
          {(issue.history ?? []).map((e, i) => (
            <li key={i}>
              {when(e.at)} · {HISTORY_EVENTS[e.event] ?? e.event} · {e.by} · render v{e.render_version}
              {e.note ? ` · ${e.note}` : ""}
            </li>
          ))}
        </ul>
      )}
    </FormDialog>
  );
}

/** Which of the three status changes of an issue a dialog confirms. */
export type IssueAct = "close" | "reopen" | "delete";

const ACTS: Record<IssueAct, { title: string; confirm: string; impact: string }> = {
  close: {
    title: "Đóng issue",
    confirm: "Đã xử lý",
    impact: "Issue chuyển “đã đóng”; nếu là critical/major thì nút “Duyệt” của shot mở lại.",
  },
  reopen: {
    title: "Mở lại issue",
    confirm: "Mở lại",
    impact: "Issue về “mở”; nếu là critical/major thì shot không “Duyệt” được và chưa chốt được.",
  },
  delete: {
    title: "Xoá issue",
    confirm: "Xoá",
    impact: "Xoá hẳn issue khỏi bản nháp. Lần đo sau thấy lại lỗi thì issue máy được sinh lại.",
  },
};

export function IssueActDialog({
  review,
  act,
  issue,
  onClose,
}: {
  review: ShotReviewControls;
  act: IssueAct;
  issue: ShotReviewIssue;
  onClose: () => void;
}) {
  const [note, setNote] = useState("");
  const a = ACTS[act];
  return (
    <FormDialog
      open
      onClose={onClose}
      title={`${a.title} ${issue.issue_id}?`}
      confirmLabel={a.confirm}
      confirmVariant={act === "delete" ? "danger" : act === "reopen" ? "impact" : "primary"}
      onConfirm={() =>
        act === "delete"
          ? review.deleteIssue(issue.issue_id)
          : act === "close"
            ? review.closeIssue(issue.issue_id, note.trim())
            : review.reopenIssue(issue.issue_id, note.trim())
      }
      hasInput={act !== "delete"}
      size="sm"
      testId="sr-act-dialog"
    >
      <p>
        {issue.shot_id}: {issue.issue}
      </p>
      {act !== "delete" && (
        <TextArea
          value={note}
          rows={2}
          onChange={(e) => setNote(e.target.value)}
          placeholder="Ghi chú (không bắt buộc)"
          aria-label="Ghi chú"
          data-testid="sr-act-note"
        />
      )}
      <p className={storyboardStyles.notice}>
        <strong>Ảnh hưởng:</strong> {a.impact}
      </p>
    </FormDialog>
  );
}

/**
 * Sends a shot's issues to step 16: the chosen issues turn "đang sửa" and step 16 opens on the shot
 * with the note, which follows the choice until the Creator types in it. Mount it per use.
 */
export function FixDialog({
  review,
  state,
  shotId,
  issueId,
  onClose,
  onFix,
}: {
  review: ShotReviewControls;
  state: ShotReviewState;
  shotId: string;
  /** Only this issue starts chosen; null chooses every unclosed one. */
  issueId: string | null;
  onClose: () => void;
  onFix: (shotId: string, note: string) => void;
}) {
  const list = issuesOf(state).filter((i) => i.shot_id === shotId && unclosed(i));
  const [chosen, setChosen] = useState<ReadonlySet<string>>(
    () => new Set(issueId ? [issueId] : list.map((i) => i.issue_id)),
  );
  const [typed, setTyped] = useState<string | null>(null);
  const picked = list.filter((i) => chosen.has(i.issue_id));
  const note = typed ?? fixNoteOf(picked);

  return (
    <FormDialog
      open
      onClose={onClose}
      title={`Sửa ${shotId} ở bước 16 rồi render lại?`}
      confirmLabel="Mở bước 16"
      confirmVariant="impact"
      confirmDisabled={picked.length === 0}
      onConfirm={async () => {
        const fix = await review.requestFix(
          shotId,
          picked.map((i) => i.issue_id),
          note,
        );
        onFix(fix.shot_id, fix.note);
      }}
      size="lg"
      testId="sr-fix-dialog"
    >
      <p>Chọn issue gửi sang bước 16; ghi chú điền sẵn từ cột “Cách sửa”, bạn sửa thêm được.</p>
      {list.map((i) => (
        <label key={i.issue_id} className={styles.choice}>
          <input
            type="checkbox"
            checked={chosen.has(i.issue_id)}
            onChange={() =>
              setChosen((c) => {
                const next = new Set(c);
                if (!next.delete(i.issue_id)) next.add(i.issue_id);
                return next;
              })
            }
            data-testid={`sr-fix-${i.issue_id}`}
          />
          <span>
            <strong>
              {i.issue_id} · {i.severity}
            </strong>
            <br />
            {i.issue}
          </span>
        </label>
      ))}
      <label className={styles.field} htmlFor="sr-fix-note">
        Ghi chú mang sang bước 16
        <TextArea id="sr-fix-note" value={note} rows={4} onChange={(e) => setTyped(e.target.value)} data-testid="sr-fix-note" />
      </label>
      <div className={storyboardStyles.notice}>
        <strong>Ảnh hưởng:</strong>
        <ul className={storyboardStyles.noticeList}>
          <li>Bước 16 mở ở {shotId} với ghi chú này; render lại theo timeline mới rồi chốt lại bước 16.</li>
          <li>{shotId} về “Chưa xem” khi có render mới; bạn xem lại rồi mới bấm “Đã xử lý”.</li>
          <li>Issue đã chọn chuyển “đang sửa ở bước 16”, vẫn chặn chốt cho tới khi đóng.</li>
          <li>Bước 17 hiện “input đã đổi”; bước 18 cũng vậy nếu đã dùng shot-review đã chốt.</li>
          <li>Các shot khác giữ nguyên quyết định.</li>
        </ul>
      </div>
    </FormDialog>
  );
}
