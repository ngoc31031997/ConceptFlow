import { useEffect, useState } from "react";
import type { SoundMixSettings, SoundMixState } from "../../api/client";
import type { SoundMixControls } from "../../hooks/useSoundMix";
import { useSoundMixProgress } from "../../hooks/useSoundMixProgress";
import editStyles from "../editmanifest/editManifest.module.css";
import motionStyles from "../motion/motion.module.css";
import researchStyles from "../research/research.module.css";
import storyboardStyles from "../storyboard/storyboard.module.css";
import { Button, Dropdown, TextArea, TextInput } from "../ui";
import { FormDialog } from "../visualplan/PlanDialogs";
import { mixRunning, mixStageText } from "./soundModel";
import styles from "./soundMix.module.css";

type SettingKey = keyof SoundMixSettings;

const CHOICES: { key: SettingKey; label: string; options: { value: string; label: string }[] }[] = [
  {
    key: "sample_rate",
    label: "Sample rate",
    options: [
      { value: "48000", label: "48000 Hz" },
      { value: "44100", label: "44100 Hz" },
    ],
  },
  {
    key: "channels",
    label: "Kênh",
    options: [
      { value: "2", label: "2 (stereo)" },
      { value: "1", label: "1 (mono)" },
    ],
  },
];

const NUMBERS: { key: SettingKey; label: string }[] = [
  { key: "loudness_target_lufs", label: "Loudness đích (LUFS)" },
  { key: "true_peak_max_dbtp", label: "True peak tối đa (dBTP)" },
  { key: "ducking_db", label: "Ducking nhạc (dB)" },
  { key: "ducking_attack_seconds", label: "Ducking hạ trong (s)" },
  { key: "ducking_release_seconds", label: "Ducking nâng trong (s)" },
  { key: "voice_highpass_hz", label: "Lọc thông cao lời đọc (Hz, 0 = tắt)" },
];

const KEYS: SettingKey[] = [...CHOICES.map((c) => c.key), ...NUMBERS.map((n) => n.key)];

type SettingsForm = Record<SettingKey, string>;

const formOf = (s: SoundMixSettings): SettingsForm =>
  Object.fromEntries(KEYS.map((k) => [k, String(s[k])])) as SettingsForm;

/**
 * Block 4 of step 19: the mix settings, then the button that mixes the tracks above with them; while a
 * mix runs, its live progress and the button that cancels it.
 */
