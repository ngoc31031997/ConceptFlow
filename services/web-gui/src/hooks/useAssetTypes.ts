import { useEffect, useState } from "react";
import { listAssetTypes, type AssetTypeCatalog } from "../api/client";

/** What the asset type catalog is: still loading, loaded, or why it could not be read. */
export interface AssetTypesState {
  catalog: AssetTypeCatalog | null;
  /** Why the catalog could not be read; "" while it loads or once it is loaded. */
  error: string;
}

/**
 * Reads the asset type catalog once when `enabled` turns true. A failure stays in `error`, so the screen can
 * say the type of an asset cannot be picked or checked instead of showing an empty list as if it were the catalog.
 */
export function useAssetTypes(enabled = true): AssetTypesState {
  const [state, setState] = useState<AssetTypesState>({ catalog: null, error: "" });
  useEffect(() => {
    if (!enabled) return;
    let alive = true;
    listAssetTypes()
      .then((catalog) => alive && setState({ catalog, error: "" }))
      .catch((err: unknown) => {
        if (!alive) return;
        setState({ catalog: null, error: err instanceof Error ? err.message : "Không tải được danh mục loại tài sản." });
      });
    return () => {
      alive = false;
    };
  }, [enabled]);
  return state;
}
