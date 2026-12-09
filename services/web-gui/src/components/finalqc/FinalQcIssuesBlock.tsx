import { useState } from "react";
import type { FinalQcGroup, FinalQcIssue, FinalQcIssueFields, FinalQcState } from "../../api/client";
import type { FinalQcControls } from "../../hooks/useFinalQc";
import { visualErrorText } from "../../hooks/useVisualConcept";
import { seconds } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Dropdown, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { FinalQcIssueForm } from "./FinalQcIssueForm";
import {
  GROUPS,
  GROUP_TITLE,
  ISSUE_STATUS,
  SEVERITY_TONE,
  emptyIssueFields,
  issueFieldsValid,
  issuesOf,
  itemsOf,
  seekFinalVideo,
} from "./finalQcModel";
import styles from "./finalQc.module.css";

/** Adds a Creator issue, or edits one. Mount it per use: it keeps what is typed through reloads of the screen. */
function IssueDialog({
  qc,
  state,
  issue,
  onClose,
}: {
  qc: FinalQcControls;
  state: FinalQcState;
  /** The issue to edit; null adds one. */
  issue: FinalQcIssue | null;
  onClose: () => void;
}) {
  const [group, setGroup] = useState<FinalQcGroup>(issue?.group ?? "content");
  const [itemId, setItemId] = useState(issue?.item_id ?? "");
  const [fields, setFields] = useState<FinalQcIssueFields>(
    issue
      ? { severity: issue.severity, issue: issue.issue, action: issue.action, fix_step: issue.fix_step, at_seconds: issue.at_seconds }
      : emptyIssueFields(),
  );

  async function save() {
    if (!issue) {
      await qc.addIssue({ ...fields, group, ...(itemId ? { item_id: itemId } : {}) });
      return;
    }
    const changed = Object.fromEntries(
      Object.entries(fields).filter(([k, v]) => issue[k as keyof FinalQcIssueFields] !== v),
    );
    if (Object.keys(changed).length > 0) await qc.editIssue(issue.issue_id, changed);
  }

  return (
    <FormDialog
      open
      onClose={onClose}
      title={issue ? `Sửa vấn đề ${issue.issue_id}` : "Thêm vấn đề QC"}
      confirmLabel="Lưu vấn đề"
      confirmDisabled={!issueFieldsValid(fields)}
      onConfirm={save}
      size="lg"
      testId="fq-issue-dialog"
    >
      {!issue && (
        <div className={styles.pair}>
          <div className={styles.field}>
            Nhóm
            <Dropdown
              aria-label="Nhóm"
              value={group}
              options={GROUPS.map((g) => ({ value: g.id, label: g.title }))}
              onChange={(v) => {
                setGroup(v as FinalQcGroup);
                setItemId("");
              }}
              data-testid="fq-issue-group"
            />
          </div>
          <div className={styles.field}>
            Mục bị ảnh hưởng
            <Dropdown
              aria-label="Mục bị ảnh hưởng"
              value={itemId}
              options={[
                { value: "", label: "Không gắn mục" },
                ...itemsOf(state, group).map((i) => ({ value: i.item_id, label: `${i.item_id} · ${i.text}` })),
              ]}
              onChange={setItemId}
              data-testid="fq-issue-item"
            />
          </div>
        </div>
      )}
      <FinalQcIssueForm fields={fields} onChange={setFields} testPrefix="fq-issue" />
      <p className={storyboardStyles.notice}>
        <strong>Ảnh hưởng:</strong> chỉ đổi bản nháp final-qc. Vấn đề còn mở thì QC là “Không đạt” và bước 21 bị khoá; chỉ lỗi
        minor mới chấp nhận kèm ghi chú được.
      </p>
    </FormDialog>
  );
}

/** Which of the status changes of an issue a dialog confirms. */
type Act = "accept" | "delete";

function ActDialog({
  qc,
  act,
  issue,
  onClose,
}: {
  qc: FinalQcControls;
  act: Act;
  issue: FinalQcIssue;
  onClose: () => void;
}) {
  const [note, setNote] = useState(issue.note);
  return (
    <FormDialog
      open
      onClose={onClose}
      title={act === "accept" ? `Chấp nhận ${issue.issue_id} kèm ghi chú` : `Xoá ${issue.issue_id}`}
      confirmLabel={act === "accept" ? "Chấp nhận" : "Xoá"}
      confirmVariant={act === "accept" ? "primary" : "danger"}
      confirmDisabled={act === "accept" && note.trim() === ""}
      onConfirm={() => (act === "accept" ? qc.acceptIssue(issue.issue_id, note.trim()) : qc.deleteIssue(issue.issue_id))}
      hasInput={act === "accept"}
      size="md"
      testId="fq-act-dialog"
    >
      <p>{issue.issue}</p>
      {act === "accept" && (
        <label className={styles.field} htmlFor="fq-accept-note">
          Ghi chú (bắt buộc)
          <TextArea
            id="fq-accept-note"
            value={note}
            rows={3}
            onChange={(e) => setNote(e.target.value)}
            data-testid="fq-accept-note"
          />
        </label>
      )}
      <ul className={storyboardStyles.noticeList}>
        {act === "accept" ? (
          <>
            <li>Vấn đề chuyển “chấp nhận kèm ghi chú” và không còn chặn.</li>
            <li>Quyết định có thể là “Đạt kèm ghi chú”; ghi chú đi vào final-qc.json và final-qc-report.md.</li>
          </>
        ) : (
          <li>Xoá hẳn vấn đề khỏi bản nháp, kể cả liên kết với mục kiểm.</li>
        )}
      </ul>
    </FormDialog>
  );
}

