import { Fragment, useEffect, useMemo, useState } from "react";
import {
  describeAiRequest,
  generateAssetProposals,
  type AiChannel,
  getAssetManifestVersion,
  type AssetProposal,
  type ManifestAsset,
  type ManifestFinding,
  type ManifestState,
  type ManifestVersion,
  type ProposalsView,
} from "../../api/client";
import type { AssetManifestControls } from "../../hooks/useAssetManifest";
import { visualErrorText } from "../../hooks/useVisualConcept";
import { AiRunDialog, AiRunPill, ChannelButton } from "../airun/AiRunDialog";
import { useAiRuns } from "../airun/AiRunsContext";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, CopyBox, TextArea } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import styles from "./assetdesign.module.css";
import { ApproveProposalDialog, AssetInfoDialog } from "./AssetDesignDialogs";
import type { StoryboardFocus } from "../../utils/flow";
import {
  cardNotes,
  cardTargets,
  codeCounts,
  findingTargets,
  groupLabel,
  groupOf,
  pendingProposals,
  proposalTitle,
  specLines,
  stateViewLines,
  type Step11Target,
} from "./assetDesignModel";

interface BlockProps {
  manifest: AssetManifestControls;
  state: ManifestState;
  readOnly: boolean;
  /** Opens step 11; with `focus` it lands on the block, asset and shot where a problem is fixed. */
  onOpenStep11: (focus?: StoryboardFocus) => void;
}

/** The chip of a count: green when the work is settled, amber otherwise. */
export function countChip(ok: boolean, text: string, testId: string) {
  return (
    <span
      className={`${researchStyles.chip} ${ok ? researchStyles.chipOk : researchStyles.chipWait}`}
      data-testid={testId}
    >
      {text}
    </span>
  );
}

/** The name of each block of step 11 a button can land on. */
const BLOCK_NAMES: Record<StoryboardFocus["block"], string> = {
  list: "khối 1 · Danh sách tài sản cần vẽ",
  draw: "khối 2 · Vẽ tài sản",
  shots: "khối 3 · Shot theo từng unit",
};

/** The buttons that open step 11 at each place a problem is fixed in; `testId` prefixes each one. */
function Step11Buttons({
  targets,
  onOpenStep11,
  testId,
}: {
  targets: Step11Target[];
  onOpenStep11: (focus: StoryboardFocus) => void;
  testId: string;
}) {
  return (
    <>
      {targets.map((t) => {
        const suffix = t.shotId ? `${t.block}-${t.shotId}` : t.block;
        return (
          <Button
            key={suffix}
            variant="view"
            onClick={() => onOpenStep11(t)}
            title={`Mở bước 11 ở ${BLOCK_NAMES[t.block]}`}
            data-testid={`${testId}-${suffix}`}
          >
            {t.label}
          </Button>
        );
      })}
    </>
  );
}

