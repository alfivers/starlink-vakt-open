// Starlink-vakt 0.9.1: verktøyene åpnes ett om gangen, «Ping jorda rundt» på forsiden og over tid, og en linje om hva
// som er nytt etter en oppdatering. Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); }, s = null, token = '';
  function el(t, kl, tx) { var e = document.createElement(t); if (kl) e.className = kl; if (tx != null) e.textContent = tx; return e; }
  function til(id) { history.replaceState(null, '', '#' + id); window.dispatchEvent(new HashChangeEvent('hashchange')); }

  // ---------- Verktøy: enten oversikten eller ett verktøy ----------
  var SIDER = ['undersokkort', 'spillkort', 'pulskort'];
  function visVerktoy() {
    var valgt = location.hash.slice(1), en = SIDER.indexOf(valgt) >= 0;
    SIDER.forEach(function (id) { $(id).classList.toggle('vk-lukket', id !== valgt); });
    $('verktoyflis').classList.toggle('vk-lukket', en);
  }
  window.addEventListener('hashchange', visVerktoy, true); // før siden ruller til kortet
  document.querySelector('#sidemeny a[data-fane="verktoy"]').addEventListener('click', function () { setTimeout(visVerktoy, 0); });
  visVerktoy();

  // ---------- Ping jorda rundt ----------
  $('b-hurtigjorda').addEventListener('click', function () { til('jordakort'); if (!$('b-jorda').disabled) $('b-jorda').click(); });
  function strek(p) { // de siste målingene som en liten kurve
    var N = 'http://www.w3.org/2000/svg', g = document.createElementNS(N, 'svg'), l = document.createElementNS(N, 'polyline');
    var lav = Math.min.apply(null, p), hoy = Math.max.apply(null, p), sp = Math.max(hoy - lav, hoy * 0.1, 1);
    g.setAttribute('viewBox', '0 0 100 24'); g.setAttribute('class', 'jorda-kurve'); g.setAttribute('role', 'img'); g.setAttribute('aria-label', 'Fra ' + Math.round(p[0]) + ' til ' + Math.round(p[p.length - 1]) + ' ms');
    l.setAttribute('points', p.map(function (v, i) { return (p.length > 1 ? 2 + i / (p.length - 1) * 96 : 50).toFixed(1) + ',' + (21 - (v - lav) / sp * 18).toFixed(1); }).join(' ')); g.appendChild(l); return g;
  }
  document.addEventListener('vakt-jorda', function (e) {
    var d = e.detail, st = d.steder || {}, ids = d.regioner.filter(function (r) { return st[r.id]; }).sort(function (a, b) { return st[a.id].midt - st[b.id].midt; });
    $('jordahist-tab').hidden = !ids.length; if (!ids.length) return;
    $('jordahist-tekst').textContent = 'Du har målt ' + (d.antall === 1 ? 'én gang' : d.antall + ' ganger') + ', sist ' + naar(d.t) + '. Tallene er millisekunder, og ligger bare på maskinen din.';
    var tb = $('jordahist-rader'); tb.textContent = '';
    ids.forEach(function (r) {
      var x = st[r.id], tr = el('tr'); tr.appendChild(el('td', '', r.navn)); [x.sist, x.midt, x.best].forEach(function (v) { tr.appendChild(el('td', '', String(Math.round(v)))); });
      var td = el('td'); if (x.p.length > 1) td.appendChild(strek(x.p)); else td.textContent = 'Kommer etter neste måling'; tr.appendChild(td); tb.appendChild(tr);
    });
    var f = ids[0], b = ids[ids.length - 1]; $('vk-jorda').textContent = f === b ? f.navn + ' ' + Math.round(st[f.id].sist) + ' ms' : f.navn + ' ' + Math.round(st[f.id].sist) + ' ms, ' + b.navn + ' ' + Math.round(st[b.id].sist) + ' ms';
  });
  function naar(t) { var x = new Date(t * 1000); return x.toLocaleDateString('nb-NO', { day: 'numeric', month: 'long' }) + ' kl. ' + x.toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' }); }

  // ---------- Fartstesten, vist i bildet mens den går ----------
  var fp = { nr: -1, kurve: [], tid: 0, fra: 0 };
  function mb(v) { return v > 0 ? Math.round(v) + ' Mbit/s' : '–'; }
  function ms(v) { return v > 0 ? Math.round(v) + ' ms' : '–'; }
  function fpKurve() {
    var k = fp.kurve, m = Math.max.apply(null, k.concat(1)), p = k.map(function (v, i) { return (i / Math.max(k.length - 1, 40) * 400).toFixed(1) + ',' + (67 - v / m * 62).toFixed(1); });
    $('fp-linje').setAttribute('points', p.join(' ')); $('fp-flate').setAttribute('d', p.length > 1 ? 'M0,70 L' + p.join(' L') + ' L' + p[p.length - 1].split(',')[0] + ',70 Z' : '');
  }
  function fpAndel(a) { a = Math.round(a * 100); $('fp-andel').firstChild.style.width = a + '%'; $('fp-andel').setAttribute('aria-valuenow', a); }
  function fpSlutt(t, lagret) { $('fp-melding').textContent = t; $('fp-melding').classList.toggle('lagret', !!lagret); $('fp-knapper').hidden = false; $('fp-ferdig').focus({ preventScroll: true }); }
  function fpHent() {
    clearTimeout(fp.tid); if ($('fartpanel').hidden) return;
    fetch('/api/fart-live').then(function (r) { return r.json(); }).then(function (d) {
      var l = d.live, f = d.siste, v = d.vanlig;
      if (l.kjorer) {
        $('fp-tall').textContent = Math.round(l.naa); $('fp-retning').textContent = l.fase === 'opp' ? 'Laster opp' : 'Laster ned'; fpAndel(l.andel);
        if (l.fase !== fp.fase) { fp.fase = l.fase; fp.kurve = []; } if (l.naa > 0) fp.kurve.push(l.naa); fpKurve(); if (l.ned > 0) $('fp-ned').textContent = mb(l.ned);
      } else if (l.nr > fp.nr) {
        if (l.feil) { $('fp-retning').textContent = 'Stoppet'; fpSlutt(l.feil); return; }
        fpAndel(1); $('fp-tall').textContent = Math.round(f.ned); $('fp-retning').textContent = 'Ferdig';
        $('fp-ned').textContent = mb(f.ned); $('fp-opp').textContent = mb(f.opp); $('fp-ping').textContent = ms(f.ping); $('fp-last').textContent = ms(Math.max(f.pned || 0, f.popp || 0));
        fpSlutt('Lagret i statistikken.' + (v && v.n > 2 ? ' Vanligvis får du ' + Math.round(v.ned) + ' ned og ' + Math.round(v.opp) + ' opp.' : '') + (f.mb > 0 ? ' Testen brukte ' + Math.round(f.mb) + ' MB.' : ''), true); return;
      } else if (Date.now() - fp.fra > 60000) { fpSlutt('Testen kom ikke i gang. Prøv igjen.'); return; }
      fp.tid = setTimeout(fpHent, 400);
    }).catch(function () { if (Date.now() - fp.fra > 90000) fpSlutt('Mistet kontakten med programmet. Prøv igjen.'); else fp.tid = setTimeout(fpHent, 1500); });
  }
  window.vaktFart = function () {
    if (!s || !s.kan_endre) return;
    if (s.pause) { window.vaktToast('Målingene står på pause. Trykk «Start alle målinger» først.'); return; }
    til('f-status'); $('fartpanel').hidden = false; $('f-scene').setAttribute('data-fart', '1');
    ['fp-tall', 'fp-ned', 'fp-opp', 'fp-ping', 'fp-last'].forEach(function (id) { $(id).textContent = '–'; });
    $('fp-retning').textContent = 'Starter'; $('fp-melding').textContent = 'Tar omtrent 20 sekunder.'; $('fp-melding').classList.remove('lagret'); $('fp-knapper').hidden = true;
    fp.kurve = []; fp.fase = ''; fp.fra = Date.now(); fpKurve(); fpAndel(0);
    fetch('/api/fart-naa', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: '{}' }).then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); })
      .then(function (r) { fp.nr = r.nr; fpHent(); }).catch(function () { fpSlutt('Fikk ikke startet testen. Prøv igjen.'); });
  };
  $('fp-igjen').addEventListener('click', function () { window.vaktFart(); });
  $('fp-ferdig').addEventListener('click', function () { clearTimeout(fp.tid); $('fartpanel').hidden = true; $('f-scene').removeAttribute('data-fart'); $('b-hurtigfart').focus({ preventScroll: true }); });

  // ---------- Hva er nytt ----------
  var spurt = false;
  function nytt() {
    if (spurt || !s || !s.godtatt || !s.kan_endre || s.fraLager) return; spurt = true;
    try {
      var foer = localStorage.getItem('vakt-sett-versjon'), brukt = !!localStorage.getItem('vakt-veiledning');
      if (foer !== s.versjon && (foer || brukt)) { $('nyttlinje-t').textContent = 'Starlink-vakt er oppdatert til ' + s.versjon + '.'; $('nyttlinje').hidden = false; } else localStorage.setItem('vakt-sett-versjon', s.versjon);
    } catch (e) { /* uten lagring vises den ikke */ }
  }
  function lukk() { $('nyttlinje').hidden = true; try { localStorage.setItem('vakt-sett-versjon', s.versjon); } catch (e) { /* vises igjen neste gang */ } }
  $('b-nyttlukk').addEventListener('click', lukk);
  $('b-nyttlinje').addEventListener('click', function () { lukk(); $('b-nytt').click(); });

  document.addEventListener('vakt-status', function (e) {
    s = e.detail.s; token = e.detail.token; nytt();
    var f = s.siste_fart; if (f) $('vk-fart').textContent = 'Sist ' + Math.round(f.ned) + ' ned og ' + Math.round(f.opp) + ' opp';
    $('b-hurtigjorda').disabled = !s.kan_endre;
    var eg = s.eget, et = $('i-eget'); et.hidden = !eg;
    if (eg) et.textContent = 'Programmet bruker ' + String(eg.cpu).replace('.', ',') + ' % av én prosessorkjerne i snitt, og ' + eg.mb + ' MB minne. Vinduet i nettleseren kommer i tillegg, og hviler når du ikke har brukt det på tre minutter.';
  });
})();
