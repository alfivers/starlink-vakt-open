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
  var s = null;

  // ---------- Saker ----------
  var STATUS = { aapen: ['Pågår', 'bad'], folges: ['Følges opp', 'warn'], lost: ['Løst', 'ok'] };
  var sisteSaker = 0;
  function sakRad(k) {
    var li = el('li', 'sak'), hode = el('div', 'sak-hode'), st = STATUS[k.status] || STATUS.folges;
    hode.appendChild(el('b', '', k.nr + ' · ' + k.tittel)); hode.appendChild(el('span', 'pille ' + st[1], st[0])); li.appendChild(hode);
    var steg = el('ol', 'sak-steg');
    [['Oppdaget', true], ['Årsak funnet', !!k.aarsak], ['Ett tiltak', true], ['Løst', k.status === 'lost']].forEach(function (x) { steg.appendChild(el('li', x[1] ? 'gjort' : '', x[0])); });
    li.appendChild(steg);
    li.appendChild(el('small', '', 'Fra ' + tid(k.fra) + (k.til ? ' til ' + tid(k.til) : ', pågår ennå') + (k.antall > 1 ? ' · ' + k.antall + ' ganger' : '') + (k.gaar_igjen ? ' · går igjen denne uka' : '')));
    li.appendChild(el('p', '', 'Årsak: ' + (k.aarsak || 'ikke funnet')));
    li.appendChild(el('p', '', 'Tiltak: ' + k.tiltak));
    return li;
  }
  function visSaker(d) {
    var alle = d.saker || [], aapne = alle.filter(function (k) { return k.status !== 'lost'; });
    var ul = $('sak-liste'); ul.textContent = ''; alle.forEach(function (k) { ul.appendChild(sakRad(k)); });
    $('sak-tom').hidden = !!alle.length;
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
      $('sak-tom').textContent = 'Saker vises bare på maskinen der programmet kjører.'; $('sak-tom').hidden = false;
    });
  }
  $('b-alle-saker').addEventListener('click', function () { til('sakerkort'); });
  $('b-meld-feil').addEventListener('click', function () { til('tilbakemelding'); $('tb-diag').checked = true; visDiagnose(); });

  // ---------- Ukens ene råd ----------
  // Rekkefølgen er prioriteten. Et råd som er vist, står i en uke så lenge det fortsatt gjelder.
  function raadListe() {
    var l = s.lokal || {}, d = l.dish, w = l.wifi, ut = [];
    function r(id, gjelder, tekst, kort) { if (gjelder) ut.push({ id: id, tekst: tekst, kort: kort }); }
    r('sikt', d && d.hindring >= 0.5, 'Noe står i veien for antennen en del av tiden. Flytt den høyere eller bort fra trær og tak.', 'lokalkort');
    r('dobbel', window.vaktDobbel, 'To rutere ruter begge to. Sett den ene i bromodus, så blir spill og samtaler roligere.', 'lokalkort');
    r('hjem', s.hjem, s.hjem ? s.hjem.tekst : '', 'lokalkort');
    r('kabel', d && d.kabel && d.kabel < 1000, 'Kabelen til ruteren går bare i ' + (d && d.kabel) + ' Mbit/s. Trykk pluggene godt inn, eller bytt kabel.', 'lokalkort');
    r('wifi', w && w.signal && w.signal < 50, 'Wi-Fi-signalet til denne maskinen er svakt. Flytt nærmere ruteren, eller bruk kabel.', 'lokalkort');
    r('24ghz', w && w.baand === '2,4 GHz', 'Maskinen bruker 2,4 GHz. Koble til 5 GHz-nettet, det er roligere på kort avstand.', 'lokalkort');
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
  function visRadar() {
    var r = s.sammen && s.sammen.radar, l = (r && r.fylker) || [], ul = $('radar-rader'); ul.textContent = '';
    l.slice().sort(function (a, b) { return b.brudd / b.av - a.brudd / a.av; }).forEach(function (f) {
      var uvaer = f.vaer && f.vaer !== 'tort' && f.brudd * 3 >= f.av, li = el('li', uvaer ? 'uvaer' : '');
      li.appendChild(el('b', '', f.navn)); li.appendChild(el('span', '', f.brudd + ' av ' + f.av + ' har hatt brudd' + (VAER[f.vaer] ? ' · ' + VAER[f.vaer] : '')));
      ul.appendChild(li);
    });
    $('radar-tom').hidden = !!l.length;
    $('radar-tom').textContent = s.deler === false ? 'Radaren krever at du deler målinger.' : 'Et fylke vises når minst tre der har sendt målinger den siste timen.';
  }

  // ---------- Sammenlignet per abonnement og antenne ----------
  function visTyper() {
    var sam = s.sammen || {}, boks = $('sam-typer'); boks.textContent = '';
    [['Per abonnement', sam.planer], ['Per antenne', sam.antenner]].forEach(function (g) {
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
    fetch('/api/diagnose', { cache: 'no-store' }).then(function (r) { return r.json(); }).then(function (d) { pre.textContent = d.tekst; })
      .catch(function () { $('tb-diag').checked = false; pre.textContent = 'Fikk ikke laget diagnosen.'; });
  }
  $('tb-diag').addEventListener('change', visDiagnose);

  document.addEventListener('vakt-status', function (e) {
    s = e.detail.s;
    visRaad(); visRadar(); visTyper();
    if (s.godtatt && Date.now() - sisteSaker > 20000) hentSaker();
  });
})();
