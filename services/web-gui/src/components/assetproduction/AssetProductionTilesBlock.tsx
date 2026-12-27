import { useEffect, useState } from "react";
import {
  getProductionAssetCode,
  productionAssetPreviewUrl,
  type AssetProductionAsset,
  type AssetProductionCode,
  type AssetProductionState,
} from "../../api/client";
import { visualErrorText } from "../../hooks/useVisualConcept";
import type { AssetProductionControls } from "../../hooks/useAssetProduction";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, CopyBox, Dialog, Select, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import {
  CHECK_BOXES,
  CHECK_VALUE_LABELS,
  FILTERS,
  STATUS_LABELS,
  assetHasErrors,
  filterAssets,
  machineErrorNote,
  ownBackgroundWarning,
  partMissing,
  versionDiffers,
  type AssetFilter,
} from "./assetProductionModel";
import styles from "./assetProduction.module.css";

/** The props of AssetProductionTilesBlock. */
export interface AssetProductionTilesBlockProps {
  production: AssetProductionControls;
  state: AssetProductionState;
  projectId: string;
  readOnly: boolean;
  /** Opens step 11 on the asset's redraw-with-note dialog, with the Creator's note. */
  onFixInStep11: (assetId: string, note: string) => void;
  /** Opens step 12, which locks the manifest again over the asset's newer code version. */
  onOpenStep12: () => void;
}

/** What the open dialog is about: one asset and one of the four tasks. */
interface Task {
  kind: "view" | "fix" | "uncomplete";
  assetId: string;
}

const CHIP_TONE = {
  ok: researchStyles.chipOk,
  bad: storyboardStyles.tagBad,
  wait: researchStyles.chipWait,
} as const;

/** The check box chip: green when passed, red when failed, plain while pending. */
function checkChipClass(value: string): string {
  if (value === "passed") return researchStyles.chipOk;
  if (value === "failed") return storyboardStyles.tagBad;
  return "";
}

/** The preview of an asset's current drawing, or a note when rendering has none. */
function Preview({ asset, className }: { asset: AssetProductionAsset; className?: string }) {
  const [broken, setBroken] = useState(false);
  useEffect(() => setBroken(false), [asset.preview_url, asset.version]);
  if (broken) {
    return (
      <span className={researchStyles.hint} data-testid={`ap-preview-empty-${asset.asset_id}`}>
        Chưa có hình
      </span>
    );
  }
  return (
    <img
      className={className}
      src={productionAssetPreviewUrl(asset.preview_url, asset.version)}
      alt={`Hình hiện tại của ${asset.name}`}
      onError={() => setBroken(true)}
      data-testid={`ap-preview-${asset.asset_id}`}
    />
  );
}

/**
 * Block 2 of step 15: one tile per asset of the manifest, with its current preview, status,
 * the three check boxes and the machine's errors. The Creator opens each ("Xem"), marks it done
 * ("Hoàn tất") or sends it back to the step that fixes it. This step draws nothing.
 */
