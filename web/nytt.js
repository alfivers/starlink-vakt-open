// Starlink-vakt 0.7.4: app-følelsen og de nye kortene. Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); };
  var hver = function (sel, f) { Array.prototype.forEach.call(document.querySelectorAll(sel), f); };
  var s = null, token = '', forrigeFart = false;
  function el(navn, klasse, tekst) { var e = document.createElement(navn); if (klasse) e.className = klasse; if (tekst != null) e.textContent = tekst; return e; }
  function tall(v, d) { return Number(v).toFixed(d == null ? 1 : d).replace('.', ','); }
  function klokke(t, dato) { var d = new Date(t * 1000), k = d.toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' }); return dato ? d.toLocaleDateString('nb-NO', { day: 'numeric', month: 'short' }) + ' ' + k : k; }
  function byte(b) { return b >= 1e12 ? tall(b / 1e12, 2) + ' TB' : b >= 1e9 ? tall(b / 1e9) + ' GB' : b >= 1e6 ? Math.round(b / 1e6) + ' MB' : Math.round(b / 1e3) + ' kB'; }
  function les(sti) { return fetch(sti, { cache: 'no-store' }).then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); }); }
  function send(sti, data) { return fetch(sti, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: JSON.stringify(data || {}) }).then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); }); }
  function husket(n, std) { try { var v = JSON.parse(localStorage.getItem('vakt-' + n)); return v == null ? std : v; } catch (e) { return std; } }
  function husk(n, v) { try { localStorage.setItem('vakt-' + n, JSON.stringify(v)); } catch (e) {} }
  function rad(ul, tittel, verdi, under, klasse) { var li = el('li', klasse || ''); li.appendChild(el('b', '', tittel)); li.appendChild(el('span', '', verdi)); if (under) li.appendChild(el('small', '', under)); ul.appendChild(li); return li; }

  var toastTid = 0;
  function toast(t, ms) { var b = $('toast'), feil = /^Fikk ikke/.test(t); b.textContent = t; b.classList.toggle('feil', feil); b.hidden = false; clearTimeout(toastTid); toastTid = setTimeout(function () { b.hidden = true; }, ms || (feil ? 7000 : 3500)); } // feil står lenger og er røde
  window.vaktToast = toast; // én beskjed om gangen, også fra levende.js
  function jobber(knapp, paa) { knapp.classList.toggle('jobber', paa); knapp.disabled = paa || !(s && s.kan_endre); }
  // Knapper som starter noe på serveren blir grå mens det pågår. Vis da at de jobber, og si fra når det er ferdig.
  [['b-puls', 'Målingen er ferdig'], ['b-jorda', 'Datasentrene er målt']].forEach(function (x) {
    var k = $(x[0]), var_ = false;
    new MutationObserver(function () {
      var paa = k.disabled && !!(s && s.kan_endre);
      k.classList.toggle('jobber', paa); if (var_ && !paa) toast(x[1]); var_ = paa;
    }).observe(k, { attributes: true, attributeFilter: ['disabled'] });
  });

  // ---------- Gå til et kort ----------
  function til(id) { history.replaceState(null, '', '#' + id); window.dispatchEvent(new HashChangeEvent('hashchange')); }
  hver('[data-til]', function (k) { k.addEventListener('click', function () { til(k.getAttribute('data-til')); }); });
  function fart() { window.vaktFart(); }
  function diagnose() { til('innstillinger'); $('ig-verktoy').open = true; $('i-diagnose').click(); $('i-diagnose').scrollIntoView({ block: 'center' }); } // om kopieringen gikk, står ved knappen

  var handlinger = { sjekk: sjekk, fart: fart, diagnose: diagnose };
  hver('[data-handling]', function (k) { k.addEventListener('click', function () { handlinger[k.getAttribute('data-handling')](); }); });

  // ---------- Sjekk nå ----------
  function sjekkPunkter() {
    var n = s.naa || {}, l = s.lokal || {}, d = l.dish, w = l.wifi, ut = [];
    function p(ok, navn, tekst) { ut.push([ok, navn, tekst]); }
    var ping = n.A > 0 ? n.A : n.B;
    p(!n.Brudd && ping > 0 && ping < 100, 'Internett', n.Brudd ? 'Brudd akkurat nå' : ping > 0 ? 'Svarer på ' + Math.round(ping) + ' ms' : 'Ingen svar på siste ping');
    if (l.ruter && l.ruter_maate !== 'stum') p(l.ruter_ms > 0 && l.ruter_ms < (l.ruter_kilde === 'starlink' ? 100 : 20), 'Ruteren', l.ruter_ms > 0 ? 'Svarer på ' + tall(l.ruter_ms) + ' ms' : 'Svarer ikke');
    if (w && !w.ukjent) p(w.signal >= 60, 'Wi-Fi', 'Signal ' + w.signal + ' %' + (w.baand ? ' på ' + w.baand : ''));
    if (d) {
      var alvor = (d.varsler || []).filter(function (v) { return !/heating|power_save|install/.test(v); });
      p(!alvor.length && !d.aarsak, 'Antennen', d.aarsak ? 'Melder: ' + ((window.vaktKodeNavn || {})[d.aarsak] || d.aarsak) : alvor.length ? 'Har meldinger, se «Antennen og hjemmenettet»' : 'Ingen feil');
      p(window.vaktGrense.hindring(d.hindring) === 'godt', 'Fri sikt', 'Hindret ' + tall(d.hindring, 2) + ' % av tiden');
      if (d.kabel) p(d.kabel >= 1000, 'Kabel til ruteren', d.kabel + ' Mbit/s');
    } else if (l.dish_feil && ((s.status || {}).nett || s.nett || 'sl') === 'sl') p(false, 'Antennen', l.dish_feil); // andre nett har ingen antenne
    return ut;
  }
  function fyll(ul, punkter) {
    ul.textContent = '';
    punkter.forEach(function (p) { var li = el('li', p[0] ? 'ok' : 'ikke'); li.appendChild(el('i', '', p[0] ? '✓' : '!')); li.appendChild(el('b', '', p[1])); li.appendChild(el('span', '', p[2])); ul.appendChild(li); });
  }
  function sjekk() { if (!s) return; fyll($('sjekk-liste'), sjekkPunkter()); $('sjekk-boks').showModal(); }
  $('b-sjekk').addEventListener('click', sjekk);
  $('sjekk-lukk').addEventListener('click', function () { $('sjekk-boks').close(); });

  // ---------- Antennen: juster og helsekort ----------
  function visAntennen() {
    var d = s.lokal && s.lokal.dish;
    $('f-trafikk').hidden = !d || s.ser_bruk === false;
    if (d) $('v-trafikk').textContent = tall(d.ned || 0) + ' / ' + tall(d.opp || 0);
    $('justerkort').classList.toggle('uten', !(d && d.retning));
    $('helsekort').classList.toggle('uten', !d);
    if (!d) return;
    if (d.retning) { // retningen og rådet står i nytt079.js
      $('just-hindr').textContent = tall(d.hindring, 2) + ' %';
      $('just-hindr-u').textContent = d.hindret_naa ? 'Noe står i veien nå' : 'Fritt akkurat nå';
    }
    var h = [[!!d.gps_ok, 'GPS', (d.gps_sat || 0) + ' satellitter'], [!d.signal_lavt, 'Signal', d.signal_lavt ? 'Har vært lavt lenge' : d.signal ? Math.round(d.signal) + ' %' : 'Normalt'],
      [window.vaktGrense.hindring(d.hindring) === 'godt', 'Fri sikt', 'Hindret ' + tall(d.hindring, 2) + ' %'], [!(d.varsler || []).some(function (v) { return /thermal/.test(v); }), 'Temperatur', (d.varsler || []).some(function (v) { return /thermal/.test(v); }) ? 'For varm' : 'Normal']];
    if (d.kabel) h.push([d.kabel >= 1000, 'Kabel', d.kabel + ' Mbit/s']);
    if (d.oppe != null) h.push([d.oppe > 3600, 'Siden sist omstart', d.oppe > 86400 ? Math.floor(d.oppe / 86400) + ' døgn' : d.oppe < 3600 ? 'under 1 time' : d.oppe < 7200 ? '1 time' : Math.floor(d.oppe / 3600) + ' timer']);
    var ok = h.filter(function (x) { return x[0]; }).length;
    $('helse-dom').textContent = ok + ' av ' + h.length + ' er i orden' + (ok === h.length ? '. Antennen har det bra.' : '.');
    fyll($('helse-liste'), h);
  }

  // ---------- Forbruk ----------
  var naRad = [], forbruk = null;
  function tegnNa() {
    var c = $('c-na'), b = c.clientWidth, h = 90; if (!b) return;
    var dpr = window.devicePixelRatio || 1; c.width = b * dpr; c.height = h * dpr;
    var g = c.getContext('2d'), stil = getComputedStyle(document.body); g.setTransform(dpr, 0, 0, dpr, 0, 0); g.clearRect(0, 0, b, h);
    var maks = Math.max.apply(null, naRad.map(function (x) { return Math.max(x[0], x[1]); }).concat([5]));
    [['--c-ned', 0], ['--up', 1]].forEach(function (f) {
      g.strokeStyle = stil.getPropertyValue(f[0]); g.lineWidth = 2; g.beginPath();
      naRad.forEach(function (x, i) { var px = b - (naRad.length - 1 - i) * (b / Math.max(29, naRad.length - 1)), py = h - 4 - x[f[1]] / maks * (h - 18); if (i) g.lineTo(px, py); else g.moveTo(px, py); });
      g.stroke();
    });
    g.fillStyle = stil.getPropertyValue('--mute'); g.font = '11px system-ui,sans-serif'; g.fillText(Math.round(maks) + ' Mbit/s', 2, 11);
  }
  function soyler(boks, liste, merke, tittel) {
    var maks = Math.max.apply(null, liste.map(function (x) { return x.ned + x.opp; }).concat([1])); boks.textContent = '';
    liste.forEach(function (x, n) {
      var k = el('div'); k.title = tittel(x) + ': ned ' + byte(x.ned) + ', opp ' + byte(x.opp);
      var a = el('i', 'meg'), b = el('i'); a.style.height = Math.round(100 * x.ned / maks) + '%'; b.style.height = Math.round(100 * x.opp / maks) + '%';
      k.appendChild(a); k.appendChild(b); k.appendChild(el('small', '', merke(x, n))); boks.appendChild(k);
    });
  }
  // Brukt av linja: toppen siste døgn mot medianen av fartstestene siste uke. Forsiden (levende.js) bruker de samme tallene.
  function visBrukt(b) {
    window.vaktBrukt = b || null;
    var p = $('fb-brukt');
    if (!p) { p = el('p', 'liten'); p.id = 'fb-brukt'; $('fb-travel').parentNode.insertBefore(p, $('fb-travel').nextSibling); }
    p.hidden = !b;
    if (!b) return;
    p.textContent = b.ned >= 0
      ? 'På det meste brukte dere ' + Math.round(b.ned) + ' % av linja ned' + (b.opp >= 0 ? ' og ' + Math.round(b.opp) + ' % opp' : '') + ' siste døgn, regnet mot medianen av hastighetstestene siste uke' + (b.kap_ned > 0 && b.kap_opp > 0 ? ' (' + Math.round(b.kap_ned) + ' Mbit/s ned, ' + Math.round(b.kap_opp) + ' opp)' : '') + '.'
      : 'Hvor mye av linja dere bruker, kommer etter første hastighetstest.';
  }
  function hentForbruk() {
    les('/api/forbruk').then(function (d) {
      forbruk = d;
      var iso = new Date(Date.now() - new Date().getTimezoneOffset() * 60000).toISOString().slice(0, 10);
      var idag = d.dager.filter(function (x) { return x.d === iso; })[0];
      $('fb-idag').textContent = idag ? byte(idag.ned + idag.opp) : '–';
      $('fb-mnd').textContent = d.dager.length ? byte(d.maaned_ned + d.maaned_opp) : '–';
      soyler($('fb-timer'), d.timer, function (x, n) { return n % 6 === 0 ? klokke(x.t).slice(0, 2) : ''; }, function (x) { return 'Kl. ' + klokke(x.t, true); });
      soyler($('fb-dager'), d.dager, function (x, n) { return n % 5 === 0 ? x.d.slice(8) + '.' : ''; }, function (x) { return x.d; });
      var ft = d.fart || [], tb = $('fb-fart-rader'); tb.textContent = ''; $('fb-fart').hidden = !ft.length;
      ft.forEach(function (x) {
        var tr = el('tr'), k1 = function (v) { return Number(v).toFixed(1).replace('.', ','); }, th = el('th', '', x.navn); th.scope = 'row'; tr.appendChild(th);
        [k1(x.snitt_ned), k1(x.topp_ned), k1(x.snitt_opp), k1(x.topp_opp), x.timer < 0.1 ? 'noen min' : x.timer < 1 ? Math.round(x.timer * 60) + ' min' : Math.round(x.timer) + ' t'].forEach(function (v) { tr.appendChild(el('td', '', v)); }); tb.appendChild(tr);
      });
      $('fb-travel').textContent = (d.travel_time >= 0 ? 'Travlest på døgnet: mellom kl. ' + d.travel_time + ' og ' + (d.travel_time + 1) % 24 + ', med ' + String(d.travel_snitt).replace('.', ',') + ' Mbit/s ned i snitt. ' : '') + 'Topp er det høyeste enkeltsekundet. Dette er det dere faktisk brukte, ikke hvor fort linja kan gå.';
      var topp = d.timer.slice().sort(function (a, b) { return (b.ned + b.opp) - (a.ned + a.opp); })[0];
      $('fb-topp').textContent = topp ? 'Mest brukt: timen fra ' + klokke(topp.t, true) + ', med ' + byte(topp.ned + topp.opp) + '.' : 'Tallene kommer når antennen har vært lest noen minutter.';
      visBrukt(d.brukt);
      visKvote(d.kvote); visHvem(d.hvem);
      if (!kvoteRort) { $('fb-grense').value = d.grense > 0 ? String(d.grense) : ''; $('fb-dag').value = String(d.dag || 1); }
    }).catch(function () {});
  }
  // Datakvoten: hvor mye som er igjen, og når den er brukt opp i samme takt som den siste uka.
  var kvoteRort = false;
  function dagMnd(t) { return new Date(t * 1000).toLocaleDateString('nb-NO', { day: 'numeric', month: 'long' }); }
  function visKvote(q) {
    $('fb-kvote').hidden = !q; if (!q) return;
    var pst = q.grense > 0 ? q.brukt / q.grense * 100 : 0, igjen = Math.max(0, q.grense - q.brukt), linje = $('fb-kvote-linje');
    $('fb-kvote-tall').textContent = igjen > 0 ? byte(igjen) + ' igjen av ' + byte(q.grense) + '. ' + byte(q.brukt) + ' er brukt siden ' + dagMnd(q.fra) + '.' : 'Kvoten på ' + byte(q.grense) + ' er brukt opp. ' + byte(q.brukt) + ' er brukt siden ' + dagMnd(q.fra) + '.';
    linje.value = Math.min(100, Math.round(pst)); linje.className = pst >= 100 ? 'daarlig' : pst >= 80 || q.tomt ? 'middels' : ''; linje.textContent = Math.round(pst) + ' %';
    $('fb-kvote-spaa').textContent = (igjen <= 0 ? '' : !q.pr_dag ? 'Når den er brukt opp, kan programmet si når det har målt i ett døgn. '
      : q.tomt ? 'I samme takt som den siste uka (' + byte(q.pr_dag) + ' i døgnet) er den brukt opp ' + dagMnd(q.tomt) + '. '
        : 'I samme takt som den siste uka (' + byte(q.pr_dag) + ' i døgnet) holder den perioden ut. ') + 'Ny periode begynner ' + dagMnd(q.til) + '.';
  }
  function visHvem(h) {
    var p = $('fb-hvem'), ok = h && h.liste && h.liste.length; p.hidden = !ok; if (!ok) return;
    p.textContent = 'Brukte mest på Wi-Fi da trafikken var høy, ' + dagMnd(h.t) + ' kl. ' + klokke(h.t) + ': ' + h.liste.map(function (x) { return x.navn + ' (' + Math.round(x.mbit) + ' Mbit/s)'; }).join(', ') + '.';
  }
  ['fb-grense', 'fb-dag'].forEach(function (id) { $(id).addEventListener('input', function () { kvoteRort = true; }); });
  $('b-kvote').addEventListener('click', function () {
    var gb = parseInt($('fb-grense').value || '0', 10), dag = parseInt($('fb-dag').value || '1', 10);
    send('/api/forbruk/grense', { gb: gb, dag: dag }).then(function (r) {
      if (r && r.ok === false) { toast(r.why || 'Fikk ikke lagret. Prøv igjen.'); return; }
      kvoteRort = false; toast(gb > 0 ? 'Kvoten er lagret' : 'Kvoten er fjernet'); hentForbruk();
    }).catch(function () { toast('Fikk ikke lagret. Prøv igjen.'); });
  });

  // ---------- Enheter ----------
  function visEnheter(d) {
    var navn = husket('enhetsnavn', {}), ul = $('enh-rader'), k = $('b-enheter');
    jobber(k, d.kjorer); $('enh-vakt').checked = d.vakt; $('enh-vakt').disabled = !s.kan_endre;
    if (d.kjorer) { $('enh-status').textContent = 'Leter … det tar noen sekunder.'; setTimeout(hentEnheter, 1500); return; }
    if (!d.tid) return;
    $('enh-status').textContent = (d.liste.length === 1 ? '1 enhet' : d.liste.length + ' enheter') + ' funnet kl. ' + klokke(d.tid) + '. ' + (s.kan_endre ? 'Trykk på et navn for å endre det.' : 'Navn du har skrevet selv, vises bare på maskinen Linjevakt kjører på.');
    ul.textContent = '';
    d.liste.forEach(function (e) {
      var li = el('li', e.ny ? 'ny' : ''), inn = el('input'); inn.value = navn[e.mac] || e.navn || ''; inn.placeholder = 'Ukjent enhet'; inn.maxLength = 40; inn.setAttribute('aria-label', e.ip ? 'Navn på ' + e.ip : 'Navn på enheten'); inn.disabled = !s.kan_endre;
      inn.addEventListener('change', function () { navn[e.mac] = inn.value; husk('enhetsnavn', navn); toast('Navnet er lagret'); });
      li.appendChild(inn); li.appendChild(el('span', '', e.ny ? 'Ny' : '')); li.appendChild(el('small', '', e.ip)); ul.appendChild(li);
    });
  }
  function hentEnheter() { les('/api/enheter').then(visEnheter).catch(function () {}); }
  $('b-enheter').addEventListener('click', function () { jobber(this, true); send('/api/enheter/start').then(function () { setTimeout(hentEnheter, 500); }).catch(function () { jobber($('b-enheter'), false); toast('Fikk ikke startet. Prøv igjen.'); }); });
  $('enh-vakt').addEventListener('change', function () { send('/api/enheter/start', { vakt: this.checked }).then(function () { toast('Lagret'); }).catch(function () { toast('Fikk ikke lagret. Prøv igjen.'); }); });

  // ---------- Ruteren ----------
  function ruterJobb(knapp, sti, vis) {
    jobber(knapp, true); $('rk-status').textContent = 'Spør ruteren …';
    send(sti).then(function (d) { jobber(knapp, false); $('rk-rader').textContent = ''; if (!d.ok) { $('rk-status').textContent = d.why; return; } vis(d); })
      .catch(function () { jobber(knapp, false); $('rk-status').textContent = 'Fikk ikke svar.'; });
  }
  $('b-klienter').addEventListener('click', function () {
    ruterJobb(this, '/api/ruter-klienter', function (d) {
      $('rk-status').textContent = (d.liste.length === 1 ? '1 enhet' : d.liste.length + ' enheter') + ' på Starlink-ruteren. Tallene gjelder siden hver enhet koblet seg til.';
      d.liste.forEach(function (k) {
        var u = ['Ned ' + byte(k.ned) + ', opp ' + byte(k.opp)];
        if (k.baand) u.push(k.baand + (k.hopp > 0 ? ', gjennom ' + k.hopp + (k.hopp === 1 ? ' meshpunkt' : ' meshpunkter') : ''));
        if (k.r_ned > 0) u.push('kobling ' + Math.round(k.r_ned) + ' / ' + Math.round(k.r_opp || 0) + ' Mbit/s');
        if (k.ping > 0) u.push('ping ' + tall(k.ping) + ' ms' + (k.tap > 0 ? ', tap ' + tall(k.tap) + ' %' : ''));
        if (k.bremset) u.push('farten er begrenset i ruteren');
        rad($('rk-rader'), k.navn, byte(k.ned + k.opp), u.join(' · '));
      });
    });
  });
  $('b-upnp').addEventListener('click', function () {
    ruterJobb(this, '/api/upnp', function (d) {
      $('rk-status').textContent = 'Ruterens egen teller. Noen rutere nullstiller den ved 4 GB.';
      rad($('rk-rader'), 'Totalt tatt imot', byte(d.ned)); rad($('rk-rader'), 'Totalt sendt', byte(d.opp));
      if (d.siden) rad($('rk-rader'), 'Siden kl. ' + klokke(d.siden), byte(d.d_ned + d.d_opp), 'ned ' + byte(d.d_ned) + ', opp ' + byte(d.d_opp));
    });
  });

  // ---------- Mesh og dekning ----------
  var punkt = '';
  function punktNavn(p) { return husket('punkter', {})[p] || 'Punkt ' + p; }
  function hentWifi() {
    return les('/api/wifi-naa').then(function (d) {
      var w = d.wifi; punkt = w && w.punkt || '';
      $('mesh-naa').textContent = punkt ? 'Nå: ' + punktNavn(punkt) + ', signal ' + w.signal + ' %' + (w.baand ? ', ' + w.baand : '') : w ? 'Trådløs, men tilgangspunktet kan ikke leses på denne maskinen.' : 'Maskinen står på kabel, eller Wi-Fi kan ikke leses.';
      var ul = $('mesh-rader'); ul.textContent = '';
      d.bytter.slice(-10).reverse().forEach(function (b) { rad(ul, punktNavn(b.punkt), 'kl. ' + klokke(b.t), 'signal ' + b.signal + ' %' + (b.baand ? ', ' + b.baand : '')); });
      return d;
    });
  }
  $('b-meshnavn').addEventListener('click', function () {
    var n = $('mesh-navn').value.trim(); if (!punkt || !n) { toast(punkt ? 'Skriv et navn først' : 'Ingen tilgangspunkt å navngi'); return; }
    var p = husket('punkter', {}); p[punkt] = n; husk('punkter', p); $('mesh-navn').value = ''; toast('Navnet er lagret'); hentWifi();
  });
  function visDekning() {
    var l = husket('dekning', []), ul = $('dek-rader'); ul.textContent = '';
    l.slice().sort(function (a, b) { return b.signal - a.signal; }).forEach(function (r) {
      rad(ul, r.rom, r.signal + ' %', { godt: 'God dekning', middels: 'Brukbar', daarlig: 'Svak' }[window.vaktGrense.wifi(r.signal)] + (r.ms > 0 ? ', ruteren svarer på ' + tall(r.ms) + ' ms' : '') + (r.punkt ? ', ' + punktNavn(r.punkt) : ''));
    });
  }
  $('b-dek').addEventListener('click', function () {
    var rom = $('dek-rom').value.trim(); if (!rom) { $('dek-status').textContent = 'Skriv navnet på rommet først.'; return; }
    hentWifi().then(function (d) {
      if (!d.wifi || d.wifi.ukjent) { $('dek-status').textContent = 'Maskinen må stå på Wi-Fi.'; return; }
      var l = husket('dekning', []).filter(function (r) { return r.rom !== rom; }); l.push({ rom: rom, signal: d.wifi.signal, ms: d.ruter_ms, punkt: d.wifi.punkt || '' }); husk('dekning', l.slice(-40));
      $('dek-status').textContent = ''; $('dek-rom').value = ''; visDekning(); toast(rom + ': ' + d.wifi.signal + ' %');
    }).catch(function () { $('dek-status').textContent = 'Fikk ikke målt.'; });
  });
  window.vaktToTrykk($('b-dek-tom'), 'Trykk en gang til for å tømme', function () { husk('dekning', []); visDekning(); });
  // Hvilken knapp som er valgt, sies også til skjermlesere fra start.
  hver('#periode button,#dagvalg button,#loggfilter button,#bruddsort button', function (k) { k.setAttribute('aria-pressed', String(k.classList.contains('paa'))); });
  // Enter gjør det samme som knappen ved siden av feltet.
  [['i-kode', 'b-kode'], ['fb-grense', 'b-kvote'], ['fb-dag', 'b-kvote'], ['mesh-navn', 'b-meshnavn'], ['dek-rom', 'b-dek'], ['g-postnr', 'vv-neste'], ['hook-lenke', 'b-hook-paa']].forEach(function (p) {
    if ($(p[0]) && $(p[1])) $(p[0]).addEventListener('keydown', function (e) { if (e.key === 'Enter') { e.preventDefault(); $(p[1]).click(); } });
  });

  // ---------- Kanaler ----------
  $('b-kanal').addEventListener('click', function () {
    var k = this; jobber(k, true); $('kanal-dom').textContent = 'Lytter etter nett …';
    send('/api/kanaler').then(function (d) {
      jobber(k, false); var ul = $('kanal-rader'); ul.textContent = '';
      if (!d.ok) { $('kanal-dom').textContent = d.why; return; }
      var egen = d.kanaler.filter(function (c) { return c.kanal === d.egen; })[0];
      $('kanal-dom').textContent = egen ? 'Du bruker kanal ' + d.egen + ', som deles av ' + egen.antall + (egen.antall === 1 ? ' tilgangspunkt.' : ' tilgangspunkter.') + (egen.sterke > 2 ? ' Det kan være trangt. Noen av dem kan være dine egne. Hakker det, prøv en annen kanal i ruteren.' : ' Det er greit.') : 'Så mange nett bruker hver kanal rundt deg.';
      d.kanaler.forEach(function (c) { rad(ul, 'Kanal ' + c.kanal + (c.kanal === d.egen ? ' (din)' : ''), c.antall + (c.antall === 1 ? ' nett' : ' nett'), c.sterke + ' med sterkt signal'); });
    }).catch(function () { jobber(k, false); $('kanal-dom').textContent = 'Fikk ikke sjekket.'; });
  });

  // ---------- Spilltest ----------
  var spillVenter = false;
  function visSpill(d) {
    jobber($('b-spill'), d.kjorer);
    if (d.kjorer) { $('spill-dom').textContent = 'Tester … det tar ti sekunder.'; setTimeout(hentSpill, 1000); return; }
    var r = d.res; if (!r) return;
    var t = Object.keys(r.sentre).map(function (id) { return [r.navn[id] || id, r.sentre[id]]; }).sort(function (a, b) { return (a[1] || 1e9) - (b[1] || 1e9); });
    var best = t.length && t[0][1] ? t[0][1] : 0;
    var god = best > 0 && best < 70 && r.jitter < 30 && r.tap < 1, grei = best > 0 && best < 120 && r.jitter < 50 && r.tap < 3;
    $('spill-dom').textContent = god ? 'Klar for spill.' : grei ? 'Spillbart, men ikke perfekt.' : 'Dårlig akkurat nå.';
    var ul = $('spill-rader'); ul.textContent = '';
    t.forEach(function (x) { rad(ul, x[0], x[1] ? Math.round(x[1]) + ' ms' : 'fikk ikke svar'); });
    rad(ul, 'Jitter', tall(r.jitter) + ' ms', 'opp til 30 ms er vanlig på Starlink'); rad(ul, 'Tap', tall(r.tap) + ' %');
    rad(ul, 'Åpning for spill (NAT)', r.nat === 'aapen' ? 'Trolig grei' : r.nat === 'streng' ? 'Streng' : 'Ukjent', r.nat === 'streng' ? 'Noen spill og talechat kan slite.' : '');
    if (spillVenter) { spillVenter = false; toast('Spilltesten er ferdig'); }
  }
  function hentSpill() { les('/api/spill').then(visSpill).catch(function () {}); }
  $('b-spill').addEventListener('click', function () { spillVenter = true; jobber(this, true); send('/api/spill/start').then(function () { setTimeout(hentSpill, 500); }).catch(function () { jobber($('b-spill'), false); toast('Fikk ikke startet. Prøv igjen.'); }); });

  // ---------- Kort på skjermen: velg og flytt ----------
  var FASTE = ['nyversjon', 'domkort', 'sakerkort', 'innstillinger', 'omkort', 'tilbakemelding'];
  function kortListe() { return Array.prototype.filter.call(document.querySelectorAll('#oversikt > [data-side][id]'), function (k) { return FASTE.indexOf(k.id) < 0 && k.getAttribute('data-side') !== 'innstillinger'; }); }
  var KORTNAVN = { handlinger: 'Hurtigknapper', maalelinje: 'Beskjed om målingene', nyttlinje: 'Beskjed om ny versjon', reservelinje: 'Beskjed om VPN og annen linje', 'f-status': 'Linja nå', flisene: 'Nøkkeltall', 'flis-ant': 'Nøkkeltall for antennen', antkort: 'Antennen: sikt, strøm og oppstart', fremkort: 'Været framover', sakstatus: 'Åpne saker', verktoyflis: 'Verktøyknapper', ukegrafer: 'Ping gjennom uka', histover: 'Oversikt over perioden', histping: 'Ping i perioden', histfart: 'Fart i perioden' }; // faste navn går foran overskriften i kortet
  function kortNavn(k) { var h = k.querySelector('h2'); return KORTNAVN[k.id] || (h ? h.textContent : k.id); }
  var standard = kortListe().map(function (k) { return k.id; });
  var FANER = { oversikt: 'Nå', saker: 'Saker', nettet: 'Nettet mitt', historikk: 'Statistikk', norge: 'Norge Rundt', verktoy: 'Verktøy' };
  function ordne(rekke) {
    var forelder = $('oversikt'), alle = kortListe();
    Object.keys(FANER).forEach(function (f) {
      var her = alle.filter(function (k) { return k.getAttribute('data-side') === f; });
      var plasser = her.map(function (k) { var p = document.createComment(''); forelder.insertBefore(p, k); return p; });
      her.sort(function (a, b) { var x = rekke.indexOf(a.id), y = rekke.indexOf(b.id); if (a.id === 'loggkort' || b.id === 'loggkort') return a.id === 'loggkort' ? 1 : -1; return (x < 0 ? (a.id === 'statkort' ? -1 : 999) : x) - (y < 0 ? (b.id === 'statkort' ? -1 : 999) : y); });
      her.forEach(function (k, i) { forelder.replaceChild(k, plasser[i]); });
      if (f === 'nettet') { var ids = her.map(function (k) { return k.id; }); forelder.classList.toggle('egen-rekke', ids.join() !== standard.filter(function (x) { return ids.indexOf(x) >= 0; }).join()); } // egen rekkefølge går foran grupperingen
    });
  }
  // Festede kort (stjernen i overskriften) flyttes til «Nå», rett under toppen, i den rekkefølgen de ble festet.
  var IKKEFEST = ['verktoyflis', 'statkort', 'histover', 'histping', 'histfart', 'stattabkort', 'loggkort', 'norgekort'], hjem = {};
  kortListe().forEach(function (k) {
    var f = k.getAttribute('data-side'), h = k.querySelector('h2'); hjem[k.id] = f;
    if (f === 'oversikt' || !h || IKKEFEST.indexOf(k.id) >= 0) return;
    var b = el('button', 'fest'); b.type = 'button'; h.appendChild(b);
    b.addEventListener('click', function () {
      var l = husket('kort', {}), fest = l.fest || [], paa = fest.indexOf(k.id) < 0;
      l.fest = paa ? fest.concat(k.id) : fest.filter(function (x) { return x !== k.id; }); husk('kort', l); brukValg();
      toast(paa ? '«' + kortNavn(k) + '» ligger nå øverst under «Nå»' : '«' + kortNavn(k) + '» er tilbake under «' + FANER[f] + '»');
    });
  });
  function settFest(fest) {
    kortListe().forEach(function (k) {
      var b = k.querySelector('h2 .fest'), paa = fest.indexOf(k.id) >= 0; if (!b) return;
      k.classList.toggle('festet', paa); k.setAttribute('data-side', paa ? 'oversikt' : hjem[k.id]); if (paa) k.classList.remove('annet-del');
      b.setAttribute('aria-pressed', paa); b.title = paa ? 'Ta bort fra «Nå»' : 'Fest øverst under «Nå»'; b.setAttribute('aria-label', b.title);
    });
    if (window.vaktHist) window.vaktHist(); // et kort som er løsnet, skal tilbake til temaet sitt
  }
  function brukValg() {
    var v = husket('kort', {}), fest = v.fest || [], rekke = (v.rekke || standard).filter(function (x) { return fest.indexOf(x) < 0; });
    settFest(fest); rekke.splice.apply(rekke, [rekke.indexOf('f-status') + 1, 0].concat(fest)); ordne(rekke);
    window.vaktVisFane();
    kortListe().forEach(function (k) { k.classList.toggle('valgt-bort', (v.skjult || []).indexOf(k.id) >= 0); });
    var ul = $('kortvalg'); ul.textContent = '';
    var forrige = '';
    kortListe().forEach(function (k) {
      var f = k.getAttribute('data-side'); if (f !== forrige) { forrige = f; ul.appendChild(el('li', 'fanenavn', FANER[f] || f)); }
      var li = el('li', k.classList.contains('sl-bare') ? 'sl-bare' : ''), l = el('label', 'kryss'), c = el('input'), opp = el('button', '', '▲'); c.type = 'checkbox'; c.checked = (v.skjult || []).indexOf(k.id) < 0; opp.type = 'button'; opp.setAttribute('aria-label', 'Flytt ' + kortNavn(k) + ' opp');
      c.addEventListener('change', function () { var sk = (husket('kort', {}).skjult || []).filter(function (x) { return x !== k.id; }); if (!c.checked) sk.push(k.id); lagreValg(sk, null); });
      opp.addEventListener('click', function () {
        var r = kortListe().map(function (x) { return x.id; }), samme = kortListe().filter(function (x) { return x.getAttribute('data-side') === f && !x.classList.contains('festet'); }).map(function (x) { return x.id; }), i = samme.indexOf(k.id);
        if (i < 1) return; var a = r.indexOf(k.id), b = r.indexOf(samme[i - 1]); r[a] = samme[i - 1]; r[b] = k.id; lagreValg(null, r);
      });
      l.appendChild(c); l.appendChild(el('span', '', kortNavn(k))); li.appendChild(l); li.appendChild(opp); ul.appendChild(li);
    });
  }
  function lagreValg(skjult, rekke) { var v = husket('kort', {}); if (skjult) v.skjult = skjult; if (rekke) v.rekke = rekke; husk('kort', v); brukValg(); }
  $('b-kort-nullstill').addEventListener('click', function () { husk('kort', {}); ordne(standard); brukValg(); toast('Tilbake til standard'); });
  brukValg();

  // ---------- Lange forklaringer brettes sammen ----------
  hver('p.forklar', function (p) {
    var d = el('details', 'hjelp'); d.appendChild(el('summary', '', 'Hva betyr dette?'));
    p.parentNode.insertBefore(d, p); d.appendChild(p);
  });

  var meny = $('sidemeny');

  // ---------- Søk og hurtigtaster ----------
  var treff = [], valgt = 0;
  function alle() {
    var ut = [{ n: 'Status', f: sjekk }, { n: 'Hastighetstest', f: fart }, { n: 'Kopier diagnose', f: diagnose }];
    hver('#oversikt > [data-side], #hjelpdel > [data-side]', function (k) { var h = k.querySelector('h2'); if (h && k.id && !k.hidden && !(k.classList.contains('sl-bare') && document.body.classList.contains('ikke-sl'))) ut.push({ n: KORTNAVN[k.id] || h.textContent, f: function () { til(k.id); } }); });
    return ut;
  }
  function visSok() {
    var q = $('sok-felt').value.trim().toLowerCase(), ul = $('sok-liste'); ul.textContent = '';
    treff = alle().filter(function (x) { return x.n.toLowerCase().indexOf(q) >= 0; }).slice(0, 10); valgt = Math.min(valgt, Math.max(0, treff.length - 1));
    treff.forEach(function (x, i) { var li = el('li'), b = el('button', i === valgt ? 'paa' : '', x.n); b.type = 'button'; b.addEventListener('click', function () { $('sok-boks').close(); x.f(); }); li.appendChild(b); ul.appendChild(li); });
  }
  function aapneSok() { if (!s || !s.godtatt) return; valgt = 0; $('sok-felt').value = ''; visSok(); $('sok-boks').showModal(); $('sok-felt').focus(); }
  $('b-sok').addEventListener('click', aapneSok);
  $('sok-felt').addEventListener('input', function () { valgt = 0; visSok(); });
  $('sok-felt').addEventListener('keydown', function (e) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); valgt = (valgt + (e.key === 'ArrowDown' ? 1 : treff.length - 1)) % Math.max(1, treff.length); visSok(); }
    else if (e.key === 'Enter' && treff[valgt]) { e.preventDefault(); $('sok-boks').close(); treff[valgt].f(); }
  });
  $('sok-boks').addEventListener('click', function (e) { if (e.target === this) this.close(); });
  window.addEventListener('keydown', function (e) {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); aapneSok(); return; }
    if (e.ctrlKey || e.metaKey || e.altKey || /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement.tagName) || document.querySelector('dialog[open]')) return;
    var a = meny.querySelectorAll('a[data-fane]')[parseInt(e.key, 10) - 1];
    if (a && s && s.godtatt) a.click();
  });

  // ---------- Status ----------
  var forste = true, nesteForbruk = 0;
  document.addEventListener('vakt-status', function (e) {
    s = e.detail.s; token = e.detail.token;
    var d = s.lokal && s.lokal.dish;
    if (d && !s.fraLager && s.ser_bruk !== false) { naRad.push([d.ned || 0, d.opp || 0]); if (naRad.length > 150) naRad.shift(); }
    $('forbrukkort').hidden = $('enhetkort').hidden = s.ser_bruk === false && !s.fraLager; // andre skjermer hjemme ser begge når forbruket vises der (0.9.15)
    $('fb-na').textContent = d ? tall(d.ned || 0) + ' / ' + tall(d.opp || 0) + ' Mbit/s' : '–';
    visAntennen(); tegnNa();
    var fk = !!(s.status && s.status.fart_kjorer); $('b-fart').classList.toggle('jobber', fk); if (forrigeFart && !fk && $('fartpanel').hidden) toast('Hastighetstesten er ferdig'); forrigeFart = fk;
    ['b-enheter', 'b-klienter', 'b-upnp', 'b-kanal', 'b-spill'].forEach(function (id) { var k = $(id); if (!k.classList.contains('jobber')) k.disabled = !s.kan_endre; });
    if (Date.now() > nesteForbruk) { nesteForbruk = Date.now() + 60000; hentForbruk(); hentWifi().catch(function () {}); }
    if (forste) { forste = false; hentEnheter(); hentSpill(); visDekning(); }
  });
  window.addEventListener('resize', function () { tegnNa(); });
})();
