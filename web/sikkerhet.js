// Starlink-vakt 0.8.0: «Sikkerhet og personvern» under Innstillinger. Viser det programmet selv vet akkurat nå, ikke løfter.
// Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); };
  function el(navn, klasse, tekst) { var e = document.createElement(navn); if (klasse) e.className = klasse; if (tekst != null) e.textContent = tekst; return e; }
  function tid(t) { var d = new Date(t * 1000); return d.toLocaleDateString('nb-NO', { day: 'numeric', month: 'short' }) + ' kl. ' + d.toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' }); }
  var sist = '';

  function signatur(s) {
    var v = s.signatur;
    if (v === 'butikk') return ['Microsoft Store', 'ok', 'Programmet er installert fra Microsoft Store. Microsoft har signert pakken, og Windows kontrollerer den.'];
    if (v === 'gyldig') return ['Gyldig', 'ok', 'Windows har kontrollert programfila. Den er signert, og ikke endret etterpå.'];
    if (v === 'ugyldig') return ['Ikke gyldig', 'bad', 'Programfila er endret etter at den ble signert. Slett den, og last ned på nytt fra starlink.iversenonline.no.'];
    if (v === 'ingen') return ['Mangler', 'warn', 'Denne fila er ikke kodesignert. Windows-filene fra oss er signert fra versjon 0.8.0.'];
    if (v === 'ukjent') return ['Ikke bekreftet', '', 'Windows ga ikke et sikkert svar. Høyreklikk programfila, velg Egenskaper og Digitale signaturer for å se selv.'];
    return ['Gjelder Windows', '', 'Filene for Mac og Linux er ikke kodesignert. Oppdateringene er signert på alle systemer.'];
  }

  function rader(s) {
    var st = s.status || {}, ut = [];
    ut.push(['Kodesignatur'].concat(signatur(s)));
    if (s.butikk) ut.push(['Oppdateringer', 'Microsoft Store', 'ok', 'Nye versjoner kommer bare fra Microsoft Store. Programmet henter ingen programfiler selv.']);
    else ut.push(['Oppdateringer', s.auto_oppdater ? 'Automatisk' : 'Du velger selv', s.auto_oppdater ? 'ok' : '', 'Bare versjoner signert med vår nøkkel blir installert. Nøkkelen ligger ikke på serveren.' + (s.signatur === 'gyldig' ? ' På Windows må fila også være kodesignert av samme utgiver som denne.' : '') + (st.oppd_tekst ? ' ' + st.oppd_tekst : '')]);
    ut.push(['Hvem kan se oversikten', s.lan ? 'Hjemmenettet' : 'Bare denne maskinen', s.lan ? 'warn' : 'ok', s.lan ? 'Andre hjemme kan se målingene' + (s.lan_bruk ? ', forbruket og navnene på enhetene' : '') + ', men ikke endre noe. De ser ikke ' + (s.lan_bruk ? '' : 'forbruket, enhetene dine, ') + 'adresser eller det du har skrevet om bruddene.' : 'Ingen andre på nettet kan åpne den.']);
    ut.push(['Deling', s.deler === false ? 'Av' : 'På, uten navn', s.deler === false ? 'ok' : '', s.deler === false ? 'Ingen målinger sendes. Alt blir på maskinen din.' : 'Tall om linja, postnummer og en tilfeldig ID. ' + (st.sist_sendt ? 'Sist sendt ' + tid(st.sist_sendt) + '.' : 'Ingenting er sendt siden programmet startet.')]);
    if (s.nokkel_laast != null) ut.push(['Enhetsnøkkelen', s.nokkel_laast ? 'Kryptert' : 'I programmappa', s.nokkel_laast ? 'ok' : '', s.nokkel_laast ? 'Ligger i systemets eget nøkkellager og virker bare for din brukerkonto på denne maskinen.' : /Linux/.test(navigator.userAgent) ? 'Ligger i en fil bare brukerkontoen din kan lese.' : 'Flyttes til systemets nøkkellager når programmet har gått en time.']);
    ut.push([document.body.classList.contains('ikke-sl') ? 'Ruteren' : 'Antennen og ruteren', 'Bare lesing', 'ok', 'Programmet har ingen kommandoer som kan endre eller starte utstyret ditt på nytt.']);
    return ut;
  }

  function vis(s) {
    var kort = $('sikkerhetskort'); if (!kort) return;
    kort.hidden = !s.godtatt || !s.kan_endre; if (kort.hidden) return;
    var l = rader(s), nokkel = JSON.stringify(l); if (nokkel === sist) return; sist = nokkel;
    var ul = $('sikker-rader'); ul.textContent = '';
    l.forEach(function (r) {
      var li = el('li'); li.appendChild(el('b', '', r[0])); li.appendChild(el('strong', 'pille ' + r[2], r[1])); li.appendChild(el('small', '', r[3])); ul.appendChild(li);
    });
    $('b-sikker-sendt').hidden = s.deler === false;
  }
  $('b-sikker-sendt').addEventListener('click', function () { $('statuspille').click(); });
  document.addEventListener('vakt-status', function (e) { vis(e.detail.s); });
})();
