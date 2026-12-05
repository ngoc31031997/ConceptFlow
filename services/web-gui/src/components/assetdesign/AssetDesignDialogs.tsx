import { useEffect, useState } from "react";
import { getProposalImpact, type AssetProposal, type ManifestAsset, type ProposalImpact } from "../../api/client";
import { visualErrorText } from "../../hooks/useVisualConcept";
import type { StoryboardFocus } from "../../utils/flow";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Dialog, FormField, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import styles from "./assetdesign.module.css";
import { cardNotes, cardTargets, groupLabel, groupOf, proposalTitle } from "./assetDesignModel";

/** Step 11's asset list for `asset`, with the notes of the problems fixed there. */
function listFocus(asset: ManifestAsset): StoryboardFocus {
  const list = cardTargets(cardNotes(asset)).find((t) => t.block === "list");
  const fixes = list?.fixes ?? [];
  return fixes.length > 0 ? { block: "list", assetId: asset.asset_id, fixes } : { block: "list", assetId: asset.asset_id };
}

function Tags({ items, fresh = false }: { items: string[]; fresh?: boolean }) {
  if (items.length === 0) return <span>—</span>;
  return (
    <div className={storyboardStyles.tags}>
      {items.map((t) => (
        <span key={t} className={`${storyboardStyles.tag} ${fresh ? styles.tagNew : ""}`}>
          {t}
        </span>
      ))}
    </div>
  );
}

interface AssetInfoDialogProps {
  asset: ManifestAsset | null;
  onClose: () => void;
  /** Opens step 11 at the asset's row of the asset list, where its type, parts and states are edited. */
  onOpenStep11: (focus: StoryboardFocus) => void;
}

