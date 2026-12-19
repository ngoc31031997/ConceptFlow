import { useEffect, useState } from "react";
import {
  ASSET_VIEW_LABELS,
  CLOSEST_VIEW_LABELS,
  describeAiRequest,
  type AiChannel,
  generateStoryboardAssetDetail,
  generateStoryboardAssets,
  EXEMPLAR_FOLDER_ID,
  listIllustrationFolders,
  storyboardAssetPreviewUrl,
  type AssetTypeCatalog,
  type IllustrationFolder,
  type StoryboardAsset,
  type StoryboardState,
} from "../../api/client";
import type { StoryboardControls } from "../../hooks/useStoryboard";
import researchStyles from "../research/research.module.css";
import { Button, Dialog, Select } from "../ui";
import { AiRunDialog, AiRunPill, ChannelButton } from "../airun/AiRunDialog";
import { useAiRuns } from "../airun/AiRunsContext";
import { useAssetTypes } from "../../hooks/useAssetTypes";
import { assetDrawRunPath, AssetDrawDialog, type AssetDrawKind } from "./StoryboardAssetDrawDialog";
import { DRAW_ERROR_LABEL, StoryboardRunPreview } from "./StoryboardRunPreview";
import { FormDialog } from "../visualplan/PlanDialogs";
import { AssetDialog } from "./AssetDialog";
import { AssetSpecList, AssetSpecWarning } from "./AssetSpecList";
import { StoryboardAssetDetailCard } from "./StoryboardAssetDetailCard";
import { AssetDetailRunQueueProvider, useAssetDetailRunQueue, type RunQueueSession } from "./RunQueue";
import {
  ASSET_DETAIL_LEVEL_LABELS,
  ASSET_KIND_LABELS,
  assetTierLabel,
  assetTypeText,
  interactionText,
  typeRequirementText,
  DEFAULT_LIBRARY_FOLDER,
  PROJECT_FOLDER_ID,
  allUnits,
  assetDetailRunPath,
  assetsToDraw,
  drawBlocker,
  gridCountText,
  listApproveBlocker,
} from "./storyboardModel";
import styles from "./storyboard.module.css";

const STATUS_CHIP: Record<string, { label: string; className: string }> = {
  approved: { label: "✓ Đã duyệt", className: researchStyles.chipOk },
  drawn: { label: "Đã vẽ, chờ duyệt", className: researchStyles.chipRun },
  planned: { label: "Chưa vẽ", className: researchStyles.chipWait },
  stale: { label: "Cần vẽ lại · chi tiết đã đổi", className: researchStyles.chipWait },
};

function AssetStatusChip({ status, testId }: { status: string; testId: string }) {
  const chip = STATUS_CHIP[status] ?? STATUS_CHIP.planned;
  return (
    <span className={`${researchStyles.chip} ${chip.className}`} data-testid={testId}>
      {chip.label}
    </span>
  );
}

/** Kind · tier (named for the kind) · closest view · computed detail level, in one line. */
function kindTier(asset: StoryboardAsset): string {
  return [
    ASSET_KIND_LABELS[asset.kind] ?? asset.kind,
    assetTierLabel(asset.kind, asset.tier),
    CLOSEST_VIEW_LABELS[asset.closest_view] ?? asset.closest_view,
    ASSET_DETAIL_LEVEL_LABELS[asset.detail_level] ?? asset.detail_level,
  ].join(" · ");
}

/** The angles of an asset, named and joined. */
function viewsText(asset: StoryboardAsset): string {
  return asset.views.map((v) => ASSET_VIEW_LABELS[v] ?? v).join(", ");
}

/** The interactions of an asset, one per line, the target shown by the asset's name; "—" when it has none. */
function InteractionLines({ asset, assets, testId }: { asset: StoryboardAsset; assets: StoryboardAsset[]; testId: string }) {
  if (asset.interactions.length === 0) return <span data-testid={testId}>—</span>;
  return (
    <ul className={styles.plainList} data-testid={testId}>
      {asset.interactions.map((i, n) => (
        <li key={n}>{interactionText(i, assets)}</li>
      ))}
    </ul>
  );
}

/** The parts of an asset that move, with their pivots; "—" when it has none. */
function articulationText(asset: StoryboardAsset): string {
  return asset.articulation.length > 0 ? asset.articulation.map((a) => `${a.part} (${a.pivot})`).join(", ") : "—";
}

/** The states of an asset as tags; "—" when it has none. */
function StateTags({ asset, testId }: { asset: StoryboardAsset; testId: string }) {
  if (asset.states.length === 0) return <span data-testid={testId}>—</span>;
  return (
    <span className={styles.tags} data-testid={testId}>
      {asset.states.map((s) => (
        <span key={s.state_id} className={styles.tag} title={s.description}>
          {s.state_id}
        </span>
      ))}
    </span>
  );
}