export function AssetProductionTilesBlock({
  production,
  state,
  projectId,
  readOnly,
  onFixInStep11,
  onOpenStep12,
}: AssetProductionTilesBlockProps) {
  const [filter, setFilter] = useState<AssetFilter>("all");
  const [task, setTask] = useState<Task | null>(null);
  const shown = filterAssets(state.assets, filter);
  const open = task ? state.assets.find((a) => a.asset_id === task.assetId) : undefined;
  const draft = state.status === "draft";
  const recheckError = production.errorFor("recheck");
  const [completing, setCompleting] = useState<ReadonlySet<string>>(() => new Set());
  const [completeErrors, setCompleteErrors] = useState<Readonly<Record<string, string>>>({});

  const ready = draft && !readOnly
    ? state.assets.filter((a) => a.status !== "completed" && !assetHasErrors(a))
    : [];
  const [completingAll, setCompletingAll] = useState(false);
  const [completeAllResult, setCompleteAllResult] = useState<{ ok: boolean; text: string } | null>(
    null,
  );

  /**
   * "Hoàn tất tất cả": marks every asset that is not done and has no check error, one after the
   * other through the single-asset call; it stops at the first refusal and says how far it got.
   */
  const completeAll = async () => {
    const todo = ready;
    setCompletingAll(true);
    setCompleteAllResult(null);
    let done = 0;
    try {
      for (const a of todo) {
        await production.complete(a.asset_id, a.version, "");
        done += 1;
      }
      setCompleteAllResult({ ok: true, text: `Đã hoàn tất ${done} tài nguyên.` });
    } catch (err) {
      const failed = todo[done];
      setCompleteAllResult({
        ok: false,
        text: `Đã hoàn tất ${done}/${todo.length}; dừng ở ${failed.asset_id}: ${visualErrorText(err)}`,
      });
    } finally {
      setCompletingAll(false);
    }
  };

  /** "Hoàn tất": marks the asset done at the version on screen, with no confirm step. */
  const completeAsset = async (asset: AssetProductionAsset) => {
    const id = asset.asset_id;
    setCompleting((c) => new Set(c).add(id));
    setCompleteErrors((e) => {
      const rest = { ...e };
      delete rest[id];
      return rest;
    });
    try {
      await production.complete(id, asset.version, "");
    } catch (err) {
      setCompleteErrors((e) => ({ ...e, [id]: visualErrorText(err) }));
    } finally {
      setCompleting((c) => {
        const next = new Set(c);
        next.delete(id);
        return next;
      });
    }
  };

  return (
    <>
      <div className={styles.bar}>
        <label className={styles.filter}>
          Lọc
          <Select
            value={filter}
            onChange={(e) => setFilter(e.target.value as AssetFilter)}
            aria-label="Lọc tài nguyên"
            data-testid="ap-filter"
          >
            {FILTERS.map((f) => (
              <option key={f.value} value={f.value}>
                {f.label}
              </option>
            ))}
          </Select>
        </label>
        <span className={styles.grow} />
        {draft && (
          <Button
            variant="primary"
            disabled={readOnly || ready.length === 0}
            loading={completingAll}
            onClick={() => void completeAll()}
            data-testid="ap-complete-all"
          >
            {completingAll ? "Đang hoàn tất…" : `Hoàn tất tất cả (${ready.length})`}
          </Button>
        )}
        <Button
          variant="primary"
          disabled={production.isPending("recheck") || state.status === "empty"}
          onClick={() => void production.recheck()}
          data-testid="ap-recheck"
        >
          {production.isPending("recheck") ? "Đang đọc code…" : "Kiểm lại code"}
        </Button>
      </div>
      {completeAllResult && (
        <p
          className={completeAllResult.ok ? researchStyles.hint : researchStyles.error}
          role={completeAllResult.ok ? "status" : "alert"}
          data-testid="ap-complete-all-result"
        >
          {completeAllResult.text}
        </p>
      )}
      {recheckError && (
        <p className={researchStyles.error} role="alert" data-testid="ap-recheck-error">
          {recheckError}
        </p>
      )}
      {state.assets.length === 0 ? (
        <p className={researchStyles.hint} data-testid="ap-tiles-empty">
          Chưa có tài nguyên nào từ asset-manifest.
        </p>
      ) : (
        <div className={styles.tiles} data-testid="ap-tiles">
          {shown.map((a) => {
            const status = STATUS_LABELS[a.status];
            const errors = a.checks_items.filter((c) => c.level === "error");
            return (
              <div
                key={a.asset_id}
                id={`ap-asset-${a.asset_id}`}
                className={styles.tile}
                data-testid={`ap-asset-${a.asset_id}`}
              >
                <div className={styles.frame}>
                  <Preview asset={a} />
                  <span className={styles.frameTag}>v{a.version}</span>
                </div>
                <div className={styles.row}>
                  <strong className={storyboardStyles.mono}>{a.asset_id}</strong>
                  {versionDiffers(a) && (
                    <span
                      className={`${researchStyles.chip} ${researchStyles.chipWait}`}
                      data-testid={`ap-asset-${a.asset_id}-version`}
                    >
                      lệch phiên bản manifest
                    </span>
                  )}
                </div>
                <div className={styles.row}>
                  <strong>{a.name}</strong>
                  <span className={researchStyles.chip}>{a.type}</span>
                  <span className={styles.grow} />
                  <span
                    className={`${researchStyles.chip} ${CHIP_TONE[status.tone]}`}
                    data-testid={`ap-asset-${a.asset_id}-status`}
                  >
                    {status.text}
                  </span>
                </div>
                <div className={styles.checks}>
                  {CHECK_BOXES.map((c) => (
                    <div key={c.key} className={styles.check} data-testid={`ap-asset-${a.asset_id}-${c.key}`}>
                      <span className={`${researchStyles.chip} ${checkChipClass(a.checks[c.key])}`}>
                        {CHECK_VALUE_LABELS[a.checks[c.key]]}
                      </span>
                      {c.label}
                    </div>
                  ))}
                </div>
                {errors.length > 0 && (
                  <div className={styles.errors}>
                    {errors.map((e, i) => (
                      <div
                        key={`${e.code}-${i}`}
                        className={`${storyboardStyles.notice} ${storyboardStyles.noticeBad}`}
                        data-testid={`ap-asset-${a.asset_id}-error-${i}`}
                      >
                        {e.text}
                      </div>
                    ))}
                  </div>
                )}
                {ownBackgroundWarning(a) && (
                  <div
                    className={storyboardStyles.notice}
                    data-testid={`ap-asset-${a.asset_id}-own-background`}
                  >
                    {ownBackgroundWarning(a)?.text}
                  </div>
                )}
                <div className={styles.row}>
                  <Button
                    variant="view"
                    onClick={() => setTask({ kind: "view", assetId: a.asset_id })}
                    data-testid={`ap-asset-${a.asset_id}-view`}
                  >
                    Xem
                  </Button>
                  {draft && a.status === "completed" && (
                    <Button
                      variant="ghost"
                      disabled={readOnly}
                      onClick={() => setTask({ kind: "uncomplete", assetId: a.asset_id })}
                      data-testid={`ap-asset-${a.asset_id}-uncomplete`}
                    >
                      Bỏ hoàn tất
                    </Button>
                  )}
                  {draft && a.status !== "completed" && assetHasErrors(a) && (
                    <Button
                      variant="impact"
                      disabled={readOnly}
                      onClick={() => setTask({ kind: "fix", assetId: a.asset_id })}
                      data-testid={`ap-asset-${a.asset_id}-fix`}
                    >
                      {a.fix_step === 12 ? "Mở bước 12" : "Sửa ở bước 11"}
                    </Button>
                  )}
                  {draft && a.status !== "completed" && !assetHasErrors(a) && ownBackgroundWarning(a) && (
                    <Button
                      variant="impact"
                      disabled={readOnly}
                      onClick={() => setTask({ kind: "fix", assetId: a.asset_id })}
                      data-testid={`ap-asset-${a.asset_id}-fix`}
                    >
                      Sửa ở bước 11
                    </Button>
                  )}
                  {draft && a.status !== "completed" && !assetHasErrors(a) && (
                    <Button
                      variant="primary"
                      disabled={readOnly || completingAll}
                      loading={completing.has(a.asset_id)}
                      onClick={() => void completeAsset(a)}
                      data-testid={`ap-asset-${a.asset_id}-complete`}
                    >
                      {completing.has(a.asset_id) ? "Đang lưu…" : "Hoàn tất"}
                    </Button>
                  )}
                </div>
                {completeErrors[a.asset_id] && (
                  <p
                    className={researchStyles.error}
                    role="alert"
                    data-testid={`ap-asset-${a.asset_id}-complete-error`}
                  >
                    {completeErrors[a.asset_id]}
                  </p>
                )}
              </div>
            );
          })}
        </div>
      )}
      <p className={storyboardStyles.notice}>
        “Đúng ngôn ngữ hình” = máy kiểm (luật style của phong cách bước 8, màu trong bảng màu
        visual-concept) <strong>và</strong> anh đã xem hình, bấm “Hoàn tất”; trước đó là “chờ”.
        “Hoàn tất” chỉ bấm được khi máy kiểm của tài nguyên không có lỗi.
      </p>
      {task && open && task.kind === "view" && (
        <ViewDialog
          projectId={projectId}
          asset={open}
          onClose={() => setTask(null)}
        />
      )}
      {task && open && task.kind === "uncomplete" && (
        <UncompleteDialog production={production} asset={open} onClose={() => setTask(null)} />
      )}
      {task && open && task.kind === "fix" && (
        <FixDialog
          asset={open}
          onClose={() => setTask(null)}
          onFixInStep11={onFixInStep11}
          onOpenStep12={onOpenStep12}
        />
      )}
    </>
  );
}

