// Starlink-vakt 0.8.0: den offentlige adressen din, IPv4 og IPv6, på forsidebildet. Bare på maskinen selv.
// 0.9.0: navnet adressen har i DNS, og ett trykk på adressen eller navnet kopierer det.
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
  function knapp(tekst, hva, kl) {
    var b = el('button', kl), t = el('span', '', skjult ? '••••••••' : tekst), m = el('small', '', 'Kopier'), tid = 0;
    b.type = 'button'; b.setAttribute('aria-label', 'Kopier ' + hva + (skjult ? '' : ' ' + tekst)); m.setAttribute('aria-live', 'polite'); b.appendChild(t); b.appendChild(m);
    b.addEventListener('click', function () {
      kopier(tekst, function (ok) {
        b.focus(); m.textContent = ok ? 'Kopiert' : 'Gikk ikke'; b.classList.add('kopiert'); clearTimeout(tid);
        tid = setTimeout(function () { m.textContent = 'Kopier'; b.classList.remove('kopiert'); }, 2000);
      });
    });
    return b;
  }
  function rad(navn, adr, dns, mangler) {
    var r = el('div', 'ip-rad'), h = el('div'); r.appendChild(el('span', 'ip-slag', navn)); r.appendChild(h);
    if (!adr) { h.appendChild(el('span', 'ip-mangler', mangler)); return r; }
    h.appendChild(knapp(adr, navn + '-adressen', 'ip-adr'));
    if (dns) h.appendChild(knapp(dns, 'navnet på ' + navn + '-adressen', 'ip-navn'));
    return r;
  }
  function vis() {
    rot.hidden = !ip; if (!ip) { sum = ''; return; }
    var ny = [ip.v4, ip.v6, ip.n4, ip.n6, skjult].join('|'); if (ny === sum) return; sum = ny; // bare når noe er nytt, så «Kopiert» og fokus får stå
    rot.textContent = ''; rot.appendChild(rad('IPv4', ip.v4, ip.n4, 'Ikke funnet')); rot.appendChild(rad('IPv6', ip.v6, ip.n6, 'Ikke i bruk'));
    var b = el('button', 'lenkeknapp', skjult ? 'Vis' : 'Skjul'); b.type = 'button'; b.setAttribute('aria-label', skjult ? 'Vis IP-adressene' : 'Skjul IP-adressene'); rot.firstChild.appendChild(b);
    b.addEventListener('click', function () {
      skjult = !skjult; try { localStorage.setItem('vakt-skjul-ip', skjult ? '1' : '0'); } catch (e) { /* valget huskes ikke */ }
      vis(); rot.firstChild.lastChild.focus();
    });
  }
  document.addEventListener('vakt-status', function (e) { ip = e.detail.s.min_ip || null; vis(); });
})();
