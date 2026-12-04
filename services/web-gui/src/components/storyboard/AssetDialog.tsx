import { useEffect, useState } from "react";
import {
  ASSET_VIEW_LABELS,
  CLOSEST_VIEW_LABELS,
  INTERACTION_VERB_LABELS,
  STORYBOARD_ASSET_VIEWS,
  STORYBOARD_CLOSEST_VIEWS,
  STORYBOARD_INTERACTION_VERBS,
  detailEnough,
  listIllustrations,
  type Illustration,
  type AssetTypeCatalog,
  type StoryboardArticulation,
  type StoryboardAsset,
  type StoryboardAssetKind,
  type StoryboardAssetState,
  type StoryboardAssetTier,
  type StoryboardAssetView,
  type StoryboardClosestView,
  type StoryboardInteraction,
} from "../../api/client";
import researchStyles from "../research/research.module.css";
import { Button, FormField, Select, TextArea, TextInput } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { ASSET_KIND_LABELS, ASSET_TIER_LABELS, textLines } from "./storyboardModel";
import styles from "./storyboard.module.css";

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/** The tiers in the order the select lists them. */
const TIERS: StoryboardAssetTier[] = ["hero", "support", "background"];

/** A state id: lowercase English words joined by underscores, as the server reads it. */
const STATE_ID_PATTERN = /^[a-z][a-z0-9]*(_[a-z0-9]+)*$/;

/** The type that is a part attached to another asset; it always names that asset as its parent. */
const COMPONENT_TYPE = "component";

/** Why a list of states cannot be saved, or "" when it can: an id outside snake_case, an id written twice or an empty description. */
function statesProblem(states: StoryboardAssetState[]): string {
  const seen = new Set<string>();
  for (const st of states) {
    const id = st.state_id.trim();
    if (!STATE_ID_PATTERN.test(id)) return `Mã trạng thái «${id}» phải là chữ thường tiếng Anh không dấu nối bằng gạch dưới.`;
    if (seen.has(id)) return `Mã trạng thái «${id}» bị ghi hai lần.`;
    if (st.description.trim() === "") return `Trạng thái «${id}» thiếu mô tả.`;
    seen.add(id);
  }
  return "";
}

/** A new interaction row: the first verb, aimed at nothing, with no part named yet. */
const BLANK_INTERACTION: StoryboardInteraction = { verb: "grip", target: "", part: "" };

/** The fields whose change sends a drawn or approved asset back to "Chưa vẽ" (the server's rule). */
const REDRAW_FIELDS = [
  "name",
  "kind",
  "tier",
  "closest_view",
  "interactions",
  "views",
  "articulation",
  "portrayal",
  "must_not_imply",
  "palette_tokens",
  "expressions",
  "base_illustration_id",
  "units",
  "states",
];

interface AssetDialogProps {
  open: boolean;
  onClose: () => void;
  /** The asset being edited; null adds a new one. */
  asset: StoryboardAsset | null;
  /** Every unit id of the plan, in sequence order: what the asset's units are picked from. */
  unitIds: string[];
  /** Every asset of the project: what an interaction's target is picked from (the asset itself is left out). */
  assets: StoryboardAsset[];
  /** The asset type catalog; null while it loads or when it could not be read. */
  catalog: AssetTypeCatalog | null;
  /** Why the catalog could not be read; "" otherwise. */
  catalogError: string;
  /** Stores the fields; a throw is shown in the dialog and keeps it open. */
  onSave: (fields: Record<string, unknown>) => Promise<void>;
}

/**
 * Add or edit one asset by hand: its name, its group and type (which fix its kind), the asset it is
 * attached to, how near the camera comes, the angles it is drawn from, what it does to other assets,
 * the parts that move, the states it is drawn in, the visual rules it follows, how it should feel and
 * what it must not suggest. A backdrop is drawn from one angle only. An edit sends only the fields the Creator changed, so only
 * those become the Creator's and survive the AI listing the assets again.
 */