function AssetCard({
  asset,
  assets,
  onInfo,
  onOpenStep11,
}: {
  asset: ManifestAsset;
  assets: ManifestAsset[];
  onInfo: () => void;
  onOpenStep11: (focus: StoryboardFocus) => void;
}) {
  const notes = cardNotes(asset);
  const targets = cardTargets(notes);
  const counts = codeCounts(asset);
  const spec = specLines(asset, assets);
  const stateViews = stateViewLines(asset);
  return (
    <article className={storyboardStyles.card} data-testid={`ad-card-${asset.asset_id}`}>
      <div className={storyboardStyles.cardHead}>
        <div>
          <h4>{asset.name}</h4>
          <span className={storyboardStyles.mono}>{asset.asset_id}</span>
        </div>
        <span
          className={`${researchStyles.chip} ${notes.length > 0 ? researchStyles.chipWait : researchStyles.chipOk}`}
        >
          {notes.length > 0 ? `${notes.length} cần xem` : "Đủ"}
        </span>
      </div>
      <div className={storyboardStyles.tags}>
        {asset.type ? (
          <>
            <span className={researchStyles.chip}>{groupLabel(groupOf(asset))}</span>
            <span className={`${researchStyles.chip} ${researchStyles.chipInfo}`}>{asset.type}</span>
          </>
        ) : (
          <span className={`${researchStyles.chip} ${researchStyles.chipWait}`}>chưa có loại</span>
        )}
        <span className={researchStyles.chip}>kind: {asset.kind}</span>
        <span className={researchStyles.chip}>{asset.tier}</span>
      </div>
      <dl className={storyboardStyles.kv}>
        {asset.parent_asset_id && (
          <>
            <dt>Gắn vào</dt>
            <dd>{asset.parent_asset_id}</dd>
          </>
        )}
        <dt>Bộ phận</dt>
        <dd>
          <div className={storyboardStyles.tags}>
            {asset.parts.length === 0 && <span>—</span>}
            {asset.parts.map((p) => (
              <span key={p.name} className={storyboardStyles.tag}>
                {p.name} · {p.pivot}
              </span>
            ))}
          </div>
        </dd>
        <dt>Trạng thái → shot</dt>
        <dd>
          <div className={storyboardStyles.tags}>
            {asset.states.length === 0 && <span>—</span>}
            {asset.states.map((s) => (
              <span
                key={s.state_id}
                className={`${storyboardStyles.tag} ${s.used_by_shots.length === 0 ? styles.tagNew : ""}`}
              >
                {s.state_id} → {s.used_by_shots.length > 0 ? s.used_by_shots.join(", ") : "không dùng"}
              </span>
            ))}
          </div>
        </dd>
        {stateViews.length > 0 && (
          <>
            <dt>Góc theo trạng thái</dt>
            <dd data-testid={`ad-state-views-${asset.asset_id}`}>{stateViews.join(" · ")}</dd>
          </>
        )}
        {spec.map((l) => (
          <Fragment key={l.label}>
            <dt>{l.label}</dt>
            <dd data-testid={`ad-spec-${asset.asset_id}-${l.label}`}>
              {l.value !== "" ? l.value : <span className={researchStyles.hint}>chưa có</span>}
            </dd>
          </Fragment>
        ))}
        <dt>Code</dt>
        <dd>{counts ?? "—"}</dd>
      </dl>
      {notes.map((n) => (
        <p key={n.text} className={styles.find}>
          {n.text}
        </p>
      ))}
      <div className={storyboardStyles.foot}>
        <Button variant="ghost" onClick={onInfo} data-testid={`ad-info-${asset.asset_id}`}>
          Chi tiết
        </Button>
        <Step11Buttons targets={targets} onOpenStep11={onOpenStep11} testId={`ad-open11-${asset.asset_id}`} />
      </div>
    </article>
  );
}

/** Block 1: the read-only cards of the manifest draft and "Dựng lại manifest". */
export function SummaryBlock({ manifest, state, readOnly, onOpenStep11 }: BlockProps) {
  const [filter, setFilter] = useState("all");
  const [info, setInfo] = useState<ManifestAsset | null>(null);
  const groups = useMemo(() => {
    const keys = [...new Set(state.assets.map(groupOf))];
    return ["all", ...keys];
  }, [state.assets]);
  const shown = state.assets.filter((a) => filter === "all" || groupOf(a) === filter);
  // The asset of the open dialog follows the newest draft.
  const infoAsset = info ? (state.assets.find((a) => a.asset_id === info.asset_id) ?? null) : null;
  return (
    <>
      {!state.built && (
        <p className={styles.missing} data-testid="ad-not-built">
          Manifest chưa được dựng. Bấm “Dựng lại manifest” để gom tài sản từ storyboard đã chốt.
        </p>
      )}
      {state.assets.length > 0 && (
        <div className={styles.filter} role="group" aria-label="Lọc theo nhóm" data-testid="ad-filter">
          <span className={researchStyles.hint}>Nhóm:</span>
          {groups.map((g) => {
            const count = g === "all" ? state.assets.length : state.assets.filter((a) => groupOf(a) === g).length;
            return (
              <Button
                key={g}
                variant={filter === g ? "primary" : "ghost"}
                aria-pressed={filter === g}
                onClick={() => setFilter(g)}
                data-testid={`ad-filter-${g}`}
              >
                {g === "all" ? "Tất cả" : groupLabel(g)} ({count})
              </Button>
            );
          })}
        </div>
      )}
      <div className={storyboardStyles.grid} data-testid="ad-cards">
        {shown.map((a) => (
          <AssetCard key={a.asset_id} asset={a} assets={state.assets} onInfo={() => setInfo(a)} onOpenStep11={onOpenStep11} />
        ))}
      </div>
      <div className={researchStyles.actions}>
        <Button
          variant="primary"
          onClick={() => void manifest.rebuild("rebuild:summary")}
          loading={manifest.isPending("rebuild:summary")}
          disabled={readOnly || manifest.isPending("rebuild:checks") || manifest.accepting}
          data-testid="ad-rebuild"
        >
          {manifest.isPending("rebuild:summary") ? "Đang dựng…" : "Dựng lại manifest"}
        </Button>
      </div>
      {manifest.resultFor("rebuild:summary") && (
        <p className={researchStyles.hint} role="status" data-testid="ad-rebuild-result">
          Đã dựng lại lúc {manifest.resultFor("rebuild:summary")}
        </p>
      )}
      {manifest.errorFor("rebuild:summary") && (
        <p className={researchStyles.error} role="alert" data-testid="ad-error">
          {manifest.errorFor("rebuild:summary")}
        </p>
      )}
      <AssetInfoDialog asset={infoAsset} assets={state.assets} onClose={() => setInfo(null)} onOpenStep11={onOpenStep11} />
    </>
  );
}

