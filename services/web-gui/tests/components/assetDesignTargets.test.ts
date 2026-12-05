import { describe, expect, it } from "vitest";
import type { ManifestAsset, ManifestFinding } from "../../src/api/client";
import {
  cardNotes,
  cardTargets,
  findingKey,
  findingTargets,
} from "../../src/components/assetdesign/assetDesignModel";

const ID = "AST-CORE-003";

function finding(check: string, key = ""): ManifestFinding {
  return {
    id: key ? `${check}:${ID}:${key}` : `${check}:${ID}`,
    check,
    level: "warning",
    asset_id: ID,
    text: `${check} text`,
    label: "",
    accepted: false,
    why: "",
  };
}

function asset(over: Partial<ManifestAsset> = {}): ManifestAsset {
  return {
    asset_id: ID,
    concept_id: "c",
    name: "Core",
    group: "",
    type: "",
    kind: "prop",
    tier: "support",
    parent_asset_id: "",
    visual_rule_refs: [],
    palette_tokens: [],
    must_not_imply: [],
    parts: [],
    states: [],
    used_by: [],
    render: { format: "svg", code_version: 1, status: "approved" },
    code: { status: "ok", parts: { found: 0, required: 0 }, states: { found: 0, required: 0 }, errors: [] },
    findings: [],
    ...over,
  } as ManifestAsset;
}

const blocks = (f: ManifestFinding, a?: ManifestAsset) =>
  findingTargets(f, a ?? asset()).map((t) => (t.shotId ? `${t.block}:${t.shotId}` : t.block));

describe("findingTargets", () => {
  it("sends spec and reference problems to the asset list (11.1)", () => {
    expect(blocks(finding("no_type_or_states"))).toEqual(["list"]);
    expect(blocks(finding("ref_missing", "parent"))).toEqual(["list"]);
    expect(findingTargets(finding("ref_missing", "parent"), asset())[0].label).toContain("tài sản cha");
    expect(findingTargets(finding("ref_missing", "rule:color"), asset())[0].label).toContain("mục quy tắc");
  });

  it("sends drawing and code problems to the drawing (11.2)", () => {
    expect(blocks(finding("drawing_not_approved"))).toEqual(["draw"]);
    expect(blocks(finding("code_incomplete"))).toEqual(["draw"]);
  });

  it("gives no step-11 target to a code check rendering did not answer", () => {
    expect(blocks(finding("code_incomplete"), asset({ code: null }))).toEqual([]);
  });

  it("offers both the asset list and the shot for a state a shot needs", () => {
    expect(blocks(finding("shot_state_missing", "SH-04"))).toEqual(["list", "shots:SH-04"]);
  });

  it("offers the shots and the asset list for what no shot uses", () => {
    expect(blocks(finding("state_unused", "glow"))).toEqual(["shots", "list"]);
    expect(blocks(finding("asset_unused"))).toEqual(["shots", "list"]);
  });

  it("reads the key after the check and the asset id", () => {
    expect(findingKey(finding("ref_missing", "rule:a:b"))).toBe("rule:a:b");
    expect(findingKey(finding("asset_unused"))).toBe("");
  });
});

describe("cardTargets", () => {
  it("lists each place once for an untyped asset with its no-type finding", () => {
    const a = asset({ findings: [finding("no_type_or_states")] });
    const notes = cardNotes(a);
    expect(notes).toHaveLength(2);
    expect(cardTargets(notes).map((t) => t.block)).toEqual(["list"]);
  });

  it("carries to each place the notes of every problem fixed there, each note once", () => {
    const a = asset({ findings: [finding("no_type_or_states")] });
    const [list] = cardTargets(cardNotes(a));
    expect(list.fixes).toEqual(["Chưa có loại và trạng thái", finding("no_type_or_states").text]);
  });
});

describe("findingTargets notes", () => {
  it("gives every place of a finding the finding's text", () => {
    const f = finding("shot_state_missing", "SH-04");
    expect(findingTargets(f, asset()).map((t) => t.fixes)).toEqual([[f.text], [f.text]]);
  });
});