export function AssetDialog({ open, onClose, asset, unitIds, assets, catalog, catalogError, onSave }: AssetDialogProps) {
  const [name, setName] = useState("");
  const [conceptId, setConceptId] = useState("");
  const [kind, setKind] = useState<StoryboardAssetKind>("character");
  const [group, setGroup] = useState("");
  const [type, setType] = useState("");
  const [parent, setParent] = useState("");
  const [ruleRefs, setRuleRefs] = useState("");
  const [states, setStates] = useState<StoryboardAssetState[]>([]);
  const [tier, setTier] = useState<StoryboardAssetTier>("support");
  const [closestView, setClosestView] = useState<StoryboardClosestView>("medium");
  const [views, setViews] = useState<StoryboardAssetView[]>(["front"]);
  const [interactions, setInteractions] = useState<StoryboardInteraction[]>([]);
  const [articulation, setArticulation] = useState<StoryboardArticulation[]>([]);
  const [portrayal, setPortrayal] = useState("");
  const [mustNot, setMustNot] = useState("");
  const [tokens, setTokens] = useState("");
  const [expressions, setExpressions] = useState("");
  const [base, setBase] = useState("");
  const [units, setUnits] = useState<string[]>([]);
  const [library, setLibrary] = useState<Illustration[]>([]);
  const [libraryError, setLibraryError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setName(asset?.name ?? "");
    setConceptId(asset?.concept_id ?? "");
    setKind(asset?.kind ?? "character");
    setGroup(asset?.group ?? "");
    setType(asset?.type ?? "");
    setParent(asset?.parent_asset_id ?? "");
    setRuleRefs((asset?.visual_rule_refs ?? []).join("\n"));
    setStates((asset?.states ?? []).map((st) => ({ ...st })));
    setTier(asset?.tier ?? "support");
    setClosestView(asset?.closest_view ?? "medium");
    setViews(asset?.views ?? ["front"]);
    setInteractions(asset?.interactions ?? []);
    setArticulation(asset?.articulation ?? []);
    setPortrayal(asset?.portrayal ?? "");
    setMustNot((asset?.must_not_imply ?? []).join("\n"));
    setTokens((asset?.palette_tokens ?? []).join("\n"));
    setExpressions((asset?.expressions ?? []).join("\n"));
    setBase(asset?.base_illustration_id ?? "");
    setUnits(asset?.units ?? []);
    // The form starts from the asset when it opens; a refresh of the screen behind must not reset typed text.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, asset?.asset_id]);

  useEffect(() => {
    if (!open) return;
    let alive = true;
    setLibraryError(null);
    listIllustrations({ status: "approved" })
      .then((items) => alive && setLibrary(items))
      .catch(() => {
        if (!alive) return;
        setLibrary([]);
        setLibraryError("Không tải được thư viện hình, nên chưa chọn được hình gốc.");
      });
    return () => {
      alive = false;
    };
  }, [open]);

  const next: Record<string, unknown> = {
    name: name.trim(),
    concept_id: conceptId.trim(),
    kind,
    type,
    parent_asset_id: parent,
    visual_rule_refs: textLines(ruleRefs),
    states: states.map((st) => ({ state_id: st.state_id.trim(), description: st.description.trim() })),
    tier,
    closest_view: closestView,
    interactions: interactions.map((i) => ({ ...i, part: i.part.trim() })),
    views: STORYBOARD_ASSET_VIEWS.filter((v) => views.includes(v)),
    articulation: articulation.map((a) => ({ part: a.part.trim(), pivot: a.pivot.trim() })),
    portrayal: portrayal.trim(),
    must_not_imply: textLines(mustNot),
    palette_tokens: textLines(tokens),
    base_illustration_id: base,
    // Kept in the plan's order whatever order the boxes were ticked in.
    units: unitIds.filter((u) => units.includes(u)).concat(units.filter((u) => !unitIds.includes(u))),
  };
  // Expressions written before states existed stay editable only while the asset has no states.
  const legacyExpressions = asset !== null && asset.expressions.length > 0 && states.length === 0;
  if (legacyExpressions) next.expressions = textLines(expressions);
  const changed = Object.keys(next).filter(
    (k) => asset === null || !same(next[k], asset[k as keyof StoryboardAsset]),
  );
  const resets =
    asset !== null &&
    asset.status !== "planned" &&
    changed.some((k) => REDRAW_FIELDS.includes(k));
  const baseOptions = library.filter((i) => (i.kind ?? "figure") === (kind === "backdrop" ? "backdrop" : "figure"));
  const baseKnown = base === "" || baseOptions.some((i) => i.id === base);

  const rowsComplete =
    interactions.every((i) => i.part.trim() !== "") &&
    articulation.every((a) => a.part.trim() !== "" && a.pivot.trim() !== "");
  const targets = assets.filter((a) => a.asset_id !== asset?.asset_id);
  const typeInfo = catalog?.types.find((t) => t.type_id === type);
  const groupTypes = catalog?.types.filter((t) => t.group_id === group) ?? [];
  const typeKnown = type === "" || typeInfo !== undefined;
  const stateProblem = statesProblem(states);
  const parentMissing = type === COMPONENT_TYPE && parent === "";
  const parentKnown = parent === "" || targets.some((a) => a.asset_id === parent);

  /** Picking a group clears a type that belongs to another group. */
  function pickGroup(next: string) {
    setGroup(next);
    if (typeInfo?.group_id !== next) setType("");
  }

  /** Picking a type fixes the kind and the group; a backdrop keeps one angle. */
  function pickType(next: string) {
    setType(next);
    const t = catalog?.types.find((x) => x.type_id === next);
    if (t === undefined) return;
    setGroup(t.group_id);
    pickKind(t.kind);
  }

  function patchState(index: number, patch: Partial<StoryboardAssetState>) {
    setStates((prev) => prev.map((row, i) => (i === index ? { ...row, ...patch } : row)));
  }

  /** Changing the kind keeps a backdrop to a single angle. */
  function pickKind(next: StoryboardAssetKind) {
    setKind(next);
    if (next === "backdrop") setViews((prev) => prev.slice(0, 1));
  }

  /** Ticks or unticks an angle; a backdrop swaps its one angle for the one picked. */
  function toggleView(v: StoryboardAssetView, on: boolean) {
    if (kind === "backdrop") {
      if (on) setViews([v]);
      return;
    }
    setViews((prev) => (on ? [...prev, v] : prev.filter((x) => x !== v)));
  }

  function patchInteraction(index: number, patch: Partial<StoryboardInteraction>) {
    setInteractions((prev) => prev.map((row, i) => (i === index ? { ...row, ...patch } : row)));
  }

  function patchArticulation(index: number, patch: Partial<StoryboardArticulation>) {
    setArticulation((prev) => prev.map((row, i) => (i === index ? { ...row, ...patch } : row)));
  }

  async function save() {
    const fields: Record<string, unknown> = {};
    for (const k of changed) fields[k] = next[k];
    if (asset === null) {
      fields.to_library = true;
      fields.library_folder_id = "";
    }
    if (Object.keys(fields).length > 0) await onSave(fields);
  }

  return (
    <FormDialog
      open={open}
      onClose={onClose}
      title={asset ? `Sửa tài sản ${asset.asset_id}` : "Thêm tài sản"}
      confirmLabel={asset ? "Lưu" : "Thêm tài sản"}
      confirmVariant={resets ? "impact" : "primary"}
      confirmDisabled={
        name.trim() === "" ||
        views.length === 0 ||
        !rowsComplete ||
        stateProblem !== "" ||
        parentMissing ||
        (conceptId.trim() === "" && kind !== "backdrop") ||
        (asset !== null && changed.length === 0)
      }
      onConfirm={save}
      size="lg"
      testId="sb-asset-dialog"
    >
      <div className={researchStyles.grid2}>
        <FormField label="Tên component (PascalCase, ví dụ BlackHole)">
          <TextInput
            value={name}
            onChange={(e) => setName(e.target.value)}
            data-testid="sb-asset-name"
          />
        </FormField>
        <FormField
          label={
            kind === "backdrop"
              ? "Khái niệm gắn (phông nền không gắn mục nào thì để trống)"
              : "Khái niệm gắn (ví dụ characters.astronaut)"
          }
        >
          <TextInput
            value={conceptId}
            onChange={(e) => setConceptId(e.target.value)}
            data-testid="sb-asset-concept"
          />
        </FormField>
      </div>
      <div className={researchStyles.grid2}>
        <FormField label="Nhóm">
          <Select
            value={group}
            onChange={(e) => pickGroup(e.target.value)}
            disabled={catalog === null}
            data-testid="sb-asset-group"
          >
            <option value="">Chưa phân nhóm</option>
            {group !== "" && !catalog?.groups.some((g) => g.group_id === group) && <option value={group}>{group}</option>}
            {catalog?.groups.map((g) => (
              <option key={g.group_id} value={g.group_id}>
                {g.label}
              </option>
            ))}
          </Select>
        </FormField>
        <FormField label="Loại tài sản">
          <Select
            value={type}
            onChange={(e) => pickType(e.target.value)}
            disabled={catalog === null || group === ""}
            data-testid="sb-asset-type"
          >
            <option value="">Chưa chọn loại</option>
            {!typeKnown && <option value={type}>{type}</option>}
            {groupTypes.map((t) => (
              <option key={t.type_id} value={t.type_id}>
                {t.type_id} · {t.label}
              </option>
            ))}
          </Select>
        </FormField>
      </div>
      {catalogError !== "" && (
        <p className={researchStyles.error} role="status" data-testid="sb-asset-type-error">
          Không tải được danh mục loại tài sản ({catalogError}), nên chưa chọn được nhóm và loại.
        </p>
      )}
      {typeInfo && (
        <p className={researchStyles.hint} data-testid="sb-asset-type-hint">
          Loại {typeInfo.type_id}: kind suy ra là {ASSET_KIND_LABELS[typeInfo.kind] ?? typeInfo.kind}
          {typeInfo.needs_articulation ? "; cần khai bộ phận cử động trước khi vẽ" : ""}
          {typeInfo.needs_states ? "; nên có trạng thái" : ""}
          {typeInfo.layer_hints ? `. Lớp cần tách: ${typeInfo.layer_hints}` : ""}.
        </p>
      )}
      <FormField label={type === COMPONENT_TYPE ? "Gắn vào tài sản (bắt buộc với loại component)" : "Gắn vào tài sản"}>
        <Select value={parent} onChange={(e) => setParent(e.target.value)} data-testid="sb-asset-parent">
          <option value="">— không —</option>
          {!parentKnown && <option value={parent}>{parent}</option>}
          {targets.map((a) => (
            <option key={a.asset_id} value={a.asset_id}>
              {a.name} ({a.asset_id})
            </option>
          ))}
        </Select>
        {parentMissing && (
          <p className={researchStyles.error} role="status" data-testid="sb-asset-parent-error">
            Loại component phải gắn vào một tài sản khác.
          </p>
        )}
      </FormField>
      <div className={researchStyles.grid2}>
        <FormField label={typeInfo ? "Kind (suy ra từ loại)" : "Kind"}>
          <Select
            value={kind}
            onChange={(e) => pickKind(e.target.value as StoryboardAssetKind)}
            disabled={typeInfo !== undefined}
            data-testid="sb-asset-kind"
          >
            {Object.entries(ASSET_KIND_LABELS).map(([v, label]) => (
              <option key={v} value={v}>
                {label}
              </option>
            ))}
          </Select>
        </FormField>
        <FormField label="Hạng">
          <Select
            value={tier}
            onChange={(e) => setTier(e.target.value as StoryboardAssetTier)}
            data-testid="sb-asset-tier"
          >
            {TIERS.map((v) => (
              <option key={v} value={v}>
                {ASSET_TIER_LABELS[kind][v]}
              </option>
            ))}
          </Select>
        </FormField>
      </div>
      <FormField label="Cỡ cảnh gần nhất (camera được tới gần tài sản đến đâu)">
        <Select
          value={closestView}
          onChange={(e) => setClosestView(e.target.value as StoryboardClosestView)}
          data-testid="sb-asset-closest-view"
        >
          {STORYBOARD_CLOSEST_VIEWS.map((v) => (
            <option key={v} value={v}>
              {CLOSEST_VIEW_LABELS[v]}
            </option>
          ))}
        </Select>
      </FormField>
      <FormField
        label={
          kind === "backdrop"
            ? "Góc nhìn (phông nền chỉ ghi một góc)"
            : "Góc nhìn (chọn ít nhất một; nhiều góc thì ảnh xem trước là bảng turnaround)"
        }
      >
        <div className={styles.tags} data-testid="sb-asset-views">
          {STORYBOARD_ASSET_VIEWS.map((v) => (
            <label key={v} className={styles.tag}>
              <input
                type="checkbox"
                checked={views.includes(v)}
                onChange={(e) => toggleView(v, e.target.checked)}
                data-testid={`sb-asset-view-${v}`}
              />{" "}
              {ASSET_VIEW_LABELS[v]}
            </label>
          ))}
        </div>
        {views.length === 0 && (
          <p className={researchStyles.error} role="status" data-testid="sb-asset-views-error">
            Chọn ít nhất một góc nhìn.
          </p>
        )}
      </FormField>
      <FormField label="Thao tác (tài sản này làm gì với tài sản khác, bằng bộ phận nào)">
        <div className={styles.rowList} data-testid="sb-asset-interactions">
          {interactions.map((row, i) => (
            <div key={i} className={styles.rowEditor} data-testid={`sb-asset-interaction-${i}`}>
              <Select
                value={row.verb}
                onChange={(e) => patchInteraction(i, { verb: e.target.value as StoryboardInteraction["verb"] })}
                aria-label="Động từ"
                data-testid={`sb-asset-interaction-${i}-verb`}
              >
                {STORYBOARD_INTERACTION_VERBS.map((v) => (
                  <option key={v} value={v}>
                    {INTERACTION_VERB_LABELS[v]}
                  </option>
                ))}
              </Select>
              <Select
                value={row.target}
                onChange={(e) => patchInteraction(i, { target: e.target.value })}
                aria-label="Tài sản đích"
                data-testid={`sb-asset-interaction-${i}-target`}
              >
                <option value="">Không nhằm vào tài sản nào</option>
                {row.target !== "" && !targets.some((a) => a.asset_id === row.target) && (
                  <option value={row.target}>{row.target}</option>
                )}
                {targets.map((a) => (
                  <option key={a.asset_id} value={a.asset_id}>
                    {a.name} ({a.asset_id})
                  </option>
                ))}
              </Select>
              <TextInput
                value={row.part}
                onChange={(e) => patchInteraction(i, { part: e.target.value })}
                placeholder="Bộ phận (tiếng Anh, ví dụ thumb)"
                aria-label="Bộ phận thực hiện"
                data-testid={`sb-asset-interaction-${i}-part`}
              />
              <Button
                variant="ghost"
                onClick={() => setInteractions((prev) => prev.filter((_, j) => j !== i))}
                data-testid={`sb-asset-interaction-${i}-remove`}
              >
                Xoá
              </Button>
            </div>
          ))}
          <div>
            <Button
              variant="ghost"
              onClick={() => setInteractions((prev) => [...prev, { ...BLANK_INTERACTION }])}
              data-testid="sb-asset-interaction-add"
            >
              + Thêm thao tác
            </Button>
          </div>
        </div>
      </FormField>
      <FormField label="Bộ phận cử động (tên bộ phận bằng tiếng Anh viết thường, điểm xoay bằng tiếng Việt)">
        <div className={styles.rowList} data-testid="sb-asset-articulation">
          {articulation.map((row, i) => (
            <div key={i} className={styles.rowEditor} data-testid={`sb-asset-part-${i}`}>
              <TextInput
                value={row.part}
                onChange={(e) => patchArticulation(i, { part: e.target.value })}
                placeholder="Bộ phận (ví dụ thumb)"
                aria-label="Bộ phận cử động"
                data-testid={`sb-asset-part-${i}-name`}
              />
              <TextInput
                value={row.pivot}
                onChange={(e) => patchArticulation(i, { pivot: e.target.value })}
                placeholder="Điểm xoay (ví dụ gốc ngón cái)"
                aria-label="Điểm xoay"
                data-testid={`sb-asset-part-${i}-pivot`}
              />
              <Button
                variant="ghost"
                onClick={() => setArticulation((prev) => prev.filter((_, j) => j !== i))}
                data-testid={`sb-asset-part-${i}-remove`}
              >
                Xoá
              </Button>
            </div>
          ))}
          <div>
            <Button
              variant="ghost"
              onClick={() => setArticulation((prev) => [...prev, { part: "", pivot: "" }])}
              data-testid="sb-asset-part-add"
            >
              + Thêm bộ phận
            </Button>
          </div>
        </div>
      </FormField>
      {!rowsComplete && (
        <p className={researchStyles.error} role="status" data-testid="sb-asset-rows-error">
          Mỗi thao tác cần tên bộ phận; mỗi bộ phận cử động cần cả tên và điểm xoay.
        </p>
      )}
      <FormField label="Trạng thái (mã ngắn tiếng Anh viết thường nối bằng gạch dưới, rồi mô tả; trạng thái đầu là mặc định)">
        <div className={styles.rowList} data-testid="sb-asset-states">
          {states.map((row, i) => (
            <div key={i} className={styles.rowEditor} data-testid={`sb-asset-state-${i}`}>
              <TextInput
                value={row.state_id}
                onChange={(e) => patchState(i, { state_id: e.target.value })}
                placeholder="Mã (ví dụ seed_inserted)"
                aria-label="Mã trạng thái"
                data-testid={`sb-asset-state-${i}-id`}
              />
              <TextInput
                value={row.description}
                onChange={(e) => patchState(i, { description: e.target.value })}
                placeholder="Mô tả (ví dụ chìa cắm trong ổ, máy chưa chạy)"
                aria-label="Mô tả trạng thái"
                data-testid={`sb-asset-state-${i}-description`}
              />
              <Button
                variant="ghost"
                onClick={() => setStates((prev) => prev.filter((_, j) => j !== i))}
                data-testid={`sb-asset-state-${i}-remove`}
              >
                Xoá
              </Button>
            </div>
          ))}
          <div>
            <Button
              variant="ghost"
              onClick={() => setStates((prev) => [...prev, { state_id: "", description: "" }])}
              data-testid="sb-asset-state-add"
            >
              + Thêm trạng thái
            </Button>
          </div>
        </div>
        {stateProblem !== "" && (
          <p className={researchStyles.error} role="status" data-testid="sb-asset-states-error">
            {stateProblem}
          </p>
        )}
      </FormField>
      <FormField label="Quy tắc áp dụng (mục của Ngôn ngữ hình ảnh, mỗi dòng một mục)">
        <TextArea
          value={ruleRefs}
          onChange={(e) => setRuleRefs(e.target.value)}
          rows={3}
          data-testid="sb-asset-rule-refs"
        />
      </FormField>
      <FormField label="Xuất hiện ở unit">
        <div className={styles.tags} data-testid="sb-asset-units">
          {unitIds.map((u) => (
            <label key={u} className={styles.tag}>
              <input
                type="checkbox"
                checked={units.includes(u)}
                onChange={(e) =>
                  setUnits((prev) => (e.target.checked ? [...prev, u] : prev.filter((x) => x !== u)))
                }
                data-testid={`sb-asset-unit-${u}`}
              />{" "}
              {u}
            </label>
          ))}
          {unitIds.length === 0 && <span className={researchStyles.hint}>Kế hoạch chưa có unit.</span>}
        </div>
      </FormField>
      <p className={researchStyles.hint}>
        Chi tiết bên dưới (cảm giác, điều không gợi ý, màu) có thể để trống để AI viết sau;
        tài sản phải có chi tiết mới vẽ được.
      </p>
      <FormField label="Cảm giác khi nhìn (portrayal)">
        <TextArea
          value={portrayal}
          onChange={(e) => setPortrayal(e.target.value)}
          rows={3}
          data-testid="sb-asset-portrayal"
        />
      </FormField>
      <FormField label="Không được gợi ý (mỗi dòng một mục)">
        <TextArea
          value={mustNot}
          onChange={(e) => setMustNot(e.target.value)}
          rows={2}
          data-testid="sb-asset-must-not"
        />
      </FormField>
      <div className={researchStyles.grid2}>
        <FormField label="Màu theo bảng màu (mỗi dòng một mục)">
          <TextArea
            value={tokens}
            onChange={(e) => setTokens(e.target.value)}
            rows={2}
            data-testid="sb-asset-tokens"
          />
        </FormField>
        {legacyExpressions && (
          <FormField label="Biểu cảm cũ (mỗi dòng một mục; thêm trạng thái ở trên để thay)">
            <TextArea
              value={expressions}
              onChange={(e) => setExpressions(e.target.value)}
              rows={2}
              data-testid="sb-asset-expressions"
            />
          </FormField>
        )}
      </div>
      <FormField label="Hình gốc trong thư viện (AI chỉnh theo hình này)">
        <Select
          value={base}
          onChange={(e) => setBase(e.target.value)}
          data-testid="sb-asset-base"
        >
          <option value="">Không dùng hình gốc</option>
          {!baseKnown && <option value={base}>{base}</option>}
          {baseOptions.map((i) => (
            <option key={i.id} value={i.id}>
              {i.title || i.name} ({i.name})
              {asset && !detailEnough(i.detail_level, asset.detail_level) ? " · chi tiết thấp hơn mức cần" : ""}
            </option>
          ))}
        </Select>
      </FormField>
      {libraryError && (
        <p className={researchStyles.error} role="status" data-testid="sb-asset-base-error">
          {libraryError}
        </p>
      )}
      {resets && (
        <div className={researchStyles.banner} data-testid="sb-asset-impact">
          Lưu đưa tài sản về “Chưa vẽ” (hình và code giữ tới lần vẽ lại).
          {asset && asset.used_by.length > 0
            ? ` Các shot đang dùng nó: ${asset.used_by.join(", ")}; khung của chúng cũ đi khi bạn vẽ lại tài sản.`
            : " Chưa shot nào dùng tài sản này."}
        </div>
      )}
      <p className={researchStyles.hint}>
        Trường bạn sửa được giữ khi AI lập lại danh sách tài sản.
      </p>
    </FormDialog>
  );
}
