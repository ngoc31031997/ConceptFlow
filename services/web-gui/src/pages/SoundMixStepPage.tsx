import { useCallback, useContext, useState } from "react";
import { Navigate, useNavigate, useParams } from "react-router-dom";
import type { SoundMixState } from "../api/client";
import { AppShell } from "../components/AppShell";
import { seconds } from "../components/animationproduction/animationModel";
import { countChip } from "../components/assetdesign/AssetDesignBlocks";
import researchStyles from "../components/research/research.module.css";
import { SoundInputsBlock } from "../components/soundmix/SoundInputsBlock";
import { SoundLibraryBlock } from "../components/soundmix/SoundLibraryBlock";
import { SoundMixBlock } from "../components/soundmix/SoundMixBlock";
import { SoundLockBlock, SoundResultBlock } from "../components/soundmix/SoundResultLockBlocks";
import { SoundTracksBlock } from "../components/soundmix/SoundTracksBlock";
import { inputsFine, mixCurrent, mixRunning, sectionStates } from "../components/soundmix/soundModel";
import type { StepStripProps } from "../components/StepStrip";
import { StoryboardSection } from "../components/storyboard/StoryboardSection";
import { Button } from "../components/ui";
import { WizardNav } from "../components/WizardNav";
import { ProjectDraftContext } from "../context/ProjectDraftContext";
import { useProjectFlow } from "../context/ProjectFlowContext";
import { useSoundMix } from "../hooks/useSoundMix";
import { FLOW_VIEW, VIEW_SOUND_MIX, editManifestRoute, finalQcRoute, readOnlyReason, screenRoute } from "../utils/flow";
import { revealElement } from "../utils/revealElement";

const SUBTITLE =
  "Lời đọc, nhạc và hiệu ứng với gain, nguồn và giấy phép; mix ra master audio và video có âm thanh cuối.";

const ROLE = "Bạn đưa file có giấy phép vào kho, đặt track, mix, nghe duyệt và chốt sound-mix.json cho bước QC cuối.";

/** The position of the tracks block among the six blocks. */
const TRACKS_BLOCK = 2;

/** Where the step stands and what comes next, for the line under the heading. */
function stripOf(s: SoundMixState): StepStripProps {
  if (s.status === "locked") {
    return { tone: "ok", label: `Đã chốt v${s.locked_version}`, message: "Tiếp theo: QC cuối." };
  }
  if (!s.can_run) return { tone: "todo", label: "Chưa chạy được", message: s.run_blocker };
  if (s.status === "empty") return { tone: "todo", label: "Chưa có bản nháp", message: "Tạo bản nháp từ input." };
  if (mixRunning(s)) return { tone: "wait", label: "Đang mix", message: `Đang mix bản m${s.mix?.mix_no}.` };
  if (s.inputs.some((i) => i.state === "stale")) {
    return { tone: "wait", label: "Input đã đổi", message: "Dùng bản mới rồi mix lại." };
  }
  if (s.error_count > 0) {
    return { tone: "wait", label: "Có lỗi kiểm", message: `${s.error_count} lỗi phải sửa trước khi chốt.` };
  }
  return {
    tone: "wait",
    label: `Bản nháp v${s.version}`,
    message: s.can_lock ? "Sẵn sàng chốt." : "Mix, nghe rồi duyệt.",
  };
}

/**
 * Step 19 of the 21-step flow: the narration of the picture lock is mixed with licensed music and
 * sound effects. The step asks no AI; the mix and its checks are deterministic.
 */