/** The type of an asset ("Đạo cụ · device") and the asset it is attached to, or "" for an asset with neither. */
function typeLine(asset: StoryboardAsset, catalog: AssetTypeCatalog | null, assets: StoryboardAsset[]): string {
  const parent = asset.parent_asset_id === "" ? "" : `gắn vào ${assets.find((a) => a.asset_id === asset.parent_asset_id)?.name ?? asset.parent_asset_id}`;
  return [assetTypeText(asset, catalog), parent].filter((x) => x !== "").join(" · ");
}

/**
 * The preview of an asset: a turnaround sheet (several angles) or a state grid (several states) is
 * wide, a single drawing is square; either fits its box whole.
 */
function previewShape(asset: StoryboardAsset): string {
  const sheet = asset.views.length > 1 || (asset.states.length > 1 && asset.kind !== "backdrop");
  return sheet ? styles.thumb : `${styles.thumb} ${styles.thumbSquare}`;
}

/** Where an asset stands in the detail queue: its run is open now, it waits for its turn, or it is not queued. */
function queuedState(session: RunQueueSession | null, id: string): "writing" | "waiting" | null {
  if (!session) return null;
  if (session.itemId === id) return "writing";
  return session.rest.includes(id) ? "waiting" : null;
}

interface AssetRowProps {
  projectId: string;
  asset: StoryboardAsset;
  /** Every asset of the list: an interaction names the asset it aims at from it. */
  assets: StoryboardAsset[];
  /** The asset type catalog, or null while it loads or when it could not be read. */
  catalog: AssetTypeCatalog | null;
  storyboard: StoryboardControls;
  readOnly: boolean;
  onEdit: () => void;
  onDelete: () => void;
}

/**
 * One row of the asset list: what the asset is, which units it shows in,
 * whether its detail is written, and the actions that change the list entry.
 */
