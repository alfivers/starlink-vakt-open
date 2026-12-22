// Starlink-vakt 0.8.6: nissen flyr over bildet på forsiden innimellom, fra 22. til og med 31. desember.
// Tegnes av levende.js i samme lerret som resten, bak linja, ringene og teksten.
'use strict';
(function () {
  var FART = 78, neste = 0, x = null, dryss = [], rnd = Math.random; // piksler i sekundet
  function jul(d) { return d.getMonth() === 11 && d.getDate() >= 22; }

  function strek(g, p, farge, b) { g.strokeStyle = farge; g.lineWidth = b; g.beginPath(); g.moveTo(p[0], p[1]); for (var i = 2; i < p.length; i += 2) g.lineTo(p[i], p[i + 1]); g.stroke(); }
  function flate(g, farge, d) { g.fillStyle = farge; g.fill(new Path2D(d)); }

  // Ett reinsdyr, sett fra siden, med nesa mot høyre. fase er hvor i spranget det er.
  function rein(g, fase, forst) {
    var s = Math.sin(fase), brun = '#b98a5e', mork = '#7d5a3b';
    strek(g, [-8, 3, -12 - s * 4, 9, -15 - s * 5, 15], mork, 1.7); strek(g, [8, 3, 13 + s * 4, 8, 17 + s * 5, 12], mork, 1.7);
    flate(g, brun, 'M-12 -3C-10 -8 5 -7 10 -5L15 -13L20 -11L15 0C11 6 -8 6 -11 3Z');
    strek(g, [-7, 3, -9 + s * 4, 10, -12 + s * 5, 16], brun, 1.9); strek(g, [9, 3, 12 - s * 4, 9, 15 - s * 5, 14], brun, 1.9);
    flate(g, brun, 'M14 -12C14 -17 20 -18 22 -16L28 -13C29 -11 27 -10 25 -10L18 -9Z'); // hodet
    flate(g, '#f1e4d3', 'M-12 -4L-16 -7L-13 -1Z'); // halen
    strek(g, [17, -16, 14, -22, 9, -25], '#ead9bf', 1.3); strek(g, [15, -20, 17, -26], '#ead9bf', 1.3); strek(g, [12, -23, 12, -28], '#ead9bf', 1.3);
    strek(g, [19, -16, 20, -23, 24, -27], '#ead9bf', 1.3); strek(g, [20, -21, 25, -22], '#ead9bf', 1.3);
    g.fillStyle = '#1b1410'; g.beginPath(); g.arc(21, -14, 0.9, 0, 6.2832); g.fill();
    if (forst) { g.fillStyle = 'rgba(255,70,60,.28)'; g.beginPath(); g.arc(28, -12, 6, 0, 6.2832); g.fill(); }
    g.fillStyle = forst ? '#ff4a3d' : '#2a1d14'; g.beginPath(); g.arc(28, -12, forst ? 2.2 : 1.2, 0, 6.2832); g.fill();
    strek(g, [9, -6, 11, 3], '#e2463b', 1.8); // selen
  }

  function slede(g) {
    strek(g, [-25, 15, 14, 15, 21, 12, 23, 7], '#f2c14e', 2); strek(g, [-14, 9, -14, 15], '#f2c14e', 1.5); strek(g, [8, 9, 8, 15], '#f2c14e', 1.5);
    flate(g, '#8a6a3c', 'M-22 -4C-28 -18 -10 -23 -6 -12L-5 -2Z'); // sekken
    flate(g, '#d9b36b', 'M-19 -5C-23 -16 -11 -19 -8 -11L-8 -3Z');
    flate(g, '#d7322a', 'M-7 0C-8 -11 -3 -15 2 -15C8 -15 10 -8 9 0Z'); // nissen
    strek(g, [4, -9, 12, -7], '#d7322a', 4); g.fillStyle = '#fff'; g.beginPath(); g.arc(13, -7, 1.9, 0, 6.2832); g.fill();
    g.fillStyle = '#f3c7a5'; g.beginPath(); g.arc(4, -19, 4.4, 0, 6.2832); g.fill();
    flate(g, '#fff', 'M0 -18C0 -10 5 -9 9 -13L9 -17C6 -15 4 -16 3 -19Z'); // skjegget
    flate(g, '#d7322a', 'M-1 -21C0 -30 -6 -29 -10 -24C-6 -34 6 -32 9 -22Z'); strek(g, [-1, -21, 9, -21.5], '#fff', 2.6);
    g.fillStyle = '#fff'; g.beginPath(); g.arc(-10, -24, 2.1, 0, 6.2832); g.fill();
    flate(g, '#b3201c', 'M-26 -7C-22 -3 -10 -3 0 -3L12 -3C15 -3 17 -7 19 -8C22 2 16 10 8 10L-17 10C-25 9 -27 0 -26 -7Z'); // sleden
    strek(g, [-26, -7, -20, -3, 11, -3, 19, -8], '#f2c14e', 1.8);
  }

  // g er lerretet, t er tiden og dt er tiden siden forrige bilde, begge i millisekunder.
  function tegn(g, W, H, t, dt) {
    if (!neste) neste = t + 6000; // den første turen kommer kort tid etter at vinduet åpnes
    if (x === null) { if (t < neste || !jul(new Date())) return; x = 0; dryss = []; }
    var st = W < 600 ? 0.72 : W < 900 ? 0.9 : 1.1, lengde = 210 * st, bane = function (p) { return H * (W < 600 ? 0.57 : 0.53) + Math.sin(p / 150) * 16 - Math.sin(Math.min(1, Math.max(0, p / W)) * Math.PI) * 26; };
    x += FART * dt / 1000;
    if (x > W + lengde + 60) { x = null; neste = t + 90000 + rnd() * 90000; return; } // så går det halvannet til tre minutter
    var bak = x - lengde + 30 * st, i, p;
    g.save(); g.lineCap = 'round'; g.lineJoin = 'round';
    if (rnd() < 0.5) dryss.push({ x: bak - 28 * st, y: bane(bak) + 8 * st + rnd() * 8, a: 1, r: 0.6 + rnd() * 1.3 });
    dryss = dryss.filter(function (q) { q.a -= dt / 1900; q.y += dt * 0.011; return q.a > 0; });
    dryss.forEach(function (q) { g.fillStyle = 'rgba(255,221,140,' + q.a * 0.85 + ')'; g.beginPath(); g.arc(q.x, q.y, q.r, 0, 6.2832); g.fill(); });
    var plass = [x - 28 * st, x - 78 * st, x - 128 * st];
    g.strokeStyle = 'rgba(242,193,78,.75)'; g.lineWidth = 1.1; g.beginPath(); g.moveTo(bak + 19 * st, bane(bak) - 4 * st);
    for (i = 2; i >= 0; i--) g.lineTo(plass[i] + 10 * st, bane(plass[i]) - 1 * st);
    g.stroke();
    function sett(px, f) { g.save(); g.translate(px, bane(px)); g.rotate(Math.atan2(bane(px + 4) - bane(px - 4), 8)); g.scale(st, st); f(); g.restore(); }
    sett(bak, function () { slede(g); });
    for (i = 2; i >= 0; i--) { p = plass[i]; sett(p, (function (n) { return function () { rein(g, t / 130 + n * 1.3, n === 0); }; })(i)); }
    g.restore();
  }
  window.juleScene = { tegn: tegn, jul: jul };
})();
