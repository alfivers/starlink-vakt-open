// Starlink-vakt 0.9.5: hindret sikt mot været, time for time den siste uka. Vises under «Har antennen fri sikt?».
// To felt med samme tidslinje: øverst hvor stor del av tiden noe sto i veien, nederst nedbøren. Hvitt er snø.
'use strict';
(function () {
  var rute = document.getElementById('ant-sikt'); if (!rute) return;
  var data = null, boks = null, kv = null, dom = null, sist = 0;
  function k(x, d) { return Number(x).toFixed(d).replace('.', ','); }
  function bygg() {
    boks = document.createElement('div'); boks.className = 'sikt-vaer';
    var h = document.createElement('h4'); h.textContent = 'Hindret sikt og været, siste uke';
    kv = document.createElement('canvas'); kv.setAttribute('role', 'img');
    dom = document.createElement('p'); dom.className = 'liten';
    boks.appendChild(h); boks.appendChild(kv); boks.appendChild(dom); rute.appendChild(boks);
  }
  function tegn() {
    if (!data || !kv) return;
    var tt = data.timer || []; boks.hidden = !tt.length; if (!tt.length) return;
    dom.textContent = data.dom || ''; dom.className = 'liten sikt-dom ' + (data.nivaa || '');
    var b = kv.clientWidth, h = kv.clientHeight; if (!b || !h) return;
    var r = Math.min(window.devicePixelRatio || 1, 2), g = kv.getContext('2d'), til = Date.now() / 1000, fra = til - (data.dager || 7) * 86400;
    kv.width = b * r; kv.height = h * r; g.setTransform(r, 0, 0, r, 0, 0);
    var topp = Math.round(h * 0.6), skille = topp + 6, bunn = h - 14, tH = Math.max.apply(null, tt.map(function (x) { return x.h; }).concat([1])) * 1.15, tN = Math.max.apply(null, tt.map(function (x) { return x.n; }).concat([2]));
    function X(t) { return (t - fra) / (til - fra) * b; }
    // Dagene: tynne streker og ukedag under.
    g.font = '10px system-ui, sans-serif'; g.textBaseline = 'top'; g.strokeStyle = 'rgba(154,168,199,.18)'; g.fillStyle = '#9aa8c7'; g.lineWidth = 1;
    var d = new Date(fra * 1000); d.setHours(24, 0, 0, 0);
    for (; d.getTime() / 1000 < til; d.setDate(d.getDate() + 1)) {
      var x = Math.round(X(d.getTime() / 1000)) + 0.5; g.beginPath(); g.moveTo(x, 12); g.lineTo(x, bunn); g.stroke();
      g.fillText(['søn', 'man', 'tir', 'ons', 'tor', 'fre', 'lør'][d.getDay()], x + 3, bunn + 2);
    }
    g.fillText('Hindret, opptil ' + k(tH / 1.15, 1) + ' %', 0, 0); g.fillText('Nedbør, opptil ' + k(tN, 1) + ' mm i timen', 0, skille);
    // Nedbøren: stolper nederst. Hvitt er snø.
    var bredde = Math.max(1, b / ((til - fra) / 3600) - 1);
    tt.forEach(function (p) { if (!(p.n > 0)) return; var hh = Math.max(1, p.n / tN * (bunn - skille - 13)); g.fillStyle = p.sno ? '#e8eefc' : '#38bdf8'; g.fillRect(X(p.t), bunn - hh, bredde, hh); });
    // Hindret sikt: linje øverst. Et opphold i målingene bryter linja.
    g.strokeStyle = '#f5a623'; g.lineWidth = 2; g.lineJoin = 'round'; g.beginPath(); var forrige = 0;
    tt.forEach(function (p) { var x = X(p.t + 1800), y = topp - p.h / tH * (topp - 14); if (forrige && p.t - forrige <= 3600) g.lineTo(x, y); else g.moveTo(x, y); forrige = p.t; });
    g.stroke();
    var vaate = tt.filter(function (p) { return p.n >= 0.1; }).length;
    kv.setAttribute('aria-label', 'Hindret sikt time for time den siste uka, høyest ' + k(tH / 1.15, 1) + ' prosent, og nedbør i ' + vaate + ' av ' + tt.length + ' timer');
  }
  function hent() {
    if (document.hidden || Date.now() - sist < 15 * 60000) return; sist = Date.now();
    fetch('/api/sikt', { cache: 'no-store' }).then(function (r) { if (!r.ok) throw 0; return r.json(); }).then(function (x) { data = x; if (!boks) bygg(); tegn(); }).catch(function () { sist = 0; });
  }
  // Bare når antennen leses: uten antenne finnes det ingen sikt å vise.
  document.addEventListener('vakt-status', function (e) { var s = e.detail.s; if (s && s.lokal && s.lokal.dish) hent(); });
  window.addEventListener('resize', tegn);
})();

