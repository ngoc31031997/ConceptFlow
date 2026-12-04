import { useEffect, useState } from "react";
import {
  describeAiRequest,
  fixStoryboardShot,
  generateStoryboardUnit,
  storyboardFrameUrl,
  type StoryboardBeat,
  type StoryboardShot,
  type StoryboardState,
  type StoryboardUnit,
} from "../../api/client";
import type { StoryboardControls } from "../../hooks/useStoryboard";
import researchStyles from "../research/research.module.css";
import { Button, Card, Dialog, topmostDialog } from "../ui";
import { UnitStatusChip } from "../units/UnitStatusChip";
import { AiRunDialog, AiRunPill } from "../airun/AiRunDialog";
import { StoryboardRunPreview } from "./StoryboardRunPreview";
import { FormDialog } from "../visualplan/PlanDialogs";
import { BulkShotActions } from "./BulkShotActions";
import { useShotsRunQueue } from "./ShotsRunQueue";
import { ShotDialog } from "./ShotDialog";
import {
  CAMERA_LABELS,
  POSITION_LABELS,
  allShots,
  allUnits,
  approveBlockers,
  assetRefText,
  labelText,
  needsLayoutFix,
  writeBlocker,
} from "./storyboardModel";
import styles from "./storyboard.module.css";
import { revealElement } from "../../utils/revealElement";

/** Where an asset id or free name sits in the frame, as one readable phrase. */
function placement(name: string, position: string): string {
  return `${name} @ ${POSITION_LABELS[position] ?? position}`;
}

interface FrameImageProps {
  projectId: string;
  shot: StoryboardShot;
  /** Prefix of the test ids, so a tile and the open modal can show the same frame. */
  testId: string;
  /** Bumped after each redraw: the frame keeps its URL, so this makes the browser fetch it again. */
  drawCount?: number;
}

/**
 * The frame last drawn for a shot. A frame that is missing, failed to draw or
 * cannot be loaded says so in the box; nothing stands in for a picture.
 */
function FrameImage({ projectId, shot, testId: prefix, drawCount = 0 }: FrameImageProps) {
  const [broken, setBroken] = useState(false);
  useEffect(() => setBroken(false), [shot.frame.path, shot.frame.stale, drawCount]);
  const testId = `${prefix}-frame`;
  const stale = shot.frame.stale ? styles.thumbStale : "";
  if (shot.frame.path === "" || broken) {
    const failed = shot.frame.error !== "" || broken;
    return (
      <div
        className={`${styles.thumb} ${styles.placeholder} ${failed ? styles.placeholderError : ""}`}
        data-testid={`${testId}-empty`}
      >
        {broken
          ? "Không tải được ảnh khung"
          : shot.frame.error !== ""
            ? "Dựng khung lỗi"
            : "Chưa có khung"}
      </div>
    );
  }
  return (
    <img
      className={`${styles.thumb} ${stale}`}
      src={drawCount > 0 ? `${storyboardFrameUrl(projectId, shot.shot_id)}?v=${drawCount}` : storyboardFrameUrl(projectId, shot.shot_id)}
      alt={`Khung ${shot.shot_id}`}
      onError={() => setBroken(true)}
      data-testid={testId}
    />
  );
}

/** Whether the system's AI is working on this shot now (a layout fix). */
function shotRunning(storyboard: StoryboardControls, shotId: string): boolean {
  const r = storyboard.running;
  return typeof r === "object" && r !== null && "shot" in r && r.shot === shotId;
}

interface ShotTileProps {
  projectId: string;
  unit: StoryboardUnit;
  shot: StoryboardShot;
  storyboard: StoryboardControls;
  /** The whole-film grid has no unit headers, so each tile names its unit. */
  showUnit: boolean;
  onOpen: () => void;
}

/**
 * One shot in the grid: its frame, id, camera view, purpose and state. A click
 * opens the shot modal, where every action on the shot lives.
 */
