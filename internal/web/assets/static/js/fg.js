/* Foreground silhouettes after the reference: a tree framing the right, leaves hanging in from the top left,
   a bush on the left, tall grass with flowers, seed heads and dandelion puffs, and the fox on a small rise.
   Drawn once per size into a canvas; the shader adds light, rim and glow. */
function drawForeground(cv, W, H, opts = {}) {
  const ctx = cv.getContext('2d');
  cv.width = W; cv.height = H;
  ctx.clearRect(0, 0, W, H);
  let seed = opts.seed || 7;
  const rnd = () => { seed = (seed * 16807) % 2147483647; return (seed - 1) / 2147483646 };
  const R = (a, b) => a + (b - a) * rnd();
  const S = Math.max(W, H) / 1450;                  // size unit: leaves and blades keep their size on phones and wide screens
  const portrait = W / H < .8;

  const leaf = (x, y, len, wid, ang, col) => {
    ctx.save(); ctx.translate(x, y); ctx.rotate(ang); ctx.fillStyle = col;
    ctx.beginPath(); ctx.moveTo(0, 0);
    ctx.bezierCurveTo(len * .28, -wid, len * .72, -wid * .75, len, 0);
    ctx.bezierCurveTo(len * .72, wid * .75, len * .28, wid, 0, 0);
    ctx.fill(); ctx.restore();
  };
  const branch = (pts, w0, w1, col) => {        // a tapered branch through points
    ctx.fillStyle = col;
    const n = pts.length, L = [], Rt = [];
    for (let i = 0; i < n; i++) {
      const a = pts[Math.max(0, i - 1)], b = pts[Math.min(n - 1, i + 1)];
      const dx = b[0] - a[0], dy = b[1] - a[1], d = Math.hypot(dx, dy) || 1;
      const w = (w0 + (w1 - w0) * i / (n - 1)) / 2;
      L.push([pts[i][0] - dy / d * w, pts[i][1] + dx / d * w]); Rt.push([pts[i][0] + dy / d * w, pts[i][1] - dx / d * w]);
    }
    ctx.beginPath(); ctx.moveTo(...L[0]);
    for (let i = 1; i < n; i++) ctx.lineTo(...L[i]);
    for (let i = n - 1; i >= 0; i--) ctx.lineTo(...Rt[i]);
    ctx.closePath(); ctx.fill();
  };
  const curve = (x0, y0, x1, y1, bend, steps = 10) => {
    const out = [];
    for (let i = 0; i <= steps; i++) { const t = i / steps; out.push([x0 + (x1 - x0) * t + Math.sin(t * Math.PI) * bend, y0 + (y1 - y0) * t]) }
    return out;
  };
  const cluster = (cx, cy, rx, ry, n, size, col, droop = 0) => {
    // dense core so the crown is not see-through, then leaves on the outside for the edge
    ctx.fillStyle = col;
    for (let i = 0; i < n * .25; i++) {
      const a = R(0, 6.283), r = Math.sqrt(rnd()) * .62;
      ctx.beginPath(); ctx.ellipse(cx + Math.cos(a) * rx * r, cy + Math.sin(a) * ry * r, size * R(1.6, 2.6), size * R(1.2, 2), R(0, 3), 0, 6.283); ctx.fill();
    }
    for (let i = 0; i < n; i++) {
      const a = R(0, 6.283), r = Math.pow(rnd(), .45);
      const x = cx + Math.cos(a) * rx * r, y = cy + Math.sin(a) * ry * r;
      const out = Math.atan2(y - cy, x - cx);
      leaf(x, y, size * R(1.4, 2.4), size * R(.45, .7), out + R(-.9, .9) + droop, col);
    }
  };

  /* ---------- far bushes on the left, lighter (farther) ---------- */
  const bushCol = '#2d2757', grassBack = '#231e4b', grassFront = '#17143a', treeCol = '#151232';
  const bushes = portrait ? [[.02, .78, .16, .13]] : [[.0, .7, .1, .16], [.07, .78, .09, .1], [.95, .8, .07, .09]];
  for (const [bx, by, brx, bry] of bushes) cluster(bx * W, by * H, brx * W, bry * H, 900 * (brx * bry / .016), 7 * S, bushCol);

  /* ---------- the tree on the right ---------- */
  const tx = (portrait ? .9 : .87) * W;
  const trunk = curve(tx + 20 * S, H + 10, tx - 6 * S, H * .3, -30 * S, 18).map(([x, y], i) => [x + Math.sin(i * .9) * 5 * S, y]);
  branch(trunk, 66 * S, 24 * S, treeCol);
  for (const s of [-1, 1]) branch(curve(tx + 20 * S, H - 40 * S, tx + 20 * S + s * 60 * S, H + 10, 10 * S, 6), 22 * S, 8 * S, treeCol);
  const limbs = [
    [[tx - 4 * S, H * .52], [tx - 70 * S, H * .45], [tx - 150 * S, H * .40], [tx - 210 * S, H * .38]],
    [[tx - 4 * S, H * .40], [tx + 40 * S, H * .30], [tx + 110 * S, H * .24]],
    [[tx - 6 * S, H * .34], [tx - 40 * S, H * .22], [tx - 60 * S, H * .1]],
    [[tx - 2 * S, H * .36], [tx + 20 * S, H * .16], [tx + 60 * S, H * .02]],
    [[tx - 4 * S, H * .46], [tx - 60 * S, H * .3], [tx - 120 * S, H * .26]],
    [[tx - 2 * S, H * .44], [tx + 50 * S, H * .38], [tx + 120 * S, H * .36]]];
  for (const l of limbs) {
    const [a0, a1] = [l[0], l[l.length - 1]];
    const pts = curve(a0[0], a0[1], a1[0], a1[1], R(-30, 30) * S, 12);
    branch(pts, 18 * S, 4 * S, treeCol);
    for (let k = 4; k < pts.length - 1; k += 3) {          // twigs
      const [px, py] = pts[k], ang = R(-2.6, -.5), len = R(30, 70) * S;
      branch(curve(px, py, px + Math.cos(ang) * len, py + Math.sin(ang) * len, R(-10, 10) * S, 6), 5 * S, 1.5 * S, treeCol);
      if (!portrait) cluster(px + Math.cos(ang) * len, py + Math.sin(ang) * len, 34 * S, 24 * S, 160, 6.2 * S, treeCol, .5);
    }
  }
  const crown = portrait ? [[.86, .12, .22, .12], [.98, .2, .14, .1], [.75, .22, .12, .07]] :
    [[.86, .14, .12, .16], [.95, .24, .09, .12], [.79, .28, .08, .08], [.73, .36, .06, .05], [.93, .05, .1, .09], [.82, .02, .07, .06]];
  for (const [cx, cy, rx, ry] of crown) cluster(cx * W, cy * H, rx * W, ry * H, 1400 * Math.sqrt(rx * ry / .02), 6.2 * S, treeCol, .5);

  /* ---------- leaves hanging in from the top left ---------- */
  branch([[-20, H * .05], [W * .08, H * .07], [W * .17, H * .05], [W * .25, H * .1]], 16 * S, 3 * S, treeCol);
  const over = portrait ? [[.04, .02, .18, .06], [.2, .06, .1, .04]] : [[.03, .02, .1, .08], [.13, .07, .07, .05], [.22, .11, .05, .035], [.08, .1, .05, .04]];
  for (const [cx, cy, rx, ry] of over) cluster(cx * W, cy * H, rx * W, ry * H, 900 * Math.sqrt(rx * ry / .02), 5.6 * S, treeCol, .9);

  /* ---------- the fox on a small rise ---------- */
  const foxH = (portrait ? .12 : .17) * H, fox = new Path2D(FOX_BODY), tail = new Path2D(FOX_TAIL);
  const fxp = (portrait ? .5 : .57) * W, fyp = H * (portrait ? .965 : .968);
  ctx.save(); ctx.translate(fxp - foxH * .45, fyp - foxH); ctx.scale(foxH / 210, foxH / 210);
  ctx.fillStyle = '#100d26'; ctx.fill(tail); ctx.fill(fox); ctx.restore();

  /* ---------- grass ---------- */
  const blade = (x, base, h, bend, w, col) => {
    ctx.fillStyle = col; ctx.beginPath();
    ctx.moveTo(x - w, base);
    ctx.quadraticCurveTo(x - w * .4 + bend * .35, base - h * .6, x + bend, base - h);
    ctx.quadraticCurveTo(x + w * .4 + bend * .3, base - h * .55, x + w, base);
    ctx.fill();
  };
  const height = x => { const u = x / W; return (portrait ? .13 : .16) * H * (.7 + .8 * Math.pow(Math.abs(u - .5) * 2, 1.6)) };
  for (let pass = 0; pass < 2; pass++) {
    const col = pass ? grassFront : grassBack, clumps = Math.round(W / ((pass ? 16 : 22) * S));
    for (let c = 0; c < clumps; c++) {
      const cx = R(-20, W + 20), ch = height(cx) * R(.55, 1.15) * (pass ? 1 : .8), n = Math.round(R(7, 16));
      for (let i = 0; i < n; i++) {
        const off = R(-1, 1), x = cx + off * 9 * S, hh = ch * R(.45, 1.05);
        blade(x, H + 4, hh, (off * .35 + R(-.18, .18)) * hh, R(1.3, 2.6) * S, col);
      }
    }
    for (let i = 0; i < W / (34 * S); i++) {           // long blades that lean and curl over
      const x = R(-20, W + 20), hh = height(x) * R(.9, 1.45);
      blade(x, H + 4, hh, R(.35, .75) * hh * (rnd() < .5 ? -1 : 1), R(1.6, 2.6) * S, col);
    }
  }
  /* seed heads, sparse, grains only near the top */
  ctx.strokeStyle = grassFront; ctx.fillStyle = grassFront;
  for (let i = 0; i < W / (90 * S); i++) {
    const x = R(0, W), hh = height(x) * R(1.05, 1.5), bend = R(-.15, .4) * hh;
    const pts = curve(x, H + 4, x + bend, H - hh, bend * .3, 16);
    ctx.lineWidth = 1.3 * S; ctx.beginPath(); ctx.moveTo(...pts[0]); for (const p of pts) ctx.lineTo(...p); ctx.stroke();
    for (let k = 10; k < pts.length; k++) {
      if (rnd() < .3) continue;
      const [px, py] = pts[k], side = k % 2 ? 1 : -1;
      leaf(px, py, R(5, 8) * S, 1.8 * S, Math.PI / 2 + side * R(.25, .6) + (bend > 0 ? .4 : -.2), grassFront);
    }
  }
  /* dandelion puffs */
  for (let i = 0; i < (portrait ? 3 : 6); i++) {
    const x = R(.03, .97) * W, hh = height(x) * R(.9, 1.3), r = R(9, 14) * S;
    const pts = curve(x, H + 4, x + R(-12, 12) * S, H - hh, R(-6, 6) * S, 10);
    ctx.lineWidth = 1.3 * S; ctx.beginPath(); ctx.moveTo(...pts[0]); for (const p of pts) ctx.lineTo(...p); ctx.stroke();
    const [cx, cy] = pts[pts.length - 1];
    ctx.lineWidth = .7 * S;
    for (let k = 0; k < 34; k++) { const a = k / 34 * 6.283 + R(-.05, .05); ctx.beginPath(); ctx.moveTo(cx, cy); ctx.lineTo(cx + Math.cos(a) * r, cy + Math.sin(a) * r); ctx.stroke(); ctx.beginPath(); ctx.arc(cx + Math.cos(a) * r, cy + Math.sin(a) * r, .9 * S, 0, 6.283); ctx.fill() }
    ctx.beginPath(); ctx.arc(cx, cy, 2.4 * S, 0, 6.283); ctx.fill();
  }
  /* small flowers on thin stems */
  const petals = ['#f4a7c8', '#ffe3ef', '#d9c4ff', '#ffc9d9', '#fff2f6'];
  for (let i = 0; i < W / 40; i++) {
    const x = R(0, W), hh = height(x) * R(.3, .85), c = petals[Math.floor(R(0, petals.length))];
    const pts = curve(x, H + 4, x + R(-8, 8) * S, H - hh, R(-5, 5) * S, 8);
    ctx.lineWidth = 1.1 * S; ctx.strokeStyle = grassFront; ctx.beginPath(); ctx.moveTo(...pts[0]); for (const p of pts) ctx.lineTo(...p); ctx.stroke();
    const [cx, cy] = pts[pts.length - 1], pr = R(2.4, 3.6) * S, rot = R(0, 1.2);
    for (let k = 0; k < 5; k++) { const a = rot + k / 5 * 6.283; ctx.fillStyle = c; ctx.beginPath(); ctx.ellipse(cx + Math.cos(a) * pr, cy + Math.sin(a) * pr, pr * .95, pr * .6, a, 0, 6.283); ctx.fill() }
    ctx.fillStyle = '#ffcf6b'; ctx.beginPath(); ctx.arc(cx, cy, pr * .55, 0, 6.283); ctx.fill();
  }
  return { fox: [fxp - foxH * .45, fyp - foxH, foxH] };
}
