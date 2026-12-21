// Starlink-vakt 0.8.0: den offentlige adressen din, IPv4 og IPv6, ved siden av pingen. Bare på maskinen selv.
// Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); }, ip = null, skjult = false;
  try { skjult = localStorage.getItem('vakt-skjul-ip') === '1'; } catch (e) { /* valget huskes ikke */ }
  function vis() {
    $('minip').hidden = !ip; if (!ip) return;
    $('minip-4').textContent = !ip.v4 ? 'Ikke funnet' : skjult ? '••••••••' : ip.v4;
    $('minip-6').textContent = !ip.v6 ? 'Ikke i bruk' : skjult ? '••••••••' : ip.v6;
    $('b-minip').textContent = skjult ? 'Vis' : 'Skjul';
    $('b-minip').setAttribute('aria-label', skjult ? 'Vis IP-adressene' : 'Skjul IP-adressene');
  }
  $('b-minip').addEventListener('click', function () {
    skjult = !skjult; try { localStorage.setItem('vakt-skjul-ip', skjult ? '1' : '0'); } catch (e) { /* valget huskes ikke */ }
    vis();
  });
  document.addEventListener('vakt-status', function (e) { ip = e.detail.s.min_ip || null; vis(); });
})();
