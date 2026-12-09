import { useState } from "react";
import { soundFileUrl, type AudioAsset, type AudioLicenseFields } from "../../api/client";
import type { SoundMixControls } from "../../hooks/useSoundMix";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Dropdown, TextInput } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { ASSET_STATUS, TRACK_TYPES } from "./soundModel";
import styles from "./soundMix.module.css";

const EMPTY_LICENCE: AudioLicenseFields = {
  title: "",
  license_ref: "",
  license_source: "",
  license_url: "",
  expires_on: "",
  conditions: "",
  requires_attribution: false,
  attribution_text: "",
};

const KIND_OPTIONS = [
  { value: "music", label: "nhạc (music)" },
  { value: "sfx", label: "hiệu ứng (sfx)" },
];

const licenceOf = (a: AudioAsset): AudioLicenseFields => ({
  title: a.title,
  license_ref: a.license_ref,
  license_source: a.license_source,
  license_url: a.license_url,
  expires_on: a.expires_on ?? "",
  conditions: a.conditions,
  requires_attribution: a.requires_attribution,
  attribution_text: a.attribution_text,
});

/** The licence form of an upload and of an edit. */
function LicenceFields({
  value,
  onChange,
}: {
  value: AudioLicenseFields;
  onChange: (next: AudioLicenseFields) => void;
}) {
  const text = (key: Exclude<keyof AudioLicenseFields, "requires_attribution">, label: string, type = "text") => (
    <label className={styles.field}>
      {label}
      <TextInput
        type={type}
        value={value[key]}
        onChange={(e) => onChange({ ...value, [key]: e.target.value })}
        data-testid={`sm-licence-${key}`}
      />
    </label>
  );
  return (
    <>
      <div className={styles.fields}>
        {text("title", "Tên")}
        {text("license_ref", "Mã giấy phép (license_ref) *")}
        {text("license_source", "Nguồn *")}
        {text("license_url", "Link giấy phép")}
        {text("expires_on", "Hết hạn (để trống: không hạn)", "date")}
        {text("conditions", "Điều kiện")}
        {text("attribution_text", "Câu ghi công")}
      </div>
      <label className={motionStyles.row}>
        <input
          type="checkbox"
          checked={value.requires_attribution}
          onChange={(e) => onChange({ ...value, requires_attribution: e.target.checked })}
        />
        Phải ghi công
      </label>
    </>
  );
}

