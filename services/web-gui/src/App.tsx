import { useContext, useEffect } from "react";
import { BrowserRouter, Routes, Route, Navigate, useLocation, useNavigate } from "react-router-dom";
import { ProjectDraftContext, ProjectDraftProvider } from "./context/ProjectDraftContext";
import { ProjectFlowProvider } from "./context/ProjectFlowContext";
import { ThemeProvider } from "./context/ThemeContext";
import { NavigationLoader } from "./components/NavigationLoader";
import { KeyboardShortcutsHelp } from "./components/KeyboardShortcutsHelp";
import { ScriptStepPage } from "./pages/ScriptStepPage";
import { ResumeProjectPage } from "./pages/ResumeProjectPage";
import { CreativeBriefStepPage } from "./pages/CreativeBriefStepPage";
import { OAuthCallbackPage } from "./pages/OAuthCallbackPage";
import { VideoListPage } from "./pages/VideoListPage";
import { MaterialSettingsPage } from "./pages/MaterialSettingsPage";
import { IllustrationLibraryPage } from "./pages/IllustrationLibraryPage";
import { PromptSettingsPage } from "./pages/PromptSettingsPage";
import { JournalPage } from "./pages/JournalPage";
import { FlowMapPage } from "./pages/FlowMapPage";
import { AiModelSettingsPage } from "./pages/AiModelSettingsPage";
import { ReferenceLibraryPage } from "./pages/ReferenceLibraryPage";
import { StepPreviewPage } from "./pages/StepPreviewPage";
import { ComingStepPage } from "./pages/ComingStepPage";
import { LockStepPage } from "./pages/LockStepPage";
import { ScriptWriteStepPage } from "./pages/ScriptWriteStepPage";
import { ResearchStepPage } from "./pages/ResearchStepPage";
import { BeatsStepPage } from "./pages/BeatsStepPage";
import { StoryStepPage } from "./pages/StoryStepPage";
import { VisualConceptStepPage } from "./pages/VisualConceptStepPage";
import { VisualPlanStepPage } from "./pages/VisualPlanStepPage";
import { VisualSequenceStepPage } from "./pages/VisualSequenceStepPage";
import { StoryboardStepPage } from "./pages/StoryboardStepPage";
import { AssetDesignStepPage } from "./pages/AssetDesignStepPage";
import { MotionStepPage } from "./pages/MotionStepPage";
import { AnimaticStepPage } from "./pages/AnimaticStepPage";
import { AssetProductionStepPage } from "./pages/AssetProductionStepPage";
import { AnimationProductionStepPage } from "./pages/AnimationProductionStepPage";
import { ShotReviewStepPage } from "./pages/ShotReviewStepPage";
import { EditManifestStepPage } from "./pages/EditManifestStepPage";
import { SoundMixStepPage } from "./pages/SoundMixStepPage";
import { FinalQcStepPage } from "./pages/FinalQcStepPage";
import { DeliveryStepPage } from "./pages/DeliveryStepPage";
import { CurrentStepRedirect } from "./components/CurrentStepRedirect";
import { VIEW_FIRST_COMING, comingRoute } from "./utils/flow";

/** A wizard address of a step the app does not have yet opens that step's "not developed" page. */
function ComingWizardStep({ n }: { n: number }) {
  const draft = useContext(ProjectDraftContext);
  return <Navigate to={comingRoute(n, draft.projectId)} replace />;
}

/**
 * The wizard draft lives only in memory (see ProjectDraftContext), so a page
 * load that lands on a /create/* step has no draft behind it — send it back
 * to step 1 instead of showing an empty step. Runs once per page load; in-app
 * navigation never remounts App.
 */
