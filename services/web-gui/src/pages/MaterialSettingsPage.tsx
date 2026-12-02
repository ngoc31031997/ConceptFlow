import { useCallback, useEffect, useMemo, useState } from "react";
import { AppShell } from "../components/AppShell";
import { DrawerGuideDialog } from "../components/materials/DrawerGuideDialog";
import { GUIDE_TITLE } from "../components/materials/guideTitle";
import { MaterialConfirmDialog } from "../components/materials/MaterialConfirmDialog";
import { MaterialFormDialog } from "../components/materials/MaterialFormDialog";
import { MaterialPreviewDialog } from "../components/materials/MaterialPreviewDialog";
import { Button, Card, CopyBox } from "../components/ui";
import {
  ApiError,
  MATERIAL_GROUPS,
  MATERIAL_GROUP_TITLES,
  deleteMaterial,
  listDrawerGuides,
  listMaterials,
  listReferenceStyles,
  resetDrawerGuide,
  resetMaterial,
  type DrawerGuide,
  type Material,
  type MaterialUsage,
  type ReferenceStyle,
} from "../api/client";
import glass from "../styles/glass.module.css";
import confirmStyles from "../components/materials/materials.module.css";
import styles from "./MaterialSettingsPage.module.css";

const DEFAULT_REF_ID = "R12";

function message(e: unknown, fallback: string): string {
  return e instanceof Error && e.message ? e.message : fallback;
}

/** The compact traits line of a material: softness, thin and emissive only when set. */
function traits(material: Material): string {
  const parts: string[] = [];
  if (material.softness > 0) parts.push(`nhoè ${material.softness}`);
  if (material.thin) parts.push("mỏng");
  if (material.emissive) parts.push("phát sáng");
  return parts.join(" · ");
}

/**
 * Cài đặt · Vật liệu: the material profiles `<Shape material>` draws with and
 * the wording of the drawer's component guides, both stored in rendering-db.
 */
