// Starlink-vakt 0.8.7: himmelen over huset på forsiden, og snøen som legger seg nederst i bildet.
// Sola, månen og månefasen regnes ut på maskinen fra klokka og stedet i innstillingene. Stjernene er pynt.
// Tegnes av levende.js i samme lerret som resten.
'use strict';
(function () {
  var R = Math.PI / 180, E = R * 23.4397, sted = null, sky = 1, sno = 0, maal = 0, stjerner = [], sBredde = 0;
  // Fast tilfeldig rekke, så stjernene står stille fra gang til gang.
  var fro = 7; function rnd() { fro = (fro * 16807) % 2147483647; return fro / 2147483647; }

  // ---------- Hvor sola og månen står (samme formler som i åpne astronomibibliotek, nøyaktig til rundt en grad) ----------
  function ra(l, b) { return Math.atan2(Math.sin(l) * Math.cos(E) - Math.tan(b) * Math.sin(E), Math.cos(l)); }
  function dek(l, b) { return Math.asin(Math.sin(b) * Math.cos(E) + Math.cos(b) * Math.sin(E) * Math.sin(l)); }
  function sol(d) { var m = R * (357.5291 + 0.98560028 * d), l = m + R * (1.9148 * Math.sin(m) + 0.02 * Math.sin(2 * m)) + R * 102.9372 + Math.PI; return { ra: ra(l, 0), dek: dek(l, 0) }; }
  function maane(d) {
    var m = R * (134.963 + 13.064993 * d), f = R * (93.272 + 13.22935 * d), l = R * (218.316 + 13.176396 * d) + R * 6.289 * Math.sin(m), b = R * 5.128 * Math.sin(f);
    return { ra: ra(l, b), dek: dek(l, b), km: 385001 - 20905 * Math.cos(m) };
  }
  // t er unix-tid i sekunder. Høyde og retning i grader, retning fra nord med klokka.
  function regn(t, lat, lon) {
    var d = t / 86400 - 0.5 + 2440588 - 2451545, phi = R * lat, lst = R * (280.16 + 360.9856235 * d) + R * lon, s = sol(d), m = maane(d);
    function paa(x) {
      var H = lst - x.ra;
      return { h: Math.asin(Math.sin(phi) * Math.sin(x.dek) + Math.cos(phi) * Math.cos(x.dek) * Math.cos(H)) / R, az: (Math.atan2(Math.sin(H), Math.cos(H) * Math.sin(phi) - Math.tan(x.dek) * Math.cos(phi)) / R + 540) % 360,
        pa: Math.atan2(Math.sin(H), Math.tan(phi) * Math.cos(x.dek) - Math.sin(x.dek) * Math.cos(H)) };
    }
    var ps = paa(s), pm = paa(m), SD = 149598000;
    var v = Math.acos(Math.sin(s.dek) * Math.sin(m.dek) + Math.cos(s.dek) * Math.cos(m.dek) * Math.cos(s.ra - m.ra)), inn = Math.atan2(SD * Math.sin(v), m.km - SD * Math.cos(v));
    var lys = Math.atan2(Math.cos(s.dek) * Math.sin(s.ra - m.ra), Math.sin(s.dek) * Math.cos(m.dek) - Math.cos(s.dek) * Math.sin(m.dek) * Math.cos(s.ra - m.ra));
    return { sol: ps, maane: pm, andel: (1 + Math.cos(inn)) / 2, voks: lys < 0, vinkel: lys - pm.pa };
  }

  // Fargene over bildet etter hvor høyt sola står: [grader, øverst, nederst, glød ved horisonten]
  var TRINN = [[-18, [4, 8, 24, 0], [4, 8, 24, 0], 0], [-12, [10, 20, 62, 0.25], [14, 30, 84, 0.2], 0], [-6, [22, 48, 140, 0.38], [48, 86, 176, 0.34], 0.12],
    [-2, [36, 66, 150, 0.32], [150, 96, 130, 0.34], 0.5], [1, [52, 92, 170, 0.28], [226, 134, 90, 0.34], 0.6], [8, [60, 118, 196, 0.3], [122, 164, 214, 0.22], 0.12], [25, [64, 128, 208, 0.32], [128, 176, 226, 0.22], 0]];
  function farge(h) {
    var a = TRINN[0], b = TRINN[TRINN.length - 1], i;
    if (h <= a[0]) return a; if (h >= b[0]) return b;
    for (i = 1; i < TRINN.length; i++) if (h <= TRINN[i][0]) { a = TRINN[i - 1]; b = TRINN[i]; break; }
    var k = (h - a[0]) / (b[0] - a[0]), bl = function (x, y) { return x.map(function (v, n) { return v + (y[n] - v) * k; }); };
    return [h, bl(a[1], b[1]), bl(a[2], b[2]), a[3] + (b[3] - a[3]) * k];
  }
  function rgba(x) { return 'rgba(' + Math.round(x[0]) + ',' + Math.round(x[1]) + ',' + Math.round(x[2]) + ',' + x[3].toFixed(3) + ')'; }

  function tegnMaane(g, x, y, r, p, a) {
    g.save(); g.translate(x, y); g.globalAlpha = a;
    var gl = g.createRadialGradient(0, 0, r, 0, 0, r * 4); gl.addColorStop(0, 'rgba(214,224,255,' + 0.22 * p.andel + ')'); gl.addColorStop(1, 'rgba(214,224,255,0)'); g.fillStyle = gl; g.fillRect(-r * 4, -r * 4, r * 8, r * 8);
    g.fillStyle = 'rgba(58,68,98,.75)'; g.beginPath(); g.arc(0, 0, r, 0, 6.2832); g.fill();
    g.rotate(-p.vinkel); g.fillStyle = '#eef1fb'; g.beginPath(); g.arc(0, 0, r, Math.PI, 0); g.ellipse(0, 0, r, r * Math.abs(2 * p.andel - 1), 0, 0, Math.PI, p.andel < 0.5); g.fill();
    g.restore();
  }

  // hode er hvor langt ned teksten øverst går på smal skjerm. Sola og månen holdes i det ledige feltet til høyre.
  function tegn(g, W, H, t, hode) {
    if (!sted) return;
    var p = regn(window.himmelScene.tid || Date.now() / 1000, sted[0], sted[1]), f = farge(p.sol.h), gr = g.createLinearGradient(0, 0, 0, H), smal = W < 700;
    gr.addColorStop(0, rgba(f[1])); gr.addColorStop(0.72, rgba(f[2])); gr.addColorStop(1, 'rgba(4,7,14,0)'); g.fillStyle = gr; g.fillRect(0, 0, W, H);
    function plass(q) { return [W * (0.64 + 0.31 * Math.max(0, Math.min(1, (q.az - 60) / 240))), (smal ? hode + 70 : 300) - Math.max(0, Math.min(1, q.h / 55)) * (smal ? 40 : 130)]; }
    var klar = Math.max(0.08, sky);
    if (f[3] > 0.02) { // gløden der sola går opp eller ned
      var gx = plass(p.sol)[0], gy = H * 0.7, d = g.createRadialGradient(gx, gy, 0, gx, gy, W * 0.5);
      d.addColorStop(0, 'rgba(255,158,88,' + f[3] * (0.35 + 0.65 * klar) * 0.6 + ')'); d.addColorStop(1, 'rgba(255,158,88,0)'); g.fillStyle = d; g.fillRect(0, 0, W, H);
    }
    if (p.sol.h > 1) {
      var s = plass(p.sol), sg = g.createRadialGradient(s[0], s[1], 0, s[0], s[1], 70); sg.addColorStop(0, 'rgba(255,240,196,' + 0.75 * klar + ')'); sg.addColorStop(0.18, 'rgba(255,226,150,' + 0.42 * klar + ')'); sg.addColorStop(1, 'rgba(255,214,120,0)');
      g.fillStyle = sg; g.fillRect(s[0] - 70, s[1] - 70, 140, 140);
    }
    var natt = Math.max(0, Math.min(1, (-4 - p.sol.h) / 8)) * klar;
    if (natt > 0.02) {
      if (sBredde !== W) { sBredde = W; stjerner = []; fro = 7; for (var i = 0; i < Math.min(150, W / 7); i++) stjerner.push([rnd() * W, rnd() * H * 0.62, 0.4 + rnd() * rnd() * 1.3, rnd() * 6.3]); }
      g.fillStyle = '#fff';
      stjerner.forEach(function (x) { g.globalAlpha = natt * (0.45 + 0.4 * Math.sin(t / 1700 + x[3])) * (x[1] < 170 && x[0] < W * 0.45 ? 0.35 : 1); g.beginPath(); g.arc(x[0], x[1], x[2], 0, 6.2832); g.fill(); });
      g.globalAlpha = 1;
    }
    if (p.maane.h > 0 && p.andel > 0.02) { var m = plass(p.maane); tegnMaane(g, m[0], m[1], smal ? 10 : 14, p, (p.sol.h < -4 ? 1 : 0.45) * Math.max(0.15, klar)); }
  }

  // Snøen i forgrunnen. Mengden glir mot det målet været og antennen gir.
  function bakke(g, W, H, dt) {
    sno += (maal - sno) * (dt > 500 ? 1 : Math.min(1, dt / 2500)); if (sno < 0.01) return;
    var h = 5 + 27 * sno, x;
    function kant(x, k) { return H - h * k - Math.sin(x / 97) * h * 0.16 - Math.sin(x / 41 + 2) * h * 0.09; }
    [[1.25, 'rgba(172,196,232,.5)'], [1, 'rgba(236,243,254,.92)']].forEach(function (l) {
      g.fillStyle = l[1]; g.beginPath(); g.moveTo(0, H); for (x = 0; x <= W + 12; x += 12) g.lineTo(x, kant(x + l[0] * 60, l[0])); g.lineTo(W, H); g.fill();
    });
  }

  // Hvor mye snø som ligger, fra været time for time. Et anslag: 12 mm nedbør i kulde fyller bildet. Mildvær og
  // antennens egen smelting tar den bort igjen. varmt er et sett med timer (unix/3600) der antennen smeltet.
  function snoMengde(vaer, t, varmt) {
    var m = 0;
    (vaer || []).slice().sort(function (a, b) { return a.t - b.t; }).forEach(function (v) {
      if (v.t > t || v.t < t - 48 * 3600) return;
      var kaldt = v.temp != null ? v.temp <= 1 : /snow/.test(v.sym || '');
      if (kaldt && v.nedbor > 0) m += v.nedbor / 12;
      if (v.temp > 2) m -= (v.temp - 2) * 0.03;
      if (varmt && varmt[Math.floor(v.t / 3600)]) m *= 0.75;
      m = Math.max(0, Math.min(1, m));
    });
    return m;
  }
  function klarhet(x) {
    var y = String((x && x.sym) || ''); if (/rain|snow|sleet|thunder|fog/.test(y)) return 0.08; if (/partlycloudy/.test(y)) return 0.55; if (/cloudy/.test(y)) return 0.15; if (/fair/.test(y)) return 0.85;
    return x && x.sky != null ? Math.max(0.08, 1 - x.sky / 100) : 1;
  }
  window.himmelScene = { tid: 0, regn: regn, tegn: tegn, bakke: bakke, snoMengde: snoMengde, sted: function (p) { sted = p; }, vaer: function (x) { sky = klarhet(x); }, sno: function (m) { maal = m; } };
})();