function RedirectStaleWizardLoad() {
  const { pathname } = useLocation();
  const navigate = useNavigate();
  useEffect(() => {
    if (pathname.startsWith("/create/")) navigate("/", { replace: true });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  return null;
}

export function App() {
  return (
    <ThemeProvider>
      <ProjectDraftProvider>
        <BrowserRouter>
          <ProjectFlowProvider>
          <RedirectStaleWizardLoad />
          <NavigationLoader />
          <KeyboardShortcutsHelp />
          <Routes>
            {/* "/" (Bước 1) viết ý tưởng từ đề tài và tạo project.
                "/create/script/brief" (Bước 2) chọn dạng video, ngôn ngữ,
                thời lượng rồi viết brief từ ý tưởng đã duyệt. Mỗi bước một
                URL riêng để Back/reload/bookmark đều chạy, và bước nào cũng
                bấm sang được bất kể tiến độ. */}
            <Route path="/" element={<ScriptStepPage />} />
            <Route path="/create/script/brief" element={<CreativeBriefStepPage />} />
            <Route path="/create/script/settings" element={<Navigate to="/create/script/brief" replace />} />
            {/* The old wizard's script, storyboard, drawings and code screens are gone:
                each address opens the page of the step that is not developed yet. */}
            <Route path="/create/script/outline" element={<Navigate to="/create/script/brief" replace />} />
            <Route path="/create/script/storyboard" element={<ComingWizardStep n={11} />} />
            <Route path="/create/script/illustrations" element={<ComingWizardStep n={VIEW_FIRST_COMING} />} />
            <Route path="/create/script/code" element={<ComingWizardStep n={VIEW_FIRST_COMING} />} />
            {/* Read-only preview of a step not reached yet. */}
            <Route path="/create/preview/:step" element={<StepPreviewPage />} />
            <Route path="/create/settings" element={<Navigate to="/create/script/brief" replace />} />
            <Route path="/create/review" element={<Navigate to="/create/script/brief" replace />} />

            {/* Admin screen to edit pipeline prompt wording, outside
                the Creator wizard flow. */}
            <Route path="/settings/prompts" element={<PromptSettingsPage />} />
            <Route path="/settings/ai-model" element={<AiModelSettingsPage />} />
            {/* The illustration library, folders of reviewed drawings. */}
            <Route path="/settings/illustrations" element={<IllustrationLibraryPage />} />
            <Route path="/settings/materials" element={<MaterialSettingsPage />} />
            <Route path="/settings/reference-styles" element={<ReferenceLibraryPage />} />

            {/* Links to the former validate / render / result / publish screens, and to a
                preview of a running step past the storyboard, open the step the project
                stands at (CurrentStepRedirect); the screens themselves are not routed. */}
            <Route path="/projects/:id/preview/:step" element={<StepPreviewPage />} />
            <Route path="/projects/:id/research" element={<ResearchStepPage />} />
            <Route path="/projects/:id/story" element={<StoryStepPage />} />
            <Route path="/projects/:id/beats" element={<BeatsStepPage />} />
            <Route path="/projects/:id/script" element={<ScriptWriteStepPage />} />
            <Route path="/projects/:id/lock" element={<LockStepPage />} />
            <Route path="/projects/:id/visual-concept" element={<VisualConceptStepPage />} />
            <Route path="/projects/:id/visual-plan" element={<VisualPlanStepPage />} />
            <Route path="/projects/:id/visual-sequence" element={<VisualSequenceStepPage />} />
            <Route path="/projects/:id/storyboard" element={<StoryboardStepPage />} />
            <Route path="/projects/:id/asset-design" element={<AssetDesignStepPage />} />
            <Route path="/projects/:id/motion" element={<MotionStepPage />} />
            <Route path="/projects/:id/animatic" element={<AnimaticStepPage />} />
            <Route path="/projects/:id/asset-production" element={<AssetProductionStepPage />} />
            <Route path="/projects/:id/animation-production" element={<AnimationProductionStepPage />} />
            <Route path="/projects/:id/shot-review" element={<ShotReviewStepPage />} />
            <Route path="/projects/:id/edit-manifest" element={<EditManifestStepPage />} />
            <Route path="/projects/:id/sound-mix" element={<SoundMixStepPage />} />
            <Route path="/projects/:id/final-qc" element={<FinalQcStepPage />} />
            <Route path="/projects/:id/delivery" element={<DeliveryStepPage />} />
            <Route path="/projects/:id/coming/:n" element={<ComingStepPage />} />
            <Route path="/create/coming/:n" element={<ComingStepPage />} />
            <Route path="/projects/:id/resume" element={<ResumeProjectPage />} />
            <Route path="/projects/:id/validate" element={<CurrentStepRedirect />} />
            <Route path="/projects/:id/render" element={<CurrentStepRedirect />} />
            <Route path="/projects/:id/result" element={<CurrentStepRedirect />} />
            <Route path="/projects/:id/publish" element={<CurrentStepRedirect />} />
            <Route path="/oauth/youtube/callback" element={<OAuthCallbackPage />} />
            <Route path="/videos" element={<VideoListPage />} />
            <Route path="/journal" element={<JournalPage />} />
            <Route path="/flow" element={<FlowMapPage />} />
          </Routes>
          </ProjectFlowProvider>
        </BrowserRouter>
      </ProjectDraftProvider>
    </ThemeProvider>
  );
}