export function MaterialSettingsPage() {
  const [materials, setMaterials] = useState<Material[]>([]);
  const [guides, setGuides] = useState<DrawerGuide[]>([]);
  const [refStyles, setRefStyles] = useState<ReferenceStyle[]>([]);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [formFor, setFormFor] = useState<{ material: Material | null } | null>(null);
  const [deleting, setDeleting] = useState<Material | null>(null);
  const [resetting, setResetting] = useState<Material | null>(null);
  const [previewing, setPreviewing] = useState<Material | null>(null);
  const [editingGuide, setEditingGuide] = useState<DrawerGuide | null>(null);
  const [deleteUsedBy, setDeleteUsedBy] = useState<MaterialUsage[] | undefined>(undefined);
  const [resettingGuide, setResettingGuide] = useState<DrawerGuide | null>(null);

  const reload = useCallback(async () => {
    try {
      const [m, g] = await Promise.all([listMaterials(), listDrawerGuides()]);
      setMaterials(m);
      setGuides(g);
      setLoadError(null);
    } catch (e) {
      setLoadError(message(e, "Không tải được vật liệu."));
    }
  }, []);

  useEffect(() => {
    void reload();
    listReferenceStyles()
      .then(setRefStyles)
      .catch(() => setRefStyles([]));
  }, [reload]);

  const previewRefId = useMemo(() => {
    const withKit = refStyles.filter((s) => s.kit);
    return (withKit.find((s) => s.id === DEFAULT_REF_ID) ?? withKit[0] ?? refStyles[0])?.id ?? "";
  }, [refStyles]);

  const grouped = MATERIAL_GROUPS.map((group) => ({
    group,
    items: materials.filter((m) => m.group === group).sort((a, b) => a.position - b.position),
  })).filter((g) => g.items.length > 0);

  const afterChange = () => {
    setFormFor(null);
    setEditingGuide(null);
    void reload();
  };

  const confirmDelete = async () => {
    if (!deleting) return;
    await deleteMaterial(deleting.name);
    setDeleting(null);
    void reload();
  };
  const runDelete = async () => {
    setDeleteUsedBy(undefined);
    try {
      await confirmDelete();
    } catch (e) {
      if (e instanceof ApiError && e.usedBy) setDeleteUsedBy(e.usedBy);
      throw e;
    }
  };

  const confirmReset = async () => {
    if (!resetting) return;
    await resetMaterial(resetting.name);
    setResetting(null);
    void reload();
  };

  const confirmGuideReset = async () => {
    if (!resettingGuide) return;
    await resetDrawerGuide(resettingGuide.kind);
    setResettingGuide(null);
    void reload();
  };

  return (
    <div data-testid="material-settings-page">
      <AppShell
        title="Cài đặt · Vật liệu"
        subtitle="Vật liệu AI được chọn khi vẽ bằng <Shape material> và câu chữ hướng dẫn linh kiện của bộ vẽ. Lưu trong cơ sở dữ liệu, sửa là bộ vẽ dùng ngay."
        wide
      >
        {loadError && (
          <p role="alert" className={styles.error} data-testid="material-load-error">
            {loadError}
          </p>
        )}
        <div className={styles.stack}>
          <Card title="1 · Vật liệu" hint={`${materials.length} vật liệu`}>
            <div className={styles.toolbar}>
              <Button onClick={() => setFormFor({ material: null })} data-testid="material-add">
                + Thêm vật liệu
              </Button>
            </div>
            {grouped.map(({ group, items }) => (
              <section key={group} data-testid={`material-group-${group}`}>
                <h3 className={styles.groupTitle}>{MATERIAL_GROUP_TITLES[group]}</h3>
                {items.map((m) => (
                  <div key={m.name} className={styles.row} data-testid={`material-row-${m.name}`}>
                    <div>
                      <div className={styles.head}>
                        <span className={styles.name}>{m.label}</span>
                        <span className={styles.key}>{m.name}</span>
                        {m.is_system && <span className={`${glass.badge} ${glass.badgeNeutral}`}>gốc</span>}
                        {m.is_modified && <span className={`${glass.badge} ${glass.badgeProgress}`}>đã sửa</span>}
                      </div>
                      <p className={styles.desc}>{m.ai_description}</p>
                      {traits(m) && <p className={styles.traits}>{traits(m)}</p>}
                    </div>
                    <div className={styles.actions}>
                      <Button variant="view" onClick={() => setPreviewing(m)} disabled={!previewRefId} data-testid={`material-preview-${m.name}`}>
                        Xem mẫu
                      </Button>
                      <Button variant="ghost" onClick={() => setFormFor({ material: m })} data-testid={`material-edit-${m.name}`}>
                        Sửa
                      </Button>
                      {m.is_system && m.is_modified && (
                        <Button variant="ghost" onClick={() => setResetting(m)} data-testid={`material-reset-${m.name}`}>
                          Khôi phục mặc định
                        </Button>
                      )}
                      {!m.is_system && (
                        <Button
                          variant="dangerGhost"
                          onClick={() => {
                            setDeleteUsedBy(undefined);
                            setDeleting(m);
                          }}
                          data-testid={`material-delete-${m.name}`}
                        >
                          Xoá
                        </Button>
                      )}
                    </div>
                  </div>
                ))}
              </section>
            ))}
          </Card>

          <Card title="2 · Hướng dẫn bộ vẽ" hint="Câu chữ chèn vào chỗ {{helpers}} của prompt bộ vẽ">
            {guides.map((g) => (
              <div key={g.kind} className={styles.guide} data-testid={`guide-${g.kind}`}>
                <div className={styles.head}>
                  <span className={styles.name}>{GUIDE_TITLE[g.kind]}</span>
                  {!g.is_default && <span className={`${glass.badge} ${glass.badgeProgress}`}>khác bản gốc</span>}
                  <span className={styles.key}>
                    biến: {g.variables.length > 0 ? g.variables.map((v) => `{{${v}}}`).join(" ") : "không có"}
                  </span>
                </div>
                <div className={glass.mtXs}>
                  <CopyBox text={g.template_text} what={`hướng dẫn bộ vẽ ${GUIDE_TITLE[g.kind]}`}>
                    <pre className={styles.guideText}>{g.template_text}</pre>
                  </CopyBox>
                </div>
                <div className={`${styles.actions} ${glass.mtXs}`}>
                  <Button variant="ghost" onClick={() => setEditingGuide(g)} data-testid={`guide-edit-${g.kind}`}>
                    Sửa
                  </Button>
                  {!g.is_default && (
                    <Button variant="ghost" onClick={() => setResettingGuide(g)} data-testid={`guide-reset-${g.kind}`}>
                      Khôi phục mặc định
                    </Button>
                  )}
                </div>
              </div>
            ))}
          </Card>
        </div>
      </AppShell>

      <MaterialFormDialog
        open={formFor !== null}
        material={formFor?.material ?? null}
        onClose={() => setFormFor(null)}
        onSaved={afterChange}
      />
      <MaterialConfirmDialog
        open={deleting !== null}
        onClose={() => setDeleting(null)}
        onConfirm={runDelete}
        title={deleting ? `Xoá vật liệu ${deleting.label}?` : "Xoá vật liệu?"}
        confirmLabel="Xoá vật liệu"
        variant="danger"
        testId="material-delete-dialog"
        errorExtra={
          deleteUsedBy && deleteUsedBy.length > 0 ? (
            <ul className={confirmStyles.usedList} data-testid="material-used-by">
              {deleteUsedBy.map((u) => (
                <li key={u.id}>
                  {u.name} ({u.id})
                </li>
              ))}
            </ul>
          ) : undefined
        }
      >
        <p>
          Vật liệu “{deleting?.label}” ({deleting?.name}) bị xoá khỏi bộ vẽ. Không khôi phục được.
        </p>
        <p>Chỉ xoá được khi không hình hoặc tài sản nào còn dùng.</p>
      </MaterialConfirmDialog>
      <MaterialConfirmDialog
        open={resetting !== null}
        onClose={() => setResetting(null)}
        onConfirm={confirmReset}
        title={resetting ? `Khôi phục ${resetting.label} về mặc định?` : "Khôi phục vật liệu?"}
        confirmLabel="Khôi phục mặc định"
        variant="impact"
        testId="material-reset-dialog"
      >
        <p>Hồ sơ của “{resetting?.label}” trở về bản gốc; phần đã sửa bị mất.</p>
        <p>Các hình và tài sản dùng vật liệu này sẽ trông như bản gốc ở lần dựng kế tiếp.</p>
      </MaterialConfirmDialog>
      <MaterialPreviewDialog
        material={previewing}
        refStyles={refStyles}
        initialRefId={previewRefId}
        onClose={() => setPreviewing(null)}
      />
      <DrawerGuideDialog guide={editingGuide} onClose={() => setEditingGuide(null)} onSaved={afterChange} />
      <MaterialConfirmDialog
        open={resettingGuide !== null}
        onClose={() => setResettingGuide(null)}
        onConfirm={confirmGuideReset}
        title={resettingGuide ? `Khôi phục hướng dẫn ${GUIDE_TITLE[resettingGuide.kind]} về mặc định?` : "Khôi phục hướng dẫn?"}
        confirmLabel="Khôi phục mặc định"
        variant="impact"
        testId="drawer-guide-reset-dialog"
      >
        <p>Câu chữ bạn đã sửa bị thay bằng bản gốc; không khôi phục lại được.</p>
        <p>Các lần vẽ sau của AI dùng câu chữ gốc. Hình đã vẽ không đổi.</p>
      </MaterialConfirmDialog>
    </div>
  );
}