function AssetRow({ projectId, asset, assets, catalog, storyboard, readOnly, onEdit, onDelete }: AssetRowProps) {
  const [detailing, setDetailing] = useState(false);
  const queue = useAssetDetailRunQueue();
  const session = queue?.session ?? null;
  const id = asset.asset_id;
  const testId = `sb-asset-${id}`;
  const runPath = assetDetailRunPath(projectId, id);
  const inQueue = queuedState(session, id);
  const queued = inQueue === "writing" ? session : null;
  const disabled = readOnly || storyboard.busy || storyboard.running !== null || session !== null;
  const editDisabled = readOnly || storyboard.busy || inQueue === "writing";
  const inUse = asset.used_by.length > 0;
  const typeInfo = typeLine(asset, catalog, assets);
  const requirement = typeRequirementText(asset, catalog);

  return (
    <tr id={`sb-asset-row-${id}`} data-testid={`sb-asset-row-${id}`}>
      <td>
        <b>{asset.name}</b> <span className={styles.mono}>{id}</span>
        <div className={researchStyles.hint} data-testid={`${testId}-portrayal`}>
          {asset.has_detail ? asset.portrayal : "Chưa viết chi tiết"}
        </div>
      </td>
      <td>
        {typeInfo !== "" && (
          <div className={styles.mono} data-testid={`${testId}-type`}>
            {typeInfo}
          </div>
        )}
        <div data-testid={`${testId}-kind`}>{kindTier(asset)}</div>
        <div className={researchStyles.hint} data-testid={`${testId}-views`}>
          Góc: {viewsText(asset)}
        </div>
        <InteractionLines asset={asset} assets={assets} testId={`${testId}-interactions`} />
        <div className={researchStyles.hint} data-testid={`${testId}-parts`}>
          Bộ phận: {articulationText(asset)}
        </div>
        <AssetSpecList asset={asset} assets={assets} testId={testId} />
        <AssetSpecWarning asset={asset} testId={`${testId}-spec-missing`} />
        {requirement !== "" && (
          <p className={`${styles.notice} ${styles.noticeWarn}`} data-testid={`${testId}-requirement`}>
            {requirement}.
          </p>
        )}
      </td>
      <td>
        <StateTags asset={asset} testId={`${testId}-states`} />
      </td>
      <td>
        <span className={styles.tags} data-testid={`${testId}-units`}>
          {asset.units.length > 0
            ? asset.units.map((u) => (
                <span key={u} className={styles.tag}>
                  {u}
                </span>
              ))
            : "Chưa gắn unit nào"}
        </span>
      </td>
      <td>
        {inQueue === "writing" ? (
          <span className={`${researchStyles.chip} ${researchStyles.chipRun}`} data-testid={`${testId}-detail-state`}>
            ● Đang viết
          </span>
        ) : inQueue === "waiting" ? (
          <span className={`${researchStyles.chip} ${researchStyles.chipWait}`} data-testid={`${testId}-detail-state`}>
            Chờ lượt
          </span>
        ) : (
          <span
            className={`${researchStyles.chip} ${asset.has_detail ? researchStyles.chipOk : researchStyles.chipWait}`}
            data-testid={`${testId}-detail-state`}
          >
            {asset.has_detail ? "Đã có chi tiết" : "Chưa có chi tiết"}
          </span>
        )}
        <div className={researchStyles.hint}>
          Hình gốc: <span className={styles.mono}>{asset.base_illustration_id || "Vẽ mới"}</span>
        </div>
      </td>
      <td>
        <div className={styles.assetListActions}>
          <Button
            variant="ghost"
            onClick={onEdit}
            disabled={editDisabled}
            data-testid={`${testId}-edit`}
          >
            Sửa
          </Button>
          <Button
            variant="run"
            onClick={() => setDetailing(true)}
            disabled={disabled}
            data-testid={`${testId}-detail`}
          >
            {asset.has_detail ? "AI viết lại chi tiết" : "AI viết chi tiết"}
          </Button>
          <AiRunPill runPath={runPath} onOpen={() => setDetailing(true)} testId={`${testId}-detail-run`} />
          <Button
            variant="dangerGhost"
            onClick={onDelete}
            disabled={editDisabled || inUse}
            title={inUse ? `Shot ${asset.used_by.join(", ")} đang dùng tài sản này` : undefined}
            data-testid={`${testId}-delete`}
          >
            Xoá
          </Button>
        </div>
        <AiRunDialog
          key={queued ? `queue-${queued.seq}` : "own"}
          open={detailing || queued !== null}
          onClose={() => {
            setDetailing(false);
            if (queued) queue?.stop();
          }}
          autoChannel={queued?.channel}
          onSettled={queued ? queue?.settled : undefined}
          title={
            asset.has_detail
              ? `Viết lại chi tiết của ${asset.name} kèm ghi chú`
              : `Viết chi tiết cho ${asset.name}`
          }
          runPath={runPath}
          describe={(note) => describeAiRequest((external) => generateStoryboardAssetDetail(projectId, id, note, { external }))}
          renderPreview={(p) => <StoryboardRunPreview kind="asset_detail" preview={p} />}
          impact={
            <p className={researchStyles.hint} data-testid={`${testId}-detail-impact`}>
              AI chỉ đọc mục khái niệm của tài sản, bảng màu, các unit nó xuất hiện (
              {asset.units.length > 0 ? asset.units.join(", ") : "chưa gắn unit nào"}) và tóm tắt
              các tài sản khác. Không đổi tên, loại, hạng hay hình gốc; trường bạn đã sửa tay giữ
              nguyên. Danh sách tài sản về “Chờ duyệt”.
              {asset.status !== "planned"
                ? " Nếu chi tiết đổi, tài sản về “Chưa vẽ” (hình giữ tới lần vẽ lại)."
                : ""}
            </p>
          }
          onApplied={storyboard.reload}
          testId={`${testId}-detail-dialog`}
        />
      </td>
    </tr>
  );
}

interface AssetListSectionProps {
  projectId: string;
  state: StoryboardState;
  storyboard: StoryboardControls;
  readOnly: boolean;
}

/**
 * Section 1 of step 11, the asset list: the AI (or the Creator) names the
 * assets, the AI writes each one's detail, and the Creator approves the list,
 * which opens the drawing in section 2.
 */
export function StoryboardAssetListSection(props: AssetListSectionProps) {
  return (
    <AssetDetailRunQueueProvider state={props.state}>
      <AssetListBody {...props} />
    </AssetDetailRunQueueProvider>
  );
}