interface DialogBase {
  asset: AssetProductionAsset;
  onClose: () => void;
}

/** "Xem": the current drawing, the Part list, the facts of the asset and its code to copy. */
function ViewDialog({ projectId, asset, onClose }: DialogBase & { projectId: string }) {
  const [code, setCode] = useState<AssetProductionCode | null>(null);
  const [codeError, setCodeError] = useState<string | null>(null);
  useEffect(() => {
    let alive = true;
    getProductionAssetCode(projectId, asset.asset_id).then(
      (c) => alive && setCode(c),
      (err) => alive && setCodeError(visualErrorText(err)),
    );
    return () => {
      alive = false;
    };
  }, [projectId, asset.asset_id]);

  return (
    <Dialog
      open
      onClose={onClose}
      title={`Xem ${asset.asset_id} · ${asset.name}`}
      size="xl"
      testId="ap-view-dialog"
      footer={
        <Button variant="ghost" onClick={onClose} data-testid="ap-view-close">
          Đóng
        </Button>
      }
    >
      <div className={styles.viewGrid}>
        <div className={styles.frame}>
          <Preview asset={asset} className={styles.viewImage} />
        </div>
        <div>
          <h4>Part (manifest → code)</h4>
          {asset.layers.length === 0 ? (
            <span className={researchStyles.hint}>Không có Part.</span>
          ) : (
            <div className={styles.checks} data-testid="ap-view-parts">
              {asset.layers.map((p) => {
                const missing = partMissing(asset, p);
                return (
                  <div key={p} className={styles.checkRow}>
                    <span
                      className={`${researchStyles.chip} ${missing ? storyboardStyles.tagBad : researchStyles.chipOk}`}
                    >
                      {missing ? "thiếu" : "có"}
                    </span>
                    <span className={storyboardStyles.mono}>{p}</span>
                  </div>
                );
              })}
            </div>
          )}
          <h4>Thông tin</h4>
          <dl className={styles.kv} data-testid="ap-view-info">
            <dt>Phiên bản code</dt>
            <dd>v{asset.version} ở rendering</dd>
            <dt>Loại</dt>
            <dd>{asset.type}</dd>
            <dt>State</dt>
            <dd className={storyboardStyles.mono}>{asset.states.join(", ") || "—"}</dd>
            <dt>Dùng ở shot</dt>
            <dd className={storyboardStyles.mono}>{asset.used_in.join(", ") || "—"}</dd>
          </dl>
        </div>
      </div>
      <h4>Code</h4>
      {codeError && (
        <p className={researchStyles.error} role="alert" data-testid="ap-view-code-error">
          {codeError}
        </p>
      )}
      {!code && !codeError && <p className={researchStyles.hint}>Đang tải code…</p>}
      {code && (
        <CopyBox text={code.code} what={`code ${asset.asset_id}`} copyTestId="ap-view-copy">
          <pre className={styles.code} data-testid="ap-view-code">
            {code.code}
          </pre>
        </CopyBox>
      )}
    </Dialog>
  );
}

