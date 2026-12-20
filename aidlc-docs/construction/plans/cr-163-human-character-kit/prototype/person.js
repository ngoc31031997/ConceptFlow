// Prototype of a rigged human figure: bones with angles, three views, shaded parts.
(function () {
  let uid = 0;
  const f = (n) => Math.round(n * 10) / 10;
  const rad = (a) => (a * Math.PI) / 180;
  const dirv = (a) => [Math.sin(rad(a)), Math.cos(rad(a))];
  const add = (p, v, k = 1) => [p[0] + v[0] * k, p[1] + v[1] * k];

  function hex(c) { c = c.replace('#', ''); return [0, 2, 4].map((i) => parseInt(c.slice(i, i + 2), 16)); }
  function toHex(r) { return '#' + r.map((v) => Math.max(0, Math.min(255, Math.round(v))).toString(16).padStart(2, '0')).join(''); }
  function mix(a, b, t) { const A = hex(a), B = hex(b); return toHex(A.map((v, i) => v + (B[i] - v) * t)); }
  function shade(c, k) { return k < 0 ? mix(c, '#0A0F24', -k) : mix(c, '#FFFFFF', k); }

  function capsule(A, B, r1, r2) {
    const dx = B[0] - A[0], dy = B[1] - A[1], L = Math.hypot(dx, dy) || 1;
    const d = [dx / L, dy / L], n = [-d[1], d[0]];
    const a1 = add(A, n, r1), b1 = add(B, n, r2), b2 = add(B, n, -r2), a2 = add(A, n, -r1);
    return `M${f(a1[0])},${f(a1[1])}L${f(b1[0])},${f(b1[1])}A${r2},${r2} 0 0 0 ${f(b2[0])},${f(b2[1])}L${f(a2[0])},${f(a2[1])}A${r1},${r1} 0 0 0 ${f(a1[0])},${f(a1[1])}Z`;
  }
  function smooth(pts, t = 1) {
    const n = pts.length;
    let s = `M${f(pts[0][0])},${f(pts[0][1])}`;
    for (let i = 0; i < n; i++) {
      const p0 = pts[(i - 1 + n) % n], p1 = pts[i], p2 = pts[(i + 1) % n], p3 = pts[(i + 2) % n];
      const c1 = [p1[0] + ((p2[0] - p0[0]) / 6) * t, p1[1] + ((p2[1] - p0[1]) / 6) * t];
      const c2 = [p2[0] - ((p3[0] - p1[0]) / 6) * t, p2[1] - ((p3[1] - p1[1]) / 6) * t];
      s += `C${f(c1[0])},${f(c1[1])} ${f(c2[0])},${f(c2[1])} ${f(p2[0])},${f(p2[1])}`;
    }
    return s + 'Z';
  }
  function ellipseAt(c, rx, ry, rot = 0, n = 16) {
    const pts = [];
    for (let i = 0; i < n; i++) {
      const t = (i / n) * Math.PI * 2, x = rx * Math.cos(t), y = ry * Math.sin(t), r = rad(rot);
      pts.push([c[0] + x * Math.cos(r) - y * Math.sin(r), c[1] + x * Math.sin(r) + y * Math.cos(r)]);
    }
    return smooth(pts);
  }
  const translate = (pts, dx, dy) => pts.map(([x, y]) => [x + dx, y + dy]);

  // A form lit from the upper left: shadow crescent lower right, rim of light upper left.
  function part(d, base, look, o = {}) {
    const id = 'p' + uid++;
    const s = o.s ?? 5, r = o.r ?? 2.2;
    const sh = o.shadow ?? shade(base, -0.26);
    const rim = o.rim === false ? '' :
      `<mask id="m${id}" maskUnits="userSpaceOnUse" x="-3000" y="-3000" width="6000" height="6000"><path d="${d}" fill="#fff"/><path d="${d}" transform="translate(${r},${r})" fill="#000"/>${o.rimExclude ? `<path d="${o.rimExclude}" fill="#000"/>` : ''}</mask>` +
      `<path d="${d}" fill="${look.rim}" opacity="${look.rimOpacity}" mask="url(#m${id})"/>`;
    return `<g><clipPath id="c${id}"><path d="${d}"/></clipPath>` +
      `<path d="${d}" fill="${sh}"/>` +
      `<g clip-path="url(#c${id})"><path d="${d}" fill="${base}" transform="translate(${-s},${-s * 0.8})"/></g>` +
      rim + `</g>`;
  }

  // ---------- skeleton per view (hips at 0,0; drawing faces the viewer's right) ----------
  const VIEW = {
    front: {
      neck: [0, -148], head: [0, -210], shN: [-46, -134], shF: [46, -134], hipN: [-21, -10], hipF: [21, -10],
      torso: [[-14, -160], [-36, -152], [-52, -138], [-52, -114], [-44, -84], [-38, -54], [-41, -24], [-41, -30], [0, -32], [41, -30], [41, -24], [38, -54], [44, -84], [52, -114], [52, -138], [36, -152], [14, -160]],
      pants: [[-40, -42], [0, -44], [40, -42], [42, -14], [41, 6], [22, 14], [0, 10], [-22, 14], [-41, 6], [-42, -14]],
      collar: [[-15, -160], [0, -138], [15, -160]],
      farBehind: false,
    },
    three_quarter: {
      neck: [5, -148], head: [7, -210], shN: [-38, -134], shF: [34, -137], hipN: [-16, -10], hipF: [17, -10],
      torso: [[-8, -161], [-30, -152], [-44, -136], [-43, -110], [-36, -80], [-31, -52], [-35, -22], [-35, -30], [4, -32], [34, -30], [34, -24], [33, -54], [40, -86], [44, -116], [38, -142], [24, -155], [10, -161]],
      pants: [[-35, -42], [4, -44], [34, -42], [36, -14], [36, 6], [18, 14], [2, 10], [-17, 14], [-36, 6], [-37, -14]],
      collar: [[-6, -160], [12, -138], [22, -158]],
      farBehind: true,
    },
    side: {
      neck: [0, -148], head: [5, -210], shN: [-2, -134], shF: [4, -137], hipN: [1, -10], hipF: [-4, -10],
      torso: [[-10, -161], [-24, -150], [-30, -128], [-28, -98], [-22, -66], [-23, -36], [-27, -30], [0, -32], [22, -30], [22, -28], [19, -60], [25, -94], [29, -122], [22, -148], [8, -161]],
      pants: [[-24, -42], [0, -44], [21, -40], [23, -10], [21, 8], [4, 14], [-14, 12], [-25, 4], [-27, -16]],
      collar: [[4, -160], [18, -146], [20, -158]],
      farBehind: true,
    },
  };

  // Angles: 0 points down, +90 points to the viewer's right; [bone, child bone] in absolute degrees.
  const POSE = {
    stand: {
      front: { tilt: 0, head: 0, armN: [-9, -4], armF: [9, 4], legN: [-2, 0], legF: [2, 0] },
      three_quarter: { tilt: 0, head: 0, armN: [-8, 0], armF: [8, 14], legN: [-3, 0], legF: [4, 1] },
      side: { tilt: 0, head: 0, armN: [5, 22], armF: [-9, -4], legN: [3, 0], legF: [-3, -1] },
    },
    float: {
      front: { tilt: -5, head: -6, armN: [-104, -138], armF: [100, 128], legN: [-20, 6], legF: [12, 58] },
      three_quarter: { tilt: 9, head: 6, armN: [-112, -146], armF: [108, 138], legN: [-26, 12], legF: [20, 68] },
      side: { tilt: 26, head: -14, armN: [136, 104], armF: [-148, -118], legN: [32, -24], legF: [-18, -70] },
    },
    stretch: {
      front: { tilt: 0, head: 0, armN: [-168, -176], armF: [168, 176], legN: [-3, -1], legF: [3, 1] },
      three_quarter: { tilt: 0, head: 4, armN: [-170, -178], armF: [164, 172], legN: [-3, 0], legF: [4, 2] },
      side: { tilt: 0, head: 6, armN: [172, 178], armF: [-176, -178], legN: [3, 0], legF: [-3, -1] },
    },
  };

  const ARM = [68, 60], LEG = [96, 84];

  function ring(A, d, r, color, look) {
    return part(capsule(add(A, d, -3), add(A, d, 3), r, r), color, look, { s: 2 });
  }

  function arm(sh, ang, look, base, o) {
    const el = add(sh, dirv(ang[0]), ARM[0]);
    const wr = add(el, dirv(ang[1]), ARM[1]);
    const d = dirv(ang[1]), d0 = dirv(ang[0]);
    const c = o.costume, pad = c ? c.pad : 0;
    let s = part(capsule(el, wr, 11.5 + pad, 10 + pad), base, look, { s: 4 });
    s += part(capsule(sh, el, 13 + pad, 11.5 + pad), base, look, { s: 4 });
    if (c) {
      const rc = o.dark ? shade(c.ring, -0.18) : c.ring;
      s += ring(el, d, 12 + pad, rc, look);
      s += ring(add(wr, d, -4), d, 11.5 + pad, rc, look);
    } else {
      s += part(capsule(add(wr, d, -7), add(wr, d, -2), 11, 11), shade(base, -0.12), look, { s: 2, rim: false });
    }
    // mitten hand (a glove in costume) with thumb toward the body's front
    const hand = c ? (o.dark ? shade(c.glove, -0.18) : c.glove) : look.skin;
    const k = c ? 1.18 : 1;
    const hc = add(wr, d, 9 * k), rot = Math.atan2(d[1], d[0]) * 180 / Math.PI;
    const thumbSide = o.thumb ?? 1;
    const tc = add(add(wr, d, 6 * k), [-d[1] * thumbSide, d[0] * thumbSide], 9 * k);
    s += part(ellipseAt(tc, 5 * k, 7 * k, rot + 30 * thumbSide), shade(hand, -0.06), look, { s: 2, rim: false });
    s += part(ellipseAt(hc, 12 * k, 10 * k, rot), hand, look, { s: 3 });
    if (o.watch) {
      const wc = add(wr, d, c ? -14 : -11), face = add(wc, [-d[1] * o.watchSide, d[0] * o.watchSide], 4 + pad);
      s += part(capsule(add(wc, d, -2.5), add(wc, d, 2.5), 11 + pad, 11 + pad), shade(look.gold, -0.3), look, { s: 1.5, rim: false });
      s += part(ellipseAt(face, 6.5, 6.5), look.gold, look, { s: 1.5 });
      s += `<circle cx="${f(face[0])}" cy="${f(face[1])}" r="4.2" fill="${look.watchFace}"/>`;
      s += `<path d="M${f(face[0])},${f(face[1])}l0,-3M${f(face[0])},${f(face[1])}l2.2,1" stroke="${shade(look.gold, -0.55)}" stroke-width="1.1" stroke-linecap="round"/>`;
    }
    return s;
  }

  function leg(hip, ang, look, o) {
    const kn = add(hip, dirv(ang[0]), LEG[0]);
    const an = add(kn, dirv(ang[1]), LEG[1]);
    const d = dirv(ang[1]);
    const c = o.costume, pad = c ? c.pad : 0;
    const pantsBase = c ? c.suit : look.pants;
    const pants = o.dark ? shade(pantsBase, -0.18) : pantsBase;
    let s = part(capsule(kn, an, 14.5 + pad, 12 + pad), pants, look, { s: 4 });
    s += part(capsule(hip, kn, 19 + pad, 14.5 + pad), pants, look, { s: 4, rimExclude: o.block });
    if (c) s += ring(kn, d, 15 + pad, o.dark ? shade(c.ring, -0.18) : c.ring, look);
    const shoeBase = c ? c.boot : look.shoe;
    const shoe = o.dark ? shade(shoeBase, -0.18) : shoeBase;
    const bk = c ? 1.22 : 1;
    if (o.view === 'front') {
      const c = add(an, d, 8 * bk);
      const rot = Math.atan2(d[1], d[0]) * 180 / Math.PI - 90;
      s += part(ellipseAt(add(c, [o.side * 3, 0]), 15 * bk, 11 * bk, rot), shoe, look, { s: 3 });
    } else {
      const fd = [d[1], -d[0]];
      const fc = add(add(an, d, 6 * bk), fd, 9);
      const rot = Math.atan2(fd[1], fd[0]) * 180 / Math.PI;
      s += part(ellipseAt(fc, 21 * bk, 10.5 * bk, rot), shoe, look, { s: 3 });
      s += `<path d="${capsule(add(add(fc, d, 8 * bk), fd, -16 * bk), add(add(fc, d, 8 * bk), fd, 16 * bk), 2.2 * bk, 2.2 * bk)}" fill="${shade(shoe, -0.35)}"/>`;
    }
    return s;
  }

  function eggHead(c, rx, ry, view) {
    const pts = [];
    const n = 20;
    for (let i = 0; i < n; i++) {
      const t = (i / n) * Math.PI * 2;
      let x = Math.sin(t), y = -Math.cos(t);
      const jaw = y > 0 ? 1 - 0.16 * y : 1;
      let px = c[0] + rx * x * jaw, py = c[1] + ry * y;
      if (view === 'side' && x > 0) px += 4 * Math.max(0, y + 0.1); // chin forward
      if (view === 'side' && x < 0) px -= 3; // back of skull
      pts.push([px, py]);
    }
    return smooth(pts);
  }

  function eye(c, rx, ry, look, mood) {
    let s = `<ellipse cx="${f(c[0])}" cy="${f(c[1])}" rx="${rx}" ry="${ry}" fill="${look.ink}"/>`;
    s += `<circle cx="${f(c[0] + rx * 0.35)}" cy="${f(c[1] - ry * 0.4)}" r="${f(rx * 0.38)}" fill="#fff"/>`;
    return s;
  }

  function head(view, look) {
    const V = VIEW[view], c = V.head, rx = 41, ry = 47;
    const skin = look.skin, hairC = look.hair;
    let back = '', front = '';
    const face = view === 'side'
      ? smooth(translate([[0, -47], [24, -41], [37, -22], [40, -6], [47, 7], [41, 14], [41, 20], [38, 25], [37, 33], [27, 42], [8, 45], [-14, 40], [-33, 24], [-40, 0], [-36, -26], [-20, -42]], c[0], c[1]))
      : eggHead(c, rx, ry, view);
    const stroke = (d, w, col) => `<path d="${d}" fill="none" stroke="${col}" stroke-width="${w}" stroke-linecap="round" stroke-linejoin="round"/>`;
    const brow = look.ink;
    if (view === 'front') {
      back += part(ellipseAt([c[0] - 40, c[1] + 6], 7.5, 10.5), skin, look, { s: 2 });
      back += part(ellipseAt([c[0] + 40, c[1] + 6], 7.5, 10.5), skin, look, { s: 2 });
      // back hair volume
      back += part(smooth(translate([[-46, 6], [-48, -24], [-36, -48], [0, -60], [36, -48], [48, -24], [46, 6], [30, -10], [-30, -10]], c[0], c[1])), hairC, look, { s: 4, rim: false });
      front += part(face, skin, look, { s: 7 });
      front += `<ellipse cx="${c[0] - 22}" cy="${c[1] + 17}" rx="7" ry="4" fill="${look.blush}" opacity="0.45"/>`;
      front += `<ellipse cx="${c[0] + 22}" cy="${c[1] + 17}" rx="7" ry="4" fill="${look.blush}" opacity="0.45"/>`;
      front += eye([c[0] - 15, c[1] + 4], 4.6, 6.2, look) + eye([c[0] + 15, c[1] + 4], 4.6, 6.2, look);
      front += stroke(`M${c[0] - 22},${c[1] - 9}q7,-5 13,-1`, 3, brow) + stroke(`M${c[0] + 22},${c[1] - 9}q-7,-5 -13,-1`, 3, brow);
      front += stroke(`M${c[0] - 2},${c[1] + 13}q2,3 4,0`, 2, shade(skin, -0.3));
      front += stroke(`M${c[0] - 8},${c[1] + 23}q8,7 16,0`, 2.6, look.mouth);
      front += part(smooth(translate([[-43, 0], [-45, -22], [-36, -44], [-14, -55], [10, -55], [32, -46], [44, -26], [44, -4], [38, -16], [30, -26], [14, -28], [0, -24], [-14, -30], [-28, -24], [-36, -12]], c[0], c[1])), hairC, look, { s: 4 });
    } else if (view === 'three_quarter') {
      back += part(smooth(translate([[-44, 14], [-48, -20], [-38, -46], [-8, -60], [24, -54], [42, -34], [44, -10], [20, -20], [-20, -8], [-34, 20]], c[0], c[1])), hairC, look, { s: 4, rim: false });
      front += part(face, skin, look, { s: 7 });
      front += part(ellipseAt([c[0] - 26, c[1] + 6], 7.5, 10.5), skin, look, { s: 2 });
      front += stroke(`M${c[0] - 27},${c[1] + 2}q3,4 0,8`, 1.8, shade(skin, -0.28));
      front += `<ellipse cx="${c[0] - 6}" cy="${c[1] + 17}" rx="7" ry="4" fill="${look.blush}" opacity="0.45"/>`;
      front += `<ellipse cx="${c[0] + 32}" cy="${c[1] + 17}" rx="4.5" ry="3.6" fill="${look.blush}" opacity="0.45"/>`;
      front += eye([c[0] + 4, c[1] + 4], 4.5, 6.2, look) + eye([c[0] + 27, c[1] + 4], 3.8, 6, look);
      front += stroke(`M${c[0] - 3},${c[1] - 9}q7,-5 13,-1`, 3, brow) + stroke(`M${c[0] + 21},${c[1] - 10}q6,-4 11,0`, 2.8, brow);
      front += stroke(`M${c[0] + 17},${c[1] + 10}q4,4 -1,7`, 2, shade(skin, -0.3));
      front += stroke(`M${c[0] + 8},${c[1] + 24}q7,6 14,0`, 2.6, look.mouth);
      front += part(smooth(translate([[-40, 4], [-44, -24], [-30, -46], [-6, -56], [20, -54], [38, -42], [44, -22], [42, -6], [34, -18], [22, -26], [8, -24], [-6, -28], [-20, -22], [-28, -6], [-32, 8]], c[0], c[1])), hairC, look, { s: 4 });
    } else {
      front += part(face, skin, look, { s: 7 });
      front += `<ellipse cx="${c[0] + 20}" cy="${c[1] + 18}" rx="6" ry="4" fill="${look.blush}" opacity="0.45"/>`;
      front += eye([c[0] + 25, c[1] + 3], 3.8, 6.2, look);
      front += stroke(`M${c[0] + 18},${c[1] - 10}q7,-5 13,0`, 3, brow);
      front += stroke(`M${c[0] + 31},${c[1] + 24}q4,2 8,-1`, 2.6, look.mouth);
      front += part(smooth(translate([[-42, 26], [-48, -6], [-42, -36], [-18, -54], [10, -56], [32, -46], [40, -28], [38, -16], [26, -24], [10, -24], [-4, -18], [-12, -4], [-20, 14], [-28, 30]], c[0], c[1])), hairC, look, { s: 4 });
      front += part(ellipseAt([c[0] - 6, c[1] + 8], 7.5, 10.5), skin, look, { s: 2, rim: false });
      front += stroke(`M${c[0] - 7},${c[1] + 4}q3,4 0,8`, 1.8, shade(skin, -0.28));
    }
    return { back, front };
  }

  // A costume dresses the same bones: it only adds or swaps layers in the slots below.
  const COSTUMES = {
    astronaut: {
      pad: 5, suit: '#F2F5FA', ring: '#91A8C4', glove: '#91A8C4', boot: '#5E7896',
      pack: '#C9D3E2', visor: '#63DCEB', lights: ['#F4C66A', '#63DCEB', '#77C9A5'],
      // backpack box per view: [x, y, w, h], drawn behind the torso
      packBox: { front: [-58, -168, 116, 118], three_quarter: [-70, -166, 66, 118], side: [-66, -164, 44, 116] },
      panel: { front: [-20, -118, 40, 28], three_quarter: [-2, -118, 30, 28], side: [8, -118, 14, 26] },
    },
  };

  function puff(pts, k, cx, cy) {
    return pts.map(([x, y]) => [cx + (x - cx) * k, cy + (y - cy) * k]);
  }

  function roundRect(x, y, w, h, r) {
    return `M${x + r},${y}h${w - 2 * r}a${r},${r} 0 0 1 ${r},${r}v${h - 2 * r}a${r},${r} 0 0 1 ${-r},${r}h${-(w - 2 * r)}a${r},${r} 0 0 1 ${-r},${-r}v${-(h - 2 * r)}a${r},${r} 0 0 1 ${r},${-r}Z`;
  }

  function helmet(view, V, look, C) {
    const c = V.head, R = 64;
    const cx = c[0] + (view === 'side' ? 4 : view === 'three_quarter' ? 3 : 0), cy = c[1] - 2;
    const back = `<circle cx="${cx}" cy="${cy}" r="${R}" fill="${shade(C.visor, -0.75)}" opacity="0.55"/>`;
    let front = `<circle cx="${cx}" cy="${cy}" r="${R}" fill="${C.visor}" opacity="0.14"/>`;
    front += `<path d="M${cx - R * 0.62},${cy - R * 0.45}A${R * 0.78},${R * 0.78} 0 0 1 ${cx + R * 0.1},${cy - R * 0.76}" fill="none" stroke="#FFFFFF" stroke-width="7" stroke-linecap="round" opacity="0.55"/>`;
    front += `<circle cx="${cx + R * 0.48}" cy="${cy - R * 0.5}" r="4" fill="#FFFFFF" opacity="0.6"/>`;
    const ringD = `M${cx - R},${cy}A${R},${R} 0 1 1 ${cx + R},${cy}A${R},${R} 0 1 1 ${cx - R},${cy}ZM${cx - R + 8},${cy}A${R - 8},${R - 8} 0 1 0 ${cx + R - 8},${cy}A${R - 8},${R - 8} 0 1 0 ${cx - R + 8},${cy}Z`;
    front += part(ringD, C.suit, look, { s: 3 });
    return { back, front };
  }

  function person(view, poseName, look, opts = {}) {
    const V = VIEW[view], P = POSE[poseName][view];
    const C = opts.costume ? COSTUMES[opts.costume] : null;
    const top = C ? C.suit : look.top;
    const farLook = shade(top, -0.18);
    const neck = part(capsule(V.neck, add(V.neck, [V.head[0] - V.neck[0], -26]), 12, 12), shade(look.skin, -0.12), look, { s: 3, rim: false });
    const torsoPts = C ? puff(V.torso, 1.1, V.neck[0], -70) : V.torso;
    const torso = part(smooth(torsoPts), top, look, { s: 9 });
    const collar = C
      ? part(ellipseAt([V.neck[0] + (view === 'front' ? 0 : 4), V.neck[1] - 6], view === 'side' ? 30 : 40, 13), C.ring, look, { s: 3 })
      : `<path d="${smooth(V.collar, 0.6)}" fill="${shade(look.top, -0.3)}"/>`;
    const pantsPts = C ? puff(V.pants, 1.1, 0, -10) : V.pants;
    const pantsD = smooth(pantsPts);
    const pants = C
      ? part(pantsD, C.suit, look, { s: 7 }) + part(roundRect(pantsPts[pantsPts.length - 1][0] + 1, -48, pantsPts[3][0] - pantsPts[pantsPts.length - 1][0] - 2, 10, 5), C.ring, look, { s: 2 })
      : part(pantsD, look.pants, look, { s: 7 }) +
        `<path d="M${V.pants[V.pants.length - 1][0] + 3},${-36}Q0,${-33} ${V.pants[3][0] - 3},${-36}" fill="none" stroke="${shade(look.pants, -0.3)}" stroke-width="4" stroke-linecap="round"/>`;
    let extra = '';
    if (C) {
      const [px, py, pw, ph] = C.panel[view];
      extra += part(roundRect(px, py, pw, ph, 5), C.pack, look, { s: 2 });
      const n = view === 'side' ? 1 : 3;
      for (let i = 0; i < n; i++) extra += `<circle cx="${px + (pw / (n + 1)) * (i + 1)}" cy="${py + ph / 2}" r="3.6" fill="${C.lights[i]}"/>`;
    }
    const backpack = C ? (() => { const [x, y, w, hh] = C.packBox[view]; return part(roundRect(x, y, w, hh, 16), C.pack, look, { s: 6 }); })() : '';
    const h = head(view, look);
    const hm = C ? helmet(view, V, look, C) : { back: '', front: '' };
    const rot = `rotate(${P.head} ${V.neck[0]} ${V.neck[1]})`;
    const headBack = `<g transform="${rot}">${hm.back}${h.back}</g>`;
    const headFront = `<g transform="${rot}">${neck}${h.front}${hm.front}</g>`;
    const armO = { costume: C };
    let s = '';
    if (view === 'front') {
      s += backpack + headBack + torso + pants + extra;
      s += leg(V.hipF, P.legF, look, { view, side: 1, block: pantsD, costume: C }) + leg(V.hipN, P.legN, look, { view, side: -1, block: pantsD, costume: C });
      s += arm(V.shF, P.armF, look, top, { ...armO, thumb: -1 }) + arm(V.shN, P.armN, look, top, { ...armO, thumb: 1, watch: opts.watch, watchSide: 1 });
      s += headFront + collar;
    } else {
      s += arm(V.shF, P.armF, look, farLook, { ...armO, thumb: 1, dark: true });
      s += leg(V.hipF, P.legF, look, { view, dark: true, block: pantsD, costume: C });
      s += backpack + headBack + torso + pants + extra;
      s += leg(V.hipN, P.legN, look, { view, block: pantsD, costume: C });
      s += headFront + collar;
      s += arm(V.shN, P.armN, look, top, { ...armO, thumb: -1, watch: opts.watch, watchSide: -1 });
    }
    let tf = `rotate(${P.tilt} 0 -60)`;
    if (opts.stretch) tf = `translate(0 -80) scale(${opts.stretch[0]} ${opts.stretch[1]}) translate(0 80) ` + tf;
    return `<g transform="${tf}">${s}</g>`;
  }

  window.HumanKit = { person, shade, mix };
})();