/** The asset list's actions, detail card, table and dialogs; the list-wide actions wait while the detail queue runs. */
function AssetListBody({ projectId, state, storyboard, readOnly }: AssetListSectionProps) {
  const [editing, setEditing] = useState<StoryboardAsset | "new" | null>(null);
  const [deleting, setDeleting] = useState<StoryboardAsset | null>(null);
  const [aiOpen, setAiOpen] = useState(false);
  const { catalog, error: catalogError } = useAssetTypes();
  const queueRunning = (useAssetDetailRunQueue()?.session ?? null) !== null;
  const items = state.assets.items;
  const disabled = readOnly || storyboard.busy || storyboard.running !== null || queueRunning;
  const approveBlocker = listApproveBlocker(state);

  return (
    <>
      <div className={researchStyles.actions}>
        <Button
          variant="ghost"
          onClick={() => setEditing("new")}
          disabled={disabled}
          data-testid="sb-asset-add"
        >
          + Thêm tài sản
        </Button>
        <Button
          variant="run"
          onClick={() => setAiOpen(true)}
          disabled={disabled}
          data-testid="sb-assets-generate"
        >
          {items.length > 0 ? "AI lập lại danh sách" : "AI lập danh sách"}
        </Button>
        <AiRunPill runPath={`/v1/projects/${projectId}/storyboard/assets/generate`} onOpen={() => setAiOpen(true)} testId="sb-assets-run" />
      </div>
      {items.length === 0 ? (
        <p className={researchStyles.hint} data-testid="sb-assets-empty">
          Chưa có tài sản. Thêm tay hoặc cho AI lập danh sách từ ngôn ngữ hình ảnh và các unit.
        </p>
      ) : (
        <>
          <StoryboardAssetDetailCard
            projectId={projectId}
            state={state}
            storyboard={storyboard}
            readOnly={readOnly}
          />
          <div className={styles.assetListBox}>
            <table className={`${styles.assetTable} ${styles.assetListTable}`} data-testid="sb-asset-list">
              <thead>
                <tr>
                  <th>Tên · mã · cảm giác</th>
                  <th>Loại · hạng · cỡ cảnh · chi tiết</th>
                  <th>Trạng thái</th>
                  <th>Unit</th>
                  <th>Chi tiết · hình gốc</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {items.map((a) => (
                  <AssetRow
                    key={a.asset_id}
                    assets={items}
                    catalog={catalog}
                    projectId={projectId}
                    asset={a}
                    storyboard={storyboard}
                    readOnly={readOnly}
                    onEdit={() => setEditing(a)}
                    onDelete={() => setDeleting(a)}
                  />
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
      <div className={researchStyles.actions}>
        <span className={researchStyles.grow} />
        {state.assets.approved ? (
          <Button
            variant="ghost"
            onClick={() => void storyboard.unapproveAssetList()}
            disabled={disabled}
            data-testid="sb-assets-unapprove"
          >
            Bỏ duyệt danh sách
          </Button>
        ) : (
          <Button
            variant="primary"
            onClick={() => void storyboard.approveAssetList()}
            disabled={disabled || approveBlocker !== ""}
            title={approveBlocker || undefined}
            data-testid="sb-assets-approve"
          >
            Duyệt danh sách
          </Button>
        )}
      </div>
      {!state.assets.approved && approveBlocker !== "" && items.length > 0 && (
        <p className={researchStyles.hint} data-testid="sb-assets-approve-blocker">
          {approveBlocker}.
        </p>
      )}

      <AssetDialog
        open={editing !== null}
        onClose={() => setEditing(null)}
        asset={editing === "new" || editing === null ? null : editing}
        unitIds={allUnits(state).map((u) => u.unit_id)}
        assets={state.assets.items}
        catalog={catalog}
        catalogError={catalogError}
        onSave={(fields) =>
          editing === "new" || editing === null
            ? storyboard.addAsset(fields)
            : storyboard.editAsset(editing.asset_id, fields)
        }
      />
      <FormDialog
        open={deleting !== null}
        onClose={() => setDeleting(null)}
        title={`Xoá tài sản ${deleting?.asset_id ?? ""} · ${deleting?.name ?? ""}?`}
        confirmLabel="Xoá tài sản"
        confirmVariant="danger"
        hasInput={false}
        onConfirm={() => (deleting ? storyboard.deleteAsset(deleting.asset_id) : Promise.resolve())}
        size="sm"
        testId="sb-asset-delete-dialog"
      >
        <p data-testid="sb-asset-delete-impact">
          Xoá hình đã vẽ và mô tả của tài sản. Chưa shot nào dùng nó.
          {deleting?.library_illustration_id ? " Hình đã đưa vào thư viện được giữ lại." : ""}
        </p>
        <p className={researchStyles.hint}>
          Không khôi phục được. Mã {deleting?.asset_id} không được dùng lại.
        </p>
      </FormDialog>
      <AiRunDialog
        open={aiOpen}
        onClose={() => setAiOpen(false)}
        title={items.length > 0 ? "AI lập lại danh sách tài sản" : "AI lập danh sách tài sản"}
        runPath={`/v1/projects/${projectId}/storyboard/assets/generate`}
        describe={(note) => describeAiRequest((external) => generateStoryboardAssets(projectId, note, { external }))}
        renderPreview={(p) => <StoryboardRunPreview kind="assets" preview={p} />}
        impact={
          <p className={researchStyles.hint}>
            AI đọc ngôn ngữ hình ảnh, kế hoạch và chuỗi hình đã chốt cùng hình đã duyệt của thư
            viện, và chỉ lập khung danh sách (tên, nhóm, loại, tài sản cha, hạng, cỡ cảnh, thao tác, góc nhìn, hình gốc, unit); chi tiết từng tài
            sản viết ở lượt sau. Tài sản giữ mã khi AI giữ nó; trường bạn đã sửa tay giữ nguyên; tài
            sản đang được shot dùng không bị bỏ. Danh sách về “Chờ duyệt”; tài sản không đổi không
            phải vẽ lại.
          </p>
        }
        onApplied={storyboard.reload}
        testId="sb-assets-dialog"
      />
    </>
  );
}

interface AssetCardProps {
  projectId: string;
  projectName: string;
  asset: StoryboardAsset;
  folders: IllustrationFolder[];
  foldersError: string | null;
  state: StoryboardState;
  storyboard: StoryboardControls;
  readOnly: boolean;
  /** The asset type catalog, or null while it loads or when it could not be read. */
  catalog: AssetTypeCatalog | null;
  /** Opens the drawing dialog of this asset on one of its three turns. */
  onDraw: (kind: AssetDrawKind) => void;
}

/**
 * One asset to draw: its preview, what it should look like, whether approving
 * puts it in the library and where, and the actions that draw, redraw or
 * approve it.
 */
/** The drawing turns of an asset, in the order the card looks for one whose code was refused. */
const DRAW_KINDS: AssetDrawKind[] = ["fix", "redraw", "draw"];

function AssetCard({
  projectId,
  projectName,
  asset,
  folders,
  foldersError,
  state,
  storyboard,
  readOnly,
  catalog,
  onDraw,
}: AssetCardProps) {
  const id = asset.asset_id;
  const testId = `sb-asset-${id}`;
  const approved = asset.status === "approved";
  // A planned asset that still has a picture was drawn before its detail changed:
  // the old picture stays as a reference until the redraw, and is never approvable.
  const stale = asset.status === "planned" && asset.preview_path !== "";
  const [detailOpen, setDetailOpen] = useState(false);
  const pendingKey = `asset:${id}`;
  const itemPending = storyboard.isPending(pendingKey);
  const disabled = readOnly || storyboard.busy || storyboard.running !== null || itemPending;
  const editDisabled = readOnly || storyboard.busy || itemPending;
  const drawReason = drawBlocker(asset, state, catalog);
  const typeInfo = typeLine(asset, catalog, state.assets.items);
  const ai = useAiRuns();
  // A drawing turn whose code could not be read stays open until the Creator resends it with its
  // error, redraws it or drops it; the card names the error and opens that turn.
  const failedKind = DRAW_KINDS.find((k) => ai.runs[assetDrawRunPath(projectId, id, k)]?.status === "unreadable");
  const failedError = failedKind ? ai.runs[assetDrawRunPath(projectId, id, failedKind)].error_detail : undefined;
  const inUse = asset.used_by.length > 0;
  // The system folder "Từ dự án" is the default entry; the Hình mẫu folder only takes exemplars.
  const folderOptions = folders.filter(
    (f) => f.id !== EXEMPLAR_FOLDER_ID && f.id !== PROJECT_FOLDER_ID,
  );
  const folderValue = asset.library_folder_id === PROJECT_FOLDER_ID ? "" : asset.library_folder_id;
  const folderKnown = folderValue === "" || folderOptions.some((f) => f.id === folderValue);


  return (
    <>
      <article id={testId} className={styles.card} data-testid={testId}>
        <div className={styles.cardHead}>
          <div>
            <h4>{asset.name}</h4>
            <span className={styles.mono}>{id}</span>
          </div>
          <AssetStatusChip status={stale ? "stale" : asset.status} testId={`${testId}-status`} />
        </div>
        {asset.preview_path !== "" ? (
          <div className={styles.previewWrap}>
            <img
              className={`${previewShape(asset)} ${stale ? styles.previewOld : ""}`}
              src={storyboardAssetPreviewUrl(projectId, id, asset.version)}
              alt={`Xem trước tài sản ${asset.name}`}
              data-testid={`${testId}-preview`}
            />
            {stale && (
              <span className={styles.previewOldTag} data-testid={`${testId}-preview-old`}>
                Hình cũ
              </span>
            )}
          </div>
        ) : (
          <div
            className={`${previewShape(asset)} ${styles.placeholder}`}
            data-testid={`${testId}-empty`}
          >
            Chưa vẽ
          </div>
        )}
        <dl className={styles.kv}>
          {typeInfo !== "" && (
            <>
              <dt>Nhóm · loại</dt>
              <dd data-testid={`${testId}-type`}>{typeInfo}</dd>
            </>
          )}
          <dt>Loại · hạng</dt>
          <dd>{kindTier(asset)}</dd>
          <dt>Góc</dt>
          <dd>{viewsText(asset)}</dd>
          {asset.states.length > 0 && (
            <>
              <dt>Trạng thái</dt>
              <dd>
                <StateTags asset={asset} testId={`${testId}-states`} />
              </dd>
              <dt>Lưới xem trước</dt>
              <dd data-testid={`${testId}-grid-count`}>{gridCountText(asset)}</dd>
            </>
          )}
          <dt>Shot dùng</dt>
          <dd>{inUse ? `${asset.used_by.length} shot` : "Chưa shot nào"}</dd>
        </dl>
        {asset.warnings.length > 0 && (
          <p className={`${styles.notice} ${styles.noticeWarn}`} data-testid={`${testId}-warn-count`}>
            {asset.warnings.length} cảnh báo · xem ở Chi tiết
          </p>
        )}
        <AssetSpecWarning asset={asset} testId={`${testId}-card-spec-missing`} />
        {failedKind && (
          <div className={`${styles.notice} ${styles.noticeBad}`} role="alert" data-testid={`${testId}-draw-failed`}>
            <span>
              Lỗi vẽ
              {failedError
                ? ` · ${DRAW_ERROR_LABEL[failedError.kind] ?? failedError.kind}${failedError.line !== null ? ` · dòng ${failedError.line}` : ""}`
                : ""}
            </span>
            <span>
              <Button
                variant="view"
                onClick={() => onDraw(failedKind)}
                disabled={readOnly}
                data-testid={`${testId}-draw-failed-open`}
              >
                Xem lỗi
              </Button>
            </span>
          </div>
        )}
        <div className={styles.foot}>
          <Button
            variant="view"
            onClick={() => setDetailOpen(true)}
            data-testid={`${testId}-info`}
          >
            Chi tiết
          </Button>
          {asset.status === "planned" && (
            <Button
              variant="run"
              onClick={() => onDraw("draw")}
              disabled={disabled || drawReason !== ""}
              title={drawReason || undefined}
              data-testid={`${testId}-draw`}
            >
              {stale ? "Vẽ lại" : "Vẽ"}
            </Button>
          )}
          {asset.status === "drawn" && (
            <>
              <Button
                variant="run"
                onClick={() => onDraw("redraw")}
                disabled={disabled || drawReason !== ""}
                title={drawReason || undefined}
                data-testid={`${testId}-redraw`}
              >
                Vẽ lại
              </Button>
              <Button
                variant="primary"
                onClick={() => void storyboard.approveAsset(id, projectName)}
                disabled={disabled}
                data-testid={`${testId}-approve`}
              >
                Duyệt
              </Button>
            </>
          )}
          {approved && (
            <Button
              variant="ghost"
              onClick={() => void storyboard.unapproveAsset(id)}
              disabled={disabled}
              data-testid={`${testId}-unapprove`}
            >
              Bỏ duyệt
            </Button>
          )}
        </div>
        {(["draw", "redraw", "fix"] as const).map((kind) => (
          <AiRunPill
            key={kind}
            runPath={assetDrawRunPath(projectId, id, kind)}
            onOpen={() => onDraw(kind)}
            testId={`${testId}-${kind}-run`}
          />
        ))}
        {storyboard.errorFor(pendingKey) && (
          <p className={researchStyles.error} role="alert" data-testid={`${testId}-error`}>
            {storyboard.errorFor(pendingKey)}
          </p>
        )}
        {asset.status !== "approved" && drawReason !== "" && !state.kit.missing && (
          <p className={researchStyles.hint} data-testid={`${testId}-draw-reason`}>
            {drawReason}.
          </p>
        )}
      </article>
        <Dialog
          open={detailOpen}
          onClose={() => setDetailOpen(false)}
          title={`${asset.name} · ${id}`}
          size="full"
          testId={`${testId}-info-dialog`}
          footer={
            <Button variant="ghost" onClick={() => setDetailOpen(false)}>
              Đóng
            </Button>
          }
        >
          {asset.preview_path !== "" && (
            <img
              className={`${styles.thumb} ${styles.detailPreview}`}
              src={storyboardAssetPreviewUrl(projectId, id, asset.version)}
              alt={`Xem trước tài sản ${asset.name}`}
            />
          )}
          <dl className={styles.kv}>
            {typeInfo !== "" && (
              <>
                <dt>Nhóm · loại</dt>
                <dd data-testid={`${testId}-info-type`}>{typeInfo}</dd>
              </>
            )}
            <dt>Loại · hạng</dt>
            <dd data-testid={`${testId}-info-kind`}>{kindTier(asset)}</dd>
            <dt>Góc nhìn</dt>
            <dd data-testid={`${testId}-info-views`}>{viewsText(asset)}</dd>
            <dt>Thao tác</dt>
            <dd>
              <InteractionLines asset={asset} assets={state.assets.items} testId={`${testId}-info-interactions`} />
            </dd>
            <dt>Bộ phận cử động</dt>
            <dd data-testid={`${testId}-info-parts`}>{articulationText(asset)}</dd>
            <dt>Trạng thái</dt>
            <dd data-testid={`${testId}-info-states`}>
              {asset.states.length > 0
                ? asset.states.map((s) => `${s.state_id}: ${s.description}`).join("; ")
                : "—"}
            </dd>
            <dt>Quy tắc áp dụng</dt>
            <dd data-testid={`${testId}-info-rules`}>
              {asset.visual_rule_refs.length > 0 ? asset.visual_rule_refs.join(", ") : "—"}
            </dd>
            <dt>Duyệt</dt>
            <dd>
              <AssetStatusChip status={asset.status} testId={`${testId}-detail-status`} />
            </dd>
          </dl>
          <AssetSpecList asset={asset} assets={state.assets.items} testId={`${testId}-info`} />
          <AssetSpecWarning asset={asset} testId={`${testId}-info-spec-missing`} />
          <dl className={styles.kv}>
            <dt>Cảm giác</dt>
            <dd>{asset.has_detail ? asset.portrayal : "Chưa viết chi tiết"}</dd>
            <dt>Không gợi ý</dt>
            <dd>{asset.must_not_imply.length > 0 ? asset.must_not_imply.join("; ") : "—"}</dd>
            <dt>{asset.states.length === 0 && asset.expressions.length > 0 ? "Màu · biểu cảm" : "Màu"}</dt>
            <dd data-testid={`${testId}-tokens`}>
              {asset.palette_tokens.length > 0 ? asset.palette_tokens.join(", ") : "—"}
              {asset.states.length === 0 && asset.expressions.length > 0 ? ` · ${asset.expressions.join(", ")}` : ""}
            </dd>
            <dt>Shot dùng</dt>
            <dd>{inUse ? asset.used_by.join(", ") : "Chưa shot nào"}</dd>
          </dl>
          {asset.warnings.length > 0 && (
            <ul className={`${styles.notice} ${styles.noticeWarn} ${styles.noticeList}`}>
              {asset.warnings.map((w) => (
                <li key={`${w.line ?? ""}${w.message}`}>{w.message}</li>
              ))}
            </ul>
          )}
          <div className={styles.libRow} data-testid={`${testId}-library`}>
            <label>
              <input
                type="checkbox"
                checked={asset.to_library}
                disabled={editDisabled || approved}
                onChange={(e) => void storyboard.patchAsset(id, { to_library: e.target.checked })}
                data-testid={`${testId}-to-library`}
              />{" "}
              Đưa vào thư viện khi duyệt, thư mục
            </label>
            <Select
              aria-label="Thư mục thư viện"
              value={folderKnown ? folderValue : asset.library_folder_id}
              disabled={editDisabled || approved || !asset.to_library}
              onChange={(e) => void storyboard.patchAsset(id, { library_folder_id: e.target.value })}
              data-testid={`${testId}-folder`}
            >
              <option value={DEFAULT_LIBRARY_FOLDER}>Từ dự án</option>
              {!folderKnown && (
                <option value={asset.library_folder_id}>{asset.library_folder_id}</option>
              )}
              {folderOptions.map((f) => (
                <option key={f.id} value={f.id}>
                  {f.name}
                </option>
              ))}
            </Select>
            {foldersError && (
              <span className={researchStyles.hint} data-testid={`${testId}-folders-error`}>
                {foldersError}
              </span>
            )}
            {approved && <span className={researchStyles.hint}>Bỏ duyệt để đổi thư viện.</span>}
          </div>
        </Dialog>
    </>
  );
}

interface AssetDrawSectionProps {
  projectId: string;
  projectName: string;
  state: StoryboardState;
  storyboard: StoryboardControls;
  readOnly: boolean;
  /**
   * An asset another step asks to redraw, with the Creator's note: its redraw dialog opens with
   * the note filled in once. Called back with the asset id once it was handled.
   */
  redraw?: { assetId: string; note: string } | null;
  onRedrawHandled?: (assetId: string) => void;
}

/** The drawing dialog that is open: one asset, one turn, and the assets the queue still has to draw after it. */
interface DrawSession {
  assetId: string;
  kind: AssetDrawKind;
  /** The note the redraw form starts with. */
  note?: string;
  /** Set when "Vẽ tất cả" opened it: the channel the run starts on at once. */
  channel?: AiChannel;
  /** Ids the queue draws after this one, in list order. */
  rest: string[];
}

/**
 * Section 2 of step 11: drawing each asset of the approved list with the
 * project's kit and approving each drawing. Every drawing runs through the AI run dialog on the
 * step's channel and is previewed before it is stored. "Vẽ tất cả" opens one run per asset not
 * drawn yet, in list order; the next opens only once the current one was applied or dropped,
 * and closing the dialog ends the queue.
 */
export function StoryboardAssetDrawSection({
  projectId,
  projectName,
  state,
  storyboard,
  readOnly,
  redraw,
  onRedrawHandled,
}: AssetDrawSectionProps) {
  const ai = useAiRuns();
  const [folders, setFolders] = useState<IllustrationFolder[]>([]);
  const [foldersError, setFoldersError] = useState<string | null>(null);
  const [session, setSession] = useState<DrawSession | null>(null);
  const { catalog } = useAssetTypes();
  const toDraw = assetsToDraw(state, catalog);
  const drawn = state.assets.items.filter((a) => a.status === "drawn");
  const disabled = readOnly || storyboard.busy || storyboard.running !== null || session !== null;
  const drawing = session ? state.assets.items.find((a) => a.asset_id === session.assetId) : undefined;

  useEffect(() => {
    let alive = true;
    listIllustrationFolders()
      .then((f) => alive && setFolders(f))
      .catch(() => alive && setFoldersError("Không tải được các thư mục thư viện."));
    return () => {
      alive = false;
    };
  }, []);

  // An asset that left the list while its dialog was due to open ends the queue.
  useEffect(() => {
    if (session && !drawing) setSession(null);
  }, [session, drawing]);

  // A redraw another step asked for opens the asset's redraw dialog with that note, once. An asset
  // that is not "drawn" cannot be redrawn here, so the page's arrival banner tells the Creator.
  useEffect(() => {
    if (!redraw) return;
    const target = state.assets.items.find((a) => a.asset_id === redraw.assetId);
    if (target?.status === "drawn" && target.preview_path !== "" && session === null) {
      setSession({ assetId: redraw.assetId, kind: "redraw", note: redraw.note, rest: [] });
    }
    onRedrawHandled?.(redraw.assetId);
    // Only when a new request arrives.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [redraw]);

  function drawAll(channel: AiChannel) {
    const [first, ...rest] = toDraw.map((a) => a.asset_id);
    if (first) setSession({ assetId: first, kind: "draw", channel, rest });
  }

  function settled() {
    setSession((s) => {
      if (!s || s.rest.length === 0) return null;
      const [next, ...rest] = s.rest;
      return { assetId: next, kind: "draw", channel: s.channel, rest };
    });
  }

  return (
    <>
      {toDraw.length > 0 && (
        <div className={researchStyles.actions}>
          <span className={researchStyles.grow} />
          <ChannelButton
            channel={ai.defaultChannel}
            label={`Vẽ ${toDraw.length} tài sản chưa vẽ`}
            onRun={drawAll}
            disabled={disabled}
            unavailable={ai.queue.available ? {} : { extension: "Chưa có extension AI Bridge trên trình duyệt này" }}
            testId="sb-assets-draw-all"
          />
        </div>
      )}
      <div className={styles.grid} data-testid="sb-asset-grid">
        {state.assets.items.map((a) => (
          <AssetCard
            key={a.asset_id}
            projectId={projectId}
            projectName={projectName}
            asset={a}
            folders={folders}
            foldersError={foldersError}
            state={state}
            storyboard={storyboard}
            readOnly={readOnly}
            catalog={catalog}
            onDraw={(kind) => setSession({ assetId: a.asset_id, kind, rest: [] })}
          />
        ))}
      </div>
      {drawn.length > 0 && (
        <div className={researchStyles.actions}>
          <span className={researchStyles.grow} />
          <Button
            variant="primary"
            onClick={() => void storyboard.approveAssets(projectName)}
            disabled={disabled}
            data-testid="sb-assets-approve-all"
          >
            Duyệt tất cả hình đã vẽ · {drawn.length}
          </Button>
        </div>
      )}
      {session && drawing && (
        <AssetDrawDialog
          key={session.assetId}
          projectId={projectId}
          asset={drawing}
          initialKind={session.kind}
          initialNote={session.note}
          autoChannel={session.channel}
          onApplied={storyboard.reload}
          onClose={() => setSession(null)}
          onSettled={session.channel ? settled : undefined}
          testId={`sb-asset-${drawing.asset_id}-draw-dialog`}
        />
      )}
    </>
  );
}
