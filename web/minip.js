// Starlink-vakt 0.8.0: den offentlige adressen din, IPv4 og IPv6, på forsidebildet. Bare på maskinen selv.
// 0.9.0: navnet adressen har i DNS. 0.9.1: én knapp kopierer alt; vil du ha bare én linje, kan den markeres.
// Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var rot = document.getElementById('minip'), ip = null, skjult = false, sum = '';
  try { skjult = localStorage.getItem('vakt-skjul-ip') === '1'; } catch (e) { /* valget huskes ikke */ }
  function el(t, kl, tx) { var e = document.createElement(t); if (kl) e.className = kl; if (tx != null) e.textContent = tx; return e; }
  function kopier(tekst, ferdig) {
    function gammel() {
      var ta = document.createElement('textarea'), ok = false; ta.value = tekst; document.body.appendChild(ta); ta.select();
      try { ok = document.execCommand('copy'); } catch (e) { ok = false; } document.body.removeChild(ta); ferdig(ok);
    }
    if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(tekst).then(function () { ferdig(true); }, gammel); else gammel();
  }
  function rad(navn, adr, dns, mangler) {
    var r = el('div', 'ip-rad'), h = el('div'); r.appendChild(el('span', 'ip-slag', navn)); r.appendChild(h);
    if (!adr) { h.appendChild(el('span', 'ip-mangler', mangler)); return r; }
    h.appendChild(el('span', 'ip-adr', skjult ? '••••••••' : adr));
    if (dns) h.appendChild(el('span', 'ip-navn', skjult ? '••••••••' : dns));
    return r;
  }
  // Alt som vises, én linje for hver: «IPv4: 203.0.113.47 (navnet)».
  function alt() {
    return [['IPv4', ip.v4, ip.n4], ['IPv6', ip.v6, ip.n6]].filter(function (x) { return x[1]; }).map(function (x) { return x[0] + ': ' + x[1] + (x[2] ? ' (' + x[2] + ')' : ''); }).join('\n');
  }
  function kopierknapp() {
    var b = el('button', 'lenkeknapp', 'Kopier'), tid = 0; b.type = 'button'; b.setAttribute('aria-live', 'polite');
    b.title = 'Kopierer IP-adressene og navnene';
    b.addEventListener('click', function () {
      kopier(alt(), function (ok) {
        b.focus(); b.textContent = ok ? 'Kopiert' : 'Gikk ikke'; clearTimeout(tid);
        tid = setTimeout(function () { b.textContent = 'Kopier'; }, 2000);
      });
    });
    return b;
  }
  function vis() {
    rot.hidden = !ip; if (!ip) { sum = ''; return; }
    var ny = [ip.v4, ip.v6, ip.n4, ip.n6, ip.venter, skjult].join('|'); if (ny === sum) return; sum = ny; // bare når noe er nytt, så «Kopiert» og fokus får stå
    rot.textContent = ''; rot.appendChild(rad('IPv4', ip.v4, ip.n4, 'Ikke funnet')); rot.appendChild(rad('IPv6', ip.v6, ip.n6, 'Ikke i bruk'));
    if (ip.venter) { rot.textContent = ''; rot.appendChild(rad('IP', '', '', 'Nytt nett. Henter adressen …')); return; }
    var kn = el('div', 'ip-knapper'); if (ip.v4 || ip.v6) kn.appendChild(kopierknapp()); rot.appendChild(kn);
    var b = el('button', 'lenkeknapp', skjult ? 'Vis' : 'Skjul'); b.type = 'button'; b.setAttribute('aria-label', skjult ? 'Vis IP-adressene' : 'Skjul IP-adressene'); kn.appendChild(b);
    b.addEventListener('click', function () {
      skjult = !skjult; try { localStorage.setItem('vakt-skjul-ip', skjult ? '1' : '0'); } catch (e) { /* valget huskes ikke */ }
      vis(); rot.lastChild.lastChild.focus();
    });
  }
  document.addEventListener('vakt-status', function (e) { ip = e.detail.s.min_ip || null; vis(); });
})();
