// Kit test fixture, not product code: a doctor's long white coat written the way a drawing asset
// dresses the kit's `Person`, its tail on `hipHem` hanging from the waist to below the knees and
// swinging with the thighs (`b.hem`).
import React from 'react';
import {Person, Wear, puffPoints, smoothPath, taperPath, type FigureProps, type PersonPose, type PersonView} from './conceptflow-mini/illustration';
import {Shape} from './conceptflow-mini/material';

const COAT = '#F4F7FB';
const SHIRT = '#7FB7E6';
/** How far the coat stands out from the body, in body units. */
const PAD = 2;

/** A doctor in a long open white coat over a blue shirt. */
export function Doctor({angle = 'front', state = 'stand', ...fig}: FigureProps & {angle?: PersonView; state?: PersonPose}) {
  return (
    <Person {...fig} view={angle} pose={state} shirt={SHIRT} pants="#3A4A6B">
      <Wear slot="torso">
        {(b) => {
          const neck = b.joints.neck[0];
          const toward = b.view === 'front' ? 0 : b.view === 'three_quarter' ? 8 : 14;
          return (
            <>
              <Shape material="fabric" color={COAT} d={smoothPath(puffPoints(b.torso, 1.04, [neck, -70]))} />
              <Shape
                material="fabric"
                color={SHIRT}
                d={smoothPath([
                  [neck + toward - 13, -160],
                  [neck + toward + 13, -160],
                  [neck + toward + 4, -100],
                  [neck + toward - 4, -100],
                ])}
              />
            </>
          );
        }}
      </Wear>
      <Wear slot="upperArm" replace>
        {(b) => <Shape material="fabric" color={COAT} d={taperPath([0, 0], [0, b.length], b.r1 + PAD, b.r2 + PAD)} />}
      </Wear>
      <Wear slot="foreArm" replace>
        {(b) => <Shape material="fabric" color={COAT} d={taperPath([0, 0], [0, b.length - 4], b.r1 + PAD, b.r2 + PAD + 1)} />}
      </Wear>
      <Wear slot="hipHem">
        {(b) => {
          const h = b.hem!;
          const front = Math.max(h.kneeL[0], h.kneeR[0], h.waistR[0]) + 12;
          const back = Math.min(h.kneeL[0], h.kneeR[0], h.waistL[0]) - 12;
          const low = Math.max(h.kneeL[1], h.kneeR[1]) + 16;
          return (
            <Shape
              material="fabric"
              color={COAT}
              d={smoothPath(
                [
                  [h.waistL[0] - 2, h.waistL[1] - 8],
                  [h.waistR[0] + 2, h.waistR[1] - 8],
                  [front, low],
                  [back, low],
                ],
                0.4,
              )}
            />
          );
        }}
      </Wear>
    </Person>
  );
}