/** "Chi tiết" of an asset: read-only; the type, parts and states are edited in step 11. */
export function AssetInfoDialog({ asset, onClose, onOpenStep11 }: AssetInfoDialogProps) {
  return (
    <Dialog
      open={asset !== null}
      onClose={onClose}
      title={asset ? `Tài sản ${asset.name}` : ""}
      size="lg"
      hasInput={false}
      testId="ad-info"
      footer={
        <>
          <Button variant="ghost" onClick={onClose} data-testid="ad-info-close">
            Đóng
          </Button>
          <Button
            variant="view"
            onClick={() => asset && onOpenStep11(listFocus(asset))}
            data-testid="ad-info-step11"
          >
            Sửa ở 11.1
          </Button>
        </>
      }
    >
      {asset && (
        <div className={researchStyles.body}>
          <dl className={storyboardStyles.kv}>
            <dt>Mã</dt>
            <dd className={storyboardStyles.mono}>{asset.asset_id}</dd>
            <dt>Loại</dt>
            <dd>{asset.type ? `${groupLabel(groupOf(asset))} · ${asset.type}` : "—"}</dd>
            <dt>Gắn vào</dt>
            <dd>{asset.parent_asset_id || "—"}</dd>
            <dt>Quy tắc</dt>
            <dd>
              <Tags items={asset.visual_rule_refs} />
            </dd>
            <dt>Bộ phận</dt>
            <dd>
              <Tags items={asset.parts.map((p) => `${p.name} · xoay ở ${p.pivot}`)} />
            </dd>
          </dl>
          <div className={storyboardStyles.tableScroll}>
            <table className={storyboardStyles.assetTable}>
              <thead>
                <tr>
                  <th>Trạng thái</th>
                  <th>Mô tả</th>
                  <th>Shot dùng</th>
                </tr>
              </thead>
              <tbody>
                {asset.states.length === 0 && (
                  <tr>
                    <td colSpan={3}>—</td>
                  </tr>
                )}
                {asset.states.map((s) => (
                  <tr key={s.state_id}>
                    <td className={storyboardStyles.mono}>{s.state_id}</td>
                    <td>{s.description}</td>
                    <td>{s.used_by_shots.length > 0 ? s.used_by_shots.join(", ") : <i>không dùng</i>}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className={researchStyles.hint}>
            Chỉ xem. Sửa loại, bộ phận, trạng thái ở bước 11; manifest dựng lại sau khi storyboard chốt lại.
          </p>
        </div>
      )}
    </Dialog>
  );
}

interface AcceptDialogProps {
  /** The warning to accept; null while the dialog is closed. */
  finding: { id: string; assetName: string; text: string } | null;
  onClose: () => void;
  onAccept: (findingId: string, why: string) => Promise<void>;
}

/** Accepts a warning of the checks with a reason, which goes into the locked manifest. */
export function AcceptFindingDialog({ finding, onClose, onAccept }: AcceptDialogProps) {
  const [why, setWhy] = useState("");
  useEffect(() => {
    if (finding) setWhy("");
  }, [finding]);
  return (
    <FormDialog
      open={finding !== null}
      onClose={onClose}
      title={finding ? `Chấp nhận cảnh báo của ${finding.assetName}` : ""}
      confirmLabel="Chấp nhận cảnh báo"
      confirmDisabled={why.trim() === ""}
      onConfirm={() => (finding ? onAccept(finding.id, why.trim()) : Promise.resolve())}
      testId="ad-accept"
    >
      {finding && (
        <>
          <p>{finding.text}</p>
          <FormField label="Vì sao chấp nhận?">
            <TextArea
              value={why}
              onChange={(e) => setWhy(e.target.value)}
              rows={3}
              data-testid="ad-accept-why"
            />
          </FormField>
          <p className={researchStyles.hint}>
            Lý do được ghi vào asset-manifest khi chốt. Cảnh báo đã chấp nhận không chặn việc chốt.
          </p>
        </>
      )}
    </FormDialog>
  );
}

interface ApproveDialogProps {
  projectId: string;
  proposal: AssetProposal | null;
  onClose: () => void;
  onApprove: (proposalId: string) => Promise<void>;
}

/**
 * "Duyệt…" of a proposal: reads what approving would change in step 11 from the
 * server, lists it in the orange impact box above the main action, then approves.
 */
export function ApproveProposalDialog({ projectId, proposal, onClose, onApprove }: ApproveDialogProps) {
  const [impact, setImpact] = useState<ProposalImpact | null>(null);
  const [error, setError] = useState<string | null>(null);
  const id = proposal?.proposal_id ?? "";

  useEffect(() => {
    setImpact(null);
    setError(null);
    if (!id) return;
    let alive = true;
    getProposalImpact(projectId, id).then(
      (i) => alive && setImpact(i),
      (err: unknown) => alive && setError(visualErrorText(err)),
    );
    return () => {
      alive = false;
    };
  }, [projectId, id]);

  return (
    <FormDialog
      open={proposal !== null}
      onClose={onClose}
      title="Duyệt đề xuất?"
      size="md"
      hasInput={false}
      confirmLabel="Duyệt và ghi về bước 11"
      confirmVariant="impact"
      confirmDisabled={impact === null}
      onConfirm={() => onApprove(id)}
      testId="ad-approve"
    >
      {proposal && (
        <>
          <p>
            <b>{proposalTitle(proposal)}</b>: {proposal.reason}
          </p>
          {error && (
            <p className={researchStyles.error} role="alert" data-testid="ad-approve-error">
              {error}
            </p>
          )}
          {!impact && !error && <p className={researchStyles.hint}>Đang đọc tác động…</p>}
          {impact && (
            <div className={styles.impact} data-testid="ad-approve-impact">
              <b>Ghi ngay về bước 11</b>
              <ul>
                {impact.assets.map((a) => (
                  <li key={`${a.asset_id}-${a.action}`}>
                    {a.action === "draw" ? "Vẽ" : "Vẽ lại"} {a.name}: {a.why}
                  </li>
                ))}
                {impact.shots_to_draft.length > 0 && (
                  <li>
                    {impact.shots_to_draft.length} shot (
                    {impact.shots_to_draft.map((s) => s.shot_id).join(", ")}) được thêm hoặc đổi và quay về
                    nháp.
                  </li>
                )}
                {impact.storyboard_reopened && (
                  <li>
                    Storyboard v{impact.storyboard_version} mở lại; manifest này thành bản cũ cho tới khi
                    storyboard chốt lại.
                  </li>
                )}
              </ul>
            </div>
          )}
          <p className={researchStyles.hint}>Không tự hoàn tác. Muốn bỏ thì sửa lại ở bước 11.</p>
        </>
      )}
    </FormDialog>
  );
}
