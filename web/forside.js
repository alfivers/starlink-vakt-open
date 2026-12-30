// Starlink-vakt 0.9.4: forsiden («Nå») delt i seks deler, med en rad brikker som følger med nedover.
// Kortene fra før fylles av de samme filene som før. Denne fila eier brikkene, overskriftene på delene, «Skjul»,
// og de nye kortene: Klar for, Siste hendelser, Antennen (med kuppelen), Passer abonnementet ditt?, Wi-Fi og ruter,
// Norge den siste timen og Du mot Norge. Alt leses fra programmet på maskinen (/api/...). Ingenting hentes utenfra
// herfra, og ingenting sendes. Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); }, rot = $('oversikt');
  var G = window.vaktGrense, ro = matchMedia('(prefers-reduced-motion:reduce)').matches;
  var s = null, serie = null, fane = 'oversikt';
  function el(t, kl, tx) { var e = document.createElement(t); if (kl) e.className = kl; if (tx != null) e.textContent = tx; return e; }
  function k(x, d) { return Number(x).toFixed(d == null ? 1 : d).replace('.', ','); }
  function to(x) { return (x < 10 ? '0' : '') + x; }
  function kl(t, sek) { var x = new Date(t * 1000); return to(x.getHours()) + ':' + to(x.getMinutes()) + (sek ? ':' + to(x.getSeconds()) : ''); }
  function dagKl(t) {
    var x = new Date(t * 1000), midn = new Date(); midn.setHours(0, 0, 0, 0);
    return (x >= midn ? 'i dag' : midn - x <= 864e5 ? 'i går' : x.toLocaleDateString('nb-NO', { day: 'numeric', month: 'short' })) + ' kl. ' + kl(t);
  }
  function tid(x) {
    x = Math.round(x); if (x < 60) return x + ' sek';
    if (x < 3600) return Math.floor(x / 60) + ' min' + (x < 600 && x % 60 ? ' ' + x % 60 + ' sek' : '');
    if (x < 86400) return Math.floor(x / 3600) + ' t ' + Math.floor(x % 3600 / 60) + ' min';
    var d = Math.floor(x / 86400); return d + (d === 1 ? ' dag' : ' dager');
  }
  function gb(x) { return x >= 1e12 ? k(x / 1e12, 2) + ' TB' : x >= 1e9 ? k(x / 1e9, 1) + ' GB' : Math.round(x / 1e6) + ' MB'; }
  function flere(n, en, fl) { return n + ' ' + (n === 1 ? en : fl); }
  function sett(e, t) { if (e && e.textContent !== t) e.textContent = t; }
  function klasse(e, grunn, niva) { var n = grunn + (niva ? ' ' + niva : ''); if (e.className !== n) e.className = n; }
  function husket(n, std) { try { var v = JSON.parse(localStorage.getItem('vakt-' + n)); return v == null ? std : v; } catch (e) { return std; } }
  function husk(n, v) { try { localStorage.setItem('vakt-' + n, JSON.stringify(v)); } catch (e) { /* fullt eller sperret */ } }
  function les(sti) { return fetch(sti, { cache: 'no-store' }).then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); }); }
  function erSl() { var st = (s && s.status) || {}; return (st.nett || (s && s.nett) || 'sl') === 'sl' || !!(s && s.lokal && s.lokal.dish); }
  function paaForsiden() { return fane === 'oversikt' && !document.hidden && !!$('f-scene').offsetParent; }

  // ---------- Fanen: delene og rekkefølgen gjelder bare «Nå» ----------
  function settFane(n) { fane = n; rot.classList.toggle('naa', n === 'oversikt'); }
  document.addEventListener('vakt-fane', function (e) { settFane(e.detail); vis(); });
  var aktiv = document.querySelector('#sidemeny a.paa[data-fane]'); settFane(aktiv ? aktiv.getAttribute('data-fane') : 'oversikt');

  // ---------- «Skjul» og «Vis» på hver del. Valget huskes på denne maskinen. ----------
  var DELER = ['linja', 'antennen', 'vaer', 'hjemme', 'dogn', 'norge'], skjult = husket('delskjul', []);
  if (!Array.isArray(skjult)) skjult = [];
  function visSkjul() {
    DELER.forEach(function (g) {
      var paa = skjult.indexOf(g) >= 0, b = document.querySelector('[data-skjul="' + g + '"]'), navn = $('del-' + g).textContent;
      rot.classList.toggle('sk-' + g, paa); b.textContent = paa ? 'Vis' : 'Skjul'; b.setAttribute('aria-expanded', String(!paa));
      b.setAttribute('aria-label', (paa ? 'Vis ' : 'Skjul ') + navn);
    });
    window.dispatchEvent(new Event('resize')); // grafene tegnes på nytt når de blir synlige
  }
  function settSkjul(g, paa) {
    skjult = skjult.filter(function (x) { return x !== g && DELER.indexOf(x) >= 0; }); if (paa) skjult.push(g);
    husk('delskjul', skjult); visSkjul(); if (!paa) vis();
  }
  DELER.forEach(function (g) { document.querySelector('[data-skjul="' + g + '"]').addEventListener('click', function () { settSkjul(g, skjult.indexOf(g) < 0); }); });
  visSkjul(); window.vaktVisDel = function (g) { if (skjult.indexOf(g) >= 0) settSkjul(g, false); };
  // En lenke til et kort i en skjult del åpner delen først.
  function aapneFor(e) { var c = e && e.closest && e.closest('[data-gr]'), g = c && c.getAttribute('data-gr'); if (g && skjult.indexOf(g) >= 0) settSkjul(g, false); }
  window.addEventListener('hashchange', function () { if (location.hash.length > 1) aapneFor(document.getElementById(location.hash.slice(1))); });
  if (location.hash.length > 1) aapneFor(document.getElementById(location.hash.slice(1)));
  $('b-adr').addEventListener('click', function () { aapneFor($('adrkort')); if (!$('adrkort').hidden) { $('adrkort').scrollIntoView({ block: 'center' }); } });

  // ---------- Brikkene: et trykk hopper til delen ----------
  Array.prototype.forEach.call(document.querySelectorAll('.delnav a'), function (a) {
    a.addEventListener('click', function (e) {
      e.preventDefault(); var g = a.getAttribute('data-hopp'), h = $('del-' + g), varSkjult = skjult.indexOf(g) >= 0;
      if (varSkjult) settSkjul(g, false);
      history.replaceState(null, '', '#del-' + g);
      // en del som nettopp ble åpnet tegner grafene sine først, så hoppet venter et øyeblikk
      setTimeout(function () { h.scrollIntoView({ behavior: ro ? 'auto' : 'smooth', block: 'start' }); }, varSkjult ? 120 : 0);
    });
  });
  // Dommen står både i brikken og ved overskriften. fersk sier hvor nye tallene er.
  function dom(g, tekst, niva, fersk) {
    var a = document.querySelector('.delnav a[data-hopp="' + g + '"]'), e = $('dd-' + g);
    sett($('db-' + g), tekst || '–'); klasse(a, a.classList.contains('sl-bare') ? 'sl-bare' : '', niva);
    sett(e, tekst || ''); e.hidden = !tekst; klasse(e, 'deldom', niva); sett($('df-' + g), fersk || '');
  }

  function wifi() { var w = s && !s.fraLager && s.lokal && s.lokal.wifi; return w && w.signal ? w : null; }

  function visDommer() {
    var n = s.naa || {}, l = s.lokal || {}, d = l.dish, st = s.status || {}, V = window.vaktVinduer;
    // Linja
    var L = window.vaktLinje(s, serie && (serie.siste || serie.punkter)), t = '', niva = '';
    if (s.fraLager) t = 'Gamle tall';
    // På VPN går vår egen ping gjennom tunnelen. Antennens egen ping gjelder Starlink-linja alene, så den vises da.
    else if (L.slag === 'maalt' && s.reserve && s.reserve.vpn) { var pp = d && d.pop_ping > 0 ? d.pop_ping : 0; t = pp ? 'På VPN · Starlink ' + Math.round(pp) + ' ms' : 'På VPN · ping ' + Math.round(L.ping) + ' ms'; niva = pp ? window.vaktGrense.ping(pp) : L.niva; }
    else if (L.slag === 'maalt') { t = 'Ping ' + Math.round(L.ping) + ' ms'; niva = L.niva; }
    else if (L.slag === 'brudd') { t = 'Brudd nå'; niva = 'daarlig'; }
    else if (L.slag === 'utennett') { t = 'Uten nett'; niva = 'daarlig'; }
    else if (L.slag === 'ujevn') { t = 'Ujevn'; niva = 'middels'; }
    else t = { pause: 'På pause', starter: 'Starter', test: 'Tester farten' }[L.slag] || L.ord;
    dom('linja', t, niva, s.fraLager ? 'Programmet svarer ikke nå' : n.Tid ? 'Siste måling kl. ' + kl(n.Tid, true) : '');
    // Antennen
    if (!d && l.dish_nekter) dom('antennen', 'Gir ikke fra seg tall', '', 'Antennen svarer, men programvaren i den stenger for lesing. Linja måles som før');
    else if (!d) dom('antennen', l.dish_feil ? (l.dish_kjent ? 'Svarer ikke nå' : 'Ikke funnet') : 'Leter', '', l.dish_kjent ? 'Antennen har svart før. Programmet prøver igjen hvert halve minutt' : l.dish_feil ? 'Får ikke kontakt med antennen' : '');
    else {
      if (d.sperre) { t = 'Sperret'; niva = 'daarlig'; }
      else if (d.aarsak) { t = 'Ikke på nett'; niva = 'daarlig'; }
      else if (d.hindring != null) { t = 'Sikt ' + k(Math.max(0, 100 - d.hindring), d.hindring > 0 && d.hindring < 1 ? 2 : 1) + ' %'; niva = G.verst(G.hindring(d.hindring), d.hindret_naa ? 'middels' : 'godt'); }
      else { t = 'På nett'; niva = 'godt'; }
      dom('antennen', t, niva, [d.hw || '', d.oppe > 0 ? 'på i ' + tid(d.oppe) : ''].filter(Boolean).join(' · '));
    }
    // Været
    var v = V && V.vaer, timer = s.mitt && s.mitt.timer, adr = s.mitt && s.mitt.adresse;
    dom('vaer', v ? v.tittel : adr || timer ? 'Henter varselet' : 'Uten sted', v ? (v.merkes ? 'middels' : 'godt') : '', timer && timer[0] ? 'Varselet gjelder fra kl. ' + kl(timer[0].t) : '');
    // Hjemme
    var w = wifi();
    if (w) dom('hjemme', 'Wi-Fi ' + w.signal + ' %', G.wifi(w.signal), abo ? 'Forbruket lest kl. ' + kl(aboTid / 1000) : '');
    else if (l.ruter_ms > 0) dom('hjemme', 'Ruter ' + (l.ruter_ms < 10 ? k(l.ruter_ms, 1) : Math.round(l.ruter_ms)) + ' ms', G.ruter(l.ruter_ms), abo ? 'Forbruket lest kl. ' + kl(aboTid / 1000) : '');
    else dom('hjemme', s.lokal_paa === false ? 'Måles ikke' : 'Kabel eller ukjent', '', abo ? 'Forbruket lest kl. ' + kl(aboTid / 1000) : '');
    // Døgnet
    if (!V) dom('dogn', 'Henter tallene', '', '');
    else {
      var na = V.natt, b = V.brudd;
      if (na && na.maalt >= 30) dom('dogn', na.antall ? flere(na.antall, 'brudd', 'brudd') + (na.paagaar ? ' i natt så langt' : ' i natt') : na.paagaar ? 'Ingen brudd i natt så langt' : 'Ingen brudd i natt', na.antall ? 'middels' : 'godt', 'Oppdatert kl. ' + kl(V.na));
      else dom('dogn', b.antall ? b.antall + ' brudd i dag' : V.oppe.idag >= 0 ? 'Ingen brudd i dag' : 'Ikke målt ennå', b.antall ? 'middels' : V.oppe.idag >= 0 ? 'godt' : '', 'Oppdatert kl. ' + kl(V.na));
    }
    // Norge
    var ra = s.sammen && s.sammen.radar, no = ra && ra.norge;
    if (no && no.av > 0) dom('norge', no.brudd ? no.brudd + ' av ' + no.av + ' har brudd' : 'Alt fungerer', window.vaktGrense.omraade(no.brudd, no.av), st.sist_sendt ? 'Oppdatert kl. ' + kl(st.sist_sendt) : '');
    else dom('norge', s.deler === false ? 'Deling er av' : 'Venter på tall', '', '');
  }

  // ---------- Klar for ----------
  var JA = { ja: ['Ja', 'ok'], greit: ['Greit', 'gul'], nei: ['Nei', 'rod'] };
  function visKlar() {
    var V = window.vaktVinduer, ul = $('klar-rader'), n = s.naa || {}, nede = !!n.Brudd && !s.pause && !s.fraLager;
    var kn = nede ? { samtale: 'nei', film: 'nei', spill: 'nei' } : (V && V.klar) || {};
    var r = [['Videosamtale', kn.samtale], ['Strømming i 4K', kn.film], ['Raske spill', kn.spill]], sum = JSON.stringify(r); if (ul.getAttribute('data-sum') === sum) return; ul.setAttribute('data-sum', sum);
    ul.textContent = '';
    r.forEach(function (x) {
      var j = JA[x[1]], li = el('li', j ? j[1] : '', x[0]); li.appendChild(el('b', '', j ? j[0] : x[0] === 'Strømming i 4K' && kn.samtale ? 'Kjør en hastighetstest' : 'Om noen minutter')); ul.appendChild(li);
    });
  }

  // ---------- Siste hendelser: de fem nyeste fra loggen. Loggen finnes bare på maskinen selv. ----------
  var hendTid = 0, hendSum = '';
  function hentHendelser() {
    if (!s || !s.godtatt || s.fraLager || !paaForsiden() || Date.now() - hendTid < 60000) return;
    hendTid = Date.now();
    les('/api/hendelser').then(function (d) {
      var l = ((d && d.liste) || []).slice().sort(function (a, b) { return b.t - a.t; }).slice(0, 5), sum = JSON.stringify(l.map(function (x) { return [x.t, x.tittel]; }));
      $('hendkort').hidden = false; $('hend-tom').hidden = !!l.length; if (sum === hendSum) return; hendSum = sum;
      var ul = $('hend-liste'); ul.textContent = '';
      l.forEach(function (x) {
        var li = el('li'), a = el('a', '', x.tittel), sp = el('span'), tm = el('time', '', dagKl(x.t).replace(' kl. ', ' ').replace(/^i /, 'I '));
        a.href = '#hendelse-' + x.t; a.title = 'Se hva som skjedde'; sp.appendChild(a);
        li.appendChild(tm); li.appendChild(el('i', x.alvor ? 'rod' : '')); li.appendChild(sp); ul.appendChild(li);
      });
    }).catch(function () { $('hendkort').hidden = true; }); // andre på hjemmenettet får ikke lese loggen
  }

  // ---------- Antennen ----------
  var STEG = [['rf', 'Radio'], ['gps', 'GPS'], ['nett', 'På nett'], ['svar', 'Svar'], ['stabil', 'Stabil']];
  function kr(v) { return v >= 100 ? Math.round(v) + ' kr' : k(v, v >= 10 ? 0 : 1) + ' kr'; }
  function tallrad(boks, liste) {
    var sum = JSON.stringify(liste); if (boks.getAttribute('data-sum') === sum) return; boks.setAttribute('data-sum', sum); boks.textContent = '';
    liste.forEach(function (x) { var d = el('div'); d.appendChild(el('b', '', x[0])); d.appendChild(el('span', '', x[1])); boks.appendChild(d); });
  }
  var himmelTid = -1;
  function visAntenne() {
    var l = s.lokal || {}, d = l.dish, h = l.hist || {}, st = s.strom, V = window.vaktVinduer;
    if (!d) {
      sett($('ant-sikt-dom'), l.dish_feil ? 'Får ikke lest antennen' : 'Leter etter antennen'); klasse($('ant-sikt-dom'), 'fs-sv', '');
      sett($('ant-sikt-tekst'), l.dish_feil ? 'Programmet får ikke kontakt med 192.168.100.1. Med egen ruter må den slippe trafikken dit, port 9200. Resten av målingene virker som før.' : '');
      $('kuppel-boks').hidden = true; tallrad($('ant-strom-tall'), []); sett($('ant-strom-tekst'), 'Kommer når antennen er lest.');
      sett($('ant-start-dom'), '–'); $('ant-start-steg').hidden = $('ant-start-navn').hidden = true; sett($('ant-start-tekst'), 'Kommer når antennen er lest.');
      sett($('ant-merket-dom'), '–'); $('ant-merket-linje').hidden = $('ant-merket-akse').hidden = true; sett($('ant-merket-tekst'), 'Kommer når antennen er lest.');
      return;
    }
    // Fri sikt
    var niva = d.hindring != null ? G.verst(G.hindring(d.hindring), d.hindret_naa ? 'middels' : 'godt') : '';
    var pst = d.hindring != null ? k(d.hindring, d.hindring > 0 && d.hindring < 1 ? 2 : 1) + ' % er blokkert' : '';
    sett($('ant-sikt-dom'), d.hindring == null ? 'Sikten er ikke målt ennå' : d.hindret_naa ? 'Noe står i veien akkurat nå. ' + pst : { godt: 'Ja. ', middels: 'Litt i veien. ', daarlig: 'Mye i veien. ' }[G.hindring(d.hindring)] + pst);
    klasse($('ant-sikt-dom'), 'fs-sv', niva === 'godt' ? '' : niva);
    $('b-ant-oyne').hidden = $('oynekort').hidden;
    if (h.himmel && h.tid !== himmelTid && paaForsiden()) { himmelTid = h.tid; les('/api/himmel').then(kuppel.kart).catch(function () { himmelTid = -1; }); }
    if (!h.himmel) { $('kuppel-boks').hidden = true; sett($('ant-sikt-tekst'), 'Antennen har ikke sendt kartet over himmelen ennå. Kuppelen kommer når det er lest.'); }
    // Strøm
    var varmer = (d.varsler || []).indexOf('is_heating') >= 0, tall = [];
    if (h.watt > 0) tall.push([Math.round(h.watt) + ' W', 'siste kvarter']);
    if (st && st.watt > 0) tall.push([Math.round(st.watt) + ' W', 'snitt i måneden']);
    if (V && V.kr >= 0 && h.watt > 0) tall.push([k(V.kr, 2) + ' kr', 'så langt i dag']);
    tallrad($('ant-strom-tall'), tall);
    sett($('ant-strom-tekst'), !tall.length ? 'Antennen har ikke oppgitt strømforbruket ennå.' : (st && st.kr_norge > 0 ? 'Anslag: ca. ' + kr(st.kr_norge) + ' i måneden med Norgespris. ' : '') + (varmer ? 'Snøsmeltingen er på nå, og da går forbruket opp.' : st && st.watt_uten > 0 && st.watt_varme > 0 ? 'Med snøsmelting ca. ' + Math.round(st.watt_varme) + ' W, ellers ca. ' + Math.round(st.watt_uten) + ' W.' : ''));
    $('b-ant-strom').hidden = $('stromkort').hidden;
    // Siste oppstart
    var t = d.start || {}, steg = STEG.filter(function (x) { return t[x[0]] > 0; }).sort(function (a, b) { return t[a[0]] - t[b[0]]; });
    sett($('ant-start-dom'), t.stabil > 0 ? 'Stabil etter ' + tid(t.stabil) : t.nett > 0 ? 'På nett etter ' + tid(t.nett) : d.oppe > 0 ? 'Har stått på i ' + tid(d.oppe) : 'Ikke oppgitt');
    var sb = $('ant-start-steg'), sn = $('ant-start-navn'), ssum = JSON.stringify(steg.map(function (x) { return t[x[0]]; }));
    sb.hidden = sn.hidden = steg.length < 2;
    if (sb.getAttribute('data-sum') !== ssum) {
      sb.setAttribute('data-sum', ssum); sb.textContent = ''; sn.textContent = ''; var forr = 0;
      steg.forEach(function (x, i) { var b = el('i', i === steg.length - 1 ? 'sist' : ''); b.style.flex = String(Math.max(1, t[x[0]] - forr)); forr = t[x[0]]; sb.appendChild(b); sn.appendChild(el('span', '', x[1])); });
      sb.setAttribute('aria-label', steg.map(function (x) { return x[1] + ' etter ' + tid(t[x[0]]); }).join(', '));
    }
    sett($('ant-start-tekst'), [d.oppe > 0 ? 'Startet ' + dagKl(Date.now() / 1000 - d.oppe) : '', d.oppstart ? 'Årsak: ' + d.oppstart : '', d.starter > 0 ? 'Startet ' + flere(d.starter, 'gang', 'ganger') + ' i alt' : ''].filter(Boolean).join('. ') + (d.oppe > 0 || d.oppstart ? '.' : ''));
    // Hva har antennen merket?
    var m = h.sml, tl = $('ant-merket-linje'), ak = $('ant-merket-akse');
    tl.hidden = ak.hidden = !m;
    if (!m) { sett($('ant-merket-dom'), 'Loggen er ikke lest ennå'); sett($('ant-merket-tekst'), 'Antennen fører sin egen logg over brudd. Den kommer etter noen minutter.'); return; }
    sett($('ant-merket-dom'), !m.antenne && !m.egne ? 'Ingen brudd' : flere(m.antenne, 'brudd', 'brudd') + ' i antennens logg');
    var na = Date.now() / 1000, fra = Math.min(m.fra, na - 600), P = function (x) { return Math.max(0, Math.min(100, (x - fra) / (na - fra) * 100)); }, biter = [];
    if (d.oppe > 0 && na - d.oppe >= fra) biter.push([P(na - d.oppe), 0.8, 'start']);
    (h.brudd || []).forEach(function (x) { if (x.s >= fra) biter.push([P(x.s), Math.max(0.6, x.d / (na - fra) * 100), 'ant']); });
    ((serie && serie.alle_brudd) || []).forEach(function (x) { if (x.s >= fra) biter.push([P(x.s), Math.max(0.6, x.d / (na - fra) * 100), 'egne']); });
    var bsum = JSON.stringify(biter.map(function (x) { return [Math.round(x[0] * 10), x[2]]; }));
    if (tl.getAttribute('data-sum') !== bsum) {
      tl.setAttribute('data-sum', bsum); tl.textContent = '';
      biter.slice(-80).forEach(function (x) { var i = el('i', x[2]); i.style.left = x[0].toFixed(2) + '%'; i.style.width = x[1].toFixed(2) + '%'; tl.appendChild(i); });
      tl.setAttribute('aria-label', 'Tidslinje siden ' + dagKl(m.fra) + ' med ' + biter.length + ' merker');
    }
    var fraT = dagKl(fra).replace(/^i /, 'I ');
    if (ak.getAttribute('data-sum') !== fraT) { ak.setAttribute('data-sum', fraT); ak.textContent = ''; ak.appendChild(el('span', '', fraT)); ak.appendChild(el('span', '', 'Nå')); }
    sett($('ant-merket-tekst'), 'Gult: antennen startet. Blått: antennens egen logg. Rødt: brudd programmet målte. Programmet målte ' + flere(m.egne, 'brudd', 'brudd')
      + (m.felles ? ', ' + m.felles + ' så begge' : '') + (m.bare_ant ? ', ' + m.bare_ant + ' så bare antennen' : '') + (m.bare_egne ? ', ' + m.bare_egne + ' så bare programmet' : '') + (m.korte ? '. ' + flere(m.korte, 'kort hakk', 'korte hakk') + ' under 3 sek' : '') + '.');
  }

  // ---------- Kuppelen: himmelen over antennen. Snurrer sakte, og kan dras rundt og opp og ned. ----------
  // Hver prikk er en retning på himmelen. Rød betyr at antennen har målt at noe står i veien der. Midten av kartet er
  // rett opp, og kanten er horisonten. På faste abonnement står kartet med nord øverst og øst til høyre, og da tegnes
  // N, S, Ø og V (nord: true fra /api/himmel). På abonnement for bruk i fart følger kartet antennen, og de tegnes ikke.
  var kuppel = (function () {
    var sv = $('kuppel'), sv2 = $('nt-kuppel').appendChild(sv.cloneNode(false)), NS = 'http://www.w3.org/2000/svg', cx = 160, R = 74, RR = 85, RINGER = 9, pk = [], mk = [], ring = null;
    sv2.removeAttribute('id'); // kopien i ruta under linja
    var snu = -0.9, hell = 0.27, dra = null, hvil = 0, sist = 0, synlig = true, harKart = false, roede = 0, maalte = 0;
    function ny(t, a) { var e = document.createElementNS(NS, t); Object.keys(a || {}).forEach(function (x) { e.setAttribute(x, a[x]); }); sv.appendChild(e); return e; }
    function bygg() {
      ring = ny('ellipse', { cx: cx, fill: 'none', stroke: '#38bdf8', 'stroke-opacity': '.55', 'stroke-width': '1.5', 'stroke-dasharray': '3 5' });
      for (var r = 0; r < RINGER; r++) {
        var h = r / (RINGER - 1) * Math.PI / 2 * 0.97, n = Math.max(1, Math.round(40 * Math.cos(h)));
        for (var i = 0; i < n; i++) pk.push({ az: i / n * 2 * Math.PI, el: h, r: r, i: i, n: n, c: ny('circle', { fill: '#e8edf9' }), rod: false, tom: false });
      }
      [['N', 0], ['Ø', 90], ['S', 180], ['V', 270]].forEach(function (m) {
        var b = ny('circle', { r: 13, 'stroke-width': 2, fill: '#0b1228', stroke: '#38bdf8' }), t = ny('text', { 'text-anchor': 'middle', 'font-size': 15, 'font-weight': 700, fill: '#fff' }); t.textContent = m[0];
        b.style.display = t.style.display = 'none'; mk.push({ az: m[1] * Math.PI / 180, t: t, b: b });
      });
    }
    function tegn() {
      if (!ring) return;
      var sp = Math.sin(hell), cp = Math.cos(hell), cy = 128 - 28 * Math.abs(sp);
      ring.setAttribute('cy', cy); ring.setAttribute('rx', RR); ring.setAttribute('ry', Math.max(0.5, RR * Math.abs(sp)));
      pk.forEach(function (p) {
        var a = p.az + snu, x = Math.sin(a) * Math.cos(p.el), z = Math.cos(a) * Math.cos(p.el), y = Math.sin(p.el), d = z * cp - y * sp;
        p.c.setAttribute('cx', (cx + R * x).toFixed(1)); p.c.setAttribute('cy', (cy - R * (y * cp + z * sp)).toFixed(1));
        p.c.setAttribute('r', p.rod ? 3.4 : d < 0 ? 2.1 : 1.4); p.c.setAttribute('opacity', p.rod ? 1 : p.tom ? 0.18 : d < 0 ? 0.95 : 0.35);
      });
      mk.forEach(function (m) { var a = m.az + snu, mx = cx + RR * Math.sin(a), my = cy - RR * sp * Math.cos(a); m.b.setAttribute('cx', mx.toFixed(1)); m.b.setAttribute('cy', my.toFixed(1)); m.t.setAttribute('x', mx.toFixed(1)); m.t.setAttribute('y', (my + 5.3).toFixed(1)); });
      if (sv2.clientWidth) { while (sv2.firstChild) sv2.removeChild(sv2.firstChild); Array.prototype.forEach.call(sv.childNodes, function (n) { sv2.appendChild(n.cloneNode(true)); }); } // samme himmel i ruta under linja
    }
    // Kartet fra antennen: 0 = ikke målt, 1 til 101 = 0 til 100 % fri sikt. Under 50 % regnes som hindret, som ellers i programmet.
    function kart(m) {
      if (!m || !m.r || !m.d || m.d.length !== m.r * m.c) { $('kuppel-boks').hidden = true; harKart = false; return; }
      if (!ring) bygg();
      var hx = m.c / 2, hy = m.r / 2, x, y, treff = {}, sett0 = {};
      roede = 0; maalte = 0;
      for (y = 0; y < m.r; y++) for (x = 0; x < m.c; x++) {
        var w = m.d[y * m.c + x], dx = (x + 0.5 - hx) / hx, dy = (y + 0.5 - hy) / hy, dd = Math.sqrt(dx * dx + dy * dy); if (!w || dd > 1) continue;
        var hoyde = (1 - dd) * Math.PI / 2, r = Math.max(0, Math.min(RINGER - 1, Math.round(hoyde / (Math.PI / 2 * 0.97) * (RINGER - 1)))), n = Math.max(1, Math.round(40 * Math.cos(r / (RINGER - 1) * Math.PI / 2 * 0.97)));
        var az = Math.atan2(dx, -dy); if (az < 0) az += 2 * Math.PI; var i = Math.round(az / (2 * Math.PI) * n) % n, nk = r + ':' + i;
        maalte++; sett0[nk] = true; if (w <= 50) { roede++; treff[nk] = true; }
      }
      pk.forEach(function (p) { var nk = p.r + ':' + p.i; p.rod = !!treff[nk]; p.tom = !sett0[nk]; p.c.setAttribute('fill', p.rod ? '#ef5350' : '#e8edf9'); });
      mk.forEach(function (q) { q.b.style.display = q.t.style.display = m.nord === true ? '' : 'none'; });
      harKart = true; $('kuppel-boks').hidden = false; tegn();
      sv2.setAttribute('aria-label', 'Himmelen over antennen som en kuppel. Piltastene snur den.'); sv.setAttribute('aria-label', 'Himmelen over antennen som en kuppel. ' + (maalte ? (roede ? 'Røde prikker viser retninger der noe står i veien.' : 'Ingen hindringer i det antennen har målt.') : 'Antennen har ikke målt himmelen ennå.') + ' Piltastene snur kuppelen.');
      sett($('ant-sikt-tekst'), (!maalte ? 'Antennen har ikke målt himmelen ennå. ' : roede ? 'De røde prikkene viser hvor antennen har målt at noe står i veien. ' : 'Ingen røde prikker: antennen har ikke målt noe i veien. ') + 'Midten er rett opp, kanten er horisonten. Dra i kuppelen, eller bruk piltastene, for å snu den.' + (m.nord === true ? '' : ' Himmelretningene er ikke tegnet inn, fordi kartet fra antennen følger antennen og ikke kompasset på dette abonnementet.'));
    }
    function vri(a, b) { snu += a; hell = Math.max(-0.5, Math.min(Math.PI / 2, hell + b)); hvil = performance.now() + 4000; tegn(); }
    [sv, sv2].forEach(function (x) {
    x.addEventListener('pointerdown', function (e) { dra = { x: e.clientX, y: e.clientY }; x.setPointerCapture(e.pointerId); x.classList.add('drar'); });
    x.addEventListener('pointermove', function (e) { if (!dra) return; vri((e.clientX - dra.x) * 0.012, (e.clientY - dra.y) * 0.012); dra = { x: e.clientX, y: e.clientY }; });
    function slipp() { if (dra) { dra = null; hvil = performance.now() + 4000; x.classList.remove('drar'); } }
    x.addEventListener('pointerup', slipp); x.addEventListener('pointercancel', slipp);
    x.addEventListener('dblclick', function () { hell = 0.27; tegn(); });
    x.addEventListener('keydown', function (e) {
      var t = { ArrowLeft: [-0.15, 0], ArrowRight: [0.15, 0], ArrowUp: [0, 0.1], ArrowDown: [0, -0.1] }[e.key];
      if (t) { e.preventDefault(); vri(t[0], t[1]); } else if (e.key === 'Home') { e.preventDefault(); snu = -0.9; hell = 0.27; hvil = performance.now() + 4000; tegn(); }
    });
    });
    var syn = [false, false]; // hvilke av de to som er i bildet
    if (window.IntersectionObserver) { var io = new IntersectionObserver(function (l) { l.forEach(function (x) { syn[x.target === sv ? 0 : 1] = x.isIntersecting; }); synlig = syn[0] || syn[1]; }); io.observe(sv); io.observe(sv2); }
    // Snurrer sakte, høyst 20 bilder i sekundet, og bare når kuppelen er i bildet og noen bruker vinduet.
    if (!ro) requestAnimationFrame(function steg(t) {
      requestAnimationFrame(steg);
      if (t - sist < 50) return; var dt = Math.min(200, t - sist); sist = t;
      if (!harKart || dra || t < hvil || document.hidden || !synlig || document.body.classList.contains('hviler')) return;
      snu += dt / 1000 * 0.22; tegn();
    });
    return { kart: kart };
  })();

  // ---------- Passer abonnementet ditt? Forbruket programmet alt fører (forbruk.go), lest fra antennen. ----------
  // Tallene gjelder alt som går gjennom antennen, altså hele husstanden, men bare tiden programmet har kjørt.
  // Andelen regnes mot medianen av fartstestene siste uke, som i ruta «Mest brukt siste døgn». Grensene 50 og 80 %
  // er de samme som der. Rådet er forsiktig: det sier hva som er målt, og foreslår noe å prøve.
  var abo = null, aboTid = 0;
  function hentAbo() {
    if (!s || !s.godtatt || s.fraLager || !s.ser_bruk || !erSl() || !paaForsiden() || Date.now() - aboTid < 300000) return;
    aboTid = Date.now();
    les('/api/forbruk').then(function (d) { abo = d; window.vaktAbo = d; visAbo(); }).catch(function () { abo = null; window.vaktAbo = null; $('abokort').hidden = true; });
  }
  function visAbo() {
    var kort = $('abokort'), d = abo; kort.hidden = !d || !s || !s.ser_bruk || !!s.fraLager; if (kort.hidden) return;
    var na = Date.now() / 1000, lv = window.vaktData, V = window.vaktVinduer, b = d.brukt, kap = b && b.kap_ned > 0 ? b.kap_ned : 0;
    var mnd = (d.maaned_ned || 0) + (d.maaned_opp || 0);
    sett($('abo-mnd'), d.dager && d.dager.length ? gb(lv ? lv.mnd_ned + lv.mnd_opp : mnd) : '–');
    sett($('abo-mnd-u'), [lv ? gb(lv.ned + lv.opp) + ' i dag' : '', V && V.igaar > 0 ? gb(V.igaar) + ' i går' : '', d.grense > 0 ? 'grensen din er ' + d.grense + ' GB' : ''].filter(Boolean).join(' · ') || 'Kommer når antennen har vært lest en stund');
    var timer = (d.timer || []).filter(function (x) { return x.t > na - 86400 && x.s > 0; }).map(function (x) { return { t: x.t, v: x.ned * 8 / 1e6 / x.s, min: x.s / 60 }; });
    var topp = null; timer.forEach(function (x) { if (x.min >= 10 && (!topp || x.v > topp.v)) topp = x; });
    var boks = $('abo-timer'), start = Math.floor(na / 3600) * 3600 - 23 * 3600, maks = Math.max.apply(null, timer.map(function (x) { return x.v; }).concat([0.1])), per = {};
    timer.forEach(function (x) { per[x.t] = x; });
    var tsum = start + ':' + aboTid; // søylene bygges bare på nytt når forbruket er lest på nytt, eller timen er skiftet
    if (boks.getAttribute('data-sum') !== tsum) { boks.setAttribute('data-sum', tsum); boks.textContent = ''; } else start = Infinity;
    for (var i = 0; i < 24 && start < Infinity; i++) {
      var x = per[start + i * 3600], f = el('i', !x ? 'tom' : topp && x.t === topp.t ? 'topp' : ''), h = new Date((start + i * 3600) * 1000).getHours();
      f.style.height = x ? Math.max(4, Math.round(x.v / maks * 100)) + '%' : '2px'; f.title = 'Kl. ' + to(h) + ': ' + (x ? k(x.v, 1) + ' Mbit/s ned i snitt' + (kap ? ', ' + Math.round(x.v / kap * 100) + ' % av linja' : '') : 'ikke målt'); boks.appendChild(f);
    }
    boks.setAttribute('aria-label', 'Nedlasting time for time det siste døgnet' + (topp ? '. Travlest kl. ' + to(new Date(topp.t * 1000).getHours()) : ''));
    sett($('abo-timer-u'), 'Målt i ' + timer.length + ' av 24 timer. Gult er den travleste.');
    if (!topp) {
      sett($('abo-topp'), '–'); sett($('abo-topp-u'), 'Kommer når antennen har vært lest i minst ti minutter av en time');
      sett($('abo-dom'), 'Vi har ikke målt forbruket lenge nok ennå'); sett($('abo-raad'), 'La programmet stå på et døgn, så ser du hvor mye av linja dere bruker.'); return;
    }
    var th = new Date(topp.t * 1000).getHours(), naar = 'kl. ' + to(th) + '–' + to((th + 1) % 24), andel = kap ? Math.round(topp.v / kap * 100) : -1;
    sett($('abo-topp'), kap ? andel + ' %' : k(topp.v, 1) + ' Mbit/s');
    sett($('abo-topp-u'), kap ? 'av linja i snitt, ' + naar + ' (' + k(topp.v, 1) + ' Mbit/s ned)' : 'ned i snitt, ' + naar);
    if (!kap) {
      sett($('abo-dom'), 'Kjør en hastighetstest, så ser du hvor mye av linja dere bruker');
      sett($('abo-raad'), 'Målt: i den travleste timen siste døgn lastet dere ned ' + k(topp.v, 1) + ' Mbit/s i snitt. Uten en hastighetstest vet vi ikke hvor mye linja klarer.'); return;
    }
    var maalt = 'Målt siste døgn: i den travleste timen brukte dere ' + andel + ' % av linja i snitt' + (b.ned >= 0 ? ', og ' + Math.round(b.ned) + ' % i det høyeste sekundet' : '') + '. ';
    var mot = 'Regnet mot medianen av ' + flere(b.tester || 0, 'hastighetstest', 'hastighetstester') + ' siste uke (' + Math.round(kap) + ' Mbit/s ned).';
    if (andel >= 80) { sett($('abo-dom'), 'I den travleste timen fyller forbruket linja'); sett($('abo-raad'), maalt + 'Da kan det være forbruket som gir treghet akkurat da. Noe å prøve: se hva som bruker nettet i den timen, før du vurderer et annet abonnement. ' + mot + ' Ett døgn sier lite, så følg med over flere dager.'); }
    else if (andel >= 50) { sett($('abo-dom'), 'Linja er godt brukt i den travleste timen'); sett($('abo-raad'), maalt + 'Det er plass igjen, men ikke mye. Følg med over flere dager før du gjør noe. ' + mot); }
    else { sett($('abo-dom'), 'Linja har god plass til det dere bruker'); sett($('abo-raad'), maalt + 'Da ser det ikke ut til at forbruket fyller linja. ' + mot); }
  }

  // ---------- Wi-Fi og ruter ----------
  function visWifi() {
    var l = s.lokal || {}, w = wifi(), V = window.vaktVinduer, tall = [];
    if (w) { sett($('fs-wifi-dom'), { godt: 'Godt signal', middels: 'Middels signal', daarlig: 'Svakt signal' }[G.wifi(w.signal)]); klasse($('fs-wifi-dom'), 'fs-sv', G.wifi(w.signal) === 'godt' ? '' : G.wifi(w.signal)); tall.push([w.signal + ' %', 'signal nå']); if (w.baand) tall.push([w.baand, 'bånd']); }
    else { sett($('fs-wifi-dom'), l.wifi && l.wifi.ukjent ? 'Wi-Fi, men signalet kan ikke leses' : s.lokal_paa === false ? 'Måling av hjemmenettet er slått av' : 'Kabel eller ukjent tilkobling'); klasse($('fs-wifi-dom'), 'fs-sv', ''); }
    if (l.ruter_ms > 0) tall.push([(l.ruter_ms < 10 ? k(l.ruter_ms, 1) : Math.round(l.ruter_ms)) + ' ms', 'til ruteren']);
    if (V && V.enheter > 0) tall.push([String(V.enheter), V.enheter === 1 ? 'enhet funnet' : 'enheter funnet']);
    tallrad($('wifi-tall'), tall);
    var wd = (V && V.wifi) || [], lav = wd.length > 1 ? wd.reduce(function (a, q) { return q[2] < a[2] ? q : a; }) : null, t = '';
    if (w && lav) {
      t = 'Lavest siste døgn: ' + Math.round(lav[2]) + ' % kl. ' + to(new Date(lav[0] * 1000).getHours()) + '.';
      if (lav[2] < 40) t += ' Under 40 % er svakt, og svakt Wi-Fi kan gi lav fart selv om linja er bra. Noe å prøve: bruk maskinen nærmere ruteren en stund, og se om signalet stiger.';
    } else if (w && w.baand === '2,4 GHz') t = '';
    else if (w) t = 'Over 60 % er godt. Svakt Wi-Fi kan gi lav fart og hakking, selv om linja er bra.';
    else t = s.lokal_paa === false ? 'Du kan slå den på under Innstillinger.' : 'Programmet ser ikke noe Wi-Fi-signal på denne maskinen.';
    if (w && w.baand === '2,4 GHz') t += (t ? ' ' : '') + 'Du er på 2,4 GHz. Det rekker langt, men er tregere. Prøv 5 GHz hvis ruteren har det og er i nærheten.';
    sett($('wifi-tekst'), t + ' Mer under «Nettet mitt»: enheter, mesh og kanaler.');
  }

  // ---------- Norge den siste timen, og Du mot Norge ----------
  var LANDSDEL = { Nordland: 'nord', Troms: 'nord', Finnmark: 'nord', 'Troms og Finnmark': 'nord', 'Trøndelag': 'midt', 'Møre og Romsdal': 'midt' };
  var DELNAVN = [['nord', 'Nord-Norge'], ['midt', 'Midt-Norge'], ['sor', 'Sør-Norge']], VAER = { regn: 'regn', sno: 'snø', vind: 'sterk vind', tort: 'opphold' };
  function visNorge() {
    var ra = s.sammen && s.sammen.radar, no = ra && ra.norge, fy = (ra && ra.fylker) || [], N = window.vaktNorge, d = N && N.ok && N.norge, t = (d && d.tall) || {}, m = (N && N.min) || {};
    var n = s.naa || {}, nede = !!n.Brudd && !s.pause && !s.fraLager, V = window.vaktVinduer, q = V && V.kval, f = s.siste_fart;
    var har = no && no.av > 0, niva = !har ? '' : window.vaktGrense.omraade(no.brudd, no.av);
    klasse($('nn-prikk'), 'fs-prikk', niva);
    sett($('nn-tittel'), !har ? (s.deler === false ? 'Slå på deling for å se hvordan det går i landet' : 'Venter på første sending') : !no.brudd ? 'Alt fungerer i hele Norge' : niva === 'daarlig' ? 'Mange har brudd nå' : flere(no.brudd, 'linje har hatt brudd', 'linjer har hatt brudd'));
    sett($('nn-tekst'), har ? flere(no.av, 'linje målte', 'linjer målte') + ' den siste timen' + (fy.length ? ', i ' + flere(fy.length, 'fylke', 'fylker') : '') + '. ' + (!no.brudd ? 'Ingen hadde brudd på 15 sekunder eller mer.' : (no.av - no.brudd) + ' av dem var uten brudd.') + (s.fraLager || s.pause ? '' : nede ? ' Din linje har brudd nå.' : ' Din linje er oppe.')
      : s.deler === false ? 'Du deler ikke målingene dine, og da hentes heller ikke tallene fra de andre.' : 'Tallene kommer når programmet har sendt første gang, om et par minutter.');
    var ruter = [];
    if (har) ruter.push(['Linjer uten brudd', (no.av - no.brudd) + ' av ' + no.av, s.fraLager || s.pause ? '' : nede ? 'Din: brudd nå' : 'Din: oppe']);
    var ping = t.ping > 0 ? t.ping : window.vaktMidt > 0 ? window.vaktMidt : s.sammen && s.sammen.norge && s.sammen.norge.ping > 0 ? s.sammen.norge.ping : 0;
    if (ping) ruter.push(['Ping', Math.round(ping) + ' ms', q && q.ping > 0 ? 'Din i dag: ' + Math.round(q.ping) + ' ms' : n.A > 0 ? 'Din nå: ' + Math.round(n.A) + ' ms' : '']);
    var ap = s.sammen && s.sammen.andre_plan; // farten følger abonnementet, så den vises bare mot dem med samme
    if (erSl() && ap && ap.ned > 0) ruter.push(['Fart ned, ' + (window.vaktPlanNavn(ap.plan) || 'ditt abonnement'), Math.round(ap.ned) + ' Mbit/s', f ? 'Din siste test: ' + Math.round(f.ned) + ' Mbit/s' : '']);
    if (t.oppetid > 0) ruter.push(['Oppetid, ' + (d.dager || 30) + ' dager', k(Math.floor(t.oppetid * 100) / 100, 2) + ' %', m.oppetid ? 'Din: ' + k(Math.floor(m.oppetid.min * 100) / 100, 2) + ' %' : '']);
    var boks = $('nn-tall'), sum = JSON.stringify(ruter);
    if (boks.getAttribute('data-sum') !== sum) {
      boks.setAttribute('data-sum', sum); boks.textContent = '';
      ruter.forEach(function (x) { var c = el('div'); c.appendChild(el('span', '', x[0])); c.appendChild(el('b', '', x[1])); if (x[2]) c.appendChild(el('small', '', x[2])); boks.appendChild(c); });
    }
    boks.hidden = !ruter.length;
    // Landsdelene: fylkene fra den siste timen lagt sammen
    var ld = $('nn-deler'), deler = {}; ld.hidden = !har;
    fy.forEach(function (x) { var g = LANDSDEL[x.navn] || 'sor', p = deler[g] || (deler[g] = { av: 0, brudd: 0, vaer: {} }); p.av += x.av; p.brudd += x.brudd; if (x.vaer && x.vaer !== 'tort') p.vaer[x.vaer] = (p.vaer[x.vaer] || 0) + x.av; });
    var dsum = JSON.stringify(deler);
    if (har && ld.getAttribute('data-sum') !== dsum) {
      ld.setAttribute('data-sum', dsum); ld.textContent = '';
      DELNAVN.forEach(function (x) {
        var p = deler[x[0]], c = el('div'), vaer = p ? Object.keys(p.vaer).sort(function (a, b) { return p.vaer[b] - p.vaer[a]; })[0] : '';
        c.appendChild(el('i', 'fs-prikk ' + (p ? window.vaktGrense.omraade(p.brudd, p.av) : ''))); c.appendChild(document.createTextNode(x[1]));
        c.appendChild(el('small', '', !p ? 'Ingen har sendt herfra den siste timen' : flere(p.av, 'linje', 'linjer') + (p.brudd ? ' · ' + p.brudd + ' med brudd' : ' · ingen brudd') + ' · ' + (VAER[vaer] || 'opphold'))); ld.appendChild(c);
      });
    }
    sett($('nn-fot'), d && d.enheter ? 'Tallene for Norge bygger på ' + flere(d.enheter, 'linje', 'linjer') + ' som deler målingene sine, siste ' + d.dager + ' dager. Ingen kan se hvem som er hvem.' : 'Ingen navn eller adresser vises. Tallene bygger på dem som deler, og det står hvor mange.');

    // Du mot Norge
    var pl = window.vaktPlass, sk = $('dm-skala'), p = m.ping;
    // Andre nett (0.9.5): sammenlign med dem som har samme slags nett og deler målingene sine.
    var ak = (s.status || {}).nett || s.nett, gr = !erSl() && ((s.sammen && s.sammen.andre) || []).filter(function (x) { return x.kode === ak; })[0], e7 = s.egen7, f7 = s.fart7;
    if (gr && gr.ping && e7 && e7.ping) {
      var nv = gr.navn.toLowerCase(), bedre = e7.ping <= gr.ping, biter = ['Pingen din er ' + k(e7.ping, 0) + ' ms. Hos andre med ' + nv + ' er den ' + k(gr.ping, 0) + ' ms'];
      if (f7 && f7.ned && gr.ned) biter.push('Farten din ned er ' + k(f7.ned, 0) + ' Mbit/s, hos de andre ' + k(gr.ned, 0));
      sett($('dm-dom'), bedre ? 'Pingen din er like god eller bedre enn hos andre med ' + nv : 'Pingen din er høyere enn hos andre med ' + nv); sk.hidden = true;
      sett($('dm-tekst'), biter.join('. ') + '.'); sett($('dm-fot'), 'Bygger på ' + flere(gr.n, 'linje', 'linjer') + ' med ' + nv + ' som deler målingene sine, siste 7 dager. Midtverdier.'); return;
    }
    if (!erSl() || (N && N.starlink === false) || (V && V.annen)) { sett($('dm-dom'), 'Sammenligningen gjelder Starlink'); sk.hidden = true; sett($('dm-tekst'), 'Du måler et annet nett nå, så linja di sammenlignes ikke med Starlink i Norge.'); sett($('dm-fot'), ''); return; }
    if (p && p.bedre != null) {
      sett($('dm-dom'), window.vaktAvTi(p.bedre) ? 'Pingen din er bedre enn hos ' + window.vaktAvTi(p.bedre) + ' av 10' : 'Pingen din er høyere enn hos de fleste'); sk.hidden = false; $('dm-prikk').style.left = Math.min(97, Math.max(3, p.bedre)) + '%';
      var pk = d && d.punkt && d.punkt[0], mer = [];
      if (m.ned && m.ned.bedre != null) mer.push('nedlasting ' + window.vaktBedreEnn(m.ned.bedre).toLowerCase());
      if (m.oppetid && m.oppetid.bedre != null) mer.push('oppetid ' + window.vaktBedreEnn(m.oppetid.bedre).toLowerCase());
      sett($('dm-tekst'), 'Du ' + Math.round(p.min) + ' ms, vanlig er ' + Math.round(p.midt) + ' ms blant ' + flere(p.antall, 'linje', 'linjer') + '.' + (mer.length ? ' Ellers: ' + mer.join(', ') + '.' : '') + (pk ? (d.punkt.length === 1 ? ' Alle går ut i ' : ' De fleste går ut i ') + pk.navn + '.' : ''));
      sett($('dm-fot'), 'Linja di de siste 30 dagene. Lengst til høyre er best.' + (N.maalt < 1440 ? ' Foreløpig, målt i ' + tid(N.maalt * 60) + '.' : ''));
    } else if (pl) {
      sett($('dm-dom'), window.vaktAvTi(pl.p) ? 'Pingen din er bedre enn hos ' + window.vaktAvTi(pl.p) + ' av 10' : 'Pingen din er høyere enn hos de fleste'); sk.hidden = false; $('dm-prikk').style.left = Math.min(97, Math.max(3, pl.p)) + '%';
      sett($('dm-tekst'), pl.n ? 'Pingen din mot ' + flere(pl.n, 'annen linje', 'andre linjer') + '.' : 'Gjelder pingen din.'); sett($('dm-fot'), 'Lengst til høyre er best.');
    } else {
      sk.hidden = true; sett($('dm-dom'), s.deler === false ? 'Vises når du deler målingene dine' : window.vaktMidt > 0 ? Math.round(window.vaktMidt) + ' ms er vanlig i Norge' : 'Kommer etter 3 timer med målinger');
      sett($('dm-tekst'), s.deler === false ? 'Sammenligningen bygger på at du deler sammendrag uten navn. Du kan slå det på under Innstillinger.' : 'Plassen din kommer når linja di er målt i 3 timer.'); sett($('dm-fot'), '');
    }
  }

  // ---------- Samlet ----------
  function vis() {
    if (!s || fane !== 'oversikt') return;
    visDommer(); visKlar(); visWifi(); visNorge(); if (erSl()) visAntenne(); if (abo) visAbo();
    hentHendelser(); hentAbo();
  }
  document.addEventListener('vakt-status', function (e) { s = e.detail.s; vis(); });
  document.addEventListener('vakt-serie', function (e) { serie = e.detail; vis(); });
  document.addEventListener('visibilitychange', vis);
  setInterval(function () { if (!document.hidden) vis(); }, 5000); // tall som kommer mellom to statuser: vinduene, Norge og forbruket
  if (window.vaktSerien) serie = window.vaktSerien; // serien kan ha kommet før denne fila ble lest
  if (window.vaktStatus) { s = window.vaktStatus; vis(); }
})();
