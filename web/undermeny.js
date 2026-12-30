// Starlink-vakt 0.9.9: undermenyen i sidemenyen. Den viser delene på siden du er på, og følger med når du ruller.
// Historikk og Norge Rundt har alt sine egne temaer, og da velger undermenyen tema i stedet for å rulle.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); }, rot = $('oversikt'), fane = 'oversikt', boks = document.createElement('div'), punkter = [], sum = '', valgt = null, venter = false;
  boks.className = 'unm'; boks.setAttribute('role', 'group'); boks.setAttribute('aria-label', 'Deler av siden');
  var ORDNING = { nettet: [['Veien ut', ['lokalkort', 'veikartkort']], ['Wi-Fi', ['meshkort', 'dekningkort', 'kanalkort', 'koblekort']], ['Enheter', ['enhetkort', 'ruterkort']], ['Forbruk', ['forbrukkort']], ['Antennen', ['helsekort', 'selvkort', 'justerkort', 'oynekort', 'satkort', 'gpskort', 'kabelkort', 'swkort']], ['Strøm og snø', ['stromkort', 'snokort', 'snoregnkort']], ['Navnetjener', ['dnskort']], ['IPv4 mot IPv6', ['veierkort']]],
    verktoy: [['Alle verktøy', ['verktoyflis']], ['Finn feilen', ['undersokkort']], ['Spilltest', ['spillkort']], ['15-sekundersrytmen', ['pulskort']]],
    innstillinger: [['Linja di', ['ig-linje']], ['Varsler', ['ig-varsler']], ['Måling', ['ig-maaling']], ['Deling og personvern', ['ig-deling']], ['Programmet', ['ig-program']], ['For viderekomne', ['ig-verktoy']], ['Sikkerhet', ['sikkerhetskort']], ['Hjelp', ['omkort']], ['Tilbakemelding', ['tilbakemelding']]] };
  ORDNING.nettet.forEach(function (g, i) { g[1].forEach(function (id) { $(id).classList.add('ug-' + (i + 1)); }); }); // kortene som hører sammen, står samlet
  function alle(q) { return Array.prototype.slice.call(document.querySelectorAll(q)); }
  function synes(e) { return !!e && !e.hidden && e.offsetParent !== null; }
  function lag() {
    if (fane === 'oversikt') return alle('.delnav a').filter(synes).map(function (a) { return { n: a.querySelector('b').textContent, e: $('del-' + a.getAttribute('data-hopp')), gjor: function () { a.click(); } }; });
    var tema = fane === 'historikk' ? '#hist-valg button' : fane === 'norge' ? '.nr-valg button' : '';
    if (tema) return alle(tema).filter(synes).map(function (b) { return { n: b.textContent, tema: b, gjor: function () { b.click(); window.scrollTo(0, 0); setTimeout(vis, 50); } }; });
    return (ORDNING[fane] || []).map(function (g) { var e = g[1].map($).filter(synes).sort(function (a, b) { return a.getBoundingClientRect().top - b.getBoundingClientRect().top; })[0]; return e && { n: g[0], e: e, gjor: function () { if (e.tagName === 'DETAILS') e.open = true; if (fane === 'nettet' && window.vaktDel) window.vaktDel(''); setTimeout(function () { e.scrollIntoView(); }, 30); } }; }).filter(Boolean);
  }
  function vis() {
    var a = document.querySelector('#sidemeny > a.paa'); if (!a) return;
    punkter = lag(); var ny = fane + punkter.map(function (p) { return p.n; }).join('|');
    if (boks.previousSibling !== a) a.parentNode.insertBefore(boks, a.nextSibling); boks.hidden = punkter.length < 2;
    if (ny !== sum) { sum = ny; boks.textContent = ''; punkter.forEach(function (p, i) { var b = document.createElement('button'); b.type = 'button'; b.textContent = p.n; b.addEventListener('click', function () { valgt = i; if (punkter[i]) punkter[i].gjor(); merk(); }); boks.appendChild(b); }); }
    merk();
  }
  function merk() { // hvor på siden er vi? Et punkt du har trykket på, holder til du ruller selv
    var n = -1; punkter.forEach(function (p, i) { if (p.tema) { if (p.tema.getAttribute('aria-pressed') === 'true') n = i; } else if (p.e.getBoundingClientRect().top < 170) n = i; });
    if (punkter.length && !punkter[0].tema) { if (window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 4 && window.scrollY > 0) n = punkter.length - 1; if (valgt != null && valgt < punkter.length) n = valgt; }
    Array.prototype.forEach.call(boks.children, function (b, i) { if (i === n) b.setAttribute('aria-current', 'true'); else b.removeAttribute('aria-current'); });
    if (fane === 'oversikt') alle('.delnav a').forEach(function (a) { var p = punkter[n]; a.classList.toggle('her', !!p && p.e === $('del-' + a.getAttribute('data-hopp'))); });
  }
  function rull() { if (venter) return; venter = true; requestAnimationFrame(function () { venter = false; merk(); }); }
  window.addEventListener('scroll', rull, { passive: true });
  ['wheel', 'touchmove', 'keydown'].forEach(function (x) { window.addEventListener(x, function () { valgt = null; }, { passive: true }); });
  window.addEventListener('pointerdown', function (e) { if (e.target === document.documentElement) valgt = null; }); // rullefeltet
  function nyFane(n) { fane = n; valgt = null; rot.classList.toggle('s-nettet', n === 'nettet'); vis(); }
  document.addEventListener('vakt-fane', function (e) { nyFane(e.detail); });
  document.addEventListener('vakt-status', vis); setInterval(function () { if (!document.hidden) vis(); }, 3000); // kort kommer og går med målingene
  var a = document.querySelector('#sidemeny a.paa[data-fane]'); nyFane(a ? a.getAttribute('data-fane') : 'oversikt');
})();
