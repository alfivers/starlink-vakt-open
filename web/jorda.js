// Starlink-vakt 0.9.4: «Ping jorda rundt» går av seg selv én gang i døgnet. Her er tallene dag for dag i kortet,
// bryteren under Innstillinger og sammenligningen i «Norge Rundt». Tekst settes alltid med textContent.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); }, NS = 'http://www.w3.org/2000/svg';
  var s = null, token = '', regioner = null, data = null, hentet = 0, valgt = '', sistT = 0, bryterSatt = false;
  function el(t, kl, tx) { var e = document.createElement(t); if (kl) e.className = kl; if (tx != null) e.textContent = tx; return e; }
  function sv(t, attr, tx) { var e = document.createElementNS(NS, t); for (var k in attr) e.setAttribute(k, attr[k]); if (tx != null) e.textContent = tx; return e; }
  function les(sti) { return fetch(sti).then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); }); }
  function ms(v) { return Math.round(v) + ' ms'; }
  function dato(d, lang) { var p = String(d).split('-'); return new Date(+p[0], p[1] - 1, +p[2]).toLocaleDateString('nb-NO', { day: 'numeric', month: lang ? 'long' : 'short' }); }
  function dagNr(d) { var p = String(d).split('-'); return Math.round(Date.UTC(+p[0], p[1] - 1, +p[2]) / 86400000); }
  function dager(n) { return n === 1 ? '1 dag' : n + ' dager'; }
  function naar(t) { var x = new Date(t * 1000); return x.toLocaleDateString('nb-NO', { day: 'numeric', month: 'long' }) + ' kl. ' + x.toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' }); }
  function navn(id) { var r = (regioner || []).filter(function (x) { return x.id === id; })[0]; return r ? r.navn : id; }

  // Tallene hentes når noen åpner statistikken eller «Norge Rundt», og høyst hvert tiende minutt ellers.
  function hent(tving) {
    if (data && !tving && Date.now() - hentet < 10 * 60000) return Promise.resolve(data);
    return Promise.all([les('/api/jorda/daglig'), regioner ? null : les('/api/jorda')]).then(function (x) {
      if (x[1] && x[1].regioner) regioner = x[1].regioner;
      data = x[0]; hentet = Date.now(); visBryter(data); return data;
    });
  }

  // ---------- Bryteren under Innstillinger ----------
  var bryter = $('i-jorda-daglig');
  function visBryter(d) { if (bryter && d) { bryter.checked = d.paa !== false; bryterSatt = true; } }
  if (bryter) bryter.addEventListener('change', function () {
    var paa = bryter.checked;
    fetch('/api/jorda/daglig/sett', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: JSON.stringify({ paa: paa }) })
      .then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); })
      .then(function (r) { if (!r.ok) throw new Error(r.why || ''); if (data) data.paa = paa; if (boks && boks.open) tegn(); })
      .catch(function () { bryter.checked = !paa; window.vaktToast('Fikk ikke lagret det. Prøv igjen.'); });
  });

  // ---------- Statistikken i kortet ----------
  var boks = $('jorda-stat');
  function linje(d) {
    if (d.paa === false) return 'Den daglige målingen er slått av under Innstillinger. Tallene kommer fra de gangene du måler selv.';
    if (d.hinder) return 'Dagens måling venter: ' + d.hinder.charAt(0).toLowerCase() + d.hinder.slice(1) + '. Programmet prøver igjen om litt.';
    return 'Programmet måler selv én gang i døgnet, rundt kl. ' + d.kl + (d.sist ? ', sist ' + naar(d.sist) : '') + '. Er maskinen av da, måles det når den er på igjen.';
  }
  function graf(id, x) {
    var g = $('jorda-stat-graf'); g.textContent = ''; g.hidden = false;
    var p = x.p, W = 720, H = 190, V = 46, B = 26, T = 14, lav = x.best.v, hoy = x.verst.v, sp = Math.max(hoy - lav, hoy * 0.1, 2);
    var bunn = Math.max(0, lav - sp * 0.15), topp = hoy + sp * 0.15, d0 = dagNr(p[0].d), d1 = dagNr(p[p.length - 1].d), spenn = Math.max(1, d1 - d0);
    function X(d) { return p.length > 1 ? V + (dagNr(d) - d0) / spenn * (W - V - 12) : (V + W - 12) / 2; }
    function Y(v) { return T + (topp - v) / (topp - bunn) * (H - T - B); }
    g.appendChild(el('p', 'jd-tittel', navn(id) + ', dag for dag'));
    var f = sv('svg', { viewBox: '0 0 ' + W + ' ' + H, class: 'jd-svg', role: 'img', 'aria-label': navn(id) + ': vanligvis ' + ms(x.midt) + ', best ' + ms(lav) + ' ' + dato(x.best.d, true) + ', dårligst ' + ms(hoy) + ' ' + dato(x.verst.d, true) + '. ' + dager(x.n) + '.' });
    [[hoy, 'jd-akse'], [lav, 'jd-akse']].forEach(function (a, i) {
      if (i && Math.abs(Y(hoy) - Y(lav)) < 14) return;
      f.appendChild(sv('line', { x1: V, x2: W - 12, y1: Y(a[0]), y2: Y(a[0]), class: 'jd-rute' }));
      f.appendChild(sv('text', { x: V - 6, y: Y(a[0]) + 4, class: a[1] + ' jd-h' }, String(Math.round(a[0]))));
    });
    if (p.length > 1) {
      f.appendChild(sv('line', { x1: V, x2: W - 12, y1: Y(x.midt), y2: Y(x.midt), class: 'jd-midt' }));
      // Linja brytes der det mangler mer enn tre dager, så et hull ikke ser ut som målinger.
      var biter = [[]];
      p.forEach(function (q, i) { if (i && dagNr(q.d) - dagNr(p[i - 1].d) > 3) biter.push([]); biter[biter.length - 1].push(X(q.d).toFixed(1) + ',' + Y(q.v).toFixed(1)); });
      biter.forEach(function (b) { if (b.length > 1) f.appendChild(sv('polyline', { points: b.join(' '), class: 'jd-linje' })); });
    }
    p.forEach(function (q) {
      var c = sv('circle', { cx: X(q.d).toFixed(1), cy: Y(q.v).toFixed(1), r: p.length > 60 ? 2 : 3.2, class: q.d === x.best.d ? 'jd-prikk jd-best' : q.d === x.verst.d && p.length > 1 ? 'jd-prikk jd-verst' : 'jd-prikk' });
      c.appendChild(sv('title', {}, dato(q.d, true) + ': ' + ms(q.v))); f.appendChild(c);
    });
    f.appendChild(sv('text', { x: p.length > 1 ? V : X(p[0].d), y: H - 6, class: 'jd-akse' + (p.length > 1 ? '' : ' jd-m') }, dato(p[0].d)));
    if (p.length > 1) f.appendChild(sv('text', { x: W - 12, y: H - 6, class: 'jd-akse jd-h' }, dato(p[p.length - 1].d)));
    g.appendChild(f);
    g.appendChild(el('p', 'liten', p.length > 1 ? 'Millisekunder. Den stiplede streken er det vanlige, ' + ms(x.midt) + '. Grønn prikk er beste dag, gul er dårligste.' : 'Én dag så langt. Kurven kommer når det er målt flere dager.'));
  }
  function tegn() {
    var d = data; if (!d || !boks) return;
    var st = d.steder || {}, ids = Object.keys(st).sort(function (a, b) { return st[a].midt - st[b].midt; });
    $('jorda-daglig-linje').textContent = linje(d);
    $('jorda-stat-tab').hidden = !ids.length; $('jorda-stat-graf').hidden = !ids.length;
    if (!ids.length) { $('jorda-stat-tekst').textContent = 'Kommer etter første måling.'; return; }
    $('jorda-stat-tekst').textContent = 'Bygger på ' + dager(d.dager) + ' med måling' + (d.dager > 1 ? ', fra ' + dato(d.fra, true) : '') + '. Trykk på et sted for å se kurven. Tallene ligger bare på maskinen din.';
    if (!st[valgt]) valgt = ids[0];
    var tb = $('jorda-stat-rader'); tb.textContent = '';
    ids.forEach(function (id) {
      var x = st[id], tr = el('tr'), td = el('td'), b = el('button', 'jd-sted', navn(id)); b.type = 'button'; b.setAttribute('aria-pressed', String(id === valgt));
      b.addEventListener('click', function () { valgt = id; tegn(); }); td.appendChild(b); tr.appendChild(td);
      tr.appendChild(el('td', '', ms(x.midt)));
      var u = el('td', '', x.uke_n ? ms(x.uke) : '–'); if (x.uke_n) u.title = 'Fra ' + dager(x.uke_n) + ' de siste sju dagene'; tr.appendChild(u);
      tr.appendChild(el('td', '', ms(x.best.v) + ' · ' + dato(x.best.d)));
      tr.appendChild(el('td', '', ms(x.verst.v) + ' · ' + dato(x.verst.d)));
      tr.appendChild(el('td', '', String(x.n))); tb.appendChild(tr);
    });
    graf(valgt, st[valgt]);
  }
  function vis(tving) { hent(tving).then(tegn).catch(function () { if (!data) $('jorda-stat-tekst').textContent = 'Fikk ikke hentet tallene nå. Prøv igjen om litt.'; }); }
  if (boks) boks.addEventListener('toggle', function () { if (boks.open) vis(false); });

  document.addEventListener('vakt-jorda', function (e) {
    var d = e.detail || {}; if (d.regioner) regioner = d.regioner;
    if (d.kjorer || !d.t || d.t === sistT) return;
    var ny = sistT !== 0; sistT = d.t;
    if (ny) { hentet = 0; if (boks && boks.open) vis(true); } // en ny måling er ferdig
  });
  document.addEventListener('vakt-status', function (e) {
    s = e.detail.s; token = e.detail.token;
    if (bryter) bryter.disabled = !s.kan_endre;
    if (bryter && !bryterSatt && s.godtatt) { bryterSatt = true; les('/api/jorda/daglig?kort=1').then(visBryter).catch(function () { bryterSatt = false; }); }
  });

  // ---------- «Norge Rundt»: slik ligger du an mot det vanlige fra Norge ----------
  // rader er listen fra nettsiden: navn, ms og n for hvert sted, og id når den er med. k er kortet som alt er tegnet.
  window.vaktJordaNorge = function (k, rader) {
    if (!k || !rader || !rader.length) return;
    hent(false).then(function (d) {
      var st = d.steder || {}, rad = k.querySelectorAll('.nr-rad'), treff = 0, raskere = 0, avvik = [];
      rader.forEach(function (r, i) {
        var reg = (regioner || []).filter(function (x) { return r.id ? x.id === r.id : x.navn === r.navn; })[0], x = reg && st[reg.id];
        if (!x || !(r.ms > 0)) return;
        treff++; if (x.midt < r.ms) raskere++; avvik.push(x.midt - r.ms);
        var n = rad[i] && rad[i].querySelector('.nr-navn'); if (!n) return;
        var sm = n.querySelector('small') || n.appendChild(el('small'));
        sm.textContent = (sm.textContent ? sm.textContent + ' · ' : '') + 'du ' + ms(x.midt);
      });
      if (!treff) return;
      avvik.sort(function (a, b) { return a - b; });
      var m = Math.round(avvik.length % 2 ? avvik[(avvik.length - 1) / 2] : (avvik[avvik.length / 2 - 1] + avvik[avvik.length / 2]) / 2);
      var t = 'Du er raskere enn det vanlige til ' + raskere + ' av ' + treff + (treff === 1 ? ' sted' : ' steder') + '. ' + (m ? 'Typisk forskjell: ' + Math.abs(m) + ' ms ' + (m < 0 ? 'raskere' : 'tregere') : 'Typisk ligger du likt') + '. Tallene dine er det vanlige over ' + dager(d.dager) + '.';
      var p = el('p', 'nr-under', t), fot = k.querySelector('.nr-fot'); if (fot) k.insertBefore(p, fot); else k.appendChild(p);
    }).catch(function () {});
  };
})();
