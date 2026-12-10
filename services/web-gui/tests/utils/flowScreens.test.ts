import { describe, it, expect } from "vitest";
import {
  FLOW_VIEW,
  VIEW_FINAL_QC,
  closedByFinalQcGate,
  finalQcRoute,
  closedByPreproductionGate,
  VIEW_BEATS,
  VIEW_LOCK,
  VIEW_RESEARCH,
  VIEW_SCRIPT,
  VIEW_STORY,
  VIEW_VISUAL_CONCEPT,
  VIEW_VISUAL_PLAN,
  VIEW_STORYBOARD,
  VIEW_ASSET_DESIGN,
  VIEW_MOTION,
  motionRoute,
  VIEW_ANIMATIC,
  animaticRoute,
  VIEW_ASSET_PRODUCTION,
  assetProductionRoute,
  VIEW_ANIMATION_PRODUCTION,
  animationProductionRoute,
  storyboardRedrawRoute,
  storyboardRedrawOf,
  assetDesignRoute,
  VIEW_VISUAL_SEQUENCE,
  beatsRoute,
  comingRoute,
  isBuilt,
  lockRoute,
  phaseOf,
  phaseOfView,
  screenRoute,
  screenStatus,
  scriptRoute,
  storyboardRoute,
  storyRoute,
  visualConceptRoute,
  visualPlanRoute,
  visualSequenceRoute,
} from "../../src/utils/flow";

describe("steps with a screen of their own", () => {
  const research = FLOW_VIEW[VIEW_RESEARCH - 1];

  it("treats the research step as built though no running step stands behind it", () => {
    expect(research.label).toBe("Nghiên cứu");
    expect(research.server).toEqual([]);
    expect(research.screen).toBe("research");
    expect(research.optional).toBe(true);
    expect(isBuilt(research)).toBe(true);
  });

  it("treats the story step as built with a screen under its video", () => {
    const story = FLOW_VIEW[VIEW_STORY - 1];
    expect(story.label).toBe("Câu chuyện");
    expect(story.screen).toBe("story");
    expect(isBuilt(story)).toBe(true);
    expect(screenRoute(story, "p1")).toBe("/projects/p1/story");
    expect(storyRoute("p1")).toBe("/projects/p1/story");
  });

  it("has a screen for every step", () => {
    expect(FLOW_VIEW.filter((v) => !isBuilt(v))).toEqual([]);
  });

  it("addresses the research screen under its video and a not-developed step under a video or alone", () => {
    expect(screenRoute(research, "p1")).toBe("/projects/p1/research");
    expect(comingRoute(7, "p1")).toBe("/projects/p1/coming/7");
    expect(comingRoute(7, "")).toBe("/create/coming/7");
  });

  const none = { researchResolved: false, storyApproved: false, beatsApproved: false, scriptApproved: false, scriptLocked: false, conceptLocked: false, planLocked: false, sequenceLocked: false, storyboardLocked: false, assetManifestLocked: false, motionLocked: false, animaticApproved: false, assetProductionLocked: false, animationLocked: false, shotReviewApproved: false, editLocked: false, soundLocked: false, finalQcPassed: false, deliveryLocked: false };
  const researched = { ...none, researchResolved: true };
  const storied = { ...researched, storyApproved: true };
  const beaten = { ...storied, beatsApproved: true };

  it("opens the research step once the config is confirmed and passes it with approval or the script", () => {
    expect(screenStatus(research, 0, none)).toBe("pending");
    expect(screenStatus(research, 2, none)).toBe("pending");
    expect(screenStatus(research, 3, none)).toBe("waiting");
    expect(screenStatus(research, 3, researched)).toBe("done");
    expect(screenStatus(research, 4, none)).toBe("done");
  });

  it("opens the story step only once research is approved or skipped, and passes it with approval", () => {
    const story = FLOW_VIEW[VIEW_STORY - 1];
    expect(screenStatus(story, 2, researched)).toBe("pending");
    expect(screenStatus(story, 3, none)).toBe("pending");
    expect(screenStatus(story, 3, researched)).toBe("waiting");
    expect(screenStatus(story, 3, storied)).toBe("done");
    expect(screenStatus(story, 4, none)).toBe("done");
  });

  it("opens the beat sheet only once the story is approved, and passes it with approval", () => {
    const beats = FLOW_VIEW[VIEW_BEATS - 1];
    expect(beats.screen).toBe("beats");
    expect(screenStatus(beats, 3, researched)).toBe("pending");
    expect(screenStatus(beats, 3, storied)).toBe("waiting");
    expect(screenStatus(beats, 3, beaten)).toBe("done");
    expect(beatsRoute("p1")).toBe("/projects/p1/beats");
    expect(screenRoute(beats, "p1")).toBe("/projects/p1/beats");
  });

  it("opens the script only once every beat is approved, and passes it with approval", () => {
    const script = FLOW_VIEW[VIEW_SCRIPT - 1];
    expect(script.screen).toBe("script");
    expect(screenStatus(script, 3, storied)).toBe("pending");
    expect(screenStatus(script, 3, beaten)).toBe("waiting");
    expect(screenStatus(script, 3, { ...beaten, scriptApproved: true })).toBe("done");
    expect(screenStatus(script, 4, none)).toBe("done");
    expect(scriptRoute("p1")).toBe("/projects/p1/script");
    expect(screenRoute(script, "p1")).toBe("/projects/p1/script");
  });

  it("opens the lock step once the script is approved, and passes it once a version is locked", () => {
    const lock = FLOW_VIEW[VIEW_LOCK - 1];
    const scripted = { ...beaten, scriptApproved: true };
    expect(lock.screen).toBe("lock");
    expect(isBuilt(lock)).toBe(true);
    expect(screenStatus(lock, 3, beaten)).toBe("pending");
    expect(screenStatus(lock, 3, scripted)).toBe("waiting");
    expect(screenStatus(lock, 3, { ...scripted, scriptLocked: true })).toBe("done");
    expect(lockRoute("p1")).toBe("/projects/p1/lock");
    expect(screenRoute(lock, "p1")).toBe("/projects/p1/lock");
  });

  it("finds the phase of a step by its place in the 21 steps", () => {
    expect(phaseOfView(3)?.name).toBe("Tiền kỳ · Nội dung");
    expect(phaseOfView(9)?.name).toBe("Tiền kỳ · Hình ảnh");
    expect(phaseOfView(21)?.name).toBe("Hậu kỳ");
    expect(phaseOfView(22)).toBeNull();
    // The running-step form still agrees with it.
    expect(phaseOf(3)).toEqual(phaseOfView(6));
  });
});

