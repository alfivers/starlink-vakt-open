// Starlink-vakt 0.8.6: snø, regn, sludd og vind over bildet på forsiden, når Meteorologisk institutt melder det.
// Tegnes av levende.js i samme lerret og samme takt som resten, bak linja, ringene og teksten.
'use strict';
(function () {
  var VIND = 8; // m/s. Frisk bris: herfra tegnes selve vinden
  var naa = null, biter = [], drag = [], bredde = 0, hoyde = 0, rnd = Math.random;

  // x er én time med vær: { t, sym, vind, retning }. For gammelt vær vises ikke.
  function sett(x) {
    var ny = null;
    if (x && (!x.t || Date.now() / 1000 - x.t < 3 * 3600)) {
      var y = String(x.sym || ''), slag = /snow/.test(y) ? 'sno' : /sleet/.test(y) ? 'sludd' : /rain/.test(y) ? 'regn' : '', v = Math.max(0, Math.min(25, x.vind || 0));
      // Retningen er der vinden kommer fra. Vestavind (270 grader) blåser mot høyre i bildet.
      var side = x.retning != null && Math.sin(x.retning * Math.PI / 180) > 0 ? -1 : 1;
      if (slag || v >= VIND) ny = { slag: slag, styrke: /heavy/.test(y) ? 1.7 : /light/.test(y) ? 0.55 : 1, vind: v, side: side };
    }
    if (JSON.stringify(ny) !== JSON.stringify(naa)) { naa = ny; bredde = 0; }
  }

  function fyll(W, H) {
    bredde = W; hoyde = H; biter = []; drag = []; var i;
    var ant = naa.slag ? Math.round(Math.min(1, W / 1100) * (naa.slag === 'regn' ? 95 : 150) * naa.styrke) : 0;
    for (i = 0; i < ant; i++) { var d = rnd(); biter.push({ x: rnd() * W, y: rnd() * H, d: d, f: rnd() * 6.3, sno: naa.slag === 'sno' || naa.slag === 'sludd' && i % 2 === 0 }); }
    var n = naa.vind >= VIND ? Math.round((3 + (naa.vind - VIND) * 0.6) * Math.min(1, W / 700 + 0.2)) : 0;
    for (i = 0; i < n; i++) drag.push({ x: rnd() * (W + 300) - 150, y: H * (0.08 + rnd() * 0.75), l: 90 + rnd() * 130, d: 0.6 + rnd() * 0.8, b: 6 + rnd() * 12 });
  }

  // g er lerretet, t er tiden og dt er tiden siden forrige bilde, begge i millisekunder.
  function tegn(g, W, H, t, dt) {
    if (!naa) return;
    if (W !== bredde || H !== hoyde) fyll(W, H);
    var s = dt / 1000, lag, p, i, vx, vy;
    g.save(); g.lineCap = 'round';
    for (lag = 0; lag < 3; lag++) { // tre lag: langt borte, midt i og nær
      var sno = new Path2D(), regn = new Path2D(), harSno = false, harRegn = false;
      for (i = 0; i < biter.length; i++) {
        p = biter[i]; if (Math.floor(p.d * 3) !== lag) continue;
        if (p.sno) { vy = 26 + p.d * 44; vx = naa.side * naa.vind * (5 + p.d * 7) + Math.sin(t / 1400 + p.f) * 11; }
        else { vy = 430 + p.d * 330; vx = naa.side * naa.vind * (11 + p.d * 9); }
        p.x += vx * s; p.y += vy * s;
        if (p.y > H + 12) { p.y = -12; p.x = rnd() * W; }
        if (p.x > W + 12) p.x = -12; else if (p.x < -12) p.x = W + 12;
        if (p.sno) { var r = 0.9 + p.d * 1.9; sno.moveTo(p.x + r, p.y); sno.arc(p.x, p.y, r, 0, 6.2832); harSno = true; }
        else { regn.moveTo(p.x, p.y); regn.lineTo(p.x - vx * 0.026, p.y - vy * 0.026); harRegn = true; }
      }
      if (harSno) { g.fillStyle = 'rgba(240,247,255,' + (0.36 + lag * 0.17) + ')'; g.fill(sno); }
      if (harRegn) { g.strokeStyle = 'rgba(178,212,245,' + (0.2 + lag * 0.12) + ')'; g.lineWidth = 0.9 + lag * 0.35; g.stroke(regn); }
    }
    drag.forEach(function (q) {
      q.x += naa.side * (90 + naa.vind * 22) * q.d * s;
      if (naa.side > 0 ? q.x - q.l > W + 40 : q.x + q.l < -40) { q.x = naa.side > 0 ? -40 : W + 40; q.y = H * (0.08 + rnd() * 0.75); }
      var bak = q.x - naa.side * q.l, gr = g.createLinearGradient(bak, 0, q.x, 0);
      gr.addColorStop(0, 'rgba(214,232,250,0)'); gr.addColorStop(0.7, 'rgba(214,232,250,.34)'); gr.addColorStop(1, 'rgba(214,232,250,0)');
      g.strokeStyle = gr; g.lineWidth = 1.4; g.beginPath(); g.moveTo(bak, q.y); g.bezierCurveTo(bak + naa.side * q.l * 0.35, q.y - q.b, bak + naa.side * q.l * 0.65, q.y + q.b, q.x, q.y); g.stroke();
    });
    // Tynnes ut bak overskriften og værtallene, så teksten er like lett å lese
    g.globalCompositeOperation = 'destination-out';
    [[0, 90, Math.min(W * 0.52, 470)], [W, 60, Math.min(W * 0.42, 320)]].forEach(function (o) {
      var d = g.createRadialGradient(o[0], o[1], 0, o[0], o[1], o[2]); d.addColorStop(0, 'rgba(0,0,0,.8)'); d.addColorStop(0.65, 'rgba(0,0,0,.6)'); d.addColorStop(1, 'rgba(0,0,0,0)');
      g.fillStyle = d; g.fillRect(o[0] - o[2], o[1] - o[2], o[2] * 2, o[2] * 2);
    });
    g.restore();
  }
  window.vaerScene = { sett: sett, tegn: tegn };
})();
