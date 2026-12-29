// Linjevakt 0.9.13: den første tiden etter oppsettet, to tall når reservelinja tar over, ping når linja er full over tid,
// og hva som kostet mest nettid i måneden. Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); }, NS = 'http://www.w3.org/2000/svg', s = null;
  function el(t, kl, tx) { var e = document.createElement(t); if (kl) e.className = kl; if (tx != null) e.textContent = tx; return e; }
  function sv(t, a) { var e = document.createElementNS(NS, t); Object.keys(a || {}).forEach(function (x) { e.setAttribute(x, a[x]); }); return e; }
  function sett(e, t) { if (e && e.textContent !== t) e.textContent = t; }
  function legg(f) { for (var i = 1; i < arguments.length; i++) f.appendChild(arguments[i]); return f; }
  function k(x, d) { return Number(x).toFixed(d || 0).replace('.', ','); }
  function to(x) { return (x < 10 ? '0' : '') + x; }
  function kl(t) { var x = new Date(t * 1000); return to(x.getHours()) + '.' + to(x.getMinutes()); }
  function pst(x) { return k(Math.floor(x * 100) / 100, x >= 100 ? 0 : 2); }
  function varighet(x) {
    x = Math.round(x); if (x < 60) return x + (x === 1 ? ' sekund' : ' sekunder'); var m = Math.round(x / 60), t = Math.floor(m / 60); if (m < 60) return m + (m === 1 ? ' minutt' : ' minutter');
    m %= 60; return t + (t === 1 ? ' time' : ' timer') + (m ? ' og ' + m + ' min' : '');
  }
  function median(v) { v = v.slice().sort(function (a, b) { return a - b; }); return v.length ? v.length % 2 ? v[(v.length - 1) / 2] : (v[v.length / 2 - 1] + v[v.length / 2]) / 2 : 0; }

  // ---------- Den første tiden ----------
  // Den første timen er tidsaksen like lang som målingen, og sidene som trenger et døgn, vises ikke ennå.
  window.vaktForste = function (st) { var f = st && st.forste; return f && st.godtatt && !st.fraLager && f.min < 60 ? f : null; };
  window.vaktMaalt = function (f) { return f.min < 1 ? 'Linjevakt har akkurat begynt å måle. Dette vet vi alt.' : 'Linjevakt har målt i ' + varighet(f.min * 60) + '. Dette vet vi alt.'; };
  var plan = null, STEG = [[0, 'Nå', 'Svartid, fart og antennen', 'Svartid, fart og hjemmenettet'], [3, 'Om 3 timer', 'Om hakkene kommer i fast takt'], [24, 'I morgen', 'Oppetid og første hele døgn'], [168, 'Om en uke', 'Hva som er vanlig hos deg'], [720, 'Om en måned', 'Hva som kostet mest nettid']];
  function visPlan() {
    var f = s.forste, vis = !!f && s.godtatt && !s.fraLager && f.min < 1440;
    if (plan) plan.hidden = !vis; if (!vis) return;
    if (!plan) {
      plan = el('section', 'fo-plan'); plan.setAttribute('aria-labelledby', 'fo-tittel'); var h = el('h2', '', 'Dette kommer etter hvert'), ol = el('ol'); h.id = 'fo-tittel';
      STEG.forEach(function (x) { ol.appendChild(legg(el('li'), el('b', '', x[1]), el('span', '', x[2]))); });
      legg(plan, h, ol, el('p', '', 'Du trenger ikke ha vinduet åpent. Linjevakt måler videre i bakgrunnen.'));
      $('lv-kjede').parentNode.insertBefore(plan, $('lv-kjede'));
    }
    var sl = !document.body.classList.contains('ikke-sl'); sett(plan.querySelector('li span'), STEG[0][sl ? 2 : 3]);
    Array.prototype.forEach.call(plan.querySelectorAll('li'), function (li, i) { var klar = f.min >= STEG[i][0] * 60; li.className = klar ? 'klar' : ''; if (i) sett(li.firstChild, klar ? 'Klar' : STEG[i][1]); });
  }

  // ---------- To tall når reservelinja tar over ----------
  var to2 = null, felt = [];
  window.vaktReserve = function (st) { return st && st.sl_nede > 0 && !st.fraLager && !window.vaktSpol ? st.sl_nede : 0; };
  function visTo() {
    var x = s.to_oppe, vis = !!x && !s.fraLager && !window.vaktSpol, naa = window.vaktReserve(s); document.body.classList.toggle('reserve-naa', !!naa);
    if (to2) to2.hidden = !vis; if (!vis) return;
    if (!to2) {
      to2 = el('section', 'to-oppe'); to2.setAttribute('aria-label', 'Oppetid det siste døgnet, med og uten reservelinja');
      ['Nettet ditt oppe', 'Starlink oppe'].forEach(function (n) {
        var o = { n: n, b: el('b'), sp: el('div', 'to-spor'), p: el('p') }, d = el('div'); o.sp.setAttribute('role', 'img'); felt.push(o);
        to2.appendChild(legg(d, el('h2', '', n), o.b, o.sp, legg(el('p', 'to-akse'), el('span', '', '24 timer siden'), el('span', '', 'Nå')), o.p));
      });
      $('lv-kjede').parentNode.insertBefore(to2, $('lv-kjede'));
    }
    [[x.nett, x.nett_ute, x.nett_l], [x.sl, x.sl_ute, x.sl_l]].forEach(function (y, i) {
      var o = felt[i], sum = JSON.stringify([y, Math.floor(x.til / 60), naa]); if (o.sum === sum) return; o.sum = sum;
      o.b.textContent = pst(y[0]); o.b.appendChild(el('small', '', ' %')); o.sp.textContent = ''; o.sp.setAttribute('aria-label', o.n + ' siste døgn: ' + pst(y[0]) + ' prosent');
      (y[2] || []).forEach(function (u) { var e = el('i'), a = Math.max(0, (u.s - x.fra) / (x.til - x.fra) * 100); e.style.left = Math.min(a, 99.5) + '%'; e.style.width = Math.min(100 - a, u.d / (x.til - x.fra) * 100) + '%'; o.sp.appendChild(e); });
      sett(o.p, !(y[1] > 0) ? 'Ingen brudd siste døgn' : i && naa ? 'Borte i ' + varighet(y[1]) + ' siste døgn. Borte nå, siden kl. ' + kl(naa) : 'Borte i ' + varighet(y[1]) + ' siste døgn');
    });
  }

  // ---------- Ping i ro og når linja er full, test for test ----------
  function visLast(serie) {
    var f = ((serie && serie.fart) || []).filter(function (x) { return x.ping > 0 && x.pned > 0 && !x.al; }), kort = $('lastkort'); kort.hidden = !f.length; if (!f.length) return;
    function topp(x) { return Math.max(x.pned, x.popp || 0); }
    var sst = f.slice(-14), ro = median(sst.map(function (x) { return x.ping; })), full = median(sst.map(topp)), opp = Math.max(0, full - ro);
    var b = sst.length, pned = median(sst.map(function (x) { return x.pned; })), popp = median(sst.map(function (x) { return x.popp || 0; }));
    sett($('last-dom'), opp < 30 ? 'Pingen holder seg lav når linja er full.' : opp < 100 ? 'Pingen stiger litt når linja er full.' : 'Pingen stiger mye når linja er full.');
    sett($('last-tall'), 'I ro ' + k(ro) + ' ms. Når linja er full ' + k(full) + ' ms. ' + (b === 1 ? 'Bygger på én test så langt.' : 'Vanlig nivå i de siste ' + b + ' testene.'));
    sett($('last-raad'), opp < 30 ? 'Samtaler og spill skal gå fint også mens noen laster ned.' : popp > pned + 20 ? 'Det er mest når noe sendes ut. Skyopplasting og sikkerhetskopier kan settes til natta. Noen rutere har køstyring (SQM eller QoS), som ofte hjelper.' : 'Samtaler og spill kan hakke mens noen laster ned mye. Store nedlastinger kan settes til natta. Noen rutere har køstyring (SQM eller QoS), som ofte hjelper.');
    var g = $('last-graf'), W = 800, H = 160, m = Math.max.apply(null, f.map(topp)), M = [50, 100, 150, 200, 300, 500, 1000, 2000].filter(function (x) { return x >= m * 1.05; })[0] || m * 1.1, t0 = f[0].t, t1 = f[f.length - 1].t;
    var X = function (t) { return t1 > t0 ? 6 + (t - t0) / (t1 - t0) * (W - 12) : W / 2; }, Y = function (v) { return H - v / M * H; }; g.textContent = '';
    [M / 2].forEach(function (y) { g.appendChild(sv('line', { x1: 0, x2: W, y1: Y(y), y2: Y(y), 'class': 'la-nett' })); });
    [[function (x) { return x.ping; }, 'la-ro', 'i ro'], [topp, 'la-full', 'når linja er full']].forEach(function (y) {
      if (f.length > 1) g.appendChild(sv('path', { d: 'M' + f.map(function (x) { return X(x.t).toFixed(1) + ' ' + Y(y[0](x)).toFixed(1); }).join('L'), 'class': y[1] }));
      if (f.length <= 40) f.forEach(function (x) { var c = sv('path', { d: 'M' + X(x.t).toFixed(1) + ' ' + Y(y[0](x)).toFixed(1) + 'h0', 'class': y[1] + ' la-pkt' }), t = sv('title'); t.textContent = new Date(x.t * 1000).toLocaleDateString('nb-NO', { day: 'numeric', month: 'short' }) + ' kl. ' + kl(x.t) + ': ' + k(y[0](x)) + ' ms ' + y[2]; c.appendChild(t); g.appendChild(c); });
    });
    var dg = function (t) { return new Date(t * 1000).toLocaleDateString('nb-NO', { day: 'numeric', month: 'short' }); };
    sett($('last-y1'), k(M) + ' ms'); sett($('last-y2'), k(M / 2) + ' ms'); sett($('last-fra'), f.length > 1 ? dg(t0) : ''); sett($('last-til'), dg(t1));
    g.setAttribute('aria-label', 'Ping i ro og når linja er full, ' + (b === 1 ? 'én test' : f.length + ' tester') + '. I ro ' + k(ro) + ' ms, full linje ' + k(full) + ' ms.');
  }

  // ---------- Hva kostet mest nettid? ----------
  var KOST = { nett: 'Starlink-nettet', hindring: 'Noe i veien for antennen', antenne: 'Antennen selv', sok: 'Antennen søkte etter satellitt', lokal: 'Hjemmenettet', ruter: 'Ruteren', ute: 'Utenfor huset', plan: 'Antennen fikk ny programvare', strom: 'Strømbrudd', trakk: 'Du trakk ut noe', omstart: 'Omstart du merket selv', flyttet: 'Antennen ble flyttet', annet: 'Annet du merket selv', ukjent: 'Ukjent årsak' };
  window.vaktKost = function (a) {
    var l = (a && a.kost) || [], ul = $('mnd-kost'), h = $('mnd-kost-tittel'); ul.textContent = ''; h.hidden = ul.hidden = !l.length; if (!l.length) return;
    var kj = l.filter(function (x) { return x.k !== 'ukjent'; })[0], sum = l.reduce(function (x, y) { return x + y.ute; }, 0);
    sett(h, kj && kj === l[0] ? 'Kostet mest nettid: ' + (KOST[kj.k] || 'annet').toLowerCase().replace('starlink', 'Starlink') : 'Hva kostet nettid?');
    l.slice(0, 5).forEach(function (x) { var i = el('i'), sp = el('span', 'kost-strek'); i.style.width = Math.max(1, 100 * x.ute / sum) + '%'; sp.appendChild(i); ul.appendChild(legg(el('li'), el('span', '', KOST[x.k] || 'Annet'), sp, el('b', '', varighet(x.ute)), el('small', '', x.n + ' brudd'))); });
  };

  document.addEventListener('vakt-status', function (e) { s = e.detail.s; document.body.classList.toggle('forste-time', !!window.vaktForste(s)); visPlan(); visTo(); });
  document.addEventListener('vakt-serie', function (e) { visLast(e.detail); });
})();
