import type { AssetProductionCheck, AssetProductionState } from "../../api/client";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button } from "../ui";
import styles from "./assetProduction.module.css";

/** The props of AssetProductionChecksBlock. */
export interface AssetProductionChecksBlockProps {
  state: AssetProductionState;
  /** Scrolls to the asset's tile and lights it up. */
  onOpenAsset: (assetId: string) => void;
}

/** One finding of the checks: its level chip, its code, its message and a button to its asset. */
function CheckRow({
  check,
  testId,
  onOpenAsset,
}: {
  check: AssetProductionCheck;
  testId: string;
  onOpenAsset: (assetId: string) => void;
}) {
  const error = check.level === "error";
  return (
    <div className={styles.checkRow} data-testid={testId}>
      <span
        className={`${researchStyles.chip} ${error ? storyboardStyles.tagBad : researchStyles.chipWait}`}
      >
        {error ? "Lỗi" : "Cảnh báo"}
      </span>
      <span className={styles.grow}>
        <span className={storyboardStyles.mono}>{check.code}</span> · {check.text}
      </span>
      {check.asset_id !== "" && (
        <Button
          variant="view"
          onClick={() => onOpenAsset(check.asset_id)}
          data-testid={`${testId}-open`}
        >
          Mở {check.asset_id}
        </Button>
      )}
    </div>
  );
}

/**
 * Block 3 of step 15: the deterministic checks the server runs on every read. An error blocks
 * the lock; a warning does not.
 */
export function AssetProductionChecksBlock({ state, onOpenAsset }: AssetProductionChecksBlockProps) {
  if (state.status === "empty") {
    return <p className={researchStyles.hint}>Máy kiểm chạy trên bản nháp.</p>;
  }
  if (state.checks.length === 0) {
    return (
      <p className={researchStyles.hint} data-testid="ap-checks-clear">
        Không có lỗi hay cảnh báo.
      </p>
    );
  }
  return (
    <div className={researchStyles.body} data-testid="ap-checks">
      {state.checks.map((c, i) => (
        <CheckRow
          key={`${c.code}-${c.asset_id}-${i}`}
          check={c}
          testId={`ap-check-${i}`}
          onOpenAsset={onOpenAsset}
        />
      ))}
    </div>
  );
}
