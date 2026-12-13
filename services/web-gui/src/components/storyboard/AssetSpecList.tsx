import { ASSET_VIEW_LABELS, type StoryboardAsset } from "../../api/client";
import researchStyles from "../research/research.module.css";
import styles from "./storyboard.module.css";
import {
  CONTENT_GROUPS,
  anchorText,
  facingText,
  layerLines,
  layoutFootText,
  scaleText,
  specMissingText,
  stateViewsOf,
} from "./storyboardModel";

const NOT_SET = <span className={researchStyles.hint}>chưa có</span>;

/** The warning for the description fields the server found missing; nothing when none is. It never blocks drawing or locking. */
export function AssetSpecWarning({ asset, testId }: { asset: StoryboardAsset; testId: string }) {
  if (asset.spec_missing.length === 0) return null;
  return (
    <p className={`${styles.notice} ${styles.noticeWarn}`} role="status" data-testid={testId}>
      Thiếu: {specMissingText(asset.spec_missing)}. Vẫn vẽ được và vẫn qua bước 12, 15; chạy lại AI chi tiết hoặc sửa
      tay để điền.
    </p>
  );
}

/**
 * The description fields of an asset the drawer and the layout need: its look, size next to another asset,
 * anchor and facing, the fixed text on the drawing (infographic and interface groups), the layout of a
 * backdrop, and the angles each state is drawn from. What is missing is named by the server, not worked out here.
 */
export function AssetSpecList({
  asset,
  assets,
  testId,
}: {
  asset: StoryboardAsset;
  assets: StoryboardAsset[];
  testId: string;
}) {
  const showContent = CONTENT_GROUPS.includes(asset.group);
  const layout = asset.kind === "backdrop" ? asset.backdrop_layout : null;
  return (
    <dl className={styles.kv} data-testid={`${testId}-spec`}>
      <dt>Hình dáng</dt>
      <dd data-testid={`${testId}-appearance`}>{asset.appearance.trim() !== "" ? asset.appearance : NOT_SET}</dd>
      <dt>Cỡ tương đối</dt>
      <dd data-testid={`${testId}-scale`}>{scaleText(asset, assets)}</dd>
      <dt>Điểm đặt · hướng mặt</dt>
      <dd data-testid={`${testId}-anchor`}>
        {asset.anchor !== "" ? anchorText(asset.anchor) : NOT_SET} ·{" "}
        {asset.facing !== "" ? facingText(asset.facing) : NOT_SET}
      </dd>
      {showContent && (
        <>
          <dt>Nội dung trên hình</dt>
          <dd data-testid={`${testId}-content`}>
            {asset.content.length > 0 ? (
              <ul className={styles.plainList}>
                {asset.content.map((c) => (
                  <li key={c.slot}>
                    <span className={styles.mono}>{c.slot}</span>: {c.text}
                  </li>
                ))}
              </ul>
            ) : (
              NOT_SET
            )}
          </dd>
        </>
      )}
      {asset.kind === "backdrop" && (
        <>
          <dt>Bố cục phông</dt>
          <dd data-testid={`${testId}-layout`}>
            {layout !== null && layout.layers.length > 0 ? (
              <>
                <ul className={styles.plainList}>
                  {layerLines(layout).map((l) => (
                    <li key={l}>{l}</li>
                  ))}
                </ul>
                <div>{layoutFootText(layout)}</div>
              </>
            ) : (
              NOT_SET
            )}
          </dd>
        </>
      )}
      {asset.states.length > 0 && (
        <>
          <dt>Góc theo trạng thái</dt>
          <dd data-testid={`${testId}-state-views`}>
            <ul className={styles.plainList}>
              {asset.states.map((s, i) => (
                <li key={s.state_id}>
                  <b>{s.state_id}</b>:{" "}
                  {stateViewsOf(asset.views, asset.states, i)
                    .map((v) => ASSET_VIEW_LABELS[v] ?? v)
                    .join(", ")}
                </li>
              ))}
            </ul>
          </dd>
        </>
      )}
    </dl>
  );
}
