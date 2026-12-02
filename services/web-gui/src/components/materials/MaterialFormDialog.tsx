import { useEffect, useState } from "react";
import {
  MATERIAL_GROUPS,
  MATERIAL_GROUP_TITLES,
  SPECULAR_CHANNELS,
  TEXTURE_CHANNELS,
  createMaterial,
  updateMaterial,
  type Material,
} from "../../api/client";
import { Button, Dialog, FormField, Select, TextArea, TextInput } from "../ui";
import {
  AI_DESCRIPTION_MAX,
  LABEL_MAX,
  draftToMaterialInput,
  emptyMaterialDraft,
  materialDraftErrors,
  materialToDraft,
  type MaterialDraft,
  type MaterialDraftErrors,
} from "./materialForm";
import styles from "./materials.module.css";

interface MaterialFormDialogProps {
  open: boolean;
  /** The material being edited; null adds a new one. */
  material: Material | null;
  onClose: () => void;
  onSaved: () => void;
}

/**
 * Add or edit a material (rule 4, a form of many fields so `lg`). The draft is
 * set only when the dialog opens, so a reload of the page behind does not wipe
 * typed text. Editing shows its impact and the save button turns orange
 * (rule 6): drawings already using the material look different at their next render.
 */
export function MaterialFormDialog({ open, material, onClose, onSaved }: MaterialFormDialogProps) {
  const [draft, setDraft] = useState<MaterialDraft>(emptyMaterialDraft);
  const [showErrors, setShowErrors] = useState(false);
  const [serverError, setServerError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const editing = material !== null;

  useEffect(() => {
    if (!open) return;
    setDraft(material ? materialToDraft(material) : emptyMaterialDraft());
    setShowErrors(false);
    setServerError(null);
    // The draft starts from the material as it was when the dialog opened.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, material?.name]);

  const errors: MaterialDraftErrors = materialDraftErrors(draft, !editing);
  const set = <K extends keyof MaterialDraft>(key: K, value: MaterialDraft[K]) =>
    setDraft((d) => ({ ...d, [key]: value }));
  const shown = (key: keyof MaterialDraft) => (showErrors ? errors[key] : undefined);

  const save = async () => {
    setShowErrors(true);
    if (Object.keys(errors).length > 0) return;
    setBusy(true);
    setServerError(null);
    try {
      const input = draftToMaterialInput(draft);
      if (editing) await updateMaterial(draft.name, input);
      else await createMaterial(input);
      onSaved();
    } catch (e) {
      setServerError(e instanceof Error && e.message ? e.message : "Không lưu được vật liệu.");
    } finally {
      setBusy(false);
    }
  };

  const fieldError = (key: keyof MaterialDraft) =>
    shown(key) ? (
      <span role="alert" className={styles.fieldError}>
        {shown(key)}
      </span>
    ) : null;

  return (
    <Dialog
      open={open}
      onClose={onClose}
      size="lg"
      hasInput
      title={editing ? `Sửa vật liệu ${material.label} (${material.name})` : "Thêm vật liệu"}
      testId="material-form"
      footer={
        <>
          <Button variant="ghost" onClick={onClose} disabled={busy}>
            Huỷ
          </Button>
          <Button
            variant={editing ? "impact" : "primary"}
            onClick={() => void save()}
            disabled={busy}
            data-testid="material-form-save"
          >
            {editing ? "Lưu và áp dụng" : "Thêm vật liệu"}
          </Button>
        </>
      }
    >
      <div className={styles.formGrid}>
        <FormField label="Tên (khoá, a-z)">
          <TextInput
            value={draft.name}
            onChange={(e) => set("name", e.target.value)}
            disabled={editing}
            maxLength={24}
            data-testid="material-name"
          />
          {fieldError("name")}
        </FormField>
        <FormField label="Tên hiển thị">
          <TextInput
            value={draft.label}
            onChange={(e) => set("label", e.target.value)}
            maxLength={LABEL_MAX}
            data-testid="material-label"
          />
          {fieldError("label")}
        </FormField>
        <FormField label="Nhóm">
          <Select value={draft.group} onChange={(e) => set("group", e.target.value as MaterialDraft["group"])} data-testid="material-group">
            {MATERIAL_GROUPS.map((g) => (
              <option key={g} value={g}>
                {MATERIAL_GROUP_TITLES[g]}
              </option>
            ))}
          </Select>
        </FormField>
        <FormField label="Độ nhoè mép (0 đến 1)">
          <TextInput value={draft.softness} onChange={(e) => set("softness", e.target.value)} inputMode="decimal" data-testid="material-softness" />
          {fieldError("softness")}
        </FormField>
        <FormField label="Kênh bóng">
          <Select
            value={draft.specular_channel}
            onChange={(e) => set("specular_channel", e.target.value as MaterialDraft["specular_channel"])}
            data-testid="material-specular-channel"
          >
            {SPECULAR_CHANNELS.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </Select>
        </FormField>
        <FormField label="Độ bóng (0 đến 2)">
          <TextInput value={draft.specular_scale} onChange={(e) => set("specular_scale", e.target.value)} inputMode="decimal" data-testid="material-specular-scale" />
          {fieldError("specular_scale")}
        </FormField>
        <FormField label="Kênh vân">
          <Select
            value={draft.texture_channel}
            onChange={(e) => set("texture_channel", e.target.value as MaterialDraft["texture_channel"])}
            data-testid="material-texture-channel"
          >
            {TEXTURE_CHANNELS.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </Select>
        </FormField>
        <FormField label="Độ vân (0 đến 2)">
          <TextInput value={draft.texture_scale} onChange={(e) => set("texture_scale", e.target.value)} inputMode="decimal" data-testid="material-texture-scale" />
          {fieldError("texture_scale")}
        </FormField>
        <FormField label="Tần số vân (0.005 đến 2)">
          <TextInput value={draft.grain_frequency} onChange={(e) => set("grain_frequency", e.target.value)} inputMode="decimal" data-testid="material-grain" />
          {fieldError("grain_frequency")}
        </FormField>
        <div className={styles.checks}>
          <label className={styles.check}>
            <input type="checkbox" checked={draft.thin} onChange={(e) => set("thin", e.target.checked)} data-testid="material-thin" />
            Mỏng
          </label>
          <label className={styles.check}>
            <input type="checkbox" checked={draft.emissive} onChange={(e) => set("emissive", e.target.checked)} data-testid="material-emissive" />
            Phát sáng
          </label>
        </div>
      </div>
      <FormField label={`Mô tả cho AI (tối đa ${AI_DESCRIPTION_MAX} ký tự; kể vật thật dùng vật liệu này)`}>
        <TextArea
          value={draft.ai_description}
          onChange={(e) => set("ai_description", e.target.value)}
          rows={3}
          data-testid="material-ai-description"
        />
        {fieldError("ai_description")}
      </FormField>
      {editing && (
        <p className={styles.impact} data-testid="material-form-impact">
          Tác động: các hình và tài sản đang dùng vật liệu này sẽ trông khác ở lần dựng kế tiếp. Ảnh đã dựng giữ nguyên cho đến khi dựng lại.
        </p>
      )}
      {serverError && (
        <p role="alert" className={styles.error} data-testid="material-form-error">
          {serverError}
        </p>
      )}
    </Dialog>
  );
}
