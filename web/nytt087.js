// Starlink-vakt 0.8.7: tallene fra Starlink-ruteren, tall i menyen, undermenyen, fortellingen, månedsrapporten,
// ny programvare på forsiden, uværskartet, satellittbyttet, antennens øyne og meldinger til Discord og Slack.
// Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); };
  var NETT = 'https://starlink.iversenonline.no', s = null, token = '', fane = '';
  function el(t, kl, tx) { var e = document.createElement(t); if (kl) e.className = kl; if (tx != null) e.textContent = tx; return e; }
  function k(x, d) { return Number(x).toFixed(d == null ? 1 : d).replace('.', ','); }
  function kl(t) { return new Date(t * 1000).toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' }); }
  function dato(d) { return new Date(d + 'T12:00:00').toLocaleDateString('nb-NO', { day: 'numeric', month: 'long' }); }
  function varighet(x) { return x < 60 ? Math.round(x) + ' sek' : x < 3600 ? Math.floor(x / 60) + ' min' : x < 86400 ? Math.floor(x / 3600) + ' t ' + Math.floor(x % 3600 / 60) + ' min' : Math.floor(x / 86400) + ' døgn'; }
  function les(sti) { return fetch(sti, { cache: 'no-store' }).then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); }); }
  function send(sti, d) { return fetch(sti, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: JSON.stringify(d || {}) }).then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); }); }
  function husket(n, r) { try { var v = JSON.parse(localStorage.getItem('vakt-' + n)); return v == null ? r : v; } catch (e) { return r; } }
  function husk(n, v) { try { localStorage.setItem('vakt-' + n, JSON.stringify(v)); } catch (e) { /* fullt eller sperret */ } }
  function til(id) { history.replaceState(null, '', '#' + id); window.dispatchEvent(new HashChangeEvent('hashchange')); }
  function rute(boks, navn, verdi, under, nivaa) {
    var r = el('div', 'lokalrad'), v = el('b', nivaa || '', verdi); r.appendChild(el('span', 'etikett', navn)); r.appendChild(v); if (under) r.appendChild(el('small', '', under)); boks.appendChild(r);
  }
  function svg(n, a) { var e = document.createElementNS('http://www.w3.org/2000/svg', n); Object.keys(a || {}).forEach(function (x) { e.setAttribute(x, a[x]); }); return e; }
  var G = window.vaktGrense || {};

  // ---------- Tallene fra Starlink-ruteren ----------
  function visRuter() {
    var r = s.lokal && s.lokal.srut; $('srut-boks').hidden = !r; $('kanal-ruterboks').hidden = !(r && (r.b24 || r.b5)); if (!r) return;
    var v = $('srut-varsler'); v.textContent = ''; (r.varsler || []).forEach(function (t) { v.appendChild(el('li', '', t)); }); v.hidden = !v.childNodes.length;
    var b = $('srut-rader'); b.textContent = '';
    [['Til antennen', r.antenne], ['Til Starlink-punktet', r.punkt], ['Til Starlink-punktet, IPv6', r.punkt6], ['Ut på internett', r.nett]].forEach(function (x) {
      var h = x[1]; if (!h) return;
      rute(b, x[0], h.ms > 0 ? k(h.ms, h.ms < 10 ? 1 : 0) + ' ms' : 'Svarer ikke', 'Tap siste fem minutter: ' + k(h.tap5) + ' %', h.tap5 >= 2 || !h.ms ? 'middels' : '');
    });
    if (r.uten_nett) rute(b, 'Ruteren melder', 'Uten nett', 'Den får ikke kontakt med internett', 'daarlig');
    if (r.ip_sek > 0) rute(b, 'Samme offentlige IP-adresse i', varighet(r.ip_sek), 'Adressen vises ikke. En ny adresse gir et kort hakk');
    var t = $('srut-tap'); t.textContent = ''; $('srut-taptittel').hidden = t.hidden = !(r.tap && r.tap.length);
    (r.tap || []).forEach(function (x) {
      var d = el('div'), g = svg('svg', { viewBox: '0 0 120 30', preserveAspectRatio: 'none', role: 'img', 'aria-label': x.navn + ': snitt ' + k(x.snitt) + ' prosent tap, verst ' + k(x.verst) + ' prosent' }), mx = Math.max(5, x.verst);
      g.appendChild(svg('path', { d: 'M0 29.5H120', 'class': 'st-bunn' }));
      x.serie.forEach(function (y, i) { if (!(y > 0)) return; var h = Math.max(1.5, y / mx * 28); g.appendChild(svg('rect', { x: 120 - (x.serie.length - i) * 2, y: 29 - h, width: 1.6, height: h, 'class': 'st-tap' })); });
      d.appendChild(el('b', '', x.navn)); d.appendChild(g); d.appendChild(el('small', '', x.verst > 0 ? 'Snitt ' + k(x.snitt, x.snitt < 1 ? 2 : 1) + ' %, verste minutt ' + k(x.verst, 0) + ' %' : 'Ingen tap')); t.appendChild(d);
    });
    var kb = $('kanal-ruter'); kb.textContent = '';
    [['2,4 GHz', r.b24], ['5 GHz', r.b5]].forEach(function (x) {
      var q = x[1]; if (!q) return; var d = el('div'), h = el('div', 'kf-hode'), i = el('div', 'kf-bane'), andre = Math.min(100, q.naboer), eget = Math.min(100 - andre, q.eget), a = el('i', 'kf-naboer'), e = el('i', 'kf-eget');
      h.appendChild(el('b', '', x[0])); h.appendChild(el('span', '', Math.round(q.opptatt) + ' % i bruk')); a.style.width = andre + '%'; e.style.width = eget + '%'; i.appendChild(a); i.appendChild(e);
      d.appendChild(h); d.appendChild(i); d.appendChild(el('small', '', 'Naboer ' + Math.round(q.naboer) + ' %, ditt eget nett ' + Math.round(q.eget) + ' %' + (q.opptatt >= 50 ? '. Trangt akkurat nå.' : ''))); kb.appendChild(d);
    });
  }
  function visStromDel() {
    var d = s.lokal && s.lokal.dish, a = d && d.watt_ant > 0, r = d && d.watt_rut > 0; $('strom-del').hidden = !(a || r); if (!(a || r)) return;
    var b = $('strom-delrader'); b.textContent = '';
    if (a) rute(b, 'Antennen', Math.round(d.watt_ant) + ' W', 'Strømmen antennen får fra ruteren eller strømforsyningen');
    if (r) rute(b, 'Ruteren', k(d.watt_rut, 0) + ' W', 'Bare når antennen måler den for seg');
  }

  // ---------- Tall i menyen ----------
  function merk(id, t, kl_) { var e = $(id); e.hidden = !t; e.textContent = t || ''; e.className = 'maaltall' + (kl_ ? ' ' + kl_ : ''); }
  var plass = husket('plass', null), plassHentet = 0;
  function visMeny() {
    var n = s.naa || {}, fersk = n.Tid && Date.now() / 1000 - n.Tid < 2 * (s.ping_hver || 5) + 10 && !s.pause && !s.fraLager, p = n.A || n.B, w = s.lokal && s.lokal.wifi;
    merk('m-naa', !fersk ? '' : n.Brudd ? 'Brudd' : p > 0 ? Math.round(p) + ' ms' : '', n.Brudd ? 'daarlig' : p > 0 && G.ping ? G.ping(p) : '');
    merk('m-nettet', w && w.signal && !s.fraLager ? w.signal + ' %' : '', w && w.signal && G.wifi ? G.wifi(w.signal) : '');
    window.vaktPlass = plass && Date.now() - plass.t < 7 * 86400000 && s.deler !== false ? plass : null;
    merk('m-norge', plass && Date.now() - plass.t < 7 * 86400000 && s.deler !== false ? window.vaktAvTi(plass.p) + ' av 10' : '');
    if (s.godtatt && !s.fraLager && s.deler !== false && Date.now() - plassHentet > 6 * 3600000) { // ferdige samletall, hentes sjelden
      plassHentet = Date.now();
      les('/api/norge').then(function (d) { window.vaktNorge = d || null; window.vaktMidt = d && d.midt || 0; if (d && !(d.maalt >= 1440)) plassHentet = Date.now() - 5.5 * 3600000; var b = d && d.min && d.min.ping && d.min.ping.bedre; if (b == null) return; plass = { p: b, t: Date.now(), n: d.min.ping.antall, min: d.maalt }; window.vaktPlass = plass; husk('plass', plass); visMeny(); }).catch(function () {});
    }
    $('m-norge').title = 'Pingen din er bedre enn så mange av 10 i Norge';
  }

  // ---------- Undermenyen i «Nettet mitt» ----------
  var DEL = {
    antennen: ['lokalkort', 'helsekort', 'selvkort', 'justerkort', 'oynekort', 'satkort', 'kabelkort', 'swkort', 'gpskort', 'stromkort'],
    hjemme: ['lokalkort', 'enhetkort', 'ruterkort', 'meshkort', 'dekningkort', 'kanalkort', 'koblekort', 'dnskort', 'veikartkort', 'forbrukkort', 'veierkort'],
    vinter: ['snokort', 'snoregnkort', 'stromkort']
  }, del = '';
  var brikker = el('div', 'valg delvalg sl-bare'); brikker.setAttribute('data-side', 'nettet'); brikker.setAttribute('role', 'group'); brikker.setAttribute('aria-label', 'Deler av Nettet mitt');
  Array.prototype.forEach.call($('undermeny').children, function (b) { brikker.appendChild(b.cloneNode(true)); });
  $('lokalkort').parentNode.insertBefore(brikker, $('oversikt').querySelector('[data-side="nettet"]'));
  if (fane !== 'nettet' && !$('undermeny').hidden) brikker.classList.add('annen-fane');
  function visDel(d) {
    del = d;
    Array.prototype.forEach.call(document.querySelectorAll('#oversikt > [data-side="nettet"][id]'), function (x) { x.classList.toggle('annet-del', !!d && DEL[d].indexOf(x.id) < 0); });
    Array.prototype.forEach.call(document.querySelectorAll('[data-del]'), function (b) { var paa = b.getAttribute('data-del') === d; b.classList.toggle('paa', paa); b.setAttribute('aria-pressed', paa); });
    window.dispatchEvent(new Event('resize'));
  }
  window.vaktDel = visDel;
  // Et valg uten noe å vise gjelder ikke lenger. Før ble siden tom når trafikken gikk utenom Starlink, for da
  // forsvinner undermenyen også (0.9.2).
  function sjekkDel() {
    var vinter = DEL.vinter.some(function (id) { return !$(id).hidden && !$(id).classList.contains('valgt-bort'); }) && !document.body.classList.contains('ikke-sl');
    Array.prototype.forEach.call(document.querySelectorAll('[data-del="vinter"]'), function (b) { b.hidden = !vinter; });
    if (del && (document.body.classList.contains('ikke-sl') || (del === 'vinter' && !vinter))) visDel('');
  }
  Array.prototype.forEach.call(document.querySelectorAll('[data-del]'), function (b) { b.addEventListener('click', function () { visDel(b.getAttribute('data-del')); window.scrollTo(0, 0); }); });

  // ---------- Linja som fortelling ----------
  var fortellHentet = 0;
  function hentFortelling() {
    fortellHentet = Date.now();
    les('/api/fortelling').then(function (d) { var b = $('fortell-tekst'), l = (d && d.setninger) || []; b.textContent = ''; l.forEach(function (t) { b.appendChild(el('p', '', t)); }); $('fortellkort').hidden = !l.length; }).catch(function () {});
  }

  // ---------- Månedsrapporten ----------
  var mnd = '', mndData = null, mndHentet = 0, MNDHVERT = 1800000; // hentes på nytt hver halvtime, og et halvt minutt etter en feil
  function flytt(m, n) { var a = +m.slice(0, 4), b = +m.slice(5) - 1 + n; a += Math.floor(b / 12); b = (b % 12 + 12) % 12; return a + '-' + (b < 9 ? '0' : '') + (b + 1); }
  function hentMaaned() { mndHentet = Date.now(); les('/api/maaned' + (mnd ? '?m=' + mnd : '')).then(function (d) { if (!d || !d.naa) { mndHentet = Date.now() - MNDHVERT + 30000; return; } mndData = d; mnd = d.naa.m; visMaaned(); }).catch(function () { mndHentet = Date.now() - MNDHVERT + 30000; $('mnd-dom').textContent = 'Fikk ikke hentet rapporten. Prøv igjen.'; }); }
  function visMaaned() {
    var a = mndData.naa, f = mndData['for'], x = a.sum || {}, y = f && f.sum && f.sum.min > 0 ? f.sum : null, b = $('mnd-rader'), na = new Date(), denne = na.getFullYear() + '-' + ('0' + (na.getMonth() + 1)).slice(-2);
    var navn = a.navn.charAt(0).toUpperCase() + a.navn.slice(1);
    $('mnd-etter').disabled = a.m >= denne; $('mnd-for').disabled = !(mndData.forste > 0) || a.dager && a.dager.length && a.dager[0].t <= mndData.forste;
    b.textContent = ''; $('mnd-dager').textContent = ''; $('mnd-liten').textContent = '';
    if (window.vaktKost) window.vaktKost(x.min > 0 ? a : null);
    if (!(x.min > 0)) { $('mnd-dom').textContent = navn + ': ingen målinger.'; return; }
    function mot(naa, for_, d, e, vist) { return for_ == null || !y ? '' : (Math.abs(naa - for_) < Math.pow(10, -d) ? 'Som måneden før' : 'Måneden før: ' + k(vist == null ? for_ : vist, d) + e); }
    var oppe = window.vaktOppe(x.oppetid);
    $('mnd-dom').textContent = navn + ': nettet var oppe ' + k(oppe, 2) + ' % av tiden vi målte' + (x.brudd ? ', med ' + x.brudd + ' brudd på til sammen ' + varighet(x.ute) + '.' : ', uten ett eneste brudd.');
    rute(b, 'Oppetid', k(oppe, 2) + ' %', mot(x.oppetid, y && y.oppetid, 2, ' %', y && window.vaktOppe(y.oppetid)), G.oppetid ? G.oppetid(x.oppetid) : '');
    rute(b, 'Ping', Math.round(x.ping) + ' ms', mot(x.ping, y && y.ping, 0, ' ms'), G.ping ? G.ping(x.ping) : '');
    rute(b, 'Pakketap', k(x.tap, 2) + ' %', mot(x.tap, y && y.tap, 2, ' %'), G.tap ? G.tap(x.tap) : '');
    rute(b, 'Jitter', k(x.jitter) + ' ms', mot(x.jitter, y && y.jitter, 1, ' ms'), G.jitter ? G.jitter(x.jitter) : '');
    if (x.tester > 0) rute(b, 'Fart', Math.round(x.ned) + ' / ' + Math.round(x.opp) + ' Mbit/s', 'Median av ' + x.tester + (x.tester === 1 ? ' test' : ' tester') + (y && y.tester ? '. Måneden før: ' + Math.round(y.ned) + ' / ' + Math.round(y.opp) : ''));
    if (x.brudd) rute(b, 'Lengste brudd', varighet(x.lengste), a.verst ? 'Verste dag: ' + new Date(a.verst.t * 1000).toLocaleDateString('nb-NO', { day: 'numeric', month: 'long' }) : '');
    (a.dager || []).forEach(function (d) {
      var i = el('i', !d.min ? 'tom' : !d.ute ? 'ok' : d.ute < 300 ? 'warn' : 'bad'), n = new Date(d.t * 1000).getDate(); i.title = n + '.: ' + (!d.min ? 'ikke målt' : d.ute ? varighet(d.ute) + ' uten nett' : 'uten brudd'); i.textContent = n; $('mnd-dager').appendChild(i);
    });
    $('mnd-liten').textContent = 'Hver rute er en dag: grønn uten brudd, gul under fem minutter borte, rød over. Bygger på ' + k(x.dekning, 0) + ' % av måneden' + (a.m === denne ? ' så langt' : '') + '.';
  }
  $('mnd-for').addEventListener('click', function () { mnd = flytt(mnd, -1); hentMaaned(); });
  $('mnd-etter').addEventListener('click', function () { mnd = flytt(mnd, 1); hentMaaned(); });

  // ---------- Ny programvare i antennen, på forsiden de første 14 dagene ----------
  document.addEventListener('vakt-innsikt', function (e) {
    var l = (e.detail && e.detail.sw) || [], x = l[l.length - 1], kort = $('fwnyttkort'), f = x && x['for'], et = x && x.etter;
    kort.hidden = !(x && x.fra && Date.now() / 1000 - x.fra < 14 * 86400); if (kort.hidden) return;
    var dager = Math.max(0, Math.floor((Date.now() / 1000 - x.fra) / 86400)), b = $('fwn-rader'); b.textContent = '';
    $('fwn-dom').textContent = !x.nivaa ? 'Antennen fikk ny programvare. Vi måler linja, og sammenligner med uka før.' : ({ bedre: 'Linja er bedre etter oppdateringen.', verre: 'Linja er dårligere etter oppdateringen.', likt: 'Linja er omtrent som før oppdateringen.' }[x.nivaa]) + (x.ferdig ? '' : ' Foreløpig: uka etter er ikke over.');
    $('fwn-dom').className = 'fwn-dom ' + ({ bedre: 'godt', verre: 'middels' }[x.nivaa] || '');
    if (x.nivaa && f && et) [['Ping', f.ping, et.ping, 'ms', 0], ['Pakketap', f.tap, et.tap, '%', 2]].forEach(function (r) {
      var d = el('div'), mx = Math.max(r[1], r[2], 0.01); d.appendChild(el('b', '', r[0]));
      [['Før', r[1], ''], ['Etter', r[2], 'meg']].forEach(function (q) { var p = el('div', 'samstolpe'), i = el('i'), st = el('s', q[2]); st.style.width = Math.max(1, 100 * q[1] / mx) + '%'; i.appendChild(st); p.appendChild(el('small', '', q[0])); p.appendChild(i); p.appendChild(el('small', '', k(q[1], r[4]) + ' ' + r[3])); d.appendChild(p); }); b.appendChild(d);
    });
    $('fwn-liten').textContent = 'Versjon ' + x.sw + ', ' + (dager ? 'for ' + dager + (dager === 1 ? ' dag' : ' dager') + ' siden.' : 'i dag.');
  });
  $('b-fwnytt').addEventListener('click', function () { til('swkort'); });

  // ---------- Været framover (0.9.4) ----------
  // Overskriften følger været. «Uvær» brukes bare når varselet viser sterk vind, mye nedbør eller torden, eller når
  // fylker har brudd mens det er vær der. Grensene er de samme som ellers i programmet: liten kuling (10,8 m/s),
  // vindkast på 17 m/s og 4 mm nedbør på en time (se nytt076.js og vinduer.go).
  var VORD = { tort: 'opphold', regn: 'regn', sno: 'snø', vind: 'sterk vind' }, bilder = [], landHentet = 0, uvEgen = false, uvLand = false;
  function erUvaer(x) { return x.vind >= 10.8 || x.kast >= 17 || x.nedbor >= 4 || /heavy|thunder/.test(x.sym || ''); }
  function nedborOrd(x) { var y = x.sym || ''; return /sleet/.test(y) ? 'sludd' : /snow/.test(y) ? 'snø' : /rain/.test(y) || x.nedbor >= 0.2 ? 'regn' : ''; }
  function ramse(l) { return l.length > 1 ? l.slice(0, -1).join(', ') + ' og ' + l[l.length - 1] : l.join(''); }
  function naar(x) { return x.t * 1000 <= Date.now() ? 'nå' : 'fra kl. ' + kl(x.t); }
  function visTittel() { $('uvaer-tittel').textContent = uvEgen || uvLand ? 'Uvær på vei' : 'Været framover'; }
  // Kartet er tatt bort (eieren ville ikke ha det). Fylkene står i lista «Siste time», og her står hvordan været er i landet.
  function visLand() {
    var b = bilder[bilder.length - 1], f = (b && b.f) || [], linjer = f.reduce(function (a, x) { return a + (x.av || 0); }, 0);
    var ute = f.filter(function (x) { return x.vaer && x.vaer !== 'tort' && x.brudd > 0; }), t;
    uvLand = ute.length > 0;
    if (!f.length) t = 'I landet ellers: ingen har sendt målinger den siste timen, så vi vet ikke hvordan det er der nå.';
    else {
      if (ute.length) t = 'I landet ellers: brudd i ' + ramse(ute.map(function (x) { return x.navn + ' (' + VORD[x.vaer] + ', ' + x.brudd + ' av ' + x.av + ')'; })) + '.';
      else {
        var slag = ['regn', 'sno', 'vind'].map(function (v) { var n = f.filter(function (x) { return x.vaer === v; }).map(function (x) { return x.navn; }); return n.length ? VORD[v] + ' i ' + ramse(n) : ''; }).filter(Boolean);
        var uten = f.filter(function (x) { return x.brudd > 0; });
        t = 'I landet ellers: ' + (slag.length ? slag.join(', ') : 'opphold der vi har målinger') + '. ' + (uten.length ? 'Brudd i ' + ramse(uten.map(function (x) { return x.navn; })) + ', men ikke uvær der.' : 'Ingen har brudd.');
      }
      t += ' Bygger på ' + linjer + (linjer === 1 ? ' linje' : ' linjer') + ' i ' + f.length + (f.length === 1 ? ' fylke' : ' fylker') + ' den siste timen.';
    }
    $('uvaer-land').textContent = t; visTittel();
  }
  function hentLand() {
    landHentet = Date.now();
    les('/api/landet').then(function (d) { bilder = (d && d.bilder) || []; visLand(); }).catch(function () {});
  }
  function visVarsel() {
    var l = ((s.mitt && s.mitt.timer) || []).filter(function (x) { return x.t * 1000 > Date.now() - 3600000; }).slice(0, 12), u = null, n = null;
    l.forEach(function (x) { if (!u && erUvaer(x)) u = x; if (!n && nedborOrd(x)) n = x; });
    uvEgen = !!u;
    $('uvaer-egen').textContent = !l.length ? 'Velg stedet ditt øverst på siden, så ser du været framover hos deg.'
      : u ? 'Hos deg ' + naar(u) + ': ' + [/thunder/.test(u.sym || '') ? 'torden' : '', u.vind >= 10.8 ? 'vind ' + Math.round(u.vind) + ' m/s' : u.kast >= 17 ? 'vindkast ' + Math.round(u.kast) + ' m/s' : '', u.nedbor > 0 ? (nedborOrd(u) || 'nedbør') + ', ' + k(u.nedbor) + ' mm på en time' : ''].filter(Boolean).join(', ') + '. Det kan gi korte hakk på linja.'
      : 'Hos deg: ikke noe uvær i varselet de neste ' + l.length + (l.length === 1 ? ' timen' : ' timene') + '.' + (n ? ' ' + nedborOrd(n).charAt(0).toUpperCase() + nedborOrd(n).slice(1) + ' ' + naar(n) + (nedborOrd(n) === 'regn' ? '. Det merkes som regel ikke på linja.' : '.') : ' Ingen nedbør.');
    $('uvaer-egen').className = u ? 'middels' : ''; visTittel();
  }

  // ---------- Satellittbyttet ----------
  // Starlink fordeler satellittene på nytt fire ganger i minuttet, på sekund 12, 27, 42 og 57. Da kan antennen bytte.
  var satNaa = null, satLogg = [];
  window.addEventListener('message', function (e) {
    var v = e.origin === NETT && e.data && e.data.vaktSat; if (!v || typeof v.navn !== 'string' || !(v.km > 0 && v.km < 3000)) return;
    var n = v.navn.slice(0, 30); if (satNaa !== n) { satLogg.unshift({ n: n, t: Date.now() / 1000, el: v.el }); satLogg = satLogg.slice(0, 5); satNaa = n; visSat(); }
    $('sat-bytte').hidden = false;
  });
  function visSat() {
    var ul = $('sat-logg'); ul.textContent = '';
    satLogg.forEach(function (x, i) { var li = el('li'); li.appendChild(el('b', '', x.n)); li.appendChild(el('span', '', i ? 'fra kl. ' + kl(x.t) : 'trolig nå, fra kl. ' + kl(x.t))); ul.appendChild(li); });
    $('sat-tekst').textContent = 'Det skjer på sekund 12, 27, 42 og 57 i hvert minutt. Navnene under er regnet ut fra banedata: antennen forteller ikke hvilken satellitt den bruker.';
  }
  setInterval(function () {
    if (document.hidden || $('sat-bytte').hidden || !$('sat-bytte').offsetParent) return;
    var sek = Date.now() / 1000 % 15, igjen = (27 - sek) % 15; $('sat-sek').textContent = Math.ceil(igjen) || 15; $('sat-klokke').style.setProperty('--andel', (100 * (1 - igjen / 15)).toFixed(1) + '%');
  }, 250);

  // ---------- Antennens øyne ----------
  var dager = [], kart = {}, oyeHentet = 0;
  function hentKart(d) { return kart[d] ? Promise.resolve(kart[d]) : les('/api/himmel-dager?d=' + d).then(function (x) { if (x.r > 0 && x.d && x.d.length === x.r * x.c) kart[d] = x; return kart[d]; }); }
  function hentOyne() {
    oyeHentet = Date.now(); kart = {};
    les('/api/himmel-dager').then(function (x) {
      dager = (x && x.dager) || []; $('oynekort').hidden = !dager.length; if (!dager.length) return;
      var v = $('oyne-tid'); v.max = dager.length - 1; v.value = v.max; $('oyne-tidboks').hidden = $('oyne-nyboks').hidden = dager.length < 2; visOyne();
    }).catch(function () {});
  }
  function visOyne() {
    var i = +$('oyne-tid').value, d = dager[i]; if (!d) return;
    var f = dager[0], t = dato(d.d) + (i === dager.length - 1 ? ' (nyeste)' : ''); $('oyne-dag').textContent = t; $('oyne-tid').setAttribute('aria-valuetext', t);
    $('oyne-dom').textContent = k(d.hindret, 2) + ' % av himmelen antennen har målt, er hindret.' + (dager.length < 2 ? ' I morgen kommer neste kart, og da ser du om noe endrer seg.' : i && Math.abs(d.hindret - f.hindret) >= 0.05 ? ' Det er ' + (d.hindret > f.hindret ? 'mer' : 'mindre') + ' enn ' + dato(f.d) + ' (' + k(f.hindret, 2) + ' %).' : i ? ' Det er som ' + dato(f.d) + '.' : ' Dette er det første kartet.');
    Promise.all([hentKart(d.d), i && $('oyne-nye').checked ? hentKart(f.d) : null]).then(function (r) { if (+$('oyne-tid').value === i && r[0]) tegnOyne(r[0], r[1] && r[1].r === r[0].r && r[1].c === r[0].c ? r[1] : null); }).catch(function () {});
  }
  // Himmelen som en kuppel over antennen, slik Starlink-appen viser den. Avstanden fra midten i kartet er vinkelen fra
  // rett opp, og kanten er horisonten. Hver rute i kartet tegnes på kuppelen. Dra for å snu den.
  var oye = null, snu = -0.5, hell = 0.55, OVEN = Math.PI / 2, tegnes = false;
  var FARGER = ['fri', 'delvis', 'hindret', 'ny'], FYLL = { fri: '#3f8cff', delvis: '#a07ad0', hindret: '#ff4d4f', ny: '#ffd54f' };
  function byggKuppel(m, forr) {
    var hx = m.c / 2, hy = m.r / 2, x, y, n = 0, p = new Float32Array((m.r + 1) * (m.c + 1) * 3), ruter = { fri: [], delvis: [], hindret: [], ny: [] };
    for (y = 0; y <= m.r; y++) for (x = 0; x <= m.c; x++) {
      var dx = (x - hx) / hx, dy = (y - hy) / hy, d = Math.sqrt(dx * dx + dy * dy), v = Math.min(1, d) * Math.PI / 2, q = d ? Math.sin(v) / d : 0; p[n++] = dx * q; p[n++] = dy * q; p[n++] = Math.cos(v);
    }
    for (y = 0; y < m.r; y++) for (x = 0; x < m.c; x++) {
      var i = y * m.c + x, w = m.d[i], ax = (x + 0.5 - hx) / hx, ay = (y + 0.5 - hy) / hy; if (!w || ax * ax + ay * ay > 1) continue;
      ruter[forr && w <= 50 && forr.d[i] > 50 ? 'ny' : w > 90 ? 'fri' : w > 50 ? 'delvis' : 'hindret'].push(y * (m.c + 1) + x);
    }
    return { p: p, bredde: m.c + 1, ruter: ruter };
  }
  function tegnOyne(m, forr) {
    oye = byggKuppel(m, forr); tegnKuppel();
    $('oyne-kart').setAttribute('aria-label', 'Himmelen sett fra antennen ' + $('oyne-dag').textContent + '. ' + $('oyne-dom').textContent);
  }
  function tegnKuppel() {
    if (!oye) return;
    var c = $('oyne-kart'), g = c.getContext('2d'), W = c.width, H = c.height, R = H / 2 - 8, st = Math.sin(hell), ct = Math.cos(hell), sr = Math.sin(snu), cr = Math.cos(snu), mx = W / 2, my = H / 2 + (R - R * st) / 2;
    function X(a, b) { return mx + R * (a * cr - b * sr); }
    function Y(a, b, z) { return my + R * ((a * sr + b * cr) * st - z * ct); }
    function foran(a, b, z) { return (a * sr + b * cr) * ct + z * st >= 0; }
    function ring(v, foer) { // sirkel med lik høyde på himmelen. foer er sant for delen bak kuppelen
      var i, a, b, z = Math.cos(v), s = Math.sin(v), paa = false; g.beginPath();
      for (i = 0; i <= 96; i++) { a = s * Math.cos(i * Math.PI / 48); b = s * Math.sin(i * Math.PI / 48); if (foran(a, b, z) === foer) { paa = false; continue; } if (paa) g.lineTo(X(a, b), Y(a, b, z)); else g.moveTo(X(a, b), Y(a, b, z)); paa = true; }
      g.stroke();
    }
    function flater(navn, foer) {
      var p = oye.p, l = oye.ruter[navn], b = oye.bredde, i, j, k; g.beginPath();
      for (i = 0; i < l.length; i++) {
        j = l[i] * 3; if (foran(p[j], p[j + 1], p[j + 2]) === foer) continue;
        g.moveTo(X(p[j], p[j + 1]), Y(p[j], p[j + 1], p[j + 2]));
        k = j + 3; g.lineTo(X(p[k], p[k + 1]), Y(p[k], p[k + 1], p[k + 2])); k = j + (b + 1) * 3; g.lineTo(X(p[k], p[k + 1]), Y(p[k], p[k + 1], p[k + 2])); k = j + b * 3; g.lineTo(X(p[k], p[k + 1]), Y(p[k], p[k + 1], p[k + 2]));
        g.closePath();
      }
      g.fillStyle = FYLL[navn]; g.fill();
    }
    g.clearRect(0, 0, W, H);
    var bunn = g.createRadialGradient(mx, my, 0, mx, my, R); bunn.addColorStop(0, 'rgba(63,140,255,.20)'); bunn.addColorStop(1, 'rgba(63,140,255,.03)');
    g.beginPath(); g.ellipse(mx, my, R, Math.max(1, R * st), 0, 0, 6.2832); g.fillStyle = bunn; g.fill(); g.lineWidth = 2; g.strokeStyle = 'rgba(232,237,249,.30)'; g.stroke();
    g.lineWidth = 1; g.strokeStyle = 'rgba(232,237,249,.14)'; ring(Math.PI / 6, true); ring(Math.PI / 3, true);
    g.globalAlpha = 0.22; FARGER.forEach(function (f) { flater(f, true); }); g.globalAlpha = 1;
    // antennen midt under kuppelen
    function plate(b, d, z) { [[-b, -d], [b, -d], [b, d], [-b, d]].forEach(function (q, i) { g[i ? 'lineTo' : 'moveTo'](X(q[0], q[1]), Y(q[0], q[1], z)); }); g.closePath(); }
    g.strokeStyle = '#8fa0c4'; g.lineWidth = 5; g.beginPath(); g.moveTo(X(0, 0), Y(0, 0, 0)); g.lineTo(X(0, 0), Y(0, 0, 0.1)); g.stroke();
    g.beginPath(); plate(0.13, 0.085, 0.1); g.fillStyle = '#eef1fb'; g.fill();
    g.globalAlpha = 0.5; flater('fri', false); g.globalAlpha = 0.85; ['delvis', 'hindret', 'ny'].forEach(function (f) { flater(f, false); }); g.globalAlpha = 1;
    g.lineWidth = 1; g.strokeStyle = 'rgba(232,237,249,.30)'; ring(Math.PI / 6, false); ring(Math.PI / 3, false);
    $('oyne-vinkel').textContent = hell >= OVEN ? 'Vis fra siden' : 'Vis rett ovenfra';
  }
  function tegnSnart() { if (tegnes) return; tegnes = true; requestAnimationFrame(function () { tegnes = false; tegnKuppel(); }); }
  function vri(a, b) { snu += a; hell = Math.max(0.12, Math.min(OVEN, hell + b)); tegnSnart(); }
  (function () {
    var c = $('oyne-kart'), fra = null;
    c.addEventListener('pointerdown', function (e) { fra = [e.clientX, e.clientY]; c.setPointerCapture(e.pointerId); });
    c.addEventListener('pointermove', function (e) { if (!fra) return; vri((fra[0] - e.clientX) / 140, (e.clientY - fra[1]) / 160); fra = [e.clientX, e.clientY]; });
    ['pointerup', 'pointercancel'].forEach(function (n) { c.addEventListener(n, function () { fra = null; }); });
    c.addEventListener('keydown', function (e) { var t = { ArrowLeft: [0.15, 0], ArrowRight: [-0.15, 0], ArrowUp: [0, -0.1], ArrowDown: [0, 0.1] }[e.key]; if (t) { e.preventDefault(); vri(t[0], t[1]); } });
    $('oyne-vinkel').addEventListener('click', function () { if (hell >= OVEN) { hell = 0.55; snu = -0.5; } else { hell = OVEN; snu = 0; } tegnSnart(); });
  })();
  $('oyne-tid').addEventListener('input', visOyne); $('oyne-nye').addEventListener('change', visOyne);

  // ---------- Melding til Discord eller Slack ----------
  function visHook(h) {
    $('ig-hook').hidden = !h || !s.kan_endre; if (!h) return;
    $('is-hook').textContent = h.paa ? 'På, til ' + h.tjeneste : 'Av'; $('b-hook-prov').hidden = $('b-hook-av').hidden = !h.tjeneste; $('b-hook-paa').textContent = h.tjeneste ? 'Bytt lenke' : 'Slå på';
  }
  function hookSend(d, venter, ferdig) {
    $('hook-status').textContent = venter;
    send('/api/hook', d).then(function (r) { if (r.hook) visHook(r.hook); $('hook-status').textContent = r.ok ? ferdig : r.why || 'Det virket ikke.'; if (r.ok && d.lenke != null) $('hook-lenke').value = ''; }).catch(function () { $('hook-status').textContent = 'Fikk ikke kontakt med programmet. Prøv igjen.'; });
  }
  $('b-hook-paa').addEventListener('click', function () { var l = $('hook-lenke').value.trim(); if (!l) { $('hook-status').textContent = 'Lim inn lenken først.'; $('hook-lenke').focus(); return; } hookSend({ lenke: l, paa: true }, 'Lagrer …', 'Slått på. Send gjerne en prøvemelding.'); });
  $('b-hook-prov').addEventListener('click', function () { hookSend({ prov: true }, 'Sender …', 'Sendt. Se i kanalen din.'); });
  $('b-hook-av').addEventListener('click', function () { hookSend({ lenke: '', paa: false }, 'Slår av …', 'Slått av, og lenken er glemt.'); });

  // ---------- Når noe hentes ----------
  function aapnet() {
    if (!s || !s.godtatt || s.fraLager || document.hidden) return;
    if (fane === 'oversikt') { if (Date.now() - fortellHentet > 1800000) hentFortelling(); if (Date.now() - landHentet > 900000) hentLand(); }
    if (fane === 'nettet' && Date.now() - oyeHentet > 3600000) hentOyne();
    if (fane === 'historikk' && Date.now() - mndHentet > MNDHVERT) hentMaaned();
  }
  function nyFane(n) { fane = n; $('undermeny').hidden = n !== 'nettet'; sjekkDel(); aapnet(); }
  document.addEventListener('vakt-fane', function (e) { nyFane(e.detail); });
  document.addEventListener('vakt-status', function (e) { s = e.detail.s; token = e.detail.token || token; visRuter(); visStromDel(); visMeny(); visVarsel(); visHook(s.hook); sjekkDel(); aapnet(); });
  var aktiv = document.querySelector('#sidemeny a.paa[data-fane]'); visDel(''); nyFane(aktiv ? aktiv.getAttribute('data-fane') : 'oversikt'); brikker.classList.toggle('annen-fane', fane !== 'nettet'); visLand();
})();