/** Block 4 of step 20: the issues, machine and Creator, each with the step that fixes it. */
export function FinalQcIssuesBlock({
  qc,
  state,
  readOnly,
  onOpenStep,
}: {
  qc: FinalQcControls;
  state: FinalQcState;
  readOnly: boolean;
  onOpenStep: (step: number) => void;
}) {
  const [editing, setEditing] = useState<{ issue: FinalQcIssue | null } | null>(null);
  const [act, setAct] = useState<{ act: Act; issue: FinalQcIssue } | null>(null);
  const [failed, setFailed] = useState<{ id: string; text: string } | null>(null);
  const issues = issuesOf(state);
  const off = readOnly || state.status !== "draft";

  /** A one-click change of status; its refusal is shown under the table. */
  async function setStatus(issue: FinalQcIssue, status: "open" | "resolved") {
    setFailed(null);
    try {
      await qc.editIssue(issue.issue_id, { status });
    } catch (err) {
      setFailed({ id: issue.issue_id, text: visualErrorText(err) });
    }
  }

  return (
    <>
      {issues.length === 0 ? (
        <p className={researchStyles.hint} data-testid="fq-issues-none">
          Chưa có vấn đề nào. Máy tự ghi vấn đề khi một mục máy kiểm không đạt; điều bạn thấy ngoài danh mục ghi ở đây.
        </p>
      ) : (
        <div className={styles.scroll}>
          <table className={styles.table} data-testid="fq-issues">
            <thead>
              <tr>
                <th>ID</th>
                <th>Mức</th>
                <th>Nhóm</th>
                <th>Mô tả</th>
                <th>Nguồn</th>
                <th>Trạng thái</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {issues.map((i) => (
                <tr key={i.issue_id} data-testid={`fq-issue-${i.issue_id}`}>
                  <td className={storyboardStyles.mono}>{i.issue_id}</td>
                  <td>
                    <span className={chip(SEVERITY_TONE[i.severity])}>{i.severity}</span>
                  </td>
                  <td>
                    {GROUP_TITLE[i.group]}
                    {i.item_id ? <div className={researchStyles.hint}>{i.item_id}</div> : null}
                  </td>
                  <td>
                    {i.issue}
                    {i.action && <div className={researchStyles.hint}>Sửa: {i.action}</div>}
                    {i.at_seconds !== null && (
                      <div className={researchStyles.hint}>
                        Ở {seconds(i.at_seconds)}
                        {i.shot_id ? ` · ${i.shot_id}` : ""}
                      </div>
                    )}
                    {i.note && (
                      <div className={researchStyles.hint} data-testid={`fq-issue-note-${i.issue_id}`}>
                        Ghi chú: “{i.note}”
                      </div>
                    )}
                  </td>
                  <td>{i.source === "machine" ? "máy" : "bạn"}</td>
                  <td>
                    <span className={chip(ISSUE_STATUS[i.status].tone)}>{ISSUE_STATUS[i.status].text}</span>
                  </td>
                  <td>
                    <div className={styles.actions}>
                      {i.fix_step !== null && (
                        <Button variant="view" onClick={() => onOpenStep(i.fix_step ?? 0)} data-testid={`fq-issue-open-${i.issue_id}`}>
                          Mở bước {i.fix_step}
                        </Button>
                      )}
                      {i.at_seconds !== null && (
                        <Button variant="view" onClick={() => seekFinalVideo(i.at_seconds ?? 0)} data-testid={`fq-issue-seek-${i.issue_id}`}>
                          Đến {seconds(i.at_seconds)}
                        </Button>
                      )}
                      {i.status === "open" && i.severity === "minor" && (
                        <Button
                          variant="ghost"
                          disabled={off}
                          onClick={() => setAct({ act: "accept", issue: i })}
                          data-testid={`fq-issue-accept-${i.issue_id}`}
                        >
                          Chấp nhận kèm ghi chú
                        </Button>
                      )}
                      {i.source === "creator" && i.status === "open" && (
                        <Button variant="ghost" disabled={off} onClick={() => void setStatus(i, "resolved")} data-testid={`fq-issue-resolve-${i.issue_id}`}>
                          Đã xử lý
                        </Button>
                      )}
                      {((i.source === "creator" && i.status !== "open") || (i.source === "machine" && i.status === "accepted")) && (
                        <Button variant="ghost" disabled={off} onClick={() => void setStatus(i, "open")} data-testid={`fq-issue-reopen-${i.issue_id}`}>
                          Mở lại
                        </Button>
                      )}
                      {i.source === "creator" && (
                        <>
                          <Button variant="ghost" disabled={off} onClick={() => setEditing({ issue: i })} data-testid={`fq-issue-edit-${i.issue_id}`}>
                            Sửa
                          </Button>
                          <Button variant="danger" disabled={off} onClick={() => setAct({ act: "delete", issue: i })} data-testid={`fq-issue-delete-${i.issue_id}`}>
                            Xoá
                          </Button>
                        </>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {failed && (
        <p className={researchStyles.error} role="alert" data-testid="fq-issue-error">
          {failed.id}: {failed.text}
        </p>
      )}
      <div className={motionStyles.bar}>
        <Button variant="ghost" disabled={off} onClick={() => setEditing({ issue: null })} data-testid="fq-issue-add">
          + Thêm vấn đề
        </Button>
        <span className={motionStyles.grow} />
        <span className={researchStyles.hint}>
          Sửa xong ở bước được chỉ, quay lại đây: máy đo lại và đóng vấn đề của máy; vấn đề của bạn thì đánh dấu “đã xử lý”.
        </span>
      </div>
      {editing && <IssueDialog qc={qc} state={state} issue={editing.issue} onClose={() => setEditing(null)} />}
      {act && <ActDialog qc={qc} act={act.act} issue={act.issue} onClose={() => setAct(null)} />}
    </>
  );
}