// Strøm dag for dag (0.9.5): stolper for snittet i watt de siste to ukene, under tallene i «Strøm». Dager med
// snøsmelting er oransje, og lengst ned står hvor mye måneden har brukt.
(function () {
  var rute = document.getElementById('ant-strom'); if (!rute) return;
  var boks = null, kv = null, fakta = null, st = null;
  function k(x, d) { return Number(x).toFixed(d).replace('.', ','); }
  function bygg() {
    boks = document.createElement('div'); boks.className = 'sikt-vaer strom-dager';
    var h = document.createElement('h4'); h.textContent = 'Strøm dag for dag, siste to uker';
    kv = document.createElement('canvas'); kv.setAttribute('role', 'img'); fakta = document.createElement('p'); fakta.className = 'liten';
    boks.appendChild(h); boks.appendChild(kv); boks.appendChild(fakta); rute.appendChild(boks);
  }
  function tegn() {
    var dd = (st && st.dager) || []; if (!boks && dd.length < 2) return; if (!boks) bygg();
    boks.hidden = dd.length < 2; if (boks.hidden) return;
    var biter = [];
    if (st.kwh_hittil > 0) biter.push('Hittil i måneden: ' + k(st.kwh_hittil, 1) + ' kWh');
    if (st.varme_timer > 0) biter.push('snøsmelting i ' + k(st.varme_timer, 0) + ' timer');
    if (st.watt_varme > 0 && st.watt_uten > 0) biter.push('ca. ' + Math.round(st.watt_varme) + ' W med snøsmelting og ' + Math.round(st.watt_uten) + ' W ellers');
    var tx = biter.join(', ') + (biter.length ? '.' : '') + ' Oransje er dager der antennen smeltet snø.'; if (fakta.textContent !== tx) fakta.textContent = tx;
    var b = kv.clientWidth, h = kv.clientHeight; if (!b || !h) return;
    var r = Math.min(window.devicePixelRatio || 1, 2), g = kv.getContext('2d'), topp = Math.max.apply(null, dd.map(function (d) { return d.watt; }).concat([40])) * 1.1, bunn = h - 14, bw = b / dd.length;
    kv.width = b * r; kv.height = h * r; g.setTransform(r, 0, 0, r, 0, 0); g.font = '10px system-ui, sans-serif'; g.textBaseline = 'top';
    g.fillStyle = '#9aa8c7'; g.fillText('Snitt per dag, opptil ' + Math.round(topp / 1.1) + ' W', 0, 0);
    dd.forEach(function (d, i) {
      var hh = Math.max(2, d.watt / topp * (bunn - 16)), x = i * bw + 2;
      g.fillStyle = d.varme >= 1 ? '#f5a623' : '#38bdf8'; g.fillRect(x, bunn - hh, Math.max(2, bw - 4), hh);
      if (i % 2 === (dd.length - 1) % 2) { g.fillStyle = '#9aa8c7'; g.fillText(String(Number(d.d.slice(8))) + '.', x, bunn + 2); }
    });
    kv.setAttribute('aria-label', 'Strømforbruket dag for dag, fra ' + Math.round(Math.min.apply(null, dd.map(function (d) { return d.watt; }))) + ' til ' + Math.round(topp / 1.1) + ' watt i snitt');
  }
  document.addEventListener('vakt-status', function (e) { st = e.detail.s && e.detail.s.strom; tegn(); });
  window.addEventListener('resize', tegn);
})();