function ShotTile({ projectId, unit, shot, storyboard, showUnit, onOpen }: ShotTileProps) {
  const id = shot.shot_id;
  const testId = `sb-tile-${id}`;
  const approved = shot.status === "approved";
  const comp = shot.composition;
  const badge = shot.frame.stale
    ? { text: "Khung cũ", cls: researchStyles.chipWait, key: "stale" }
    : shot.missing_assets.length > 0
      ? { text: "Thiếu tài sản", cls: styles.tileBadgeBad, key: "missing" }
      : shot.problems.length > 0
        ? { text: `⚠ ${shot.problems.length}`, cls: researchStyles.chipWait, key: "problems" }
        : null;
  return (
    <button
      type="button"
      id={`sb-shot-${id}`}
      className={`${styles.tile} ${shot.frame.stale ? styles.cardStale : ""}`}
      onClick={onOpen}
      aria-label={`Mở shot ${id}`}
      data-testid={testId}
    >
      <FrameImage projectId={projectId} shot={shot} testId={testId} />
      <span className={styles.tileMeta}>
        <span className={styles.mono}>
          <strong>{showUnit ? `${unit.unit_id} · ${id}` : id}</strong>
        </span>
        <span className={researchStyles.hint}>· {CAMERA_LABELS[comp.camera_view] ?? comp.camera_view}</span>
        <span className={researchStyles.grow} />
        {shotRunning(storyboard, id) ? (
          <UnitStatusChip state="running" testId={`${testId}-status`} />
        ) : (
          <UnitStatusChip state={approved ? "approved" : "pending"} testId={`${testId}-status`} />
        )}
      </span>
      <span className={styles.tilePurpose}>{shot.shot_purpose}</span>
      {badge && (
        <span className={`${researchStyles.chip} ${badge.cls} ${styles.tileBadge}`} data-testid={`${testId}-${badge.key}`}>
          {badge.text}
        </span>
      )}
    </button>
  );
}

interface ShotDetailProps {
  projectId: string;
  state: StoryboardState;
  unit: StoryboardUnit;
  shot: StoryboardShot;
  storyboard: StoryboardControls;
  readOnly: boolean;
  /** Called once the shot is approved, so the modal can move on to the next shot to review. */
  onApproved: () => void;
}

/**
 * Everything about one shot, shown in the shot modal: its frame, what it shows,
 * its state (approved, pending, stale frame, missing assets, frame error) and
 * the actions on it.
 */