describe("the visual concept step", () => {
  const concept = FLOW_VIEW[VIEW_VISUAL_CONCEPT - 1];
  const none = { researchResolved: true, storyApproved: true, beatsApproved: true, scriptApproved: true, scriptLocked: false, conceptLocked: false, planLocked: false, sequenceLocked: false, storyboardLocked: false, assetManifestLocked: false, motionLocked: false, animaticApproved: false, assetProductionLocked: false, animationLocked: false, shotReviewApproved: false, editLocked: false, soundLocked: false, finalQcPassed: false, deliveryLocked: false };

  it("is step 8 with a screen of its own", () => {
    expect(concept.label).toBe("Ngôn ngữ hình ảnh");
    expect(concept.phase).toBe(1);
    expect(isBuilt(concept)).toBe(true);
    expect(screenRoute(concept, "p1")).toBe("/projects/p1/visual-concept");
    expect(visualConceptRoute("p1")).toBe("/projects/p1/visual-concept");
  });

  it("opens once the script is locked and passes once a visual concept is locked", () => {
    expect(screenStatus(concept, 3, none)).toBe("pending");
    expect(screenStatus(concept, 3, { ...none, scriptLocked: true })).toBe("waiting");
    expect(screenStatus(concept, 3, { ...none, scriptLocked: true, conceptLocked: true })).toBe("done");
  });
});

describe("the visual plan step", () => {
  const plan = FLOW_VIEW[VIEW_VISUAL_PLAN - 1];
  const none = { researchResolved: true, storyApproved: true, beatsApproved: true, scriptApproved: true, scriptLocked: true, conceptLocked: false, planLocked: false, sequenceLocked: false, storyboardLocked: false, assetManifestLocked: false, motionLocked: false, animaticApproved: false, assetProductionLocked: false, animationLocked: false, shotReviewApproved: false, editLocked: false, soundLocked: false, finalQcPassed: false, deliveryLocked: false };

  it("is step 9 with a screen of its own", () => {
    expect(plan.label).toBe("Kế hoạch hình");
    expect(plan.phase).toBe(1);
    expect(isBuilt(plan)).toBe(true);
    expect(screenRoute(plan, "p1")).toBe("/projects/p1/visual-plan");
    expect(visualPlanRoute("p1")).toBe("/projects/p1/visual-plan");
  });

  it("opens once the visual concept is locked and passes once a plan is locked", () => {
    expect(screenStatus(plan, 3, none)).toBe("pending");
    expect(screenStatus(plan, 3, { ...none, conceptLocked: true })).toBe("waiting");
    expect(screenStatus(plan, 3, { ...none, conceptLocked: true, planLocked: true })).toBe("done");
  });
});

