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
  function varighet(sek) { return sek < 60 ? sek + ' sek' : sek < 3600 ? Math.floor(sek / 60) + ' min' : Math.floor(sek / 3600) + ' t ' + Math.floor(sek % 3600 / 60) + ' min'; }
  function velg(sel, knapp) { hver(sel, function (x) { x.classList.toggle('paa', x === knapp); x.setAttribute('aria-pressed', String(x === knapp)); }); }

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
    if (navn === 'historikk') hentLogg();
    document.dispatchEvent(new CustomEvent('vakt-fane', { detail: navn }));
  }
  window.vaktVisFane = function () { visFane(fane, false); }; // et kort er festet til eller løsnet fra «Nå»
  // Lenker som «#k-brudd» (fra varsler og menyen) åpner fanen elementet ligger i.
  function gaaTil(hash, rull) {
    var hend = /^#hendelse-(\d{9,11})$/.exec(hash || ''); if (hend) { visHendelse(+hend[1]); return true; }
    var m = hash && document.getElementById(hash.slice(1)), ramme = m && m.closest('[data-side]');
    if (!ramme) return false;
    if (ramme.classList.contains('annet-del')) { // kortet er skjult av undermenyen eller et annet tema
      if (ramme.getAttribute('data-side') === 'historikk') { if (window.vaktHist) window.vaktHist(ramme.id); } else if (window.vaktDel) window.vaktDel('');
    }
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
  var logg = [], filter = '', vis = 40, loggNokkel = '', aapne = {}, maal = 0;
  if (/^#hendelse-\d{9,11}$/.test(location.hash)) visHendelse(+location.hash.slice(10)); // åpnet fra et varsel
  // Et trykk på et varsel åpner hendelsen i listen, også når loggen ikke er hentet ennå.
  function visHendelse(t) {
    maal = t; loggNokkel = '';
    if (fane !== 'historikk') visFane('historikk', false); else hentLogg();
    if (logg && logg.length) tegnLogg();
  }
  function hendelseId(h) { return h.t + ':' + h.tittel; }
  function visMer(h) {
    var d = el('details', 'hend-mer'), inne = el('div', 'hend-inn'), id = hendelseId(h); d.appendChild(el('summary', '', 'Se mer'));
    d.open = !!aapne[id]; d.addEventListener('toggle', function () { if (d.open) aapne[id] = true; else delete aapne[id]; });
    if (h.raad) inne.appendChild(el('p', '', h.raad));
    var rader = (h.tall || []).slice(), v = window.vaktVaer && window.vaktVaer(h.t); if (v) rader.push(['Været', v]);
    if (rader.length) {
      inne.appendChild(el('h4', '', 'Da det skjedde')); var ul = el('ul', 'talliste');
      rader.forEach(function (x) { var li = el('li'); li.appendChild(el('b', '', x[0])); li.appendChild(el('span', '', x[1])); ul.appendChild(li); });
      inne.appendChild(ul);
    }
    var naer = logg.filter(function (x) { return x !== h && Math.abs(x.t - h.t) <= 900; });
    if (naer.length) {
      inne.appendChild(el('h4', '', 'Skjedde også rundt da')); var nl = el('ul', 'talliste');
      naer.slice(0, 8).forEach(function (x) { var li = el('li'); li.appendChild(el('b', '', klokke(x.t))); li.appendChild(el('span', '', x.tittel)); nl.appendChild(li); });
      inne.appendChild(nl);
    }
    d.appendChild(inne); return d;
  }
  var gruppeNavn = { brudd: 'Brudd', antenne: 'Antenne', nett: 'Nett', kvalitet: 'Kvalitet', program: 'Program' };
  function tegnLogg() {
    if (maal) {
      var plass = -1; logg.forEach(function (h, i) { if (plass < 0 && h.t === maal) plass = i; });
      if (plass >= 0) {
        filter = ''; velg('#loggfilter button', document.querySelector('#loggfilter button[data-g=""]')); vis = Math.max(vis, logg.length - plass + 5); loggNokkel = '';
        logg.forEach(function (h) { if (h.t === maal) aapne[hendelseId(h)] = true; });
      }
    }
    var ul = $('loggliste'), rader = logg.filter(function (h) { return !filter || h.g === filter; });
    var nokkel = filter + ':' + vis + ':' + logg.length + ':' + (logg.length ? logg[logg.length - 1].t : 0); if (nokkel === loggNokkel) return; loggNokkel = nokkel;
    ul.textContent = '';
    if (!rader.length) { ul.appendChild(el('li', 'liten', 'Ingenting å vise ennå.')); }
    rader.slice().reverse().slice(0, vis).forEach(function (h) {
      var li = el('li', h.alvor ? 'alvor' : '');
      li.appendChild(el('time', 'etikett', klokke(h.t, true)));
      li.appendChild(el('span', 'merkelapp g-' + h.g, gruppeNavn[h.g] || h.g));
      var t = el('div'); t.appendChild(el('b', '', h.tittel)); if (h.tekst) t.appendChild(el('span', '', h.tekst));
      if (h.raad || (h.tall && h.tall.length)) t.appendChild(visMer(h));
      if (maal && h.t === maal) li.classList.add('valgt');
      li.appendChild(t); ul.appendChild(li);
    });
    $('logg-mer').hidden = rader.length <= vis;
    var vist = maal && (ul.querySelector('.valgt') || (logg.length ? $('loggkort') : null)); // er hendelsen slettet, vises loggen
    if (vist) { // grafene over tegnes etterpå og flytter listen, så vi går dit flere ganger til brukeren selv tar over
      maal = 0; var rort = false, stopp = function () { rort = true; };
      ['wheel', 'touchstart', 'keydown', 'mousedown'].forEach(function (n) { window.addEventListener(n, stopp, { once: true, passive: true }); });
      [80, 600, 1500, 3000].forEach(function (v) { setTimeout(function () { if (!rort && fane === 'historikk') vist.scrollIntoView({ block: vist.id === 'loggkort' ? 'start' : 'center', behavior: 'instant' }); }, v); });
    }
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
    post('/api/hendelser/tom').then(function () { sikker = 0; k.textContent = 'Tøm loggen'; logg = []; loggNokkel = ''; tegnLogg(); }).catch(function () { window.vaktToast('Fikk ikke tømt loggen. Prøv igjen.'); });
  });
  setInterval(function () { if (fane === 'historikk' && !document.hidden) hentLogg(); }, 10000);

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
      var d = per[n], pst = d && d.min ? Math.floor(Math.max(0, 100 - 100 * d.brudd / (d.min * 60)) * 100 + 1e-6) / 100 : null; // rundes ned: 100 % betyr ingen brudd
      var tekst = dato.toLocaleDateString('nb-NO', { weekday: 'short', day: 'numeric', month: 'short' }) + ': ' +
        (pst == null ? 'ingen måling' : 'oppetid ' + tall(pst, 2) + ' % · uten nett ' + varighet(d.brudd) + ' · pakketap ' + tall(d.tap, 2) + ' % · målt ' + tall(d.min / 60) + ' t');
      var k = el('button', 'tl ' + (pst == null ? 'tom' : { godt: 'ok', middels: 'warn', daarlig: 'bad' }[window.vaktGrense.oppetid(pst)]));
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
    var n = s.naa || {}, dom = $('video-dom'), forklar = $('video-tall');
    if (s.pause) { dom.textContent = 'På pause'; dom.className = 'tall'; forklar.textContent = 'Målingene står stille. Vurderingen kommer når de er i gang igjen.'; return; }
    if (n.Brudd) { dom.textContent = 'Nei: linja er nede'; dom.className = 'tall daarlig'; forklar.textContent = 'Samtalen vil stoppe til linja er tilbake.'; return; }
    var q = window.vaktSiste(serie && (serie.siste || serie.punkter), 15); // siste kvarter, som i «Klar for»
    if (!q || q.n < window.vaktNok || !(q.ping > 0)) { dom.textContent = '–'; dom.className = 'tall'; forklar.textContent = 'Vurderingen kommer etter noen minutter med målinger.'; return; }
    var p = q.ping, jit = q.jitter || 0, tap = q.tap || 0, opp = (s.fart_linja && s.fart_linja.opp) || 0;
    var galt = [];
    if (p > 100) galt.push('høy ping');
    if (jit > 30) galt.push('ujevn ping');
    if (tap > 2) galt.push('pakketap');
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
      ['Oppetid (alle i Norge)', o.d7, sam.oppetid, false, 0.05, function (v) { return String(window.vaktOppe(v).toFixed(2)).replace('.', ',') + ' %'; }]
    ].filter(function (m) { return typeof m[1] === 'number' && typeof m[2] === 'number' && (m[1] > 0 || m[0] === 'Pakketap'); });
  }
  function visSamDom() {
    var p = $('sam-dom'), boks = $('sam-ny'); if (!p || !s) return;
    var sam = s.sammen, sl = s && ((s.status || {}).nett || s.nett || 'sl') === 'sl';
    var finnes = sl && sam && sam.ok ? GRUPPER.filter(function (g) { return sam[g[0]]; }) : [];
    boks.hidden = p.hidden = !(finnes.length && s.egen7 && s.egen7.ping > 0);
    if (boks.hidden) return;
    var valgt = finnes.filter(function (g) { return g[0] === samGruppe; })[0] || finnes[0], x = sam[valgt[0]];
    var valg = $('samvalg'), nokkel = finnes.map(function (g) { return g[0]; }).join() + '|' + valgt[0], lik = valg.getAttribute('data-nokkel') === nokkel;
    if (!lik) { valg.setAttribute('data-nokkel', nokkel); valg.textContent = ''; } // samme knapper som sist blir stående, så tastaturet ikke mister plassen
    finnes.forEach(function (g) {
      if (lik) return;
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
    p.textContent = 'Mot ' + x.n + ' Linjevakter ' + valgt[2] + ': du gjør det bedre på ' + bedre + ' av ' + maal.length + (daarligere.length ? ', og svakere på ' + daarligere.join(', ') + '.' : '.') + (x.n < 10 ? ' Få enheter ennå, så ta tallene med en klype salt.' : '');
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
    // Rent tilfeldig treffer hvert femte hakk disse sekundene, så det sies bare når andelen er klart høyere.
    p.textContent = !k ? 'Ingen hakk siste døgn.' : 'Siste døgn: ' + k + ' hakk.' + (k >= 10 && ks / k > 0.35 && !document.body.classList.contains('ikke-sl') ? ' ' + ks + ' av dem begynte på sekundene der Starlink legger om satellittene, og er trolig normale.' : '');
  }

  // ---------- Når antennen ikke svarer: mulig grunn ----------
  function visAntenneGrunn() {
    var l = (s && s.lokal) || {}, st = (s && s.status) || {}, boks = $('lokal');
    if (!boks || !l.paa || l.dish || !l.dish_feil || (st.nett || s.nett || 'sl') !== 'sl') return;
    var t = st.starlink === false ? 'Maskinen ser ikke ut til å gå ut på internett via Starlink akkurat nå: et annet nett, mobildeling eller VPN.'
      : l.ruter && l.ruter !== '192.168.1.1' ? 'Du har egen ruter (' + l.ruter + '). Den må slippe trafikk fra maskinen til 192.168.100.1, port 9200, også når Starlink-ruteren står i bypass. Se etter en regel i brannmuren som sperrer private adresser ut mot internett, eller legg inn en statisk rute til 192.168.100.1 gjennom WAN-porten.'
      : 'Sjekk at antennen har strøm, at maskinen er på Starlink-nettet, og at brannmuren på maskinen ikke sperrer programmet (192.168.100.1, port 9200).';
    boks.appendChild(el('p', 'liten grunn', 'Mulig grunn: ' + t));
    if (!s.nett && s.kan_endre && !l.dish_kjent) { // eldre oppsett uten valgt nettype: spør én gang, så programmet slutter å lete etter en antenne som ikke finnes
      var p = el('p', 'liten grunn', 'Har du ikke Starlink? Velg nettet ditt, så tilpasser programmet seg: ');
      [['fiber', 'Fiber'], ['mobil', 'Mobilt bredbånd'], ['kabel', 'Kabel eller DSL'], ['annet', 'Annet nett'], ['sl', 'Jeg har Starlink']].forEach(function (v) {
        var b = el('button', 'knapp liten', v[1]); b.type = 'button';
        b.addEventListener('click', function () { fetch('/api/innstillinger', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: JSON.stringify({ nett: v[0] }) }).then(function (r) { if (!r.ok) throw 0; location.reload(); }).catch(function () { window.vaktToast('Fikk ikke lagret det. Prøv igjen.'); }); });
        p.appendChild(b); p.appendChild(document.createTextNode(' '));
      });
      boks.appendChild(p);
    }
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
      ['Satellitt', 'ca. 500 km opp'], ['Bakkestasjon', ''], ['Starlink-punkt' + (pop ? ': ' + pop : ''), d.pop_ping > 0 ? Math.round(d.pop_ping) + ' ms' : ''], ['Internett', f.colo ? 'Cloudflare ' + f.colo : '']];
    var b = $('rute'); b.textContent = '';
    ledd.forEach(function (x) { var k = el('div', 'rledd'); k.appendChild(el('b', '', x[0])); if (x[1]) k.appendChild(el('small', '', x[1])); b.appendChild(k); });
    var sted = s.sted && s.sted.length === 2 ? s.sted : s.punkt ? [s.punkt.lat, s.punkt.lon] : null, til = POP[String(pop).toLowerCase()];
    var kart = $('rutekart'); kart.hidden = !(sted && til);
    if (kart.hidden) return;
    var n = [sted[0].toFixed(2), sted[1].toFixed(2), til[0], til[1]].join(',');
    if (n === kartNokkel || fane !== 'nettet') return;
    kartNokkel = n;
    var f2 = el('iframe'); f2.title = 'Kart over veien fra deg til Starlink-punktet'; f2.loading = 'lazy'; f2.referrerPolicy = 'no-referrer'; f2.setAttribute('sandbox', 'allow-scripts allow-same-origin');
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
  var kobleGikk = false, kobleVent = 0;
  function visKoble() {
    var k = (s && s.kobletest) || { res: {} }, status = $('koble-status');
    hver('.kobletest', function (b) { b.disabled = !!k.kjorer || !s.kan_endre; });
    if (!k.kjorer && kobleGikk) { kobleGikk = false; status.textContent = ''; } // ellers står grunnen til at testen ikke startet
    if (k.kjorer) { status.textContent = 'Tester ' + (k.kjorer === 'wifi' ? 'Wi-Fi' : 'kabel') + ' … ' + k.pct + ' %'; kobleGikk = true; clearTimeout(kobleVent); kobleVent = setTimeout(hentKoble, 2000); }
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

  // ---------- Hvilken satellitt, og hvor mye er fysikk ----------
  var sat = null;
  var RETN = ['nord', 'nordøst', 'øst', 'sørøst', 'sør', 'sørvest', 'vest', 'nordvest'];
  window.addEventListener('message', function (e) {
    var v = e.origin === NETT && e.data && e.data.vaktSat;
    if (!v || typeof v.navn !== 'string' || !(v.km > 0 && v.km < 3000)) return;
    sat = v;
    var p = $('sat-gjett'); p.hidden = false;
    p.textContent = 'Trolig bruker du nå ' + v.navn.slice(0, 30) + ' (' + String(v.g).slice(0, 10) + '): ' + Math.round(v.el) + '° over horisonten i ' + RETN[Math.round(v.az / 45) % 8] + ', ' + Math.round(v.km) + ' km unna. Dette er et gjett: antennen forteller ikke hvilken den bruker.';
    visFysikk();
  });
  function avstand(a, b) {
    var r = Math.PI / 180, x = Math.sin((b[0] - a[0]) * r / 2), y = Math.sin((b[1] - a[1]) * r / 2);
    return 12742 * Math.asin(Math.sqrt(x * x + Math.cos(a[0] * r) * Math.cos(b[0] * r) * y * y));
  }
  function visFysikk() {
    if (!s) return;
    var st = s.status || {}, pop = st.pop ? String(st.pop.navn || st.pop.kode).toLowerCase() : '', til = POP[pop];
    var sted = s.sted && s.sted.length === 2 ? s.sted : s.punkt ? [s.punkt.lat, s.punkt.lon] : null;
    var ping = s.egen7 && s.egen7.ping, sl = (st.nett || s.nett || 'sl') === 'sl';
    $('fysikkkort').hidden = !(sl && sted && til && ping > 0); if ($('fysikkkort').hidden) return;
    var km = sat ? sat.km : 700, rom = 4 * km / 299.8, fiber = 2 * 1.3 * avstand(sted, til) / 200; // fiber går ikke i rett linje: 30 % påslag
    var rader = [['Opp og ned fra satellitten', rom], ['Fiber til ' + st.pop.navn, fiber], ['Resten: kø, planlegging og utstyr', Math.max(0, ping - rom - fiber)]];
    var ul = $('fysikk-rader'); ul.textContent = '';
    rader.forEach(function (r) {
      var li = el('li'), h = el('div', 'samhode'), rad = el('div', 'samstolpe'), ramme = el('i'), strek = el('s', 'meg');
      h.appendChild(el('b', '', r[0])); li.appendChild(h);
      strek.style.width = Math.max(1, Math.min(100, Math.round(100 * r[1] / ping))) + '%'; ramme.appendChild(strek);
      rad.appendChild(el('small', '', Math.round(100 * r[1] / ping) + ' %')); rad.appendChild(ramme); rad.appendChild(el('small', '', tall(r[1]) + ' ms')); li.appendChild(rad); ul.appendChild(li);
    });
  }

  // ---------- 15-sekundersrytmen ----------
  function send(sti, data) { return fetch(sti, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: JSON.stringify(data || {}) }).then(function (r) { return r.json(); }); }
  function les(sti) { return fetch(sti, { cache: 'no-store' }).then(function (r) { return r.json(); }); }
  var sisteP = null;
  function tegnPuls(d) {
    var c = $('c-puls'), b = c.clientWidth, h = 180; if (!b) return;
    var dpr = window.devicePixelRatio || 1; c.width = b * dpr; c.height = h * dpr;
    var g = c.getContext('2d'), stil = getComputedStyle(document.body); g.setTransform(dpr, 0, 0, dpr, 0, 0); g.clearRect(0, 0, b, h);
    var ms = d.ms || [], maks = Math.max.apply(null, ms.concat([60])), x = function (i) { return 34 + i / d.antall * (b - 40); }, y = function (v) { return h - 16 - v / maks * (h - 30); };
    g.font = '11px system-ui,sans-serif'; g.fillStyle = stil.getPropertyValue('--mute'); g.fillText(Math.round(maks) + ' ms', 0, 12);
    g.strokeStyle = stil.getPropertyValue('--warn'); g.setLineDash([4, 4]);
    for (var i = 0; i < d.antall; i++) {
      var t = d.start + i * d.mellom, sek = Math.floor(t / 1000) % 15, forrige = Math.floor((t - d.mellom) / 1000) % 15;
      if (sek === 12 && forrige !== 12) { g.beginPath(); g.moveTo(x(i), 14); g.lineTo(x(i), h - 16); g.stroke(); }
    }
    g.setLineDash([]); g.strokeStyle = stil.getPropertyValue('--acc'); g.lineWidth = 1.5; g.beginPath();
    var tegner = false;
    ms.forEach(function (v, i) { if (!v) { tegner = false; g.fillStyle = stil.getPropertyValue('--warn'); g.fillRect(x(i), h - 14, 2, 8); return; } if (tegner) g.lineTo(x(i), y(v)); else g.moveTo(x(i), y(v)); tegner = true; });
    g.stroke();
    var ok = ms.filter(function (v) { return v > 0; });
    $('puls-tekst').textContent = d.kjorer ? 'Måler … ' + Math.round(ms.length / d.antall * 60) + ' av 60 sekunder' : ok.length ? 'Laveste ' + tall(Math.min.apply(null, ok)) + ' ms, høyeste ' + tall(Math.max.apply(null, ok)) + ' ms, ' + (ms.length - ok.length) + ' tapte av ' + ms.length + '.' : '';
  }
  function hentPuls() { les('/api/puls').then(function (d) { sisteP = d; $('b-puls').disabled = d.kjorer || !s.kan_endre; if (d.start) tegnPuls(d); if (d.kjorer) setTimeout(hentPuls, 1000); }).catch(function () {}); }
  $('b-puls').addEventListener('click', function () { $('b-puls').disabled = true; send('/api/puls/start').then(function () { setTimeout(hentPuls, 300); }).catch(function () { $('b-puls').disabled = false; window.vaktToast('Fikk ikke startet målingen. Prøv igjen.'); }); });
  window.addEventListener('resize', function () { if (sisteP && sisteP.start) tegnPuls(sisteP); });

  // ---------- Jorda rundt ----------
  var regionListe = null, jordaNokkel = '', jordaMaalt = false;
  function valgte() { return Array.prototype.map.call(document.querySelectorAll('#regionvalg input:checked'), function (i) { return i.value; }); }
  function tegnJorda(d) {
    if (!regionListe) {
      regionListe = d.regioner;
      var husket = []; try { husket = JSON.parse(localStorage.getItem('vakt-regioner') || '[]'); } catch (e) {}
      var boks = $('regionvalg'); boks.textContent = '';
      regionListe.forEach(function (r) {
        var l = el('label', 'kryss'), i = el('input'); i.type = 'checkbox'; i.value = r.id; i.checked = !husket.length || husket.indexOf(r.id) >= 0;
        l.appendChild(i); l.appendChild(el('span', '', r.navn)); boks.appendChild(l);
      });
    }
    $('b-jorda').disabled = d.kjorer || !s.kan_endre;
    document.dispatchEvent(new CustomEvent('vakt-jorda', { detail: d }));
    var res = regionListe.filter(function (r) { return r.id in d.res; }).sort(function (a, b) { return (d.res[a.id] || 1e9) - (d.res[b.id] || 1e9); });
    var ul = $('jorda-rader'); ul.textContent = '';
    var svarte = res.filter(function (r) { return d.res[r.id] > 0; }), verst = svarte.length ? d.res[svarte[svarte.length - 1].id] : 1;
    $('jorda-to').hidden = !res.length;
    $('jorda-status').textContent = d.kjorer ? 'Måler … ' + res.length + ' steder er ferdig' : d.t ? 'Målt ' + new Date(d.t * 1000).toLocaleString('nb-NO', { day: 'numeric', month: 'long', hour: '2-digit', minute: '2-digit' }) : '';
    $('jorda-dom').textContent = d.kjorer || !res.length ? 'Se hvor lang tid det tar å nå 14 steder i verden.' : !svarte.length ? 'Fikk ikke svar fra noen av stedene. Sjekk at nettet virker, og prøv igjen.'
      : svarte.length === 1 ? svarte[0].navn + ' svarer på ' + Math.round(verst) + ' ms.' : svarte[0].navn + ' svarer raskest, på ' + Math.round(d.res[svarte[0].id]) + ' ms. ' + svarte[svarte.length - 1].navn + ' bruker lengst tid, ' + Math.round(verst) + ' ms.';
    res.forEach(function (r) {
      var v = d.res[r.id], li = el('li'), b = el('i', 'jorda-soyle'), f = el('i', v < 60 ? 'ok' : v < 180 ? 'gul' : 'rod'), u = (d.steder || {})[r.id]; f.style.width = v ? Math.max(2, v / verst * 100) + '%' : '0'; b.appendChild(f);
      li.appendChild(el('span', '', r.navn)); li.appendChild(b); li.appendChild(el('b', '', v ? Math.round(v) + ' ms' : 'Ikke svar')); if (u && u.n > 1) li.title = 'Vanligvis ' + Math.round(u.midt) + ' ms'; ul.appendChild(li);
    });
    var sted = s.sted && s.sted.length === 2 ? s.sted : s.punkt ? [s.punkt.lat, s.punkt.lon] : null;
    if (d.kjorer) { jordaMaalt = true; setTimeout(hentJorda, 1000); return; }
    var p = res.filter(function (r) { return d.res[r.id]; }).map(function (r) { return [r.lat, r.lon, Math.round(d.res[r.id]), r.navn].join(','); }).join(';');
    // Kartet hentes fra nettsiden, så det lastes først når du måler eller ber om det.
    var kart = $('jordakart'); kart.hidden = !(sted && p && jordaMaalt); $('jorda-sted').hidden = !!sted || !p; $('b-jordakart').hidden = !(sted && p) || jordaMaalt;
    if (kart.hidden || p === jordaNokkel) return; jordaNokkel = p;
    var f = el('iframe'); f.title = 'Verdenskart med tiden til datasentrene du valgte'; f.loading = 'lazy'; f.referrerPolicy = 'no-referrer'; f.setAttribute('sandbox', 'allow-scripts allow-same-origin');
    f.src = NETT + '/vakt-kart.html#jorda=1&lat=' + sted[0].toFixed(2) + '&lon=' + sted[1].toFixed(2) + '&p=' + encodeURIComponent(p);
    kart.textContent = ''; kart.appendChild(f);
  }
  $('b-jordakart').addEventListener('click', function () { jordaMaalt = true; hentJorda(); });
  function hentJorda() { les('/api/jorda').then(tegnJorda).catch(function () {}); }
  $('b-jorda').addEventListener('click', function () {
    var v = valgte(); if (!v.length) { $('jorda-status').textContent = 'Velg minst ett datasenter.'; return; }
    try { localStorage.setItem('vakt-regioner', JSON.stringify(v)); } catch (e) {}
    send('/api/jorda/start', { regioner: v }).then(function () { setTimeout(hentJorda, 300); }).catch(function () {});
  });
  $('b-jorda-alle').addEventListener('click', function () { hver('#regionvalg input', function (i) { i.checked = true; }); });

  // ---------- Snødetektiven ----------
  var snoAnt = false; // om kortet er hentet etter at antennen svarte
  function visSno() {
    les('/api/sno').then(function (d) {
      var dg = d.dager || [], timer = 0, ekstra = 0, snodager = 0, begge = 0;
      dg.forEach(function (x) { timer += x.varme_t; ekstra += x.ekstra; if (x.sno > 0) { snodager++; if (x.varme_t > 0) begge++; } });
      $('snokort').hidden = !(timer > 0 || snodager > 0); if ($('snokort').hidden) return;
      $('sno-dom').textContent = timer > 0
        ? 'Siste 14 dager har antennen varmet i ' + tall(timer) + (tall(timer) === '1,0' ? ' time' : ' timer') + ', og det har kostet omtrent ' + tall(ekstra, 2) + ' kWh ekstra. Det snødde ' + snodager + (snodager === 1 ? ' dag' : ' dager') + ', og varmen var på ' + begge + ' av dem.'
        : 'Det har snødd ' + snodager + ' av de siste 14 dagene' + (s && s.lokal && s.lokal.dish ? ' uten at antennen har slått på varmen.' : '. Antennen er ikke lest, så vi vet ikke om varmen har vært på.');
      var mt = Math.max.apply(null, dg.map(function (x) { return x.varme_t; }).concat([1])), ms = Math.max.apply(null, dg.map(function (x) { return x.sno; }).concat([1])), boks = $('sno-graf'); boks.textContent = '';
      dg.forEach(function (x, n) {
        var k = el('div'); k.title = x.d + ': varme ' + tall(x.varme_t) + ' t, snø ' + tall(x.sno) + ' mm' + (x.temp == null ? '' : ', kaldest ' + tall(x.temp) + ' °C');
        var a = el('i', 'meg'), b = el('i'); a.style.height = Math.round(100 * x.varme_t / mt) + '%'; b.style.height = Math.round(100 * x.sno / ms) + '%';
        k.appendChild(a); k.appendChild(b); k.appendChild(el('small', '', n % 3 === 0 ? x.d.slice(8) + '.' : '')); boks.appendChild(k);
      });
    }).catch(function () {});
  }

  // ---------- Veiledning første gang ----------
  var VEIL = [
    ['Velkommen til Linjevakt', 'Programmet måler linja di hele tiden. Øverst på «Nå» står det om den er god akkurat nå. La det gå et døgn før du dømmer.'],
    ['Når noe er galt', 'Under «Saker» står det hva som har skjedd og hva du kan gjøre. Under «Statistikk» ser du når. Under «Nettet mitt» ser du ruteren, antennen og om kabel eller Wi-Fi er best.'],
    ['Varsler og databruk','Programmet sier fra ved klokka når noe er unormalt. Under Innstillinger velger du hva det skal varsle om, og hvor mye data hastighetstestene får bruke.'],
    ['Ditt og vårt', 'Målingene ligger på maskinen din. Deler du, sendes sammendrag uten navn, og du kan se nøyaktig hva under Innstillinger. «Change log» nede i menyen forteller hva som er nytt.']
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

  $('i-nytt').addEventListener('click', function () { $('b-nytt').click(); }); // menyen er skjult på smale skjermer

  // Merket øverst åpner det som sist ble sendt.
  $('statuspille').addEventListener('click', function () {
    if (!s || !s.kan_endre) return;
    gaaTil('#ig-deling', true); $('ig-deling').open = true; if ($('sendt-tekst').hidden) $('i-sendt').click();
  });
  $('statuspille').title = 'Se hva som ble sendt';

  var veilSjekket = false;
  document.addEventListener('vakt-status', function (e) {
    var forste = !s || s.fraLager; s = e.detail.s; token = e.detail.token;
    visVideo(); visSamDom(); visRute(); visAntenneGrunn(); visOmraade(); visKoble(); visFysikk(); $('b-puls').disabled = !s.kan_endre || !!(sisteP && sisteP.kjorer);
    var ant = !s.fraLager && !!(s.lokal && s.lokal.dish); // antennen kan svare først en stund etter at siden er lastet
    if (forste) { hentPuls(); hentJorda(); }
    if (forste || (ant && !snoAnt)) visSno();
    if (ant) snoAnt = true;
    if (!veilSjekket && !s.fraLager && s.godtatt) { veilSjekket = true; forsteVeil(); }
    if (forste && fane === 'historikk') hentLogg();
  });
  document.addEventListener('vakt-serie', function (e) { serie = e.detail; tegnDager(); tegnTimer(); visHakk(); visVideo(); visSamDom(); });
})();
