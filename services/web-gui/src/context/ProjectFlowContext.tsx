import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { useMatch } from "react-router-dom";
import { getBeats, getProject, getResearch, getScript, getScriptLock, getStory, getAssetManifest,
  getMotionSpec, getAnimaticReview,
  getAssetProduction,
  getAnimationProduction,
  getDelivery,
  getEditManifest, getFinalQc, getShotReview, getSoundMix,
  getStoryboard, getVisualConcept, getVisualPlan, getVisualSequence } from "../api/client";
import { ProjectDraftContext } from "./ProjectDraftContext";
import type { Project } from "../types";
import { FLOW_STORY, isAuthoringEditable } from "../utils/flow";

const POLL_MS = 5000;

/**
 * Where the project on screen stands in the 13-step flow, as the SERVER says.
 * One place fetches it so the step bar, the wizard's "next" bar and the
 * read-only banner cannot disagree; no page has to pass it around.
 *
 * The project is the one in the URL (/projects/:id/...) or, on the wizard
 * screens, the draft in progress. Before the server has that draft (a brand
 * new idea) there is nothing to read and every field is "unknown".
 */
export interface ProjectFlow {
  project: Project | null;
  projectId: string;
  status: string | undefined;
  /** 1-13, or 0 when unknown. */
  flowStep: number;
  runState: Project["run_state"] | undefined;
  /** False once the server would refuse authoring edits (see isAuthoringEditable). */
  editable: boolean;
  /**
   * The research step no longer holds the flow back (its table is approved or
   * it was skipped). Only read while the project waits at the story step; it
   * is false before that and moot after.
   */
  researchResolved: boolean;
  /** The story is approved. Only read once research is resolved; false before that. */
  storyApproved: boolean;
  /** Every beat is approved. Only read once the story is approved; false before that. */
  beatsApproved: boolean;
  /** The dialogue of every beat is approved. Only read once the beats are approved; false before that. */
  scriptApproved: boolean;
  /** A version of the script is locked. Only read once the script is approved; false before that. */
  scriptLocked: boolean;
  /** A version of the visual concept is locked. Only read once the script is locked; false before that. */
  conceptLocked: boolean;
  /** A version of the visual plan is locked. Only read once the concept is locked; false before that. */
  planLocked: boolean;
  /** A version of the visual sequence is locked. */
  sequenceLocked: boolean;
  /** A version of the storyboard is locked. Only read once the visual sequence is locked; false before that. */
  storyboardLocked: boolean;
  /** A version of the asset manifest is locked. Only read once the storyboard is locked; false before that. */
  assetManifestLocked: boolean;
  motionLocked: boolean;
  /**
   * The newest locked version of the animatic review approves pre-production; a version locked
   * with "Cần sửa" does not count. Only read once the motion spec is locked; false before that.
   */
  animaticApproved: boolean;
  /** A version of the asset production is locked. Only read once pre-production is approved; false before that. */
  assetProductionLocked: boolean;
  /** A version of the animation production is locked. Only read once the asset production is locked; false before that. */
  animationLocked: boolean;
  /** The newest locked shot review approves a shot. Only read once the animation production is locked; false before that. */
  shotReviewApproved: boolean;
  /** A version of the edit manifest is locked. Only read once the shot review approves; false before that. */
  editLocked: boolean;
  /** A version of the sound mix is locked. Only read once the edit manifest is locked; false before that. */
  soundLocked: boolean;
  /** The newest locked version of the final QC passes and is current. */
  finalQcPassed: boolean;
  /** A version of the delivery manifest is locked. Only read once the final QC passes; false before that. */
  deliveryLocked: boolean;
  /**
   * The server has answered for this project at least once, so a null
   * `project` means "not on the server yet" rather than "still asking".
   */
  loaded: boolean;
  refetch: () => void;
}

const noFlow: ProjectFlow = {
  project: null, projectId: "", status: undefined, flowStep: 0, runState: undefined, editable: true, researchResolved: false, storyApproved: false, beatsApproved: false, scriptApproved: false, scriptLocked: false, conceptLocked: false, planLocked: false, sequenceLocked: false, storyboardLocked: false, assetManifestLocked: false, motionLocked: false, animaticApproved: false, assetProductionLocked: false, animationLocked: false, shotReviewApproved: false, editLocked: false, soundLocked: false, finalQcPassed: false, deliveryLocked: false, loaded: true,
  refetch: () => {},
};

const ProjectFlowContext = createContext<ProjectFlow>(noFlow);