describe("the visual sequence step", () => {
  const seq = FLOW_VIEW[VIEW_VISUAL_SEQUENCE - 1];
  const none = { researchResolved: true, storyApproved: true, beatsApproved: true, scriptApproved: true, scriptLocked: true, conceptLocked: true, planLocked: false, sequenceLocked: false, storyboardLocked: false, assetManifestLocked: false, motionLocked: false, animaticApproved: false, assetProductionLocked: false, animationLocked: false, shotReviewApproved: false, editLocked: false, soundLocked: false, finalQcPassed: false, deliveryLocked: false };

  it("is step 10 with a screen of its own", () => {
    expect(seq.label).toBe("Chuỗi hình");
    expect(seq.phase).toBe(1);
    expect(isBuilt(seq)).toBe(true);
    expect(screenRoute(seq, "p1")).toBe("/projects/p1/visual-sequence");
    expect(visualSequenceRoute("p1")).toBe("/projects/p1/visual-sequence");
  });

  it("opens once the visual plan is locked and passes once a sequence is locked", () => {
    expect(screenStatus(seq, 3, none)).toBe("pending");
    expect(screenStatus(seq, 3, { ...none, planLocked: true })).toBe("waiting");
    expect(screenStatus(seq, 3, { ...none, planLocked: true, sequenceLocked: true })).toBe("done");
  });
});

describe("the storyboard step", () => {
  const board = FLOW_VIEW[VIEW_STORYBOARD - 1];
  const none = { researchResolved: true, storyApproved: true, beatsApproved: true, scriptApproved: true, scriptLocked: true, conceptLocked: true, planLocked: true, sequenceLocked: false, storyboardLocked: false, assetManifestLocked: false, motionLocked: false, animaticApproved: false, assetProductionLocked: false, animationLocked: false, shotReviewApproved: false, editLocked: false, soundLocked: false, finalQcPassed: false, deliveryLocked: false };

  it("is step 11 with a screen of its own, and keeps the running step it shows", () => {
    expect(board.label).toBe("Storyboard");
    expect(board.phase).toBe(1);
    expect(board.server).toEqual([4]);
    expect(isBuilt(board)).toBe(true);
    expect(screenRoute(board, "p1")).toBe("/projects/p1/storyboard");
    expect(storyboardRoute("p1")).toBe("/projects/p1/storyboard");
  });

  it("opens once the visual sequence is locked and passes once a storyboard is locked", () => {
    expect(screenStatus(board, 3, none)).toBe("pending");
    expect(screenStatus(board, 3, { ...none, sequenceLocked: true })).toBe("waiting");
    expect(screenStatus(board, 3, { ...none, sequenceLocked: true, storyboardLocked: true })).toBe("done");
  });
});

describe("the asset design step (12)", () => {
  const none = { researchResolved: true, storyApproved: true, beatsApproved: true, scriptApproved: true, scriptLocked: true, conceptLocked: true, planLocked: true, sequenceLocked: true, storyboardLocked: false, assetManifestLocked: false, motionLocked: false, animaticApproved: false, assetProductionLocked: false, animationLocked: false, shotReviewApproved: false, editLocked: false, soundLocked: false, finalQcPassed: false, deliveryLocked: false };
  const assets = FLOW_VIEW[VIEW_ASSET_DESIGN - 1];

  it("has a screen of its own", () => {
    expect(assets.screen).toBe("asset-design");
    expect(isBuilt(assets)).toBe(true);
    expect(screenRoute(assets, "p1")).toBe("/projects/p1/asset-design");
    expect(assetDesignRoute("p1")).toBe("/projects/p1/asset-design");
  });

  it("opens once the storyboard is locked and passes once a manifest is locked", () => {
    expect(screenStatus(assets, 3, none)).toBe("pending");
    expect(screenStatus(assets, 3, { ...none, storyboardLocked: true })).toBe("waiting");
    expect(screenStatus(assets, 3, { ...none, storyboardLocked: true, assetManifestLocked: true })).toBe("done");
  });
});

