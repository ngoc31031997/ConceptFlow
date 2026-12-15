import { describe, it, expect } from "vitest";
import { narrationAxisTicks } from "../../../src/components/editmanifest/editModel";

describe("narrationAxisTicks", () => {
  it("marks 0, every 10 seconds and the end of a long timeline", () => {
    const ticks = narrationAxisTicks(565.5);
    expect(ticks[0]).toBe(0);
    expect(ticks[1]).toBe(10);
    expect(ticks.slice(-2)).toEqual([560, 565.5]);
  });

  it("leaves out a step mark closer than half a step to the end", () => {
    expect(narrationAxisTicks(43)).toEqual([0, 10, 20, 30, 43]);
  });

  it("marks only the start and end of a timeline shorter than one step", () => {
    expect(narrationAxisTicks(8)).toEqual([0, 8]);
  });

  it("marks nothing for an empty timeline", () => {
    expect(narrationAxisTicks(0)).toEqual([]);
  });
});
