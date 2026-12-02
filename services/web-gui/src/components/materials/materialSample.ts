import type { Material, MaterialGroup } from "../../api/client";

/** Component name the preview is built under; the sample is never stored. */
export const SAMPLE_COMPONENT = "MaterialSample";

/** A colour that reads well on each group of material. */
const GROUP_COLOR: Record<MaterialGroup, string> = {
  surface: "#E8B04A",
  metal: "#9AA5B1",
  transparent: "#7FC8E8",
  living: "#E89A7B",
  material: "#C9A06B",
  nature: "#6FAF5B",
  light: "#FFD84D",
};

/** Natural sample colour of each seeded material; Creator materials fall back to their group colour. */
const MATERIAL_COLOR: Record<string, string> = {
  matte: "#8A9099", glossy: "#D9534F", plastic: "#3F7FD1", rubber: "#3A3A3C", ceramic: "#E8E2D2",
  metal: "#9AA2AD", glass: "#A9D3E0", ice: "#BFE0EC", crystal: "#B48CE0", liquid: "#3F9AD9",
  skin: "#E3B391", fur: "#9C6B3C", feather: "#4FA39B", scales: "#4F9A55", bone: "#E4DAC0",
  organic: "#C98A4B", leaf: "#4CA64F", fabric: "#B8527A", leather: "#8A5A36", paper: "#EFEBDD",
  cardboard: "#C49A62", wood: "#9A6A3A", stone: "#6F7480", clay: "#A8643F", concrete: "#9A9A96",
  brick: "#A8523A", sand: "#D2BC7C", soil: "#5E4430", snow: "#F2F5FA", smoke: "#B4B4B4",
  emissive: "#FFE066", fire: "#FF8C2E",
};

/** Colour the sample starts with: the material's own, else its group's. */
export function defaultSampleColor(material: Pick<Material, "name" | "group">): string {
  return MATERIAL_COLOR[material.name] ?? GROUP_COLOR[material.group];
}

/** True for a #RRGGBB colour, the only form the sample code takes. */
export function isHexColor(text: string): boolean {
  return /^#[0-9a-fA-F]{6}$/.test(text);
}

/**
 * A fixed small drawing: an ellipse and a rect, both in the material and the colour (`colorOverride`, else the default), so the
 * preview shows how its shine, grain, thinness and softness paint on a curved
 * and on a flat shape.
 */
export function materialSampleCode(material: Pick<Material, "name" | "group">, colorOverride?: string): string {
  const color = colorOverride ?? defaultSampleColor(material);
  return `import React from 'react';
import {Figure, Shape} from './conceptflow-mini/illustration';

export function ${SAMPLE_COMPONENT}(fig: React.ComponentProps<typeof Figure>) {
  return (
    <Figure {...fig} size={fig.size ?? 280} vw={240} vh={200}>
      <Shape material="${material.name}" color="${color}" ellipse={{cx: 75, cy: 100, rx: 55, ry: 60}} />
      <Shape material="${material.name}" color="${color}" rect={{x: 140, y: 45, w: 80, h: 110}} />
    </Figure>
  );
}
`;
}
