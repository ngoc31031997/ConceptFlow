import { useState } from "react";
import { describeAiRequest, proposeStoryAngles, type AngleOption, type Story, type StoryAngleFieldKey, type StoryState } from "../../api/client";
import type { StoryControls } from "../../hooks/useStory";
import { AiRunDialog, AiRunPill } from "../airun/AiRunDialog";
import researchStyles from "../research/research.module.css";
import { Button, CopyButton, Dialog } from "../ui";
import unitStyles from "../units/units.module.css";
import { AngleOptionCard, StoryAnglePreview } from "./StoryAnglePreview";
import { StoryAngleEditModal } from "./StoryAngleEditModal";
import styles from "./story.module.css";

interface StoryAngleCardProps {
  projectId: string;
  story: StoryControls;
  state: StoryState;
  /** A language model is configured, so the AI can propose angles. */
  aiAvailable: boolean;
  /** The step cannot be changed now (the project is past editing). */
  locked: boolean;
}

/**
 * What changing the angle does to the workflow, from what the screen already knows: the story's
 * approval and whether an arc exists. The server holds no per-item dependency list for the story,
 * so the lines name the effects the story step itself guarantees and give no counts.
 */
function angleChangeImpact(s: Story | null): string[] {
  if (!s) return [];
  const lines: string[] = [];
  if (s.status === "approved") {
    lines.push("Câu chuyện về lại chờ duyệt, bạn duyệt lại sau khi đổi.");
    lines.push("Beat đã viết từ câu chuyện này hiện “cũ” để bạn xem lại; lời thoại viết từ các beat đó cần xem lại theo.");
  }
  if (s.narrativeArc.length > 0) {
    lines.push("Mạch kể hiện có giữ nguyên. Chạy lại AI viết mạch để mạch theo góc mới.");
  }
  return lines;
}

function Mine({ field, owned }: { field: StoryAngleFieldKey; owned: boolean }) {
  if (!owned) return null;
  return (
    <span className={unitStyles.mine} title="AI giữ nguyên ô này khi viết lại" data-testid={`story-mine-${field}`}>
      ✎ Bạn viết
    </span>
  );
}

/**
 * "Chọn góc kể": the AI proposes two or three angles, the Creator picks one or writes it by hand,
 * and the arc below is then written from it. Applying a run stores only the options; choosing is a
 * separate step so the Creator reads each option first. Changing the angle of a story that is
 * approved or already has an arc asks first (docs/ux-ui-design-rules.md, rule 5). A story written
 * without an angle shows "chưa chọn" and approves as before.
 */