function ShotDetail({ projectId, state, unit, shot, storyboard, readOnly, onApproved }: ShotDetailProps) {
  const [editing, setEditing] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [fixing, setFixing] = useState(false);
  const [drawCount, setDrawCount] = useState(0);
  const id = shot.shot_id;
  const testId = `sb-shot-${id}`;
  const approved = shot.status === "approved";
  const running = shotRunning(storyboard, id);
  const pendingKey = `shot:${id}`;
  const itemPending = storyboard.isPending(pendingKey);
  const disabled = readOnly || storyboard.busy || storyboard.running !== null || itemPending;
  const editDisabled = readOnly || storyboard.busy || running || itemPending;
  const blockers = approveBlockers(shot);
  const missing = shot.missing_assets.length > 0;
  const last = unit.shots.length <= 1;
  const comp = shot.composition;
  const fixable = needsLayoutFix(shot);
  const fixPath = `/v1/projects/${projectId}/storyboard/units/${unit.unit_id}/shots/${id}/fix`;
  // An approved shot is kept as it is: its edits, frame and deletion wait until the approval is taken back.
  const lockedByApproval = approved ? "Shot đã duyệt: bấm “Bỏ duyệt” trước khi sửa" : undefined;
  const redrawBlocker = approved
    ? lockedByApproval
    : missing
    ? "Cần tài sản đã duyệt trước khi dựng khung"
    : state.kit.missing
      ? state.kit.message
      : undefined;

  return (
    <article className={styles.detail} data-testid={testId}>
      <div className={styles.detailMain}>
        <FrameImage projectId={projectId} shot={shot} testId={testId} drawCount={drawCount} />
        <div className={styles.tags}>
          {shot.frame.stale && (
            <span
              className={`${researchStyles.chip} ${researchStyles.chipWait}`}
              data-testid={`${testId}-stale`}
            >
              Khung cũ
            </span>
          )}
          {missing && (
            <span className={`${researchStyles.chip}`} data-testid={`${testId}-missing-chip`}>
              Thiếu tài sản
            </span>
          )}
          {running ? (
            <UnitStatusChip state="running" testId={`${testId}-status`} />
          ) : (
            <UnitStatusChip state={approved ? "approved" : "pending"} testId={`${testId}-status`} />
          )}
        </div>
        {missing && (
          <div
            className={`${styles.notice} ${styles.noticeWarn}`}
            role="status"
            data-testid={`${testId}-missing`}
          >
            Cần tài sản đã duyệt trước khi dựng khung: {shot.missing_assets.join(", ")}.
          </div>
        )}
        {shot.frame.error && (
          <div
            className={`${styles.notice} ${styles.noticeBad}`}
            role="alert"
            data-testid={`${testId}-frame-error`}
          >
            Dựng khung lỗi: {shot.frame.error}
          </div>
        )}
        {fixable && (
          <p className={researchStyles.hint} data-testid={`${testId}-fix-hint`}>
            Nếu khung lỗi vì bố cục (vị trí, góc máy hay tài sản), bấm “AI sửa bố cục” để AI viết lại bố cục,
            hoặc “Sửa” để tự chỉnh.
          </p>
        )}
        {shot.problems.length > 0 && (
          <ul
            className={`${styles.notice} ${styles.noticeWarn} ${styles.noticeList}`}
            role="status"
            data-testid={`${testId}-problems`}
          >
            {shot.problems.map((p) => (
              <li key={`${p.check}-${p.detail}`}>{p.detail}</li>
            ))}
          </ul>
        )}
      </div>
      <dl className={styles.kv}>
        <dt>Mục đích</dt>
        <dd>{shot.shot_purpose}</dd>
        <dt>Bố cục</dt>
        <dd>
          <span className={styles.mono}>
            {placement(comp.subject, comp.subject_position)}
            {comp.main_object ? ` · ${placement(comp.main_object, comp.main_object_position)}` : ""}
          </span>{" "}
          · góc <span className={styles.mono}>{CAMERA_LABELS[comp.camera_view] ?? comp.camera_view}</span>
        </dd>
        <dt>Hành động</dt>
        <dd>{shot.action_summary}</dd>
        <dt>Nhãn chữ</dt>
        <dd data-testid={`${testId}-text`}>
          {shot.on_screen_text.length > 0
            ? shot.on_screen_text.map(labelText).join(" ")
            : "—"}
        </dd>
        <dt>Tài sản</dt>
        <dd className={styles.tags}>
          {shot.asset_refs.length === 0 && "—"}
          {shot.asset_refs.map((r) => (
            <span
              key={r.asset_id}
              className={`${styles.tag} ${shot.missing_assets.includes(r.asset_id) ? styles.tagBad : ""}`}
              data-testid={`${testId}-ref-${r.asset_id}`}
            >
              {assetRefText(r, state.assets.items)}
            </span>
          ))}
        </dd>
        {shot.notes.length > 0 && (
          <>
            <dt>Ghi chú</dt>
            <dd>{shot.notes.join("; ")}</dd>
          </>
        )}
      </dl>
      <div className={`${styles.foot} ${styles.detailFoot}`}>
        <Button
          variant="ghost"
          onClick={() => setEditing(true)}
          disabled={editDisabled || approved}
          title={lockedByApproval}
          data-testid={`${testId}-edit`}
        >
          Sửa
        </Button>
        <Button
          variant="run"
          onClick={() =>
            void storyboard.redrawFrame(unit.unit_id, id).then((ok) => {
              if (ok) setDrawCount((n) => n + 1);
            })
          }
          disabled={disabled || approved || missing || state.kit.missing}
          title={redrawBlocker || "Ghép lại khung từ hình tài sản đã duyệt và bố cục hiện tại của shot (không dùng AI)"}
          data-testid={`${testId}-redraw`}
        >
          Vẽ lại khung
        </Button>
        {fixable && (
          <>
            <Button
              variant={approved ? "impact" : "run"}
              onClick={() => setFixing(true)}
              disabled={disabled || approved || missing || state.kit.missing}
              title={redrawBlocker}
              data-testid={`${testId}-fix`}
            >
              AI sửa bố cục
            </Button>
            <AiRunPill runPath={fixPath} onOpen={() => setFixing(true)} testId={`${testId}-fix-run`} />
          </>
        )}
        {approved ? (
          <Button
            variant="ghost"
            onClick={() => void storyboard.unapproveShot(unit.unit_id, id)}
            disabled={disabled}
            data-testid={`${testId}-unapprove`}
          >
            Bỏ duyệt
          </Button>
        ) : (
          <Button
            variant="primary"
            onClick={() =>
              void storyboard.approveShot(unit.unit_id, id).then((ok) => {
                if (ok) onApproved();
              })
            }
            disabled={disabled || blockers.length > 0}
            title={blockers.length > 0 ? blockers.join("; ") : undefined}
            data-testid={`${testId}-approve`}
          >
            Duyệt
          </Button>
        )}
        <Button
          variant="dangerGhost"
          onClick={() => setDeleting(true)}
          disabled={editDisabled || approved || last}
          title={lockedByApproval ?? (last ? "Không xoá được shot cuối của unit" : undefined)}
          data-testid={`${testId}-delete`}
        >
          Xoá
        </Button>
      </div>
      {storyboard.errorFor(pendingKey) && (
        <p className={`${researchStyles.error} ${styles.detailFoot}`} role="alert" data-testid={`${testId}-error`}>
          {storyboard.errorFor(pendingKey)}
        </p>
      )}
      <ShotDialog
        open={editing}
        onClose={() => setEditing(false)}
        unit={unit}
        shot={shot}
        assets={state.assets.items}
        onSave={(fields) => storyboard.editShot(unit.unit_id, id, fields)}
      />
      <AiRunDialog
        open={fixing}
        onClose={() => setFixing(false)}
        title={`AI sửa bố cục ${id}`}
        runPath={fixPath}
        describe={(note) =>
          describeAiRequest((external) => fixStoryboardShot(projectId, unit.unit_id, id, note, { external }))
        }
        renderPreview={(p) => (
          <StoryboardRunPreview kind="shot_fix" preview={p} frameError={shot.frame.error} />
        )}
        impact={
          <p className={researchStyles.hint} data-testid={`${testId}-fix-impact`}>
            AI chỉ viết lại vị trí, góc máy và tài sản của {id}, đọc lỗi dựng khung và lỗi máy kiểm đã lưu. Mọi
            trường khác và trường bạn đã sửa tay được giữ.
            {approved ? ` ${id} đã duyệt sẽ về “Chưa duyệt”.` : ""} Khi áp dụng, khung được vẽ lại một lần. Nếu bạn
            sửa bố cục shot sau khi xem trước, hãy chạy lại lượt sửa bố cục.
          </p>
        }
        onApplied={storyboard.reload}
        testId={`${testId}-fix-dialog`}
      />
      <FormDialog
        open={deleting}
        onClose={() => setDeleting(false)}
        title={`Xoá shot ${id}?`}
        confirmLabel="Xoá shot"
        confirmVariant="danger"
        hasInput={false}
        onConfirm={() => storyboard.deleteShot(unit.unit_id, id)}
        size="sm"
        testId={`${testId}-delete-dialog`}
      >
        <p data-testid={`${testId}-delete-impact`}>
          Xoá shot {id} “{shot.shot_purpose}” cùng khung đã vẽ.
          {approved ? ` Unit ${unit.unit_id} mất trạng thái đã duyệt nếu còn shot chưa duyệt.` : ""}{" "}
          Các shot khác giữ nguyên.
        </p>
        <p className={researchStyles.hint}>Không khôi phục được. Mã {id} không được dùng lại.</p>
      </FormDialog>
    </article>
  );
}

