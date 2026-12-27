// Starlink-vakt: saker, ukens ene råd, uværsradar, sammenligning av utstyr og diagnose ved feilmelding.
// Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); };
  function el(navn, klasse, tekst) { var e = document.createElement(navn); if (klasse) e.className = klasse; if (tekst != null) e.textContent = tekst; return e; }
  function husket(n, std) { try { var v = JSON.parse(localStorage.getItem('vakt-' + n)); return v == null ? std : v; } catch (e) { return std; } }
  function husk(n, v) { try { localStorage.setItem('vakt-' + n, JSON.stringify(v)); } catch (e) {} }
  function til(id) { history.replaceState(null, '', '#' + id); window.dispatchEvent(new HashChangeEvent('hashchange')); }
  function tid(t) { var d = new Date(t * 1000); return d.toLocaleDateString('nb-NO', { day: 'numeric', month: 'short' }) + ' ' + d.toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' }); }
  function tidTil(fra, t) { var a = new Date(fra * 1000), b = new Date(t * 1000); return a.toDateString() === b.toDateString() ? b.toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' }) : tid(t); } // samme dag: bare klokkeslettet
  var s = null, sideVer = '';

  // ---------- Saker ----------
  var STATUS = { aapen: ['Pågår', 'bad'], folges: ['Følges opp', 'warn'], lost: ['Løst', 'ok'] };
  var sisteSaker = 0;
  function sakRad(k) {
    var li = el('li', 'sak'), hode = el('div', 'sak-hode'), st = k.selv ? ['Lukket', 'ok'] : STATUS[k.status] || STATUS.folges, knapper = el('div', 'knapper');
    hode.appendChild(el('b', '', k.nr + ' · ' + k.tittel)); hode.appendChild(el('span', 'pille ' + st[1], st[0])); li.appendChild(hode);
    var steg = el('ol', 'sak-steg');
    [['Oppdaget', true], ['Årsak funnet', !!k.aarsak], ['Ett tiltak', true], [k.selv ? 'Lukket' : 'Løst', k.status === 'lost']].forEach(function (x) { steg.appendChild(el('li', x[1] ? 'gjort' : '', x[0])); });
    li.appendChild(steg);
    li.appendChild(el('small', '', 'Fra ' + tid(k.fra) + (k.til ? ' til ' + tidTil(k.fra, k.til) : k.selv ? '' : ', pågår ennå') + (k.antall > 1 ? ' · ' + k.antall + ' ganger' : '') + (k.gaar_igjen ? ' · går igjen denne uka' : '')));
    var sikker = k.sikkerhet === 'maalt' ? ' (målt)' : k.sikkerhet === 'antatt' ? ' (antatt)' : '';
    li.appendChild(el('p', '', 'Årsak: ' + (k.aarsak || 'ikke funnet') + sikker));
    li.appendChild(el('p', '', 'Tiltak: ' + k.tiltak));
    if (k.lukket) li.appendChild(el('small', '', k.lukket));
    if (Date.now() / 1000 - k.fra < 30 * 86400) {
      var b = el('button', '', 'Se i grafen'); b.type = 'button';
      b.addEventListener('click', function () { document.dispatchEvent(new CustomEvent('vakt-graf', { detail: k.fra })); });
      knapper.appendChild(b);
    }
    if (k.status !== 'lost' || k.selv) {
      var lukk = el('button', '', k.selv ? 'Åpne igjen' : 'Lukk saken'); lukk.type = 'button';
      lukk.setAttribute('aria-label', lukk.textContent + ': ' + k.nr + ' ' + k.tittel);
      lukk.addEventListener('click', function () { lukk.disabled = true; lukkSak(k, lukk); });
      knapper.appendChild(lukk);
    }
    var bort = el('button', '', 'Slett'); bort.type = 'button';
    bort.setAttribute('aria-label', 'Slett: ' + k.nr + ' ' + k.tittel);
    bort.addEventListener('click', function () { bort.disabled = true; endreSak('slett', { slag: k.slag, fra: k.fra }, bort); });
    knapper.appendChild(bort);
    li.appendChild(knapper);
    return li;
  }
  function lukkSak(k, knapp) { endreSak('lukk', { slag: k.slag, fra: k.fra, aapne: !!k.selv }, knapp); }
  function endreSak(hva, data, knapp) {
    fetch('/api/saker/' + hva, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': (s && s.token) || '' }, body: JSON.stringify(data) })
      .then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); })
      .then(function (d) { if (!d.ok) throw new Error('finnes ikke'); sisteSaker = Date.now(); visSaker(d); var h = $('sakerkort').querySelector('h2'); h.tabIndex = -1; h.focus({ preventScroll: true }); })
      .catch(function () { knapp.disabled = false; knapp.textContent = 'Gikk ikke. Prøv igjen'; });
  }
  var tomTekst = $('sak-tom').textContent; // settes tilbake når en midlertidig feil er over
  function visSaker(d) {
    var alle = d.saker || [], aapne = alle.filter(function (k) { return k.status !== 'lost'; });
    var ul = $('sak-liste'); ul.textContent = ''; alle.forEach(function (k) { ul.appendChild(sakRad(k)); });
    $('sak-tom').textContent = tomTekst; $('sak-tom').hidden = !!alle.length;
    var sl = $('b-slett-saker'); sl.hidden = !alle.length; sl.disabled = false; sl.textContent = 'Slett alle'; // kan stå avslått eller med feiltekst fra sist
    // Dommen øverst: det verste først, slik delene på forsiden gjør det.
    var paa = aapne.filter(function (k) { return k.status === 'aapen'; }).length, sd = $('sak-dom');
    sd.textContent = paa ? paa + (paa === 1 ? ' sak pågår' : ' saker pågår') : aapne.length ? aapne.length + (aapne.length === 1 ? ' sak følges opp' : ' saker følges opp') : alle.length ? 'Alle saker er løst' : 'Ingen saker';
    sd.className = 'deldom ' + (paa ? 'daarlig' : aapne.length ? 'middels' : 'godt'); sd.hidden = false;
    var kort = $('sak-kort'); kort.textContent = '';
    aapne.slice(0, 3).forEach(function (k) {
      var li = el('li'), st = STATUS[k.status]; li.appendChild(el('b', '', k.nr + ' · ' + k.tittel)); li.appendChild(el('span', 'pille ' + st[1], st[0])); kort.appendChild(li);
    });
    $('sak-kort-tom').hidden = !!aapne.length;
    var n = $('sak-antall'); n.textContent = aapne.length || ''; n.hidden = !aapne.length;
  }
  function hentSaker() {
    sisteSaker = Date.now();
    fetch('/api/saker', { cache: 'no-store' }).then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); }).then(visSaker).catch(function () {
      $('sak-tom').textContent = s && s.kan_endre ? 'Fikk ikke hentet sakene. Prøver igjen om litt.' : 'Saker vises bare på maskinen der programmet kjører.'; $('sak-tom').hidden = false;
    });
  }
  $('b-alle-saker').addEventListener('click', function () { til('sakerkort'); });
  $('b-slett-saker').addEventListener('click', function () {
    if (!confirm('Alle sakene slettes for godt. Målingene og loggen under Statistikk beholdes. Vil du fortsette?')) return;
    this.disabled = true; endreSak('slett', { alle: true }, this);
  });
  $('b-meld-feil').addEventListener('click', function () { til('tilbakemelding'); $('tb-diag').checked = true; visDiagnose(); });

  // ---------- Ukens ene råd ----------
  // Rekkefølgen er prioriteten. Et råd som er vist, står i en uke så lenge det fortsatt gjelder.
  function raadListe() {
    var l = s.lokal || {}, d = l.dish, w = l.wifi, ut = [];
    function r(id, gjelder, tekst, kort) { if (gjelder) ut.push({ id: id, tekst: tekst, kort: kort }); }
    r('sikt', d && window.vaktGrense.hindring(d.hindring) !== 'godt', 'Noe står i veien for antennen en del av tiden. Flytt den høyere eller bort fra trær og tak.', 'lokalkort');
    r('dobbel', window.vaktDobbel, 'To rutere ruter begge to. Sett den ene i bromodus, så blir spill og samtaler roligere.', 'lokalkort');
    r('hjem', s.hjem, s.hjem ? s.hjem.tekst : '', 'lokalkort');
    r('kabel', d && d.kabel && d.kabel < 1000, 'Kabelen til ruteren går bare i ' + (d && d.kabel) + ' Mbit/s. Trykk pluggene godt inn, eller bytt kabel.', 'lokalkort');
    r('wifi', w && w.signal && w.signal < 50, 'Wi-Fi-signalet til denne maskinen er svakt. Flytt nærmere ruteren, eller bruk kabel.', 'lokalkort');
    r('24ghz', w && w.baand === '2,4 GHz', 'Maskinen er på 2,4 GHz' + (w && w.fart ? ' og koblet til med ' + w.fart + ' Mbit/s' : '') + '. Det rekker langt, men er tregere. Prøv 5 GHz hvis ruteren har det og er i nærheten.', 'lokalkort');
    r('monster', s.dom && s.dom.monster, s.dom && s.dom.monster, 'k-ping');
    return ut;
  }
  var raadKort = '';
  function visRaad() {
    var l = raadListe(), lagret = husket('raad', {}), valgt = null;
    l.forEach(function (x) { if (x.id === lagret.id && Date.now() - lagret.t < 7 * 86400000) valgt = x; });
    if (!valgt && l.length) { valgt = l[0]; husk('raad', { id: valgt.id, t: Date.now() }); }
    $('raad-tekst').textContent = valgt ? valgt.tekst : 'Ingenting å rette akkurat nå. La alt stå som det er.';
    raadKort = valgt ? valgt.kort : ''; $('b-raad').hidden = !valgt;
  }
  $('b-raad').addEventListener('click', function () { if (raadKort) til(raadKort); });

  // ---------- Uværsradar ----------
  var VAER = { regn: 'regn', sno: 'snø', vind: 'sterk vind', tort: 'opphold' };
  var serie = null;
  function visRadar() {
    if (!s) return;
    var r = s.sammen && s.sammen.radar, l = (r && r.fylker) || [], ul = $('radar-rader'); ul.textContent = '';
    function rad(navn, tekst, klasse) { var li = el('li', klasse || ''); li.appendChild(el('b', '', navn)); li.appendChild(el('span', '', tekst)); ul.appendChild(li); }
    // Dine egne tall og Norge samlet vises uansett hvor mange som bruker programmet.
    if (serie) {
      var na = Date.now() / 1000, egne = (serie.brudd || []).filter(function (b) { return b.k !== 'lokal' && b.s > na - 3600; }).length;
      var x = s.mitt && s.mitt.timer && s.mitt.timer[0];
      if (!x) { var v = serie.vaer || [], siste = v[v.length - 1]; if (siste && siste.t > na - 7200) x = siste; }
      var sym = (x && x.sym) || '', vaer = !x ? '' : /snow|sleet/.test(sym) ? 'snø' : /rain/.test(sym) ? 'regn' : x.vind >= 10.8 ? 'sterk vind' : 'opphold';
      rad('Deg', (egne ? egne + ' brudd' : 'ingen brudd') + (vaer ? ' · ' + vaer : ''), egne ? 'uvaer' : '');
    }
    var norge = s.sammen && s.sammen.norge;
    if (norge && norge.n) rad('Hele Norge', norge.n + ' deler målinger' + (norge.ping > 0 ? ' · typisk ping ' + Math.round(norge.ping) + ' ms' : ''));
    l.slice().sort(function (a, b) { return b.brudd / b.av - a.brudd / a.av; }).forEach(function (f) {
      var uvaer = f.vaer && f.vaer !== 'tort' && f.brudd * 3 >= f.av, li = el('li', (uvaer ? 'uvaer ' : '') + 'v-' + (VAER[f.vaer] ? f.vaer : 'tort'));
      li.appendChild(el('b', '', f.navn)); li.appendChild(el('span', '', f.brudd + ' av ' + f.av + ' har hatt brudd' + (VAER[f.vaer] ? ' · ' + VAER[f.vaer] : '')));
      ul.appendChild(li);
    });
    $('radar-tom').hidden = !!l.length;
    $('radar-tom').textContent = s.deler === false ? 'Slå på deling for å se hvordan det går hos andre.' : 'Et fylke får egen linje når noen der har sendt den siste timen. Tallet sier hvor mange det bygger på.';
  }

  // ---------- Sammenlignet per antenne. Farten per abonnement har sitt eget kort (naa.js). ----------
  function visTyper() {
    var sam = s.sammen || {}, boks = $('sam-typer'); boks.textContent = '';
    [['Per antenne', sam.antenner]].forEach(function (g) {
      if (!g[1] || !g[1].length) return;
      boks.appendChild(el('h3', '', g[0]));
      var ul = el('ul', 'typerader');
      g[1].forEach(function (x) {
        var li = el('li'); li.appendChild(el('b', '', x.navn));
        li.appendChild(el('span', '', (x.ping != null ? 'ping ' + Math.round(x.ping) + ' ms' : 'ping –') + (x.ned != null ? ' · ' + x.ned + ' Mbit/s ned' : '')));
        li.appendChild(el('small', '', x.n + (x.n === 1 ? ' måler' : ' målere') + (x.n < 3 ? ', for få til å si noe sikkert' : '')));
        ul.appendChild(li);
      });
      boks.appendChild(ul);
    });
  }

  // ---------- Meld fra om feil ----------
  function visDiagnose() {
    var pre = $('tb-diag-tekst');
    if (!$('tb-diag').checked) { pre.hidden = true; pre.textContent = ''; return; }
    pre.hidden = false; pre.textContent = 'Lager diagnosen …';
    fetch('/api/diagnose?utvikler=1&side=' + encodeURIComponent(sideVer), { cache: 'no-store' }).then(function (r) { return r.json(); }).then(function (d) { pre.textContent = d.tekst; })
      .catch(function () { $('tb-diag').checked = false; pre.textContent = 'Fikk ikke laget diagnosen.'; });
  }
  $('tb-diag').addEventListener('change', visDiagnose);

  document.addEventListener('vakt-serie', function (e) { serie = e.detail; visRadar(); });

  document.addEventListener('vakt-status', function (e) {
    s = e.detail.s;
    if (!sideVer) sideVer = s.versjon || '';
    visRaad(); visRadar(); visTyper();
    if (s.godtatt && Date.now() - sisteSaker > 20000) hentSaker();
  });
})();