/** "Bỏ hoàn tất": takes the mark back; nothing downstream has used this draft yet. */
function UncompleteDialog({
  production,
  asset,
  onClose,
}: DialogBase & { production: AssetProductionControls }) {
  return (
    <FormDialog
      open
      onClose={onClose}
      title={`Bỏ hoàn tất ${asset.asset_id}?`}
      confirmLabel="Bỏ hoàn tất"
      confirmVariant="primary"
      onConfirm={() => production.uncomplete(asset.asset_id)}
      hasInput={false}
      size="sm"
      testId="ap-uncomplete-dialog"
    >
      <p>
        Tài nguyên về “chưa xem”; bước này chưa chốt nên không bước sau nào phải làm lại.
      </p>
    </FormDialog>
  );
}

/**
 * "Sửa ở bước 11" / "Mở bước 12": this step does not draw. Step 11 gets the note and opens the
 * asset's redraw dialog; step 12 is where the manifest is locked again over a newer code version.
 */
function FixDialog({
  asset,
  onClose,
  onFixInStep11,
  onOpenStep12,
}: DialogBase & Pick<AssetProductionTilesBlockProps, "onFixInStep11" | "onOpenStep12">) {
  const toManifest = asset.fix_step === 12;
  const [note, setNote] = useState(() => machineErrorNote(asset));
  return (
    <FormDialog
      open
      onClose={onClose}
      title={toManifest ? `Chốt lại manifest cho ${asset.asset_id}?` : `Sửa ${asset.asset_id} ở bước 11?`}
      confirmLabel={toManifest ? "Mở bước 12" : "Mở bước 11"}
      confirmVariant="impact"
      onConfirm={async () => {
        if (toManifest) onOpenStep12();
        else onFixInStep11(asset.asset_id, note.trim());
      }}
      hasInput={!toManifest}
      size="md"
      testId="ap-fix-dialog"
    >
      {toManifest ? (
        <p>
          {asset.name} đã được vẽ lại ở bước 11 sau khi asset-manifest chốt. Không cần vẽ thêm: chốt
          lại bước 12 để manifest ghi phiên bản code hiện tại (v{asset.version}).
        </p>
      ) : (
        <>
          <p>
            Bước 15 không vẽ. Mở storyboard (bước 11) ở {asset.name} để vẽ lại kèm ghi chú. Ghi chú
            điền sẵn lỗi máy kiểm để lần vẽ lại sửa đúng chỗ; anh sửa hay thêm tuỳ ý.
          </p>
          <TextArea
            value={note}
            onChange={(e) => setNote(e.target.value)}
            rows={3}
            placeholder="Ghi chú cho lần vẽ lại (mang sang bước 11)"
            aria-label="Ghi chú cho lần vẽ lại"
            data-testid="ap-fix-note"
          />
        </>
      )}
      <div className={storyboardStyles.notice} data-testid="ap-fix-impact">
        <strong>Ảnh hưởng:</strong>
        <ul className={storyboardStyles.noticeList}>
          {toManifest ? (
            <>
              <li>
                Chốt lại asset-manifest (bước 12); motion-spec (13) và animatic-review (14) hiện
                “input đã đổi” và phải chốt lại.
              </li>
              <li>Tài nguyên đã hoàn tất mà phiên bản không đổi giữ “hoàn tất”.</li>
            </>
          ) : (
            <>
              <li>
                Mở khoá storyboard (bước 11) để vẽ lại; khung storyboard có tài nguyên này vẽ lại.
              </li>
              <li>Sau đó chốt lại 11 → 12 → 13 → 14 (animatic phải duyệt lại).</li>
              <li>Tài nguyên đã hoàn tất mà phiên bản không đổi giữ “hoàn tất”.</li>
            </>
          )}
        </ul>
      </div>
    </FormDialog>
  );
}