export function StoryAngleCard({ projectId, story, state, aiAvailable, locked }: StoryAngleCardProps) {
  const [runOpen, setRunOpen] = useState(false);
  const [editOpen, setEditOpen] = useState(false);
  const [pending, setPending] = useState<AngleOption | null>(null);
  const [choosing, setChoosing] = useState<string | null>(null);
  const [chosenId, setChosenId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const runPath = `/v1/projects/${projectId}/story/angles`;
  const s = state.story;
  const busy = locked || story.busy || story.writing || story.angleBusy;
  const impact = angleChangeImpact(s);
  const hasAngle = !!s && s.angle.trim() !== "";
  const options = s?.angleOptions ?? [];
  const owns = (key: StoryAngleFieldKey) => s?.creatorFields.includes(key) ?? false;

  // The option in use is the one whose fields the story carries.
  const isCurrent = (o: AngleOption) =>
    !!s && s.angle === o.angle && s.angleHook === o.hook && s.angleTurn === o.turn && s.promise === o.promise && s.throughLine === o.throughLine;

  async function choose(o: AngleOption) {
    setChoosing(o.id);
    setError(null);
    try {
      await story.chooseAngle({ option: o.id });
      setChosenId(o.id);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Không chọn được góc này. Thử lại.");
    } finally {
      setChoosing(null);
      setPending(null);
    }
  }

  function askOrChoose(o: AngleOption) {
    if (impact.length > 0) setPending(o);
    else void choose(o);
  }

  const rows: { key: StoryAngleFieldKey | null; label: string; value: string }[] = s
    ? [
        { key: "angle", label: "Góc kể", value: s.angle },
        { key: null, label: "Tình huống mở", value: s.angleHook },
        { key: null, label: "Bước ngoặt", value: s.angleTurn },
        { key: "through_line", label: "Đường dây", value: s.throughLine },
        { key: "promise", label: "Lời hứa", value: s.promise },
      ]
    : [];

  return (
    <section className={styles.angleBlock} data-testid="story-angle-card">
      <div className={styles.angleHead}>
        <h4>Chọn góc kể</h4>
        <span className={researchStyles.grow} />
        <Button variant="ghost" className={researchStyles.sm} onClick={() => setEditOpen(true)} disabled={busy} data-testid={hasAngle ? "story-angle-edit-open" : "story-angle-write"}>
          {hasAngle ? "Sửa" : "Tự viết góc"}
        </Button>
        <AiRunPill runPath={runPath} onOpen={() => setRunOpen(true)} testId="story-angle-ai-run" />
        <Button
          variant="run"
          onClick={() => setRunOpen(true)}
          disabled={busy || !aiAvailable}
          title={aiAvailable ? undefined : "Chưa cấu hình AI"}
          data-testid="story-angle-run"
        >
          {options.length > 0 ? "Đề xuất lại các góc" : "Đề xuất góc kể"}
        </Button>
      </div>

      {hasAngle ? (
        <div data-testid="story-angle-current">
          <dl className={styles.angleFields}>
            {rows.map((r) => (
              <div key={r.label} className={styles.angleRow}>
                <dt>
                  {r.label} {r.key && <Mine field={r.key} owned={owns(r.key)} />}
                </dt>
                <dd data-testid={`story-angle-value-${r.label}`}>
                  {r.value.trim() ? r.value : "(trống)"}
                  {r.value.trim() && <CopyButton text={r.value} what={r.label} />}
                </dd>
              </div>
            ))}
          </dl>
        </div>
      ) : (
        <p className={researchStyles.hint} data-testid="story-angle-none">
          Chưa chọn góc kể. Có thể bỏ qua nếu muốn AI tự chọn khi viết mạch.
        </p>
      )}
      {chosenId && hasAngle && (
        <p className={researchStyles.hint} role="status" data-testid="story-angle-chosen">
          Đã chọn góc {chosenId}.
        </p>
      )}

      {options.length > 0 && (
        <ul className={styles.angleOptions} data-testid="story-angle-options">
          {options.map((o) => {
            const current = isCurrent(o);
            return (
              <AngleOptionCard
                key={o.id}
                option={o}
                current={current}
                testId={`story-angle-option-${o.id}`}
                actions={
                  current ? null : (
                    <div className={styles.fieldActions}>
                      <Button
                        variant={impact.length > 0 ? "impact" : "primary"}
                        className={researchStyles.sm}
                        onClick={() => askOrChoose(o)}
                        loading={choosing === o.id}
                        disabled={busy}
                        data-testid={`story-angle-choose-${o.id}`}
                      >
                        Chọn góc này
                      </Button>
                    </div>
                  )
                }
              />
            );
          })}
        </ul>
      )}
      {error && (
        <p className={researchStyles.error} role="alert" data-testid="story-angle-error">
          {error}
        </p>
      )}

      <AiRunDialog
        open={runOpen}
        onClose={() => setRunOpen(false)}
        title="Đề xuất góc kể · Câu chuyện"
        runPath={runPath}
        describe={(note) => describeAiRequest((external) => proposeStoryAngles(projectId, note, { external }))}
        renderPreview={(p) => <StoryAnglePreview preview={p} />}
        impact={<p className={researchStyles.hint}>Đề xuất không đổi gì cho tới khi bạn chọn một góc.</p>}
        onApplied={() => {
          setChosenId(null);
          return story.reload();
        }}
        testId="story-angle-run-dialog"
      />

      <StoryAngleEditModal
        open={editOpen}
        onClose={() => setEditOpen(false)}
        value={{ angle: s?.angle ?? "", hook: s?.angleHook ?? "", throughLine: s?.throughLine ?? "", promise: s?.promise ?? "", turn: s?.angleTurn ?? "" }}
        impact={impact}
        onSave={(fields) => story.chooseAngle({ fields })}
      />

      <Dialog
        open={pending !== null}
        onClose={() => (choosing ? undefined : setPending(null))}
        title="Đổi góc kể?"
        size="sm"
        testId="story-angle-confirm"
        footer={
          <>
            <Button variant="ghost" onClick={() => setPending(null)} disabled={choosing !== null} data-testid="story-angle-confirm-cancel">
              Huỷ
            </Button>
            <Button variant="impact" onClick={() => pending && void choose(pending)} loading={choosing !== null} disabled={choosing !== null} data-testid="story-angle-confirm-ok">
              Đổi góc
            </Button>
          </>
        }
      >
        {pending && (
          <>
            <p className={unitStyles.note}>
              Góc hiện tại: {hasAngle ? s?.angle : "chưa chọn"}
              <br />
              Góc mới: {pending.angle}
            </p>
            <ul className={styles.impactList} data-testid="story-angle-confirm-impact">
              {impact.map((line) => (
                <li key={line}>{line}</li>
              ))}
            </ul>
          </>
        )}
      </Dialog>
    </section>
  );
}