describe("the motion design step (13)", () => {
  const none = { researchResolved: true, storyApproved: true, beatsApproved: true, scriptApproved: true, scriptLocked: true, conceptLocked: true, planLocked: true, sequenceLocked: true, storyboardLocked: true, assetManifestLocked: false, motionLocked: false, animaticApproved: false, assetProductionLocked: false, animationLocked: false, shotReviewApproved: false, editLocked: false, soundLocked: false, finalQcPassed: false, deliveryLocked: false };
  const motion = FLOW_VIEW[VIEW_MOTION - 1];

  it("has a screen of its own", () => {
    expect(motion.screen).toBe("motion");
    expect(isBuilt(motion)).toBe(true);
    expect(screenRoute(motion, "p1")).toBe("/projects/p1/motion");
    expect(motionRoute("p1")).toBe("/projects/p1/motion");
  });

  it("opens once the asset manifest is locked and passes once a motion spec is locked", () => {
    expect(screenStatus(motion, 3, none)).toBe("pending");
    expect(screenStatus(motion, 3, { ...none, assetManifestLocked: true })).toBe("waiting");
    expect(screenStatus(motion, 3, { ...none, assetManifestLocked: true, motionLocked: true })).toBe("done");
  });
});

describe("the animatic step (14)", () => {
  const none = { researchResolved: true, storyApproved: true, beatsApproved: true, scriptApproved: true, scriptLocked: true, conceptLocked: true, planLocked: true, sequenceLocked: true, storyboardLocked: true, assetManifestLocked: true, motionLocked: false, animaticApproved: false, assetProductionLocked: false, animationLocked: false, shotReviewApproved: false, editLocked: false, soundLocked: false, finalQcPassed: false, deliveryLocked: false };
  const animatic = FLOW_VIEW[VIEW_ANIMATIC - 1];

  it("has a screen of its own", () => {
    expect(animatic.screen).toBe("animatic");
    expect(isBuilt(animatic)).toBe(true);
    expect(screenRoute(animatic, "p1")).toBe("/projects/p1/animatic");
    expect(animaticRoute("p1")).toBe("/projects/p1/animatic");
  });

  it("opens once the motion spec is locked and passes only once a locked animatic review approves", () => {
    expect(screenStatus(animatic, 3, none)).toBe("pending");
    expect(screenStatus(animatic, 3, { ...none, motionLocked: true })).toBe("waiting");
    expect(screenStatus(animatic, 3, { ...none, motionLocked: true, animaticApproved: true })).toBe("done");
  });
});

describe("the pre-production gate after step 14", () => {
  const before = { researchResolved: true, storyApproved: true, beatsApproved: true, scriptApproved: true, scriptLocked: true, conceptLocked: true, planLocked: true, sequenceLocked: true, storyboardLocked: true, assetManifestLocked: true, motionLocked: true, animaticApproved: false, assetProductionLocked: false, animationLocked: false, shotReviewApproved: false, editLocked: false, soundLocked: false, finalQcPassed: false, deliveryLocked: false };
  const step = (n: number) => FLOW_VIEW[n - 1];

  it("keeps step 15 and every later step closed until a locked animatic review approves", () => {
    for (let n = VIEW_ANIMATIC + 1; n <= FLOW_VIEW.length; n += 1) {
      expect(closedByPreproductionGate(step(n), 3, before)).toBe(true);
      expect(closedByPreproductionGate(step(n), 3, { ...before, animaticApproved: true })).toBe(false);
    }
  });

  it("never closes step 14 or a step before it", () => {
    for (let n = 1; n <= VIEW_ANIMATIC; n += 1) expect(closedByPreproductionGate(step(n), 3, before)).toBe(false);
  });

  it("leaves the later steps open for a project the server has moved past the story step", () => {
    expect(closedByPreproductionGate(step(VIEW_ANIMATIC + 1), 10, before)).toBe(false);
  });
});

describe("the asset production step (15)", () => {
  const none = { researchResolved: true, storyApproved: true, beatsApproved: true, scriptApproved: true, scriptLocked: true, conceptLocked: true, planLocked: true, sequenceLocked: true, storyboardLocked: true, assetManifestLocked: true, motionLocked: true, animaticApproved: false, assetProductionLocked: false, animationLocked: false, shotReviewApproved: false, editLocked: false, soundLocked: false, finalQcPassed: false, deliveryLocked: false };
  const production = FLOW_VIEW[VIEW_ASSET_PRODUCTION - 1];

  it("has a screen of its own", () => {
    expect(production.screen).toBe("asset-production");
    expect(isBuilt(production)).toBe(true);
    expect(screenRoute(production, "p1")).toBe("/projects/p1/asset-production");
    expect(assetProductionRoute("p1")).toBe("/projects/p1/asset-production");
  });

  it("opens once pre-production is approved and passes once a version is locked", () => {
    expect(screenStatus(production, 3, none)).toBe("pending");
    expect(screenStatus(production, 3, { ...none, animaticApproved: true })).toBe("waiting");
    expect(screenStatus(production, 3, { ...none, animaticApproved: true, assetProductionLocked: true })).toBe("done");
  });

  it("builds the storyboard link with the asset and the Creator's note, and reads it back", () => {
    expect(storyboardRedrawRoute("p1", "AST-1", "")).toBe("/projects/p1/storyboard?asset=AST-1");
    const url = storyboardRedrawRoute("p1", "AST-1", " Thêm Part ");
    const params = new URLSearchParams(url.split("?")[1]);
    expect(storyboardRedrawOf(params)).toEqual({ assetId: "AST-1", note: "Thêm Part" });
    expect(storyboardRedrawOf(new URLSearchParams(""))).toBeNull();
  });
});

