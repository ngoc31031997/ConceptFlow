import { useState } from "react";
import {
  getEditManifest,
  soundFileUrl,
  type SoundMixState,
  type SoundTrack,
  type SoundTrackFields,
} from "../../api/client";
import type { SoundMixControls } from "../../hooks/useSoundMix";
import { visualErrorText } from "../../hooks/useVisualConcept";
import { seconds } from "../animationproduction/animationModel";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import { chip } from "../shotreview/shotReviewModel";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Dropdown, TextInput } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { ASSET_STATUS, TRACK_TYPES, assetOf, mixRunning } from "./soundModel";
import styles from "./soundMix.module.css";

/** The numbers of a track as typed; "" leaves a new track's value to the server. */
interface TrackForm {
  start_seconds: string;
  source_in_seconds: string;
  duration_seconds: string;
  gain_db: string;
  fade_in_seconds: string;
  fade_out_seconds: string;
  loop: boolean;
  ducking: boolean;
  anchor_shot: string;
  anchor_offset: string;
}

type NumberKey =
  "start_seconds" | "source_in_seconds" | "duration_seconds" | "gain_db" | "fade_in_seconds" | "fade_out_seconds";

const NUMBER_LABELS: Record<NumberKey, string> = {
  start_seconds: "Bắt đầu (s)",
  source_in_seconds: "Lấy từ giây thứ (trong file)",
  duration_seconds: "Độ dài (s)",
  gain_db: "Gain (dB)",
  fade_in_seconds: "Fade vào (s)",
  fade_out_seconds: "Fade ra (s)",
};

const NUMBER_KEYS = Object.keys(NUMBER_LABELS) as NumberKey[];

const NEW_FORM: TrackForm = {
  start_seconds: "",
  source_in_seconds: "",
  duration_seconds: "",
  gain_db: "",
  fade_in_seconds: "",
  fade_out_seconds: "",
  loop: false,
  ducking: false,
  anchor_shot: "",
  anchor_offset: "0",
};

const formOf = (t: SoundTrack): TrackForm => ({
  start_seconds: String(t.start_seconds),
  source_in_seconds: String(t.source_in_seconds),
  duration_seconds: String(t.duration_seconds),
  gain_db: String(t.gain_db),
  fade_in_seconds: String(t.fade_in_seconds),
  fade_out_seconds: String(t.fade_out_seconds),
  loop: t.loop,
  ducking: t.ducking,
  anchor_shot: t.anchor?.shot_id ?? "",
  anchor_offset: String(t.anchor?.offset_seconds ?? 0),
});

const badNumber = (text: string) => text.trim() !== "" && !Number.isFinite(Number(text));

/** Only what differs from `base`, so a value the server computes is not frozen by resending it. */
function changedFields(form: TrackForm, base: TrackForm, isMusic: boolean): SoundTrackFields {
  const out: SoundTrackFields = {};
  for (const key of NUMBER_KEYS) {
    // An anchored track's start is computed from its shot.
    if (key === "start_seconds" && form.anchor_shot) continue;
    if (form[key].trim() !== "" && form[key] !== base[key]) out[key] = Number(form[key]);
  }
  if (isMusic && form.loop !== base.loop) out.loop = form.loop;
  if (isMusic && form.ducking !== base.ducking) out.ducking = form.ducking;
  if (form.anchor_shot !== base.anchor_shot || (form.anchor_shot && form.anchor_offset !== base.anchor_offset)) {
    out.anchor = form.anchor_shot
      ? { shot_id: form.anchor_shot, offset_seconds: Number(form.anchor_offset || 0) }
      : null;
  }
  return out;
}

/** The fields of a track; the narration track has only its gain. */
function TrackFields({
  form,
  onChange,
  type,
  shots,
}: {
  form: TrackForm;
  onChange: (next: TrackForm) => void;
  type: SoundTrack["type"];
  /** The shots a track can be anchored to. */
  shots: string[];
}) {
  const keys: NumberKey[] = type === "voiceover" ? ["gain_db"] : NUMBER_KEYS;
  const anchorOptions = [
    { value: "", label: "Không neo (theo giây)" },
    ...[...new Set([...shots, form.anchor_shot].filter(Boolean))].map((s) => ({ value: s, label: `Neo vào ${s}` })),
  ];
  return (
    <>
      <div className={styles.fields}>
        {keys.map((key) => (
          <div key={key} className={styles.field}>
            {NUMBER_LABELS[key]}
            <TextInput
              aria-label={NUMBER_LABELS[key]}
              inputMode="decimal"
              value={form[key]}
              disabled={key === "start_seconds" && form.anchor_shot !== ""}
              onChange={(e) => onChange({ ...form, [key]: e.target.value })}
              data-testid={`sm-track-${key}`}
            />
          </div>
        ))}
        {type !== "voiceover" && form.anchor_shot !== "" && (
          <div className={styles.field}>
            Lệch so với đầu shot (s)
            <TextInput
              aria-label="Lệch so với đầu shot (s)"
              inputMode="decimal"
              value={form.anchor_offset}
              onChange={(e) => onChange({ ...form, anchor_offset: e.target.value })}
            />
          </div>
        )}
      </div>
      {type !== "voiceover" && (
        <Dropdown
          value={form.anchor_shot}
          options={anchorOptions}
          onChange={(v) => onChange({ ...form, anchor_shot: v })}
          aria-label="Neo vào shot"
        />
      )}
      {type === "music" && (
        <div className={motionStyles.row}>
          <label className={motionStyles.row}>
            <input
              type="checkbox"
              checked={form.ducking}
              onChange={(e) => onChange({ ...form, ducking: e.target.checked })}
            />
            Ducking (hạ nhạc khi có lời đọc)
          </label>
          <label className={motionStyles.row}>
            <input
              type="checkbox"
              checked={form.loop}
              onChange={(e) => onChange({ ...form, loop: e.target.checked })}
            />
            Lặp file
          </label>
        </div>
      )}
    </>
  );
}