export function SoundMixStepPage() {
  const params = useParams<{ id?: string }>();
  const draft = useContext(ProjectDraftContext);
  const flow = useProjectFlow();
  const navigate = useNavigate();
  const projectId = params.id ?? draft.projectId;
  const sound = useSoundMix(projectId);
  const [toggled, setToggled] = useState<ReadonlySet<number>>(new Set());

  const toggle = useCallback((i: number) => {
    setToggled((prev) => {
      const next = new Set(prev);
      if (next.has(i)) next.delete(i);
      else next.add(i);
      return next;
    });
  }, []);

  if (!projectId) return <Navigate to="/" replace />;

  const state = sound.state;
  const readOnly = !flow.editable;
  const states = state ? sectionStates(state) : [];

  /** A done block starts folded and an open one starts open; the Creator's click flips it. */
  const section = (i: number) => {
    const st = states[i] ?? "locked";
    const open = st !== "done";
    return {
      number: i + 1,
      state: st,
      note: st === "locked" ? "Tạo bản nháp từ input trước." : undefined,
      expanded: toggled.has(i) ? !open : open,
      onToggle: () => toggle(i),
    };
  };

  const openStep = (step: number) => {
    const view = FLOW_VIEW[step - 1];
    if (view) navigate(screenRoute(view, projectId));
  };
  const reveal = (trackId: string) => {
    if (!section(TRACKS_BLOCK).expanded) toggle(TRACKS_BLOCK);
    revealElement(`sm-track-${trackId}`, "center");
  };
  const next = () => navigate(finalQcRoute(projectId));
  // A locked version keeps its licences, so the library is not changed from its screen.
  const libraryReadOnly = readOnly || state?.status === "locked";

  return (
    <div data-testid="sound-mix-page">
      <AppShell
        viewStep={VIEW_SOUND_MIX}
        wide
        title="Âm thanh & mix"
        subtitle={SUBTITLE}
        role={ROLE}
        strip={state ? stripOf(state) : undefined}
      >
        {readOnly && flow.status && (
          <p className={researchStyles.banner} role="status" data-testid="sm-read-only">
            {readOnlyReason(flow.status)}
          </p>
        )}
        {sound.loadError && (
          <>
            <p className={researchStyles.error} role="alert" data-testid="sm-load-error">
              Không tải được bước Âm thanh & mix: {sound.loadError}
            </p>
            <div className={researchStyles.actions}>
              <Button variant="ghost" onClick={() => void sound.reload()} data-testid="sm-reload">
                Tải lại
              </Button>
            </div>
          </>
        )}
        {!state && !sound.loadError && (
          <p className={researchStyles.hint} role="status">
            Đang tải…
          </p>
        )}
        {state && (
          <div className={researchStyles.body}>
            <StoryboardSection
              {...section(0)}
              title="Input"
              intro="Phiên bản đang dùng của từng tài liệu đầu vào. Bước này chỉ chạy khi bước 18 đã chốt."
              chip={countChip(
                inputsFine(state),
                `${state.inputs.filter((i) => i.state === "locked").length}/${state.inputs.length} đã chốt`,
                "sm-chip-inputs",
              )}
              testId="sm-section-inputs"
            >
              <SoundInputsBlock sound={sound} state={state} readOnly={readOnly} onOpenStep={openStep} />
            </StoryboardSection>
            <StoryboardSection
              {...section(1)}
              title="Kho audio có giấy phép"
              intro="Dùng chung mọi video. Chỉ file bạn tải lên mới có trong kho; app không tự tải nhạc ngoài."
              chip={countChip(!!sound.library, `${sound.library?.length ?? 0} file`, "sm-chip-library")}
              testId="sm-section-library"
            >
              <SoundLibraryBlock sound={sound} readOnly={libraryReadOnly} />
            </StoryboardSection>
            <StoryboardSection
              {...section(TRACKS_BLOCK)}
              title="Track"
              intro="Lời đọc luôn có; nhạc và hiệu ứng chọn từ kho audio. Ducking hạ nhạc khi có lời đọc."
              chip={countChip(
                state.tracks.length > 0,
                `${state.tracks.length} track · ${seconds(state.picture_lock?.duration_seconds ?? 0)}`,
                "sm-chip-tracks",
              )}
              testId="sm-section-tracks"
            >
              <SoundTracksBlock sound={sound} state={state} projectId={projectId} readOnly={readOnly} />
            </StoryboardSection>
            <StoryboardSection
              {...section(3)}
              title="Mix"
              intro="Thông số mix, rồi chạy: xuất master audio và gắn vào picture lock thành video có âm thanh."
              chip={countChip(
                state.status === "locked" || mixCurrent(state),
                mixRunning(state) ? "đang mix" : state.document?.mix ? `m${state.document.mix.mix_no}` : "chưa mix",
                "sm-chip-mix",
              )}
              testId="sm-section-mix"
            >
              <SoundMixBlock sound={sound} state={state} projectId={projectId} readOnly={readOnly} />
            </StoryboardSection>
            <StoryboardSection
              {...section(4)}
              title="Kết quả mix"
              intro="Nghe video để xác nhận bằng tai. “Lỗi” và “Chưa xong” chặn chốt; cảnh báo không chặn."
              chip={countChip(
                state.error_count === 0,
                `${state.error_count} lỗi · ${state.pending_count} chưa xong · ${state.warning_count} cảnh báo`,
                "sm-chip-checks",
              )}
              testId="sm-section-result"
            >
              <SoundResultBlock
                sound={sound}
                state={state}
                projectId={projectId}
                readOnly={readOnly}
                onReveal={reveal}
              />
            </StoryboardSection>
            <StoryboardSection
              {...section(5)}
              title="Chốt"
              intro="Chốt tạo bản cố định của sound-mix.json cho bước 20."
              chip={countChip(
                state.status === "locked" || state.can_lock,
                state.status === "locked"
                  ? `Đã chốt v${state.locked_version}`
                  : state.can_lock
                    ? "Sẵn sàng chốt"
                    : "Chưa chốt",
                "sm-chip-lock",
              )}
              testId="sm-section-lock"
            >
              <SoundLockBlock
                sound={sound}
                state={state}
                projectId={projectId}
                readOnly={readOnly}
                onLockChanged={flow.refetch}
                onNext={next}
              />
            </StoryboardSection>
          </div>
        )}
      </AppShell>
      <WizardNav
        allowWhenLocked
        hint={
          state?.can_continue
            ? `Đã chốt sound-mix ở v${state.locked_version}. Sang QC cuối.`
            : "Chốt sound-mix để sang bước sau."
        }
        onBack={() => navigate(editManifestRoute(projectId))}
        onNext={next}
        nextDisabled={!state?.can_continue}
        nextLabel="Sang QC cuối"
        nextTestId="sm-next-step"
      />
    </div>
  );
}