interface ShotPlace {
  beat: StoryboardBeat;
  unit: StoryboardUnit;
  shot: StoryboardShot;
}

/** Every shot of the film in film order, with the beat and unit it belongs to. */
function shotPlaces(state: StoryboardState): ShotPlace[] {
  return state.beats.flatMap((beat) =>
    beat.units.flatMap((unit) => unit.shots.map((shot) => ({ beat, unit, shot }))),
  );
}

interface ShotModalProps {
  projectId: string;
  state: StoryboardState;
  storyboard: StoryboardControls;
  readOnly: boolean;
  /** The shot shown; null keeps the modal closed. */
  shotId: string | null;
  onShow: (shotId: string | null) => void;
}

const MODAL_TEST_ID = "sb-shot-modal";

/**
 * The shot modal opened from a tile: one shot's detail, with the previous and
 * next shot of the film one click (or ← →) away. After "Duyệt" it moves on to
 * the next shot that still waits for approval.
 */
function ShotModal({ projectId, state, storyboard, readOnly, shotId, onShow }: ShotModalProps) {
  const places = shotPlaces(state);
  const at = shotId === null ? -1 : places.findIndex((p) => p.shot.shot_id === shotId);
  const place = at >= 0 ? places[at] : null;
  // The open shot can disappear on a refresh (deleted, unit rewritten): the modal then closes.
  const gone = shotId !== null && place === null;
  useEffect(() => {
    if (gone) onShow(null);
  }, [gone, onShow]);

  const prev = at > 0 ? places[at - 1].shot.shot_id : null;
  const next = at >= 0 && at < places.length - 1 ? places[at + 1].shot.shot_id : null;

  useEffect(() => {
    if (place === null) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
      // Only while this modal is on top and the key is not moving a caret or a select.
      if (topmostDialog()?.dataset.testid !== MODAL_TEST_ID) return;
      const t = e.target as HTMLElement | null;
      if (t && (t.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(t.tagName))) return;
      const to = e.key === "ArrowLeft" ? prev : next;
      if (to === null) return;
      e.preventDefault();
      onShow(to);
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [place, prev, next, onShow]);

  /** The first shot after the current one, in film order, that is not approved yet. */
  function nextPending(): string | null {
    for (let i = at + 1; i < places.length; i++) {
      if (places[i].shot.status !== "approved") return places[i].shot.shot_id;
    }
    return null;
  }

  return (
    <Dialog
      open={place !== null}
      onClose={() => onShow(null)}
      size="xl"
      testId={MODAL_TEST_ID}
      title={
        place && (
          <>
            Shot {place.shot.shot_id}{" "}
            <span className={researchStyles.hint} data-testid="sb-shot-modal-where">
              {place.beat.key} · {place.beat.title} › {place.unit.unit_id}
            </span>
          </>
        )
      }
      footer={
        <>
          <Button variant="ghost" onClick={() => prev && onShow(prev)} disabled={prev === null} data-testid="sb-shot-modal-prev">
            ‹ Shot trước
          </Button>
          <span className={styles.mono} data-testid="sb-shot-modal-pos">
            {at + 1}/{places.length}
          </span>
          <Button variant="ghost" onClick={() => next && onShow(next)} disabled={next === null} data-testid="sb-shot-modal-next">
            Shot sau ›
          </Button>
          <span className={researchStyles.grow} />
          <Button variant="ghost" onClick={() => onShow(null)} data-testid="sb-shot-modal-done">
            Đóng
          </Button>
        </>
      }
    >
      {place && (
        <ShotDetail
          key={place.shot.shot_id}
          projectId={projectId}
          state={state}
          unit={place.unit}
          shot={place.shot}
          storyboard={storyboard}
          readOnly={readOnly}
          onApproved={() => {
            const to = nextPending();
            if (to !== null) onShow(to);
          }}
        />
      )}
    </Dialog>
  );
}

interface UnitBlockProps {
  projectId: string;
  state: StoryboardState;
  unit: StoryboardUnit;
  storyboard: StoryboardControls;
  readOnly: boolean;
  onOpenShot: (shotId: string) => void;
}

/** Whether the system's AI is writing this unit now. */
function unitRunning(storyboard: StoryboardControls, unit: StoryboardUnit): boolean {
  const r = storyboard.running;
  return typeof r === "object" && r !== null && "unit" in r && r.unit === unit.unit_id;
}

/** One unit: its header with the unit-level actions, then its shots as tiles. */
function UnitBlock({ projectId, state, unit, storyboard, readOnly, onOpenShot }: UnitBlockProps) {
  const [aiOpen, setAiOpen] = useState(false);
  const [adding, setAdding] = useState(false);
  const queue = useShotsRunQueue();
  const queued = queue?.session?.unitId === unit.unit_id ? queue.session : null;
  const testId = `sb-unit-${unit.unit_id}`;
  const running = unitRunning(storyboard, unit);
  const aiDisabled = readOnly || storyboard.busy || storyboard.running !== null || (queue?.session ?? null) !== null;
  const blocker = writeBlocker(state);
  const approvedShots = unit.shots.filter((s) => s.status === "approved").length;
  const hasApproved = approvedShots > 0;

  return (
    <div className={styles.unit} id={testId} data-testid={testId}>
      <div className={styles.unitHead}>
        <div className={styles.unitTitle}>
          <h3>{unit.unit_id}</h3>
          <span className={researchStyles.hint}>{unit.communication_goal}</span>
          {running ? (
            <UnitStatusChip state="running" testId={`${testId}-status`} />
          ) : unit.approved ? (
            <span
              className={`${researchStyles.chip} ${researchStyles.chipOk}`}
              data-testid={`${testId}-status`}
            >
              Unit đã duyệt
            </span>
          ) : (
            <span
              className={`${researchStyles.chip} ${researchStyles.chipWait}`}
              data-testid={`${testId}-status`}
            >
              {unit.written ? "Chưa duyệt đủ shot" : "Chưa có shot"}
            </span>
          )}
          {unit.stale && (
            <span className={researchStyles.chip} data-testid={`${testId}-stale`}>
              lỗi thời: {unit.stale_sources.join(", ")} đã đổi
            </span>
          )}
        </div>
        <div className={styles.foot}>
          <Button
            variant={hasApproved ? "impact" : "run"}
            onClick={() => setAiOpen(true)}
            disabled={aiDisabled || blocker !== ""}
            title={blocker || undefined}
            data-testid={`${testId}-ai`}
          >
            {unit.written ? "AI viết lại unit" : "Viết shot unit này"}
          </Button>
          <AiRunPill runPath={`/v1/projects/${projectId}/storyboard/units/${unit.unit_id}/generate`} onOpen={() => setAiOpen(true)} testId={`${testId}-ai-run`} />
          {unit.approved && (
            <Button
              variant="ghost"
              onClick={() => void unapproveShots(storyboard, [unit])}
              disabled={readOnly || storyboard.busy || storyboard.running !== null}
              data-testid={`${testId}-unapprove`}
            >
              Bỏ duyệt unit
            </Button>
          )}
        </div>
      </div>
      {unit.shots.length === 0 && (
        <p className={researchStyles.hint} data-testid={`${testId}-empty`}>
          Chưa có shot. Cho AI viết hoặc thêm tay.
        </p>
      )}
      <div className={styles.tiles}>
        {unit.shots.map((s) => (
          <ShotTile
            key={s.shot_id}
            projectId={projectId}
            unit={unit}
            shot={s}
            storyboard={storyboard}
            showUnit={false}
            onOpen={() => onOpenShot(s.shot_id)}
          />
        ))}
        <button
          type="button"
          className={`${styles.tile} ${styles.tileAdd}`}
          onClick={() => setAdding(true)}
          disabled={readOnly || storyboard.busy || storyboard.running !== null}
          data-testid={`${testId}-add-shot`}
        >
          + Thêm shot
        </button>
      </div>
      <AiRunDialog
        key={queued ? `queue-${queued.seq}` : "own"}
        open={aiOpen || queued !== null}
        onClose={() => {
          setAiOpen(false);
          if (queued) queue?.stop();
        }}
        autoChannel={queued?.channel}
        onSettled={queued ? queue?.settled : undefined}
        title={
          unit.written
            ? `Viết lại shot của ${unit.unit_id} kèm ghi chú`
            : `Viết shot cho ${unit.unit_id}`
        }
        runPath={`/v1/projects/${projectId}/storyboard/units/${unit.unit_id}/generate`}
        describe={(note) => describeAiRequest((external) => generateStoryboardUnit(projectId, unit.unit_id, note, { external }))}
        renderPreview={(p) => <StoryboardRunPreview kind="unit" preview={p} />}
        impact={
          <p className={researchStyles.hint} data-testid={`${testId}-ai-impact`}>
            AI viết riêng {unit.unit_id} trong một lượt, đọc shot của unit liền trước, rồi dựng
            khung từng shot. Trường bạn đã sửa tay được giữ.
            {hasApproved
              ? ` ${approvedShots} shot đã duyệt của unit về “Chưa duyệt” và khung vẽ lại nếu đổi.`
              : ""}{" "}
            Các unit khác giữ nguyên.
          </p>
        }
        onApplied={storyboard.reload}
        testId={`${testId}-ai-dialog`}
      />
      <ShotDialog
        open={adding}
        onClose={() => setAdding(false)}
        unit={unit}
        shot={null}
        assets={state.assets.items}
        onSave={(fields) => storyboard.addShot(unit.unit_id, fields)}
      />
    </div>
  );
}

/**
 * Takes back the approval of every approved shot in the given units, one call
 * after another so each answer builds on the previous one. Stops at the first
 * failure, whose error shows beside that shot; returns whether all succeeded.
 */
async function unapproveShots(
  storyboard: StoryboardControls,
  units: readonly StoryboardUnit[],
): Promise<boolean> {
  for (const unit of units) {
    for (const shot of unit.shots) {
      if (shot.status !== "approved") continue;
      if (!(await storyboard.unapproveShot(unit.unit_id, shot.shot_id))) return false;
    }
  }
  return true;
}

interface BeatBlockProps {
  projectId: string;
  state: StoryboardState;
  beat: StoryboardBeat;
  storyboard: StoryboardControls;
  readOnly: boolean;
  onOpenShot: (shotId: string) => void;
}

/** One beat: its title, and its units one under the other. */
function BeatBlock({ projectId, state, beat, storyboard, readOnly, onOpenShot }: BeatBlockProps) {
  const testId = `sb-beat-${beat.key}`;
  const shots = beat.units.flatMap((u) => u.shots);
  const approvedCount = shots.filter((s) => s.status === "approved").length;
  return (
    <div className={styles.beat} id={testId} data-testid={testId}>
      <div className={styles.beatHead}>
        <span className={styles.beatTitle}>
          {beat.key} · {beat.title}
        </span>
        <span className={styles.foot}>
          {beat.approved ? (
            <>
              <span className={`${researchStyles.chip} ${researchStyles.chipOk}`} data-testid={`${testId}-status`}>
                Beat đã duyệt
              </span>
              <Button
                variant="ghost"
                onClick={() => void unapproveShots(storyboard, beat.units)}
                disabled={readOnly || storyboard.busy || storyboard.running !== null}
                data-testid={`${testId}-unapprove`}
              >
                Bỏ duyệt beat
              </Button>
            </>
          ) : (
            <span className={researchStyles.chip} data-testid={`${testId}-status`}>
              {approvedCount}/{shots.length} shot đã duyệt
            </span>
          )}
        </span>
      </div>
      {beat.units.map((u) => (
        <UnitBlock
          key={u.unit_id}
          projectId={projectId}
          state={state}
          unit={u}
          storyboard={storyboard}
          readOnly={readOnly}
          onOpenShot={onOpenShot}
        />
      ))}
    </div>
  );
}

/** How block 3 lays out the shots: grouped by beat and unit, or the whole film in one grid. */
export type ShotsView = "beat" | "film";

const viewKey = (projectId: string) => `storyboard.shotsView.${projectId}`;

/** The view the Creator last chose for this project; "beat" when none was saved. */
function savedView(projectId: string): ShotsView {
  try {
    return window.localStorage.getItem(viewKey(projectId)) === "film" ? "film" : "beat";
  } catch {
    // Storage can be blocked (private mode, policy); the default view then shows.
    return "beat";
  }
}

function saveView(projectId: string, view: ShotsView): void {
  try {
    window.localStorage.setItem(viewKey(projectId), view);
  } catch {
    // Storage blocked: the choice holds for this visit only, which the toggle state already gives.
  }
}

interface StoryboardShotsTabProps {
  projectId: string;
  state: StoryboardState;
  storyboard: StoryboardControls;
  readOnly: boolean;
  /** Set when a finding asks to open a shot; the tab opens it in the shot modal. */
  focusShot: string | null;
  onFocused: () => void;
}

/**
 * Block "Shot" of step 11: every shot as a frame tile, grouped by beat and unit
 * or as one grid of the whole film. A tile opens the shot modal, which holds the
 * shot's detail and every action on it.
 */
export function StoryboardShotsTab({
  projectId,
  state,
  storyboard,
  readOnly,
  focusShot,
  onFocused,
}: StoryboardShotsTabProps) {
  const [chosen, setChosen] = useState<ShotsView>(() => savedView(projectId));
  const [openShot, setOpenShot] = useState<string | null>(null);
  // The run queue opens each unit's AI dialog from the unit header, which only the "by beat" view has.
  const queueRunning = (useShotsRunQueue()?.session ?? null) !== null;
  const view: ShotsView = queueRunning ? "beat" : chosen;
  const places = shotPlaces(state);

  useEffect(() => setChosen(savedView(projectId)), [projectId]);

  function choose(v: ShotsView) {
    setChosen(v);
    saveView(projectId, v);
  }

  // A request from another block to open a shot (a finding) or a unit ("Tới VP-…"). A unit opens
  // on its first shot still waiting for approval; a unit with none is shown in the "by beat" view.
  useEffect(() => {
    if (!focusShot) return;
    const unit = allUnits(state).find((u) => u.unit_id === focusShot);
    if (unit) {
      const waiting = unit.shots.find((s) => s.status !== "approved");
      if (waiting) {
        setOpenShot(waiting.shot_id);
      } else {
        setChosen("beat");
        revealElement(`sb-unit-${unit.unit_id}`);
      }
    } else if (allShots(state).some((s) => s.shot_id === focusShot)) {
      setOpenShot(focusShot);
    }
    onFocused();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [focusShot]);

  return (
    <>
      <Card data-testid="sb-shots">
        <div className={researchStyles.body}>
          <div className={researchStyles.head}>
            <h3>Shot theo beat và unit</h3>
            <span className={researchStyles.grow} />
            <div className={styles.segmented} role="group" aria-label="Cách xem shot">
              <Button
                variant={view === "beat" ? "view" : "ghost"}
                aria-pressed={view === "beat"}
                onClick={() => choose("beat")}
                data-testid="sb-view-beat"
              >
                Theo beat
              </Button>
              <Button
                variant={view === "film" ? "view" : "ghost"}
                aria-pressed={view === "film"}
                onClick={() => choose("film")}
                disabled={queueRunning || places.length === 0}
                title={queueRunning ? "Đang chạy AI theo hàng: xem theo beat để thấy unit nào đang chạy" : undefined}
                data-testid="sb-view-film"
              >
                Cả phim
              </Button>
            </div>
            <BulkShotActions state={state} storyboard={storyboard} readOnly={readOnly} testId="sb-shots-bulk" />
          </div>
          <p className={researchStyles.hint}>
            Bấm một khung để xem chi tiết, sửa, vẽ lại hay duyệt shot. Viền vàng đứt là khung cũ, cần vẽ lại.
            Shot có lỗi máy kiểm hoặc khung cũ ở lại khi duyệt tất cả.
          </p>
        </div>
      </Card>
      {view === "film" ? (
        <div className={styles.tiles} data-testid="sb-film">
          {places.map(({ unit, shot }) => (
            <ShotTile
              key={shot.shot_id}
              projectId={projectId}
              unit={unit}
              shot={shot}
              storyboard={storyboard}
              showUnit
              onOpen={() => setOpenShot(shot.shot_id)}
            />
          ))}
        </div>
      ) : (
        <div className={styles.beat} data-testid="sb-beats">
          {state.beats.map((b) => (
            <BeatBlock
              key={b.key}
              projectId={projectId}
              state={state}
              beat={b}
              storyboard={storyboard}
              readOnly={readOnly}
              onOpenShot={setOpenShot}
            />
          ))}
        </div>
      )}
      <ShotModal
        projectId={projectId}
        state={state}
        storyboard={storyboard}
        readOnly={readOnly}
        shotId={openShot}
        onShow={setOpenShot}
      />
    </>
  );
}