/** The name of the asset a finding is about. */
function assetNameOf(state: ManifestState, finding: ManifestFinding): string {
  return state.assets.find((a) => a.asset_id === finding.asset_id)?.name ?? finding.asset_id;
}

/** Block 2: the machine checks as a table, with accepting a warning and re-checking. */
export function ChecksBlock({ manifest, state, readOnly, onOpenStep11 }: BlockProps) {
  const open = state.findings.filter((f) => !f.accepted);
  const openWarnings = open.filter((f) => f.level === "warning").length;
  const rebuilding = manifest.isPending("rebuild:checks") || manifest.isPending("rebuild:summary");
  const acceptDisabled = readOnly || rebuilding || manifest.accepting;
  const accepted = state.findings.filter((f) => f.accepted);
  return (
    <>
      {state.findings.length === 0 ? (
        <ul className={styles.checkList} data-testid="ad-checks-ok">
          <li>✓ Code mọi tài sản có đủ bộ phận và nhánh trạng thái</li>
          <li>✓ Mọi trạng thái được ít nhất một shot dùng hoặc đã chấp nhận</li>
          <li>✓ Không shot nào cần trạng thái chưa có</li>
          <li>✓ Mọi tài sản đã duyệt hình và được dùng</li>
          <li>✓ Tài sản cha và mục quy tắc đều có thật</li>
        </ul>
      ) : (
        <div className={storyboardStyles.tableScroll}>
          <table className={`${storyboardStyles.assetTable} ${styles.findings}`} data-testid="ad-findings">
            <thead>
              <tr>
                <th>Mức</th>
                <th>Tài sản</th>
                <th>Phát hiện</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {[...open, ...accepted].map((f) => (
                <tr key={f.id} data-testid={`ad-finding-${f.id}`}>
                  <td>
                    <span
                      className={`${researchStyles.chip} ${f.level === "blocking" ? researchStyles.chipRun : researchStyles.chipWait}`}
                    >
                      {f.accepted ? "đã chấp nhận" : f.level === "blocking" ? "chặn" : "cảnh báo"}
                    </span>
                  </td>
                  <td>
                    <b>{assetNameOf(state, f)}</b>
                  </td>
                  <td>
                    {f.text}
                    {manifest.errorFor(`accept:${f.id}`) && (
                      <div className={researchStyles.error} role="alert" data-testid={`ad-finding-error-${f.id}`}>
                        {manifest.errorFor(`accept:${f.id}`)}
                      </div>
                    )}
                  </td>
                  <td>
                    <div className={storyboardStyles.foot}>
                      <Step11Buttons
                        targets={findingTargets(f, state.assets.find((a) => a.asset_id === f.asset_id))}
                        onOpenStep11={onOpenStep11}
                        testId={`ad-finding-open-${f.id}`}
                      />
                      {f.level === "warning" && !f.accepted && (
                        <Button
                          variant="ghost"
                          loading={manifest.isPending(`accept:${f.id}`)}
                          disabled={acceptDisabled}
                          onClick={() => void manifest.accept(f.id)}
                          data-testid={`ad-finding-accept-${f.id}`}
                        >
                          {manifest.isPending(`accept:${f.id}`) ? "Đang nhận…" : "Chấp nhận"}
                        </Button>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <div className={researchStyles.actions}>
        <Button
          variant="primary"
          onClick={() => void manifest.rebuild("rebuild:checks")}
          loading={manifest.isPending("rebuild:checks")}
          disabled={readOnly || manifest.isPending("rebuild:summary") || manifest.accepting}
          data-testid="ad-recheck"
        >
          {manifest.isPending("rebuild:checks") ? "Đang kiểm…" : "Kiểm lại"}
        </Button>
        {openWarnings > 0 && (
          <Button
            variant="primary"
            loading={manifest.isPending("accept:all")}
            disabled={acceptDisabled}
            onClick={() => void manifest.acceptAll()}
            data-testid="ad-accept-all"
          >
            {manifest.isPending("accept:all") ? "Đang nhận…" : `Chấp nhận tất cả cảnh báo (${openWarnings})`}
          </Button>
        )}
      </div>
      {manifest.errorFor("accept:all") && (
        <p className={researchStyles.error} role="alert" data-testid="ad-accept-all-error">
          {manifest.errorFor("accept:all")}
        </p>
      )}
      {manifest.resultFor("rebuild:checks") && (
        <p className={researchStyles.hint} role="status" data-testid="ad-recheck-result">
          Đã kiểm lại lúc {manifest.resultFor("rebuild:checks")}
        </p>
      )}
      {manifest.errorFor("rebuild:checks") && (
        <p className={researchStyles.error} role="alert" data-testid="ad-recheck-error">
          {manifest.errorFor("rebuild:checks")}
        </p>
      )}
    </>
  );
}

function ProposalCard({
  proposal,
  readOnly,
  busy,
  error,
  onDrop,
  onApprove,
}: {
  proposal: AssetProposal;
  readOnly: boolean;
  busy: boolean;
  error: string | null;
  onDrop: () => void;
  onApprove: () => void;
}) {
  const pending = proposal.status === "pending";
  const states =
    proposal.kind === "asset" ? (proposal.states ?? []).map((s) => s.state_id) : proposal.state_id ? [proposal.state_id] : [];
  return (
    <article className={storyboardStyles.card} data-testid={`ad-proposal-${proposal.proposal_id}`}>
      <div className={storyboardStyles.cardHead}>
        <h4>{proposalTitle(proposal)}</h4>
        <span
          className={`${researchStyles.chip} ${proposal.status === "approved" ? researchStyles.chipOk : proposal.status === "pending" ? researchStyles.chipInfo : ""}`}
        >
          {proposal.status_label}
        </span>
      </div>
      <div className={storyboardStyles.tags}>
        <span className={`${researchStyles.chip} ${proposal.kind === "asset" ? researchStyles.chipRun : researchStyles.chipInfo}`}>
          {proposal.kind === "asset" ? "Tài sản mới" : "Trạng thái mới"}
        </span>
        {proposal.type_label && <span className={researchStyles.chip}>{proposal.type_label}</span>}
      </div>
      <dl className={storyboardStyles.kv}>
        <dt>Lý do</dt>
        <dd>{proposal.reason}</dd>
        <dt>Liên quan</dt>
        <dd>{proposal.kind === "asset" ? proposal.related_asset_id || "—" : proposal.asset_id}</dd>
        <dt>Trạng thái</dt>
        <dd>
          <div className={storyboardStyles.tags}>
            {states.length === 0 && <span>—</span>}
            {states.map((s) => (
              <span key={s} className={`${storyboardStyles.tag} ${styles.tagNew}`}>
                {s}
              </span>
            ))}
          </div>
        </dd>
        <dt>Shot dùng</dt>
        <dd>
          <div className={storyboardStyles.tags}>
            {(proposal.shots ?? []).length === 0 && <span>—</span>}
            {(proposal.shots ?? []).map((s) => (
              <span key={s.shot_id} className={`${storyboardStyles.tag} ${styles.tagNew}`}>
                {s.shot_id}
              </span>
            ))}
          </div>
        </dd>
      </dl>
      {pending && (
        <div className={storyboardStyles.foot}>
          <Button
            variant="ghost"
            disabled={readOnly || busy}
            onClick={onDrop}
            data-testid={`ad-proposal-drop-${proposal.proposal_id}`}
          >
            Bỏ
          </Button>
          <Button
            variant="primary"
            disabled={readOnly || busy}
            onClick={onApprove}
            data-testid={`ad-proposal-approve-${proposal.proposal_id}`}
          >
            Duyệt…
          </Button>
        </div>
      )}
      {error && (
        <p className={researchStyles.error} role="alert" data-testid={`ad-proposal-error-${proposal.proposal_id}`}>
          {error}
        </p>
      )}
    </article>
  );
}

interface ProposalsBlockProps extends BlockProps {
  projectId: string;
  proposals: ProposalsView | null;
}

/** Block 3: asks the AI for missing assets and states, and shows the proposals to drop or approve. */
export function ProposalsBlock({ manifest, state, readOnly, projectId, proposals }: ProposalsBlockProps) {
  const ai = useAiRuns();
  // Each run from the button remounts the dialog so it starts on that channel; the pill reopens the open run.
  const [session, setSession] = useState<{ seq: number; channel?: AiChannel } | null>(null);
  const [approving, setApproving] = useState<AssetProposal | null>(null);
  const runPath = `/v1/projects/${projectId}/asset-manifest/proposals/generate`;
  const list = proposals?.proposals ?? [];
  const stale = state.stale || (proposals?.storyboard_reopened ?? false);
  const run = (
    <div className={researchStyles.actions}>
      <ChannelButton
        channel={ai.defaultChannel}
        label={list.length > 0 ? "Tìm thêm đề xuất" : "Tìm đề xuất"}
        onRun={(channel) => setSession((s) => ({ seq: (s?.seq ?? 0) + 1, channel }))}
        disabled={readOnly || !state.built || stale}
        unavailable={ai.queue.available ? {} : { extension: "Chưa có extension AI Bridge trên trình duyệt này" }}
        testId="ad-generate"
      />
      <AiRunPill runPath={runPath} onOpen={() => setSession((s) => ({ seq: (s?.seq ?? 0) + 1 }))} testId="ad-generate-pill" />
    </div>
  );
  return (
    <>
      {list.length === 0 ? (
        <p className={styles.missing} data-testid="ad-no-proposals">
          Chưa có đề xuất. AI đọc manifest, storyboard (cả notes của shot) và kế hoạch hình để tìm tài sản hoặc
          trạng thái còn thiếu.
        </p>
      ) : (
        <div className={storyboardStyles.grid} data-testid="ad-proposals">
          {list.map((p) => (
            <ProposalCard
              key={p.proposal_id}
              proposal={p}
              readOnly={readOnly}
              busy={manifest.isPending(`proposal:${p.proposal_id}`)}
              error={manifest.errorFor(`proposal:${p.proposal_id}`)}
              onDrop={() => void manifest.drop(p.proposal_id)}
              onApprove={() => setApproving(p)}
            />
          ))}
        </div>
      )}
      {stale && (
        <p className={researchStyles.hint} data-testid="ad-generate-blocker">
          Chạy AI sau khi storyboard chốt lại và manifest dựng lại.
        </p>
      )}
      {run}
      <AiRunDialog
        key={session?.seq ?? 0}
        open={session !== null}
        autoChannel={session?.channel}
        onClose={() => setSession(null)}
        title={list.length > 0 ? "AI tìm thêm đề xuất" : "AI tìm đề xuất tài sản và trạng thái"}
        runPath={runPath}
        describe={(note) => describeAiRequest((external) => generateAssetProposals(projectId, note, { external }))}
        impact={
          <p className={researchStyles.hint}>
            AI đọc manifest, storyboard và kế hoạch hình đã chốt, rồi đề xuất tài sản hoặc trạng thái còn
            thiếu. Chưa ghi gì về bước 11: chỉ khi bạn duyệt từng đề xuất. Đề xuất đang chờ được thay bằng
            lượt mới.
          </p>
        }
        onApplied={manifest.proposalsChanged}
        testId="ad-generate-dialog"
      />
      <ApproveProposalDialog
        projectId={projectId}
        proposal={approving}
        onClose={() => setApproving(null)}
        onApprove={manifest.approve}
      />
    </>
  );
}

/** The manifest the draft would lock, as the screen shows it (no source versions of a lock yet). */
function draftJson(state: ManifestState): string {
  return JSON.stringify(
    {
      schema_version: "1.0",
      status: "draft",
      source_versions: state.sources,
      assets: state.assets.map((a) => ({
        asset_id: a.asset_id,
        concept_id: a.concept_id,
        name: a.name,
        group: a.group,
        type: a.type,
        kind: a.kind,
        tier: a.tier,
        parent_asset_id: a.parent_asset_id,
        visual_rule_refs: a.visual_rule_refs,
        palette_tokens: a.palette_tokens,
        must_not_imply: a.must_not_imply,
        parts: a.parts,
        states: a.states,
        used_by: a.used_by,
        render: a.render,
      })),
    },
    null,
    1,
  );
}

/** Block 4: the JSON preview with copy, the lock button with what blocks it, and the locked version. */
export function LockBlock({ manifest, state, readOnly, projectId, proposals }: ProposalsBlockProps) {
  const [locking, setLocking] = useState(false);
  const [note, setNote] = useState("");
  const [version, setVersion] = useState<ManifestVersion | null>(null);
  const [versionError, setVersionError] = useState<string | null>(null);
  const pending = pendingProposals(proposals).length;
  const blockers = [...state.blockers];
  if (pending > 0) blockers.push(`Còn ${pending} đề xuất chờ duyệt hoặc bỏ.`);
  const canLock = state.can_lock && pending === 0 && !state.stale;
  const json = useMemo(() => draftJson(state), [state]);

  useEffect(() => {
    setVersion(null);
    setVersionError(null);
    if (state.locked_version === 0) return;
    let alive = true;
    getAssetManifestVersion(projectId, state.locked_version).then(
      (v) => alive && setVersion(v),
      (err: unknown) => alive && setVersionError(visualErrorText(err)),
    );
    return () => {
      alive = false;
    };
  }, [projectId, state.locked_version]);

  const lockedJson = version ? JSON.stringify(version.document, null, 1) : "";
  return (
    <>
      <CopyBox text={json} what="asset-manifest" copyTestId="ad-copy-json">
        <pre className={styles.json} data-testid="ad-json">
          {json}
        </pre>
      </CopyBox>
      {blockers.length > 0 && (
        <ul className={styles.blockers} data-testid="ad-blockers">
          {blockers.map((b) => (
            <li key={b}>{b}</li>
          ))}
        </ul>
      )}
      <div className={researchStyles.actions}>
        <Button
          variant={state.locked_version > 0 ? "impact" : "primary"}
          disabled={readOnly || !canLock}
          onClick={() => {
            setNote("");
            setLocking(true);
          }}
          data-testid="ad-lock"
        >
          Chốt asset-manifest v{state.locked_version + 1}
        </Button>
      </div>
      {state.locked_version > 0 && (
        <div className={styles.lockRow} data-testid="ad-locked">
          <span className={`${researchStyles.chip} ${researchStyles.chipOk}`}>
            asset-manifest v{state.locked_version} đã chốt
          </span>
          {version && (
            <>
              <span className={researchStyles.hint}>
                chốt lúc {new Date(version.locked_at).toLocaleString("vi-VN")} · storyboard v
                {version.storyboard_version}
                {version.note ? ` · ${version.note}` : ""}
              </span>
              <CopyBox text={lockedJson} what={`asset-manifest v${version.version}`} copyTestId="ad-copy-locked">
                <pre className={styles.json} data-testid="ad-locked-json">
                  {lockedJson}
                </pre>
              </CopyBox>
            </>
          )}
          {versionError && (
            <p className={researchStyles.error} role="alert">
              {versionError}
            </p>
          )}
        </div>
      )}
      <FormDialog
        open={locking}
        onClose={() => setLocking(false)}
        title={`Chốt asset-manifest v${state.locked_version + 1}`}
        confirmLabel={`Chốt v${state.locked_version + 1}`}
        confirmVariant={state.locked_version > 0 ? "impact" : "primary"}
        onConfirm={() => manifest.lock(note.trim())}
        testId="ad-lock-dialog"
      >
        <TextArea
          value={note}
          onChange={(e) => setNote(e.target.value)}
          rows={3}
          placeholder="Ghi chú cho bản chốt (không bắt buộc)"
          aria-label="Ghi chú cho bản chốt"
          data-testid="ad-lock-note"
        />
        <p className={researchStyles.hint}>
          Bước 13 đọc bản chốt này. Khi storyboard, ngôn ngữ hình ảnh hoặc kế hoạch hình chốt lại, bản này bị đánh
          dấu cũ và cần dựng lại.
        </p>
      </FormDialog>
    </>
  );
}