/** Block 2 of step 19: the licensed audio library, shared by every video. */
export function SoundLibraryBlock({ sound, readOnly }: { sound: SoundMixControls; readOnly: boolean }) {
  const [uploading, setUploading] = useState(false);
  const [file, setFile] = useState<File | null>(null);
  const [kind, setKind] = useState<AudioAsset["kind"]>("music");
  const [licence, setLicence] = useState(EMPTY_LICENCE);
  // The row a dialog is about is kept as it was when the dialog opened, so a reload behind it
  // does not replace what the Creator typed.
  const [editing, setEditing] = useState<AudioAsset | null>(null);
  const [removing, setRemoving] = useState<AudioAsset | null>(null);
  const [playing, setPlaying] = useState<string | null>(null);
  const [fileLeft, setFileLeft] = useState<string | null>(null);
  const library = sound.library;
  const licenceMissing = !licence.license_ref.trim() || !licence.license_source.trim();
  const lockedUses = removing?.used_by.filter((u) => u.status === "locked") ?? [];
  const draftUses = removing?.used_by.filter((u) => u.status === "draft") ?? [];
  const uses = (list: AudioAsset["used_by"]) => list.map((u) => `${u.project_id} v${u.version}`).join(", ");

  return (
    <>
      {sound.libraryError && (
        <div className={researchStyles.actions}>
          <p className={researchStyles.error} role="alert" data-testid="sm-library-error">
            Không tải được kho audio: {sound.libraryError}
          </p>
          <Button variant="ghost" onClick={() => void sound.reloadLibrary()}>
            Tải lại kho
          </Button>
        </div>
      )}
      {!library && !sound.libraryError && <p className={researchStyles.hint}>Đang tải kho audio…</p>}
      {library && library.length === 0 && (
        <p className={researchStyles.hint} data-testid="sm-library-empty">
          Kho chưa có file nào.
        </p>
      )}
      {library && library.length > 0 && (
        <div className={styles.scroll}>
          <table className={motionStyles.table}>
            <thead>
              <tr>
                <th>File</th>
                <th>Loại</th>
                <th>license_ref</th>
                <th>Nguồn</th>
                <th>Hết hạn</th>
                <th>Điều kiện</th>
                <th>Tình trạng</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {library.map((a) => (
                <tr key={a.asset_id} id={`sm-asset-${a.asset_id}`} data-testid={`sm-asset-${a.asset_id}`}>
                  <td>
                    <strong>{a.title}</strong>
                    <div className={storyboardStyles.mono}>
                      {a.asset_id} · {a.original_name}
                    </div>
                    {playing === a.asset_id && a.file_url && (
                      // Library files are music and effects with no spoken content to caption.
                      // eslint-disable-next-line jsx-a11y/media-has-caption
                      <audio className={styles.audio} controls autoPlay src={soundFileUrl(a.file_url)} />
                    )}
                  </td>
                  <td>{TRACK_TYPES[a.kind]}</td>
                  <td>{a.license_ref || <span className={chip("bad")}>chưa có</span>}</td>
                  <td>{a.license_source || "—"}</td>
                  <td>{a.expires_on ?? "không hạn"}</td>
                  <td>{a.conditions || "—"}</td>
                  <td>
                    <span className={chip(ASSET_STATUS[a.status].tone)}>{ASSET_STATUS[a.status].text}</span>
                  </td>
                  <td>
                    <div className={motionStyles.row}>
                      <Button
                        variant="ghost"
                        disabled={!a.file_url}
                        onClick={() => setPlaying(playing === a.asset_id ? null : a.asset_id)}
                      >
                        {playing === a.asset_id ? "Đóng" : "▶ Nghe"}
                      </Button>
                      <Button
                        variant="primary"
                        disabled={readOnly}
                        onClick={() => {
                          setLicence(licenceOf(a));
                          setEditing(a);
                        }}
                        data-testid={`sm-asset-edit-${a.asset_id}`}
                      >
                        Sửa giấy phép
                      </Button>
                      <Button
                        variant="dangerGhost"
                        disabled={readOnly}
                        onClick={() => setRemoving(a)}
                        data-testid={`sm-asset-delete-${a.asset_id}`}
                      >
                        Xoá khỏi kho
                      </Button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {fileLeft && (
        <div className={`${storyboardStyles.notice} ${storyboardStyles.noticeWarn}`} role="alert">
          Đã xoá {fileLeft} khỏi kho nhưng file trên đĩa chưa xoá được.
        </div>
      )}
      <div className={motionStyles.bar}>
        <span className={researchStyles.hint}>Định dạng nhận: wav, mp3, flac.</span>
        <span className={motionStyles.grow} />
        <Button
          variant="primary"
          disabled={readOnly}
          onClick={() => {
            setFile(null);
            setKind("music");
            setLicence(EMPTY_LICENCE);
            setUploading(true);
          }}
          data-testid="sm-upload"
        >
          Tải file lên…
        </Button>
      </div>
      <FormDialog
        open={uploading}
        onClose={() => setUploading(false)}
        title="Tải file audio lên kho"
        confirmLabel="Tải lên"
        confirmDisabled={!file || licenceMissing}
        onConfirm={async () => {
          if (file) await sound.upload(file, kind, licence);
        }}
        size="lg"
        testId="sm-upload-dialog"
      >
        <label className={styles.field}>
          File (wav, mp3, flac) *
          <input
            type="file"
            accept=".wav,.mp3,.flac"
            onChange={(e) => setFile(e.target.files?.[0] ?? null)}
            data-testid="sm-upload-file"
          />
        </label>
        <Dropdown
          value={kind}
          options={KIND_OPTIONS}
          onChange={(v) => setKind(v as AudioAsset["kind"])}
          aria-label="Loại"
        />
        <LicenceFields value={licence} onChange={setLicence} />
        <p className={researchStyles.hint}>Bắt buộc có mã giấy phép và nguồn. Tên để trống thì lấy tên file.</p>
      </FormDialog>
      <FormDialog
        open={editing !== null}
        onClose={() => setEditing(null)}
        title={`Sửa giấy phép · ${editing?.asset_id ?? ""}`}
        confirmLabel="Lưu giấy phép"
        confirmVariant={editing && editing.used_by.length > 0 ? "impact" : "primary"}
        confirmDisabled={licenceMissing || !licence.title.trim()}
        onConfirm={async () => {
          if (editing) await sound.saveLicense(editing, licence);
        }}
        size="lg"
        testId="sm-licence-dialog"
      >
        <LicenceFields value={licence} onChange={setLicence} />
        <ul className={storyboardStyles.noticeList}>
          <li>Mọi track dùng file này được kiểm lại giấy phép ngay; không phải mix lại.</li>
          {editing && editing.used_by.length > 0 && <li>Đang dùng ở: {uses(editing.used_by)}.</li>}
        </ul>
      </FormDialog>
      <FormDialog
        open={removing !== null}
        onClose={() => setRemoving(null)}
        title={`Xoá ${removing?.title ?? ""} khỏi kho?`}
        confirmLabel="Xoá file"
        confirmVariant="danger"
        confirmDisabled={lockedUses.length > 0}
        onConfirm={async () => {
          if (!removing) return;
          const left = await sound.removeAsset(removing);
          setFileLeft(left ? removing.asset_id : null);
        }}
        hasInput={false}
        size="sm"
        testId="sm-delete-asset-dialog"
      >
        {lockedUses.length > 0 ? (
          <p>Không xoá được: bản đã chốt đang dùng file này ({uses(lockedUses)}).</p>
        ) : (
          <>
            <p>File và giấy phép của nó bị xoá, không khôi phục được.</p>
            <ul className={storyboardStyles.noticeList}>
              {draftUses.length > 0 ? (
                <li>Track dùng file này bị bỏ khỏi bản nháp {uses(draftUses)}; các bản đó phải mix lại.</li>
              ) : (
                <li>Chưa bản nháp nào dùng file này.</li>
              )}
              <li>Các file khác giữ nguyên.</li>
            </ul>
          </>
        )}
      </FormDialog>
    </>
  );
}
