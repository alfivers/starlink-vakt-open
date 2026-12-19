// Starlink-vakt: fanene og kortene som kom i 0.7.0. Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var NETT = 'https://starlink.iversenonline.no';
  var $ = function (id) { return document.getElementById(id); };
  var hver = function (sel, f) { Array.prototype.forEach.call(document.querySelectorAll(sel), f); };
  var s = null, serie = null, token = '';
  function el(navn, klasse, tekst) { var e = document.createElement(navn); if (klasse) e.className = klasse; if (tekst != null) e.textContent = tekst; return e; }
  function tall(v, d) { return Number(v).toFixed(d == null ? 1 : d).replace('.', ','); }
  function klokke(t, dato) { var d = new Date(t * 1000), k = d.toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' }); return dato ? d.toLocaleDateString('nb-NO', { day: 'numeric', month: 'short' }) + ' ' + k : k; }
  function varighet(sek) { return sek < 60 ? sek + ' sek' : sek < 3600 ? Math.round(sek / 60) + ' min' : Math.floor(sek / 3600) + ' t ' + Math.round(sek % 3600 / 60) + ' min'; }
  function velg(sel, knapp) { hver(sel, function (x) { x.classList.toggle('paa', x === knapp); }); }

  // ---------- Fanene ----------
  var fane = 'oversikt';
  function visFane(navn, rull) {
    fane = navn;
    hver('[data-side]', function (x) { x.classList.toggle('annen-fane', x.getAttribute('data-side') !== navn); });
    hver('#sidemeny > a', function (a) {
      var paa = a.getAttribute('data-fane') === navn; a.classList.toggle('paa', paa);
      if (paa) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current');
    });
    if (rull) window.scrollTo(0, 0);
    window.dispatchEvent(new Event('resize')); // grafene tegnes på nytt når de blir synlige
    if (navn === 'logg') hentLogg();
  }
  // Lenker som «#k-brudd» (fra varsler og menyen) åpner fanen elementet ligger i.
  function gaaTil(hash, rull) {
    var m = hash && document.getElementById(hash.slice(1)), ramme = m && m.closest('[data-side]');
    if (!ramme) return false;
    visFane(ramme.getAttribute('data-side'), false);
    if (rull) setTimeout(function () { m.scrollIntoView(); }, 60); else window.scrollTo(0, 0);
    return true;
  }
  hver('#sidemeny a[data-fane]', function (a) {
    a.addEventListener('click', function (e) { e.preventDefault(); history.replaceState(null, '', a.getAttribute('href')); visFane(a.getAttribute('data-fane'), true); });
  });
  hver('.side-bunn a[href="#tilbakemelding"]', function (a) { a.addEventListener('click', function (e) { e.preventDefault(); gaaTil('#tilbakemelding', true); }); });
  window.addEventListener('hashchange', function () { gaaTil(location.hash, true); });
  if (!gaaTil(location.hash, true)) visFane('oversikt', false);

  // ---------- Change log (changelog.txt) ----------
  var boks = $('nytt-boks');
  $('nytt-tb').addEventListener('click', function () {
    $('nytt-boks').close();
    gaaTil('#tilbakemelding', true);
    setTimeout(function () { $('tb-tekst').focus(); }, 80);
  });

  $('b-nytt').addEventListener('click', function () {
    fetch('/changelog.txt', { cache: 'no-store' }).then(function (r) { return r.text(); }).then(function (t) {
      var inn = $('nytt-inn'), ul = null, maal = inn; inn.textContent = '';
      t.split(/\r?\n/).forEach(function (l) {
        if (l.indexOf('## ') === 0) {
          // Versjonene vises rett ut. Avsnittene om kode og sikkerhet ligger i trekkspill, lukket til man trykker.
          var navn = l.slice(3); ul = null; maal = inn;
          if (/^\d/.test(navn)) inn.appendChild(el('h3', '', navn));
          else { maal = el('details', 'trekk'); maal.appendChild(el('summary', '', navn)); inn.appendChild(maal); }
        }
        else if (l.indexOf('- ') === 0) { if (!ul) { ul = el('ul'); maal.appendChild(ul); } ul.appendChild(el('li', '', l.slice(2))); }
      });
      if (boks.showModal) boks.showModal(); else boks.setAttribute('open', '');
    });
  });
  $('nytt-lukk').addEventListener('click', function () { if (boks.close) boks.close(); else boks.removeAttribute('open'); });

  // ---------- Alt som har skjedd ----------
  var logg = [], filter = '', vis = 40, loggNokkel = '';
  var gruppeNavn = { brudd: 'Brudd', antenne: 'Antenne', nett: 'Nett', kvalitet: 'Kvalitet', program: 'Program' };
  function tegnLogg() {
    var ul = $('loggliste'), rader = logg.filter(function (h) { return !filter || h.g === filter; });
    var nokkel = filter + ':' + vis + ':' + logg.length + ':' + (logg.length ? logg[logg.length - 1].t : 0); if (nokkel === loggNokkel) return; loggNokkel = nokkel;
    ul.textContent = '';
    if (!rader.length) { ul.appendChild(el('li', 'liten', 'Ingenting å vise ennå.')); }
    rader.slice().reverse().slice(0, vis).forEach(function (h) {
      var li = el('li', h.alvor ? 'alvor' : '');
      li.appendChild(el('time', 'etikett', klokke(h.t, true)));
      li.appendChild(el('span', 'merkelapp g-' + h.g, gruppeNavn[h.g] || h.g));
      var t = el('div'); t.appendChild(el('b', '', h.tittel)); if (h.tekst) t.appendChild(el('span', '', h.tekst));
      li.appendChild(t); ul.appendChild(li);
    });
    $('logg-mer').hidden = rader.length <= vis;
  }
  function hentLogg() {
    if (!s || !s.godtatt || s.fraLager) return;
    fetch('/api/hendelser', { cache: 'no-store' }).then(function (r) { if (!r.ok) throw 0; return r.json(); })
      .then(function (d) { logg = d.liste || []; tegnLogg(); })
      .catch(function () { if (!s.kan_endre) $('loggkort').hidden = true; });
  }
  hver('#loggfilter button', function (k) { k.addEventListener('click', function () { filter = k.getAttribute('data-g'); vis = 40; velg('#loggfilter button', k); tegnLogg(); }); });
  $('logg-mer').addEventListener('click', function () { vis += 100; tegnLogg(); });
  function post(sti) { return fetch(sti, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: '{}' }).then(function (r) { if (!r.ok) throw 0; return r.json(); }); }
  var sikker = 0;
  $('logg-tom').addEventListener('click', function () {
    var k = this;
    if (Date.now() - sikker > 5000) { sikker = Date.now(); k.textContent = 'Trykk en gang til for å tømme'; setTimeout(function () { k.textContent = 'Tøm loggen'; }, 5000); return; }
    post('/api/hendelser/tom').then(function () { sikker = 0; k.textContent = 'Tøm loggen'; logg = []; loggNokkel = ''; tegnLogg(); });
  });
  setInterval(function () { if (fane === 'logg' && !document.hidden) hentLogg(); }, 10000);

  // ---------- Navnetjener: sjekk nå ----------
  $('b-dns').addEventListener('click', function () {
    var k = this; k.disabled = true; $('dns-sjekket').textContent = 'Sjekker …';
    post('/api/dns-sjekk').then(function (r) { $('dns-sjekket').textContent = r.ok ? 'Sjekket nå.' : 'Fikk ikke svar. Prøv igjen om litt.'; })
      .catch(function () { $('dns-sjekket').textContent = 'Fikk ikke sjekket.'; }).then(function () { k.disabled = false; });
  });

  // ---------- Oppetid dag for dag ----------
  var antallDager = 30;
  function tegnDager() {
    var b = $('dagstripe'); if (!b || !serie) return;
    var per = {}; (serie.dager || []).forEach(function (d) { per[d.d] = d; });
    b.textContent = '';
    for (var i = antallDager - 1; i >= 0; i--) {
      var dato = new Date(Date.now() - i * 86400000), n = dato.getFullYear() + '-' + String(dato.getMonth() + 1).padStart(2, '0') + '-' + String(dato.getDate()).padStart(2, '0');
      var d = per[n], pst = d && d.min ? Math.max(0, 100 - 100 * d.brudd / (d.min * 60)) : null;
      var tekst = dato.toLocaleDateString('nb-NO', { weekday: 'short', day: 'numeric', month: 'short' }) + ': ' +
        (pst == null ? 'ingen måling' : 'oppetid ' + tall(pst, 2) + ' % · uten nett ' + varighet(d.brudd) + ' · pakketap ' + tall(d.tap, 2) + ' % · målt ' + tall(d.min / 60) + ' t');
      var k = el('button', 'tl ' + (pst == null ? 'tom' : pst >= 99.9 ? 'ok' : pst >= 99 ? 'warn' : 'bad'));
      k.type = 'button'; k.title = tekst; k.setAttribute('aria-label', tekst);
      k.addEventListener('click', (function (t) { return function () { $('dag-tekst').textContent = t; }; })(tekst));
      b.appendChild(k);
    }
  }
  hver('#dagvalg button', function (k) { k.addEventListener('click', function () { antallDager = +k.getAttribute('data-d'); velg('#dagvalg button', k); tegnDager(); }); });

  // ---------- Beste tid på døgnet ----------
  function tegnTimer() {
    var b = $('timer'); if (!b || !serie) return;
    var t = (serie.timer || []).map(function (x, h) { return { h: h, ping: x.ping, jit: x.jitter, tap: x.tap, n: x.n }; }), med = t.filter(function (x) { return x.n >= 30 && x.ping > 0; });
    b.textContent = '';
    if (med.length < 12) { $('time-dom').textContent = 'Trenger noen døgn med målinger før det kan sies hvilke timer som er best.'; return; }
    var maks = Math.max.apply(null, med.map(function (x) { return x.ping; }));
    var poeng = function (x) { return x.ping + x.jit * 2 + x.tap * 10; }; // lavt er bra
    var rang = med.slice().sort(function (a, c) { return poeng(a) - poeng(c); }), beste = rang.slice(0, 3).map(function (x) { return x.h; }), verst = rang[rang.length - 1];
    t.forEach(function (x) {
      var k = el('i', beste.indexOf(x.h) >= 0 ? 'best' : x.h === verst.h ? 'verst' : '');
      k.style.height = x.n >= 30 && x.ping > 0 ? Math.max(4, Math.round(100 * x.ping / maks)) + '%' : '2%';
      k.title = 'Kl. ' + String(x.h).padStart(2, '0') + ': ' + (x.n ? 'ping ' + Math.round(x.ping) + ' ms · jitter ' + tall(x.jit) + ' ms · tap ' + tall(x.tap, 2) + ' %' : 'ingen måling');
      b.appendChild(k);
    });
    $('time-dom').textContent = 'Roligst rundt kl. ' + beste.sort(function (a, c) { return a - c; }).map(function (h) { return String(h).padStart(2, '0'); }).join(', ') +
      '. Tregest rundt kl. ' + String(verst.h).padStart(2, '0') + ' (' + Math.round(verst.ping) + ' ms).';
  }

  // ---------- Videosamtale akkurat nå ----------
  function visVideo() {
    if (!s || !$('video-dom')) return;
    var n = s.naa || {}, q = (serie && serie.dogn) || [], siste = q[q.length - 1], p = n.A > 0 ? n.A : n.B;
    var dom = $('video-dom'), forklar = $('video-tall');
    if (n.Brudd) { dom.textContent = 'Nei: linja er nede'; dom.className = 'tall daarlig'; forklar.textContent = 'Samtalen vil stoppe til linja er tilbake.'; return; }
    if (!siste || !(p > 0)) return;
    var jit = siste.j || 0, tap = siste.l || 0, opp = s.siste_fart ? s.siste_fart.opp : 0;
    var galt = [];
    if (p > 100) galt.push('høy ping');
    if (jit > 30) galt.push('ujevn ping');
    if (tap > 1) galt.push('pakketap');
    if (opp > 0 && opp < 3) galt.push('lite opplasting');
    var daarlig = p > 200 || jit > 50 || tap > 5 || (opp > 0 && opp < 1.5);
    dom.textContent = daarlig ? 'Vent litt: samtalen vil trolig hakke' : galt.length ? 'Går, men kan hakke' : 'Ja, linja holder fint';
    dom.className = 'tall ' + (daarlig ? 'daarlig' : galt.length ? 'middels' : 'godt');
    forklar.textContent = 'Teams og Zoom, siste kvarter: ping ' + Math.round(p) + ' ms · jitter ' + tall(jit) + ' ms · tap ' + tall(tap) + ' %' + (opp > 0 ? ' · opp ' + Math.round(opp) + ' Mbit/s' : '') + (galt.length ? '. Trekker ned: ' + galt.join(', ') + '.' : '.');
  }

  // ---------- Sammenlignet med andre ----------
  var samGruppe = '';
  var GRUPPER = [['kommune', 'Kommunen', 'i kommunen din'], ['fylke', 'Fylket', 'i fylket ditt'], ['plan', 'Samme abonnement', 'med samme abonnement'], ['norge', 'Norge', 'i Norge']];
  // Hvert mål: navn, ditt tall, gruppens tall, om lavt er best, hvor stor forskjell som regnes som likt, og skrivemåte.
  function samMaal(x, sam) {
    var e = s.egen7 || {}, f = s.fart7 || {}, o = s.oppetid || {};
    var helt = function (v, enhet) { return Math.round(v) + ' ' + enhet; };
    return [
      ['Ping', e.ping, x.ping, true, Math.max(3, x.ping * 0.1), function (v) { return helt(v, 'ms'); }],
      ['Ping under last', f.plast, x.plast, true, Math.max(8, x.plast * 0.15), function (v) { return helt(v, 'ms'); }],
      ['Pakketap', e.tap, x.tap, true, 0.2, function (v) { return tall(v) + ' %'; }],
      ['Fart ned', f.ned, x.ned, false, x.ned * 0.1, function (v) { return helt(v, 'Mbit/s'); }],
      ['Fart opp', f.opp, x.opp, false, x.opp * 0.1, function (v) { return helt(v, 'Mbit/s'); }],
      ['Oppetid (alle i Norge)', o.d7, sam.oppetid, false, 0.05, function (v) { return String(v.toFixed(2)).replace('.', ',') + ' %'; }]
    ].filter(function (m) { return typeof m[1] === 'number' && typeof m[2] === 'number' && (m[1] > 0 || m[0] === 'Pakketap'); });
  }
  function visSamDom() {
    var p = $('sam-dom'), boks = $('sam-ny'); if (!p || !s) return;
    var sam = s.sammen, sl = s && ((s.status || {}).nett || s.nett || 'sl') === 'sl';
    var finnes = sl && sam && sam.ok ? GRUPPER.filter(function (g) { return sam[g[0]]; }) : [];
    boks.hidden = p.hidden = !(finnes.length && s.egen7 && s.egen7.ping > 0);
    if (boks.hidden) return;
    var valgt = finnes.filter(function (g) { return g[0] === samGruppe; })[0] || finnes[0], x = sam[valgt[0]];
    var valg = $('samvalg'); valg.textContent = '';
    finnes.forEach(function (g) {
      var b = el('button', g === valgt ? 'paa' : '', g[1]); b.type = 'button'; b.setAttribute('aria-pressed', g === valgt);
      b.addEventListener('click', function () { samGruppe = g[0]; visSamDom(); });
      valg.appendChild(b);
    });
    var ul = $('samrader'), bedre = 0, daarligere = [], maal = samMaal(x, sam); ul.textContent = '';
    maal.forEach(function (m) {
      var diff = m[3] ? m[2] - m[1] : m[1] - m[2]; // over null: du er best
      var dom = Math.abs(m[1] - m[2]) <= m[4] ? 'likt' : diff > 0 ? 'bedre' : 'darligere';
      if (dom === 'bedre') bedre++; if (dom === 'darligere') daarligere.push(m[0].toLowerCase());
      var li = el('li'), maks = Math.max(m[1], m[2]) || 1;
      var hode = el('div', 'samhode'); hode.appendChild(el('b', '', m[0])); hode.appendChild(el('span', 'dom-' + dom, dom === 'bedre' ? 'Bedre enn de andre' : dom === 'likt' ? 'Omtrent likt' : 'Svakere enn de andre')); li.appendChild(hode);
      [['Du', m[1], 'meg'], ['Andre', m[2], '']].forEach(function (r) {
        var rad = el('div', 'samstolpe'), ramme = el('i'), strek = el('s', r[2]);
        strek.style.width = Math.max(1, Math.round(100 * r[1] / maks)) + '%'; ramme.appendChild(strek);
        rad.appendChild(el('small', '', r[0])); rad.appendChild(ramme); rad.appendChild(el('small', '', m[5](r[1]))); li.appendChild(rad);
      });
      ul.appendChild(li);
    });
    p.textContent = 'Mot ' + x.n + ' Starlink-vakter ' + valgt[2] + ': du gjør det bedre på ' + bedre + ' av ' + maal.length + (daarligere.length ? ', og svakere på ' + daarligere.join(', ') + '.' : '.') + (x.n < 10 ? ' Få enheter ennå, så ta tallene med en klype salt.' : '');
    visSamTimer(sam);
  }
  function visSamTimer(sam) {
    var mine = (serie && serie.timer) || [], andre = sam.timer || [];
    var alle = mine.map(function (m) { return m.ping || 0; }).concat(andre.map(Number)).filter(function (v) { return v > 0; });
    var vis = mine.length === 24 && andre.length === 24 && alle.length > 12;
    $('samtimer-boks').hidden = !vis; if (!vis) return;
    var maks = Math.max.apply(null, alle), boks = $('samtimer'); boks.textContent = '';
    for (var t = 0; t < 24; t++) {
      var k = el('div'); k.title = 'Kl. ' + t + ': du ' + (mine[t].ping > 0 ? Math.round(mine[t].ping) + ' ms' : 'ikke målt') + ', andre ' + (andre[t] > 0 ? Math.round(andre[t]) + ' ms' : 'ikke målt');
      [[mine[t].ping, 'meg'], [andre[t], '']].forEach(function (r) { var i = el('i', r[1]); i.style.height = (r[0] > 0 ? Math.round(100 * r[0] / maks) : 0) + '%'; k.appendChild(i); });
      k.appendChild(el('small', '', t % 6 === 0 ? String(t) : ''));
      boks.appendChild(k);
    }
  }

  // ---------- Hakk ved satellittbytte ----------
  function visHakk() {
    var p = $('hakk-tekst'); if (!p || !serie) return;
    var k = 0, ks = 0; (serie.dogn || []).forEach(function (m) { k += m.k || 0; ks += m.ks || 0; });
    p.textContent = k ? 'Siste døgn: ' + k + ' hakk. ' + ks + ' av dem begynte da Starlink bytter satellitt (fire ganger i minuttet) og er trolig helt normale.' : 'Ingen hakk siste døgn.';
  }

  // ---------- Når antennen ikke svarer: mulig grunn ----------
  function visAntenneGrunn() {
    var l = (s && s.lokal) || {}, st = (s && s.status) || {}, boks = $('lokal');
    if (!boks || !l.paa || l.dish || !l.dish_feil || (st.nett || s.nett || 'sl') !== 'sl') return;
    var t = st.starlink === false ? 'Maskinen ser ikke ut til å gå ut på internett via Starlink akkurat nå: et annet nett, mobildeling eller VPN.'
      : l.ruter && l.ruter !== '192.168.1.1' ? 'Du har egen ruter (' + l.ruter + '). Står Starlink-ruteren i bypass, må din ruter slippe trafikk til 192.168.100.1. Står den ikke i bypass, kan din ruter sperre veien dit.'
      : 'Sjekk at antennen har strøm, at maskinen er på Starlink-nettet, og at brannmuren på maskinen ikke sperrer programmet (192.168.100.1, port 9200).';
    boks.appendChild(el('p', 'liten grunn', 'Mulig grunn: ' + t));
  }

  // ---------- Veien trafikken går ----------
  var POP = { stockholm: [59.33, 18.07], oslo: [59.91, 10.75], 'københavn': [55.68, 12.57], copenhagen: [55.68, 12.57], frankfurt: [50.11, 8.68], london: [51.51, -0.13], warszawa: [52.23, 21.01], warsaw: [52.23, 21.01], hamburg: [53.55, 9.99], helsinki: [60.17, 24.94], amsterdam: [52.37, 4.90] };
  var kartNokkel = '';
  function visRute() {
    var kort = $('veikartkort'), st = (s && s.status) || {}, l = (s && s.lokal) || {};
    var sl = s && (st.nett || s.nett || 'sl') === 'sl';
    kort.hidden = !sl; if (!sl) return;
    var vei = l.vei || [], ant = null, ruter = null;
    vei.forEach(function (x) { if (x.navn === 'Starlink-antennen') ant = x; else if (!ruter && x.navn !== 'Starlinks nett (første punkt)') ruter = x; });
    var pop = st.pop ? (st.pop.navn || st.pop.kode) : '', f = s.siste_fart || {}, d = l.dish || {};
    var ledd = [['Maskinen', ''], [ruter ? ruter.navn : 'Ruteren', ruter && ruter.ms > 0 ? tall(ruter.ms) + ' ms' : ''], ['Antennen', ant && ant.ms > 0 ? tall(ant.ms) + ' ms' : ''],
      ['Satellitt', 'ca. 550 km opp'], ['Bakkestasjon', ''], ['Starlink-punkt' + (pop ? ': ' + pop : ''), d.pop_ping > 0 ? Math.round(d.pop_ping) + ' ms' : ''], ['Internett', f.colo ? 'Cloudflare ' + f.colo : '']];
    var b = $('rute'); b.textContent = '';
    ledd.forEach(function (x) { var k = el('div', 'rledd'); k.appendChild(el('b', '', x[0])); if (x[1]) k.appendChild(el('small', '', x[1])); b.appendChild(k); });
    var sted = s.sted && s.sted.length === 2 ? s.sted : s.punkt ? [s.punkt.lat, s.punkt.lon] : null, til = POP[String(pop).toLowerCase()];
    var kart = $('rutekart'); kart.hidden = !(sted && til);
    if (kart.hidden) return;
    var n = [sted[0].toFixed(2), sted[1].toFixed(2), til[0], til[1]].join(',');
    if (n === kartNokkel || fane !== 'nettet') return;
    kartNokkel = n;
    var f2 = el('iframe'); f2.title = 'Kart over veien fra deg til Starlink-punktet'; f2.loading = 'lazy'; f2.referrerPolicy = 'no-referrer';
    f2.src = NETT + '/vakt-kart.html#vei=1&lat=' + sted[0].toFixed(2) + '&lon=' + sted[1].toFixed(2) + '&plat=' + til[0] + '&plon=' + til[1];
    kart.textContent = ''; kart.appendChild(f2);
  }

  // ---------- Har andre også brudd? ----------
  function visOmraade() {
    var p = $('omraade'), o = s && s.sammen && s.sammen.omraade, st = (s && s.status) || {};
    var fersk = st.sist_sendt && Date.now() / 1000 - st.sist_sendt < 1500;
    p.hidden = !(o && fersk && (st.nett || s.nett || 'sl') === 'sl'); if (p.hidden) return;
    var mange = o.brudd >= 2 && o.brudd * 2 >= o.av;
    p.textContent = o.brudd === 0 ? 'Ingen av ' + o.av + ' andre vakter ' + o.hvor + ' har hatt brudd den siste timen.'
      : o.brudd + ' av ' + o.av + ' andre vakter ' + o.hvor + ' har hatt brudd den siste timen' + (mange ? '. Det er ikke bare deg: det kan tyde på noe hos Starlink.' : '.');
    if (mange) $('domkort').hidden = false;
  }

  // ---------- Kabel eller Wi-Fi ----------
  var kobleGikk = false;
  function visKoble() {
    var k = (s && s.kobletest) || { res: {} }, status = $('koble-status');
    hver('.kobletest', function (b) { b.disabled = !!k.kjorer || !s.kan_endre; });
    status.textContent = k.kjorer ? 'Tester ' + (k.kjorer === 'wifi' ? 'Wi-Fi' : 'kabel') + ' … ' + k.pct + ' %' : '';
    if (k.kjorer) { kobleGikk = true; setTimeout(hentKoble, 2000); }
    var ul = $('koble-rader'), r = k.res || {}; ul.textContent = '';
    [['kabel', 'Kabel'], ['wifi', 'Wi-Fi']].forEach(function (t) {
      var x = r[t[0]]; if (!x) return;
      var li = el('li'); li.appendChild(el('b', '', t[1]));
      li.appendChild(el('span', '', (x.ruter ? 'ruter ' + tall(x.ruter) + ' ms · ' : '') + 'internett ' + (x.nett ? tall(x.nett) + ' ms' : 'ingen svar') + ' · jitter ' + tall(x.jit) + ' ms · tap ' + tall(x.tap) + ' %'));
      li.appendChild(el('small', '', klokke(x.t, true))); ul.appendChild(li);
    });
    var dom = $('koble-dom'), a = r.kabel, b = r.wifi; dom.hidden = !(a && b && a.nett && b.nett); if (dom.hidden) return;
    var verre = b.tap - a.tap > 2 || b.nett - a.nett > 5 || b.jit - a.jit > 5 || (a.ruter && b.ruter - a.ruter > 5);
    var bedre = a.tap - b.tap > 2 || a.nett - b.nett > 5 || a.jit - b.jit > 5;
    dom.textContent = verre && !bedre ? 'Wi-Fi gir deg tregere eller mer ujevn linje enn kabel her. Flytt maskinen nærmere, eller bruk kabel.'
      : bedre && !verre ? 'Wi-Fi målte bedre enn kabel. Sjekk kabelen og porten, og test gjerne en gang til.' : 'Ingen tydelig forskjell. Wi-Fi holder fint her.';
  }
  function hentKoble() {
    fetch('/api/status', { cache: 'no-store' }).then(function (r) { return r.json(); }).then(function (n) { s.kobletest = n.kobletest; visKoble(); }).catch(function () {});
  }
  hver('.kobletest', function (b) {
    b.addEventListener('click', function () {
      b.disabled = true;
      fetch('/api/kobletest', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: JSON.stringify({ type: b.getAttribute('data-type') }) })
        .then(function (r) { return r.json(); }).then(function (r) { if (!r.ok) { $('koble-status').textContent = r.why || 'Testen startet ikke.'; return; } setTimeout(hentKoble, 500); })
        .catch(function () { $('koble-status').textContent = 'Testen startet ikke.'; });
    });
  });

  // ---------- Veiledning første gang ----------
  var VEIL = [
    ['Velkommen til Starlink-vakt', 'Programmet måler linja di hele tiden. Øverst på Oversikt står det om den er god akkurat nå. La det gå et døgn før du dømmer.'],
    ['Når noe er galt', 'Se «Hvor ligger feilen?» på Oversikt, og «Logg og brudd» for når det skjedde. Under «Nettet mitt» ser du ruteren, antennen og om kabel eller Wi-Fi er best.'],
    ['Varsler og strøm', 'Programmet sier fra ved klokka når noe er unormalt. Under Innstillinger velger du hva det skal varsle om, og hvor mye data fartstestene får bruke.'],
    ['Ditt og vårt', 'Målingene ligger på maskinen din. Deler du, sendes anonyme sammendrag, og du kan se nøyaktig hva under Innstillinger. «Change log» øverst forteller hva som er nytt.']
  ];
  var veilNr = 0;
  function visVeil(nr) {
    veilNr = nr;
    $('veil-tittel').textContent = VEIL[nr][0]; $('veil-tekst').textContent = VEIL[nr][1];
    $('veil-nr').textContent = (nr + 1) + ' av ' + VEIL.length;
    $('veil-neste').textContent = nr === VEIL.length - 1 ? 'Ferdig' : 'Neste';
    var d = $('veil-boks'); if (!d.open) { if (d.showModal) d.showModal(); else d.setAttribute('open', ''); }
  }
  function lukkVeil() { var d = $('veil-boks'); try { localStorage.setItem('vakt-veiledning', '1'); } catch (e) {} if (d.close) d.close(); else d.removeAttribute('open'); }
  $('veil-neste').addEventListener('click', function () { if (veilNr < VEIL.length - 1) visVeil(veilNr + 1); else lukkVeil(); });
  $('veil-lukk').addEventListener('click', lukkVeil);
  $('veil-boks').addEventListener('cancel', function (e) { e.preventDefault(); lukkVeil(); });
  $('b-veiledning').addEventListener('click', function () { visVeil(0); });
  function forsteVeil() {
    var sett = true; try { sett = !!localStorage.getItem('vakt-veiledning'); } catch (e) {}
    if (!sett && s.godtatt && s.kan_endre) visVeil(0);
  }

  // «Delt kl.» øverst viser hva som faktisk ble sendt.
  $('statuspille').addEventListener('click', function () {
    if (!s || !s.kan_endre) return;
    gaaTil('#ig-deling', true); $('ig-deling').open = true; if ($('sendt-tekst').hidden) $('i-sendt').click();
  });
  $('statuspille').title = 'Se hva som ble sendt';

  var veilSjekket = false;
  document.addEventListener('vakt-status', function (e) {
    var forste = !s || s.fraLager; s = e.detail.s; token = e.detail.token;
    visVideo(); visSamDom(); visRute(); visAntenneGrunn(); visOmraade(); visKoble();
    if (!veilSjekket && !s.fraLager && s.godtatt) { veilSjekket = true; forsteVeil(); }
    if (forste && fane === 'logg') hentLogg();
  });
  document.addEventListener('vakt-serie', function (e) { serie = e.detail; tegnDager(); tegnTimer(); visHakk(); visVideo(); visSamDom(); });
})();