describe("the final QC step", () => {
  const qc = FLOW_VIEW[VIEW_FINAL_QC - 1];
  const delivery = FLOW_VIEW[VIEW_FINAL_QC];
  const standing = { researchResolved: true, storyApproved: true, beatsApproved: true, scriptApproved: true, scriptLocked: true, conceptLocked: true, planLocked: true, sequenceLocked: true, storyboardLocked: true, assetManifestLocked: true, motionLocked: true, animaticApproved: true, assetProductionLocked: true, animationLocked: true, shotReviewApproved: true, editLocked: true, soundLocked: false, finalQcPassed: false, deliveryLocked: false };

  it("has a screen of its own", () => {
    expect(qc.screen).toBe("final-qc");
    expect(isBuilt(qc)).toBe(true);
    expect(screenRoute(qc, "p1")).toBe(finalQcRoute("p1"));
    expect(finalQcRoute("p1")).toBe("/projects/p1/final-qc");
  });

  it("opens once the sound mix is locked and is done once the QC passes", () => {
    expect(screenStatus(qc, 3, standing)).toBe("pending");
    expect(screenStatus(qc, 3, { ...standing, soundLocked: true })).toBe("waiting");
    expect(screenStatus(qc, 3, { ...standing, soundLocked: true, finalQcPassed: true })).toBe("done");
  });

  it("opens the delivery step once the QC passes, which is done once its manifest is locked", () => {
    const passed = { ...standing, soundLocked: true, finalQcPassed: true };
    expect(delivery.screen).toBe("delivery");
    expect(screenRoute(delivery, "p1")).toBe("/projects/p1/delivery");
    expect(screenStatus(delivery, 3, { ...standing, soundLocked: true })).toBe("pending");
    expect(screenStatus(delivery, 3, passed)).toBe("waiting");
    expect(screenStatus(delivery, 3, { ...passed, deliveryLocked: true })).toBe("done");
  });

  it("closes the steps after it until the QC passes and is current", () => {
    expect(closedByFinalQcGate(delivery, 3, { ...standing, soundLocked: true })).toBe(true);
    expect(closedByFinalQcGate(delivery, 3, { ...standing, soundLocked: true, finalQcPassed: true })).toBe(false);
    expect(closedByFinalQcGate(qc, 3, standing)).toBe(false);
    // A project past the running steps counts the screens as passed, the way the review gate does.
    expect(closedByFinalQcGate(delivery, 10, standing)).toBe(false);
  });
});

describe("the animation production step", () => {
  const animation = FLOW_VIEW[VIEW_ANIMATION_PRODUCTION - 1];
  const standing = { researchResolved: true, storyApproved: true, beatsApproved: true, scriptApproved: true, scriptLocked: true, conceptLocked: true, planLocked: true, sequenceLocked: true, storyboardLocked: true, assetManifestLocked: true, motionLocked: true, animaticApproved: true, assetProductionLocked: false, animationLocked: false, shotReviewApproved: false, editLocked: false, soundLocked: false, finalQcPassed: false, deliveryLocked: false };

  it("has a screen of its own", () => {
    expect(animation.screen).toBe("animation-production");
    expect(isBuilt(animation)).toBe(true);
    expect(screenRoute(animation, "p1")).toBe(animationProductionRoute("p1"));
  });

  it("opens once the asset production is locked and passes once the animation is locked", () => {
    expect(screenStatus(animation, 3, standing)).toBe("pending");
    expect(screenStatus(animation, 3, { ...standing, assetProductionLocked: true })).toBe("waiting");
    expect(screenStatus(animation, 3, { ...standing, assetProductionLocked: true, animationLocked: true })).toBe("done");
  });
});