const formInvalid = (form: TrackForm) => [...NUMBER_KEYS.map((k) => form[k]), form.anchor_offset].some(badNumber);

/** Block 3 of step 19: the narration track and the music and effects picked from the library. */
export function SoundTracksBlock({
  sound,
  state,
  projectId,
  readOnly,
}: {
  sound: SoundMixControls;
  state: SoundMixState;
  projectId: string;
  readOnly: boolean;
}) {
  const [editing, setEditing] = useState<SoundTrack | null>(null);
  const [removing, setRemoving] = useState<SoundTrack | null>(null);
  const [adding, setAdding] = useState(false);
  const [assetId, setAssetId] = useState("");
  const [form, setForm] = useState(NEW_FORM);
  const [base, setBase] = useState(NEW_FORM);
  const [shots, setShots] = useState<string[]>([]);
  const [shotsError, setShotsError] = useState<string | null>(null);
  const [playing, setPlaying] = useState<string | null>(null);
  const total = state.picture_lock?.duration_seconds ?? 0;
  const frozen = readOnly || state.status !== "draft" || mixRunning(state);
  const picked = sound.library?.find((a) => a.asset_id === assetId);
  const percent = (value: number) => (total > 0 ? Math.min(100, Math.max(0, (value / total) * 100)) : 0);
  // Against the empty form, only what was typed or ticked is sent and the server fills the rest.
  const addFields = changedFields(form, NEW_FORM, picked?.kind === "music");

  /** The shots of the edit manifest, read when a dialog that can anchor opens. */
  const loadShots = () => {
    setShotsError(null);
    getEditManifest(projectId).then(
      (m) => setShots(m.clips.map((c) => c.shot_id)),
      (err) => setShotsError(visualErrorText(err)),
    );
  };

  const impact = (
    <ul className={storyboardStyles.noticeList}>
      <li>
        {state.document?.mix ? "Bản mix hiện tại thành cũ; phải mix lại." : "Chưa mix nên không có gì phải làm lại."}
      </li>
      {state.locked_version > 0 && <li>Bước 20 giữ sound-mix v{state.locked_version} cho tới khi bạn chốt lại.</li>}
    </ul>
  );
  const shotsFailed = shotsError && (
    <p className={researchStyles.error} role="alert">
      Không đọc được danh sách shot để neo: {shotsError}
    </p>
  );

  return (
    <>
      <div className={styles.scroll}>
        <table className={motionStyles.table}>
          <thead>
            <tr>
              <th>Track</th>
              <th>Loại</th>
              <th>Gain</th>
              <th>Ducking</th>
              <th>Giấy phép</th>
              <th>Thời điểm (0–{seconds(total)})</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {state.tracks.map((t) => {
              const asset = assetOf(sound.library, t);
              return (
                <tr key={t.track_id} id={`sm-track-${t.track_id}`} data-testid={`sm-track-row-${t.track_id}`}>
                  <td>
                    <strong className={storyboardStyles.mono}>{t.track_id}</strong>
                    <div className={storyboardStyles.mono}>
                      {asset ? `${asset.title} · ${asset.asset_id}` : t.source.file_path}
                    </div>
                    {playing === t.track_id && t.file_url && (
                      // The narration is the project's own script; music and effects have no speech.
                      // eslint-disable-next-line jsx-a11y/media-has-caption
                      <audio className={styles.audio} controls autoPlay src={soundFileUrl(t.file_url)} />
                    )}
                  </td>
                  <td>{TRACK_TYPES[t.type]}</td>
                  <td className={storyboardStyles.mono}>{t.gain_db.toLocaleString("vi-VN")} dB</td>
                  <td>{t.type === "music" ? (t.ducking ? "bật" : "tắt") : "—"}</td>
                  <td>
                    {t.type === "voiceover" ? (
                      <span className={researchStyles.hint}>không cần (nội bộ)</span>
                    ) : (
                      <>
                        <span className={storyboardStyles.mono}>{t.license_ref || "chưa có"}</span>{" "}
                        {t.asset_status && (
                          <span className={chip(ASSET_STATUS[t.asset_status].tone)}>
                            {ASSET_STATUS[t.asset_status].text}
                          </span>
                        )}
                      </>
                    )}
                  </td>
                  <td>
                    <div className={styles.lane}>
                      <div
                        className={styles.block}
                        style={{
                          left: `${percent(t.start_seconds)}%`,
                          width: `${percent(t.end_seconds) - percent(t.start_seconds)}%`,
                        }}
                      />
                      <span className={styles.blockText}>
                        {seconds(t.start_seconds)} – {seconds(t.end_seconds)}
                        {t.anchor ? ` · neo ${t.anchor.shot_id}` : ""}
                      </span>
                    </div>
                  </td>
                  <td>
                    <div className={motionStyles.row}>
                      <Button
                        variant="ghost"
                        disabled={!t.file_url || t.asset_status === "deleted"}
                        onClick={() => setPlaying(playing === t.track_id ? null : t.track_id)}
                      >
                        {playing === t.track_id ? "Đóng" : "▶ Nghe"}
                      </Button>
                      <Button
                        variant="primary"
                        disabled={frozen}
                        onClick={() => {
                          setForm(formOf(t));
                          setBase(formOf(t));
                          setEditing(t);
                          if (t.type !== "voiceover") loadShots();
                        }}
                        data-testid={`sm-track-edit-${t.track_id}`}
                      >
                        Sửa
                      </Button>
                      {t.type !== "voiceover" && (
                        <Button
                          variant="dangerGhost"
                          disabled={frozen}
                          onClick={() => setRemoving(t)}
                          data-testid={`sm-track-delete-${t.track_id}`}
                        >
                          Xoá track
                        </Button>
                      )}
                    </div>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <div className={motionStyles.bar}>
        <Button
          variant="primary"
          disabled={frozen}
          onClick={() => {
            setAssetId("");
            setForm(NEW_FORM);
            setAdding(true);
            loadShots();
          }}
          data-testid="sm-track-add"
        >
          + Thêm từ kho audio
        </Button>
        <span className={motionStyles.grow} />
        <span className={researchStyles.hint}>Lời đọc lấy từ bước 18; ở đây chỉ chỉnh được gain của nó.</span>
      </div>
      <FormDialog
        open={adding}
        onClose={() => setAdding(false)}
        title="Thêm từ kho audio"
        confirmLabel="Thêm track"
        confirmDisabled={!picked || formInvalid(form)}
        onConfirm={() => sound.addTrack(assetId, addFields)}
        size="lg"
        testId="sm-add-dialog"
      >
        {sound.library?.length === 0 && (
          <p className={researchStyles.hint}>Kho chưa có file nào; tải file lên ở khối 2.</p>
        )}
        <div className={researchStyles.body} role="radiogroup" aria-label="File trong kho">
          {(sound.library ?? []).map((a) => (
            <label key={a.asset_id} className={motionStyles.row}>
              <input
                type="radio"
                name="sm-asset"
                disabled={a.status !== "usable"}
                checked={assetId === a.asset_id}
                onChange={() => {
                  setAssetId(a.asset_id);
                  // The server turns ducking off unless asked; music is usually ducked under speech.
                  setForm({ ...form, ducking: a.kind === "music", loop: false });
                }}
                data-testid={`sm-add-${a.asset_id}`}
              />
              <strong>{a.title}</strong>
              <span className={storyboardStyles.mono}>
                {a.asset_id} · {TRACK_TYPES[a.kind]} · {seconds(a.duration_seconds)} · {a.license_ref || "chưa có mã"}
              </span>
              <span className={chip(ASSET_STATUS[a.status].tone)}>{ASSET_STATUS[a.status].text}</span>
            </label>
          ))}
        </div>
        {picked && <TrackFields form={form} onChange={setForm} type={picked.kind} shots={shots} />}
        {shotsFailed}
        <p className={researchStyles.hint}>
          Ô để trống dùng mặc định của máy. File hết hạn hoặc thiếu giấy phép không chọn được.
        </p>
      </FormDialog>
      <FormDialog
        open={editing !== null}
        onClose={() => setEditing(null)}
        title={`Sửa track ${editing?.track_id ?? ""}`}
        confirmLabel="Lưu track"
        confirmVariant={state.document?.mix ? "impact" : "primary"}
        confirmDisabled={formInvalid(form)}
        onConfirm={async () => {
          if (editing) await sound.saveTrack(editing.track_id, changedFields(form, base, editing.type === "music"));
        }}
        size="lg"
        testId="sm-track-dialog"
      >
        {editing && <TrackFields form={form} onChange={setForm} type={editing.type} shots={shots} />}
        {shotsFailed}
        {impact}
      </FormDialog>
      <FormDialog
        open={removing !== null}
        onClose={() => setRemoving(null)}
        title={`Xoá track ${removing?.track_id ?? ""}?`}
        confirmLabel="Xoá track"
        confirmVariant="danger"
        onConfirm={async () => {
          if (removing) await sound.removeTrack(removing.track_id);
        }}
        hasInput={false}
        size="sm"
        testId="sm-track-delete-dialog"
      >
        <p>Track bị bỏ khỏi bản nháp; file vẫn ở trong kho.</p>
        {impact}
      </FormDialog>
    </>
  );
}