export function SoundMixBlock({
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
  const saved = state.mix_settings;
  const savedKey = JSON.stringify(saved);
  const [form, setForm] = useState<SettingsForm | null>(saved ? formOf(saved) : null);
  const [asking, setAsking] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const [note, setNote] = useState("");
  const running = mixRunning(state);
  const progress = useSoundMixProgress(projectId, running ? (state.mix?.mix_no ?? null) : null);
  // Only a change of the stored settings replaces what is typed; a poll that brings the same ones does not.
  useEffect(() => {
    const stored = JSON.parse(savedKey) as SoundMixSettings | null;
    setForm(stored ? formOf(stored) : null);
  }, [savedKey]);

  if (!saved || !form) return null;
  const frozen = readOnly || state.status !== "draft" || running;
  const dirty = KEYS.some((k) => form[k] !== String(saved[k]));
  const invalid = KEYS.some((k) => form[k].trim() === "" || !Number.isFinite(Number(form[k])));
  const mixAgain = !!state.document?.mix;
  const error = sound.errorFor("settings");
  const blockers = state.status === "draft" && !state.can_mix && !running;

  return (
    <>
      <div className={styles.fields}>
        {CHOICES.map((c) => (
          <div key={c.key} className={styles.field}>
            {c.label}
            <Dropdown
              value={form[c.key]}
              options={c.options}
              disabled={frozen}
              onChange={(v) => setForm({ ...form, [c.key]: v })}
              aria-label={c.label}
            />
          </div>
        ))}
        {NUMBERS.map((n) => (
          <label key={n.key} className={styles.field}>
            {n.label}
            <TextInput
              inputMode="decimal"
              value={form[n.key]}
              disabled={frozen}
              onChange={(e) => setForm({ ...form, [n.key]: e.target.value })}
              data-testid={`sm-setting-${n.key}`}
            />
          </label>
        ))}
      </div>
      {dirty && (
        <div className={researchStyles.actions}>
          <span className={researchStyles.hint}>Thông số chưa lưu.</span>
          <Button variant="ghost" onClick={() => setForm(formOf(saved))}>
            Bỏ thay đổi
          </Button>
          <Button
            variant="primary"
            disabled={frozen || invalid || sound.isPending("settings")}
            onClick={() =>
              void sound.saveSettings(
                Object.fromEntries(KEYS.map((k) => [k, Number(form[k])])) as unknown as SoundMixSettings,
              )
            }
            data-testid="sm-settings-save"
          >
            {sound.isPending("settings") ? "Đang lưu…" : "Lưu thông số"}
          </Button>
        </div>
      )}
      {error && (
        <p className={researchStyles.error} role="alert" data-testid="sm-settings-error">
          {error}
        </p>
      )}
      <dl className={storyboardStyles.kv}>
        <dt>Master audio</dt>
        <dd className={storyboardStyles.mono}>{state.document?.final_mix_path || "final-mix.wav (chưa mix)"}</dd>
        <dt>Video có âm thanh</dt>
        <dd className={storyboardStyles.mono}>
          {state.document?.video_with_final_audio_path || "video-with-final-audio.mp4 (chưa mix)"}
        </dd>
      </dl>
      {running ? (
        <div className={motionStyles.bar} data-testid="sm-mixing">
          <span className={`${researchStyles.chip} ${researchStyles.chipRun}`}>Đang mix m{state.mix?.mix_no}</span>
          <div className={editStyles.progress}>
            <span className={researchStyles.hint} role="status" data-testid="sm-mix-stage">
              {mixStageText(state.mix?.status, progress)} Màn tự cập nhật khi mix xong.
            </span>
            <div
              className={editStyles.progressBar}
              role="progressbar"
              aria-label={`Tiến độ mix m${state.mix?.mix_no}`}
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={progress?.percent}
              data-testid="sm-mix-progress"
            >
              <div className={editStyles.progressFill} style={{ width: `${progress?.percent ?? 0}%` }} />
            </div>
          </div>
          <Button variant="danger" disabled={readOnly} onClick={() => setCancelling(true)} data-testid="sm-cancel">
            Huỷ mix
          </Button>
        </div>
      ) : (
        <div className={motionStyles.bar}>
          <span className={researchStyles.hint}>
            Mix đọc {state.tracks.length} track ở trên và các thông số này.
            {dirty ? " Lưu thông số trước khi mix." : ""}
            {blockers ? " Chưa mix được: xem các lỗi ở khối Kết quả mix." : ""}
          </span>
          <span className={motionStyles.grow} />
          <Button
            variant="run"
            disabled={frozen || dirty || !state.can_mix}
            onClick={() => {
              setNote("");
              setAsking(true);
            }}
            data-testid="sm-mix"
          >
            {mixAgain ? "Mix lại" : "Mix"}
          </Button>
        </div>
      )}
      <FormDialog
        open={asking}
        onClose={() => setAsking(false)}
        title={mixAgain ? "Mix lại?" : "Mix?"}
        confirmLabel="Bắt đầu mix"
        onConfirm={() => sound.mix(note.trim())}
        testId="sm-mix-dialog"
      >
        <TextArea
          value={note}
          onChange={(e) => setNote(e.target.value)}
          rows={3}
          placeholder="Ghi chú cho lần mix (không bắt buộc)"
          aria-label="Ghi chú cho lần mix"
        />
        <ul className={storyboardStyles.noticeList}>
          <li>Mix {state.tracks.length} track thành bản mới; bản cũ giữ đến khi bản mới xong.</li>
          <li>Chưa chốt nên không bước sau nào phải làm lại.</li>
        </ul>
      </FormDialog>
      <FormDialog
        open={cancelling}
        onClose={() => setCancelling(false)}
        title="Huỷ mix?"
        confirmLabel="Huỷ mix"
        confirmVariant="danger"
        onConfirm={() => sound.cancel(state.mix?.mix_no ?? 0)}
        hasInput={false}
        size="sm"
        testId="sm-cancel-dialog"
      >
        <ul className={storyboardStyles.noticeList}>
          <li>Kết quả của bản đang mix bị bỏ; bản cũ (nếu có) giữ nguyên.</li>
          <li>video-assembly có thể vẫn chạy nốt.</li>
        </ul>
      </FormDialog>
    </>
  );
}
