import type { ShotReviewIssue, ShotReviewState } from "../../api/client";
import type { ShotReviewControls } from "../../hooks/useShotReview";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button } from "../ui";
import type { IssueAct } from "./IssueDialogs";
import { ISSUE_STATUS, SEVERITY_TONE, chip, deletable, issuesOf, unclosed } from "./shotReviewModel";
import styles from "./shotReview.module.css";

const SOURCES = { creator: "Creator", ai: "AI gợi ý", machine: "Máy" };

/**
 * Block 3 of step 17: the issue log (the rows of shot-review-log.csv) and the button that adds one.
 * "Đã xử lý" closes an issue at once; reopening and deleting still ask first.
 */
export function ShotReviewIssuesBlock({
  review,
  state,
  readOnly,
  onAdd,
  onEdit,
  onFix,
  onAct,
}: {
  review: ShotReviewControls;
  state: ShotReviewState;
  readOnly: boolean;
  onAdd: () => void;
  onEdit: (issue: ShotReviewIssue) => void;
  onFix: (issue: ShotReviewIssue) => void;
  onAct: (act: IssueAct, issue: ShotReviewIssue) => void;
}) {
  const issues = issuesOf(state);
  const off = readOnly || state.status !== "draft";
  return (
    <>
      {issues.length === 0 ? (
        <p className={researchStyles.hint} data-testid="sr-no-issue">
          Chưa có issue.
        </p>
      ) : (
        <div className={styles.scroll}>
          <table className={styles.table}>
            <thead>
              <tr>
                <th>ID</th>
                <th>Shot</th>
                <th>Mức</th>
                <th>Issue</th>
                <th>Cách sửa</th>
                <th>Trạng thái</th>
                <th>Nguồn</th>
                <th>Thao tác</th>
              </tr>
            </thead>
            <tbody>
              {issues.map((i) => (
                <tr key={i.issue_id} id={`sr-issue-${i.issue_id}`} data-testid={`sr-issue-${i.issue_id}`}>
                  <td className={storyboardStyles.mono}>{i.issue_id}</td>
                  <td className={storyboardStyles.mono}>{i.shot_id}</td>
                  <td>
                    <span className={chip(SEVERITY_TONE[i.severity])}>{i.severity}</span>
                  </td>
                  <td>{i.issue}</td>
                  <td>{i.action || <span className={chip("bad")}>chưa có</span>}</td>
                  <td>
                    <span className={chip(ISSUE_STATUS[i.status].tone)}>{ISSUE_STATUS[i.status].text}</span>
                  </td>
                  <td>
                    <span className={chip(i.source === "ai" ? "run" : "todo")}>{SOURCES[i.source]}</span>
                    {i.rule && <div className={storyboardStyles.mono}>{i.rule}</div>}
                  </td>
                  <td>
                    <div className={styles.actions}>
                      <Button
                        variant="ghost"
                        disabled={off}
                        onClick={() => onEdit(i)}
                        data-testid={`sr-edit-${i.issue_id}`}
                      >
                        Sửa
                      </Button>
                      {unclosed(i) && (
                        <>
                          <Button
                            variant="impact"
                            disabled={off || i.status === "fixing"}
                            onClick={() => onFix(i)}
                            data-testid={`sr-send-${i.issue_id}`}
                          >
                            Sửa ở bước 16
                          </Button>
                          <Button
                            variant="primary"
                            className={styles.holdSize}
                            disabled={off}
                            loading={review.isPending(`close:${i.issue_id}`)}
                            onClick={() => void review.closeIssue(i.issue_id)}
                            data-testid={`sr-close-${i.issue_id}`}
                          >
                            Đã xử lý
                          </Button>
                        </>
                      )}
                      {i.status !== "open" && (
                        <Button
                          variant="ghost"
                          disabled={off}
                          onClick={() => onAct("reopen", i)}
                          data-testid={`sr-reopen-${i.issue_id}`}
                        >
                          Mở lại
                        </Button>
                      )}
                      {deletable(i) && (
                        <Button
                          variant="dangerGhost"
                          disabled={off}
                          onClick={() => onAct("delete", i)}
                          data-testid={`sr-delete-${i.issue_id}`}
                        >
                          Xoá
                        </Button>
                      )}
                    </div>
                    {review.errorFor(`close:${i.issue_id}`) && (
                      <span className={researchStyles.error} role="alert" data-testid={`sr-close-error-${i.issue_id}`}>
                        {review.errorFor(`close:${i.issue_id}`)}
                      </span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <div className={motionStyles.bar}>
        <Button variant="ghost" disabled={off || state.shots.length === 0} onClick={onAdd} data-testid="sr-add-issue">
          + Thêm issue
        </Button>
        <Button
          variant="primary"
          className={styles.holdSize}
          disabled={off || !issues.some(unclosed)}
          loading={review.isPending("close-all")}
          onClick={() => void review.closeAllIssues()}
          data-testid="sr-close-all"
        >
          Đã xử lý tất cả
        </Button>
        {review.errorFor("close-all") && (
          <span className={researchStyles.error} role="alert" data-testid="sr-close-all-error">
            {review.errorFor("close-all")}
          </span>
        )}
      </div>
    </>
  );
}