export function ProjectFlowProvider({ children }: { children: ReactNode }) {
  const draft = useContext(ProjectDraftContext);
  const routeId = useMatch("/projects/:id/*")?.params.id;
  const projectId = routeId ?? draft.projectId;
  const [project, setProject] = useState<Project | null>(null);
  const [researchResolved, setResearchResolved] = useState(false);
  const [storyApproved, setStoryApproved] = useState(false);
  const [beatsApproved, setBeatsApproved] = useState(false);
  const [scriptApproved, setScriptApproved] = useState(false);
  const [scriptLocked, setScriptLocked] = useState(false);
  const [conceptLocked, setConceptLocked] = useState(false);
  const [planLocked, setPlanLocked] = useState(false);
  const [sequenceLocked, setSequenceLocked] = useState(false);
  const [storyboardLocked, setStoryboardLocked] = useState(false);
  const [assetManifestLocked, setAssetManifestLocked] = useState(false);
  const [motionLocked, setMotionLocked] = useState(false);
  const [animaticApproved, setAnimaticApproved] = useState(false);
  const [assetProductionLocked, setAssetProductionLocked] = useState(false);
  const [animationLocked, setAnimationLocked] = useState(false);
  const [shotReviewApproved, setShotReviewApproved] = useState(false);
  const [editLocked, setEditLocked] = useState(false);
  const [soundLocked, setSoundLocked] = useState(false);
  const [finalQcPassed, setFinalQcPassed] = useState(false);
  const [deliveryLocked, setDeliveryLocked] = useState(false);
  const [loaded, setLoaded] = useState(false);

  const load = useCallback(() => {
    if (!projectId) return;
    getProject(projectId)
      .then(async (p) => {
        // Each step opens the next only while the project waits at the story step,
        // and each read is made only when the one before it passed. A read that
        // fails leaves the step it gates closed.
        const resolved =
          p.flow_step === FLOW_STORY ? await getResearch(projectId).then((r) => r.gate.resolved, () => false) : false;
        const storyDone = resolved ? await getStory(projectId).then((s) => s.status === "approved", () => false) : false;
        const beatsDone = storyDone ? await getBeats(projectId).then((b) => b.status === "approved", () => false) : false;
        const scriptDone = beatsDone ? await getScript(projectId).then((c) => c.status === "approved", () => false) : false;
        const lockedDone = scriptDone ? await getScriptLock(projectId).then((l) => l.lockedVersion > 0, () => false) : false;
        const conceptDone = lockedDone ? await getVisualConcept(projectId).then((v) => v.locked_version > 0, () => false) : false;
        const planDone = conceptDone ? await getVisualPlan(projectId).then((v) => v.locked_version > 0, () => false) : false;
        const sequenceDone = planDone ? await getVisualSequence(projectId).then((v) => v.locked_version > 0, () => false) : false;
        const storyboardDone = sequenceDone ? await getStoryboard(projectId).then((v) => v.locked_version > 0, () => false) : false;
        const manifestDone = storyboardDone ? await getAssetManifest(projectId).then((v) => v.locked_version > 0, () => false) : false;
        const motionDone = manifestDone ? await getMotionSpec(projectId).then((v) => v.locked_version > 0, () => false) : false;
        const animaticDone = motionDone ? await getAnimaticReview(projectId).then((v) => v.can_continue, () => false) : false;
        const productionDone = animaticDone ? await getAssetProduction(projectId).then((v) => v.locked_version > 0, () => false) : false;
        const animationDone = productionDone ? await getAnimationProduction(projectId).then((v) => v.locked_version > 0, () => false) : false;
        const reviewDone = animationDone ? await getShotReview(projectId).then((v) => v.can_continue, () => false) : false;
        const editDone = reviewDone ? await getEditManifest(projectId).then((v) => v.locked_version > 0, () => false) : false;
        const soundDone = editDone ? await getSoundMix(projectId).then((v) => v.locked_version > 0, () => false) : false;
        const qcDone = soundDone ? await getFinalQc(projectId).then((v) => v.can_continue, () => false) : false;
        const deliveryDone = qcDone ? await getDelivery(projectId).then((v) => v.locked_version > 0, () => false) : false;
        setProject(p);
        setResearchResolved(resolved);
        setStoryApproved(storyDone);
        setBeatsApproved(beatsDone);
        setScriptApproved(scriptDone);
        setScriptLocked(lockedDone);
        setConceptLocked(conceptDone);
        setPlanLocked(planDone);
        setSequenceLocked(sequenceDone);
        setStoryboardLocked(storyboardDone);
        setAssetManifestLocked(manifestDone);
        setMotionLocked(motionDone);
        setAnimaticApproved(animaticDone);
        setAssetProductionLocked(productionDone);
        setAnimationLocked(animationDone);
        setShotReviewApproved(reviewDone);
        setEditLocked(editDone);
        setSoundLocked(soundDone);
        setFinalQcPassed(qcDone);
        setDeliveryLocked(deliveryDone);
      })
      .catch(() => setProject(null)) // no such project on the server yet
      .finally(() => setLoaded(true));
  }, [projectId]);

  useEffect(() => {
    setProject(null);
    setResearchResolved(false);
    setStoryApproved(false);
    setBeatsApproved(false);
    setScriptApproved(false);
    setScriptLocked(false);
    setConceptLocked(false);
    setPlanLocked(false);
    setSequenceLocked(false);
    setStoryboardLocked(false);
    setAssetManifestLocked(false);
    setMotionLocked(false);
    setAnimaticApproved(false);
    setAssetProductionLocked(false);
    setAnimationLocked(false);
    setShotReviewApproved(false);
    setEditLocked(false);
    setSoundLocked(false);
    setFinalQcPassed(false);
    setDeliveryLocked(false);
    setLoaded(!projectId);
    load();
    if (!projectId) return;
    const t = window.setInterval(load, POLL_MS);
    return () => window.clearInterval(t);
  }, [projectId, load]);

  const value: ProjectFlow = {
    project,
    projectId: projectId ?? "",
    status: project?.status,
    flowStep: project?.flow_step ?? 0,
    runState: project?.run_state,
    editable: isAuthoringEditable(project?.status),
    researchResolved,
    storyApproved,
    beatsApproved,
    scriptApproved,
    scriptLocked,
    conceptLocked,
    planLocked,
    sequenceLocked,
    storyboardLocked,
    assetManifestLocked,
    motionLocked,
    animaticApproved,
    assetProductionLocked,
    animationLocked,
    shotReviewApproved,
    editLocked,
    soundLocked,
    finalQcPassed,
    deliveryLocked,
    loaded,
    refetch: load,
  };
  return <ProjectFlowContext.Provider value={value}>{children}</ProjectFlowContext.Provider>;
}

export function useProjectFlow(): ProjectFlow {
  return useContext(ProjectFlowContext);
}
