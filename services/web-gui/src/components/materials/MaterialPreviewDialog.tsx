import { useEffect, useState } from "react";
import { ApiError, tryIllustrationSample, type Material, type ReferenceStyle } from "../../api/client";
import { Button, Dialog, Dropdown, FormField, TextInput } from "../ui";
import { SAMPLE_COMPONENT, defaultSampleColor, isHexColor, materialSampleCode } from "./materialSample";
import styles from "./materials.module.css";

const COLOR_DEBOUNCE_MS = 400;

interface MaterialPreviewDialogProps {
  /** The material to show; null closes the dialog. */
  material: Material | null;
  refStyles: ReferenceStyle[];
  initialRefId: string;
  onClose: () => void;
}

/**
 * Renders a fixed two-shape sample in the material through the try-render route and shows the PNG.
 * `xl` because it previews one item's media (rule 4): the picture is fitted inside a frame so it never overflows the body.
 */
export function MaterialPreviewDialog({ material, refStyles, initialRefId, onClose }: MaterialPreviewDialogProps) {
  const [refId, setRefId] = useState(initialRefId);
  const [png, setPng] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [color, setColor] = useState("#000000");
  const [colorText, setColorText] = useState("#000000");
  // The colour the sample is rendered with; trails `color` by the debounce.
  const [renderColor, setRenderColor] = useState<string | null>(null);

  useEffect(() => {
    if (material) setRefId(initialRefId);
  }, [material, initialRefId]);

  useEffect(() => {
    if (!material) {
      setRenderColor(null);
      return;
    }
    const start = defaultSampleColor(material);
    setColor(start);
    setColorText(start);
    setRenderColor(start);
  }, [material]);

  useEffect(() => {
    if (!isHexColor(color)) return;
    const timer = window.setTimeout(() => setRenderColor(color), COLOR_DEBOUNCE_MS);
    return () => window.clearTimeout(timer);
  }, [color]);

  const pickColor = (text: string) => {
    setColorText(text);
    if (isHexColor(text)) setColor(text);
  };

  useEffect(() => {
    if (!material || !refId || renderColor === null) return;
    let cancelled = false;
    setLoading(true);
    setPng(null);
    setError(null);
    tryIllustrationSample(SAMPLE_COMPONENT, materialSampleCode(material, renderColor), refId)
      .then((result) => {
        if (!cancelled) setPng(result.png);
      })
      .catch((e: unknown) => {
        if (cancelled) return;
        const lines = e instanceof ApiError ? (e.diagnostics ?? []).map((d) => d.message) : [];
        const base = e instanceof Error && e.message ? e.message : "Không dựng được hình mẫu.";
        setError([base, ...lines].join("\n"));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [material, refId, renderColor]);

  const options = refStyles.map((s) => ({ value: s.id, label: `${s.id} · ${s.style_name}`, hint: s.intent }));

  return (
    <Dialog
      open={material !== null}
      onClose={onClose}
      size="xl"
      title={material ? `Xem mẫu · ${material.label} (${material.name})` : "Xem mẫu"}
      testId="material-preview"
      footer={
        <Button variant="ghost" onClick={onClose}>
          Đóng
        </Button>
      }
    >
      <div className={styles.previewWrap}>
        <FormField label="Phong cách tham chiếu">
          <Dropdown value={refId} options={options} onChange={setRefId} data-testid="material-preview-ref" />
        </FormField>
        <div className={styles.colorRow}>
          <FormField label="Màu của mẫu">
            <span className={styles.colorControls}>
              <input
                type="color"
                value={color}
                onChange={(e) => pickColor(e.target.value)}
                aria-label="Chọn màu"
                data-testid="material-preview-color"
              />
              <TextInput
                value={colorText}
                onChange={(e) => pickColor(e.target.value)}
                maxLength={7}
                aria-invalid={!isHexColor(colorText)}
                data-testid="material-preview-color-text"
              />
              <Button
                variant="ghost"
                onClick={() => material && pickColor(defaultSampleColor(material))}
                data-testid="material-preview-color-reset"
              >
                Màu mặc định
              </Button>
            </span>
          </FormField>
          {!isHexColor(colorText) && (
            <span role="alert" className={styles.fieldError} data-testid="material-preview-color-error">
              Màu phải có dạng #RRGGBB, ví dụ #FF8C2E.
            </span>
          )}
          <p className={styles.hint}>Vật liệu quyết định độ bóng, vân và độ nhoè; màu đến từ prop color.</p>
        </div>
        <div className={styles.previewBox} data-testid="material-preview-frame">
          {loading && <p>Đang dựng…</p>}
          {png && (
            <img
              className={styles.previewImage}
              src={`data:image/png;base64,${png}`}
              alt={`Mẫu vật liệu ${material?.label ?? ""}`}
              data-testid="material-preview-image"
            />
          )}
          {error && (
            <p role="alert" className={styles.error} data-testid="material-preview-error">
              {error}
            </p>
          )}
        </div>
      </div>
    </Dialog>
  );
}
