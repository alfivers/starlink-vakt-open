// Starlink-vakt 0.8.7: minivinduet. Ligger øverst på skjermen der nettleseren kan det (Edge og Chrome), ellers som et
// lite, vanlig vindu. Henter tallene selv hvert femte sekund, så det virker når hovedvinduet er lukket bort.
'use strict';
(function () {
  function k(x, d) { return Number(x).toFixed(d).replace('.', ','); }
  function start(w) {
    var d = w.document, ping = [];
    function el(t, kl, tx) { var e = d.createElement(t); if (kl) e.className = kl; if (tx != null) e.textContent = tx; return e; }
    var boks = el('div', 'mini'), hode = el('div', 'mini-hode'), prikk = el('i'), dom = el('b', '', 'Henter …'), tall = el('div', 'mini-tall'), pi = el('strong', '', '–'), kv = el('canvas'), under = el('div', 'mini-under'), ned = el('span', '', '↓ –'), opp = el('span', '', '↑ –');
    hode.appendChild(prikk); hode.appendChild(dom); tall.appendChild(pi); tall.appendChild(el('small', '', 'ms ping')); under.appendChild(ned); under.appendChild(opp);
    [hode, tall, kv, under].forEach(function (x) { boks.appendChild(x); }); d.body.textContent = ''; d.body.className = 'mini-kropp'; d.body.appendChild(boks); d.title = 'Starlink-vakt';
    dom.setAttribute('role', 'status');
    function graf() {
      var b = kv.clientWidth, h = 34, r = Math.min(w.devicePixelRatio || 1, 2), g = kv.getContext('2d'); if (!b) return;
      kv.width = b * r; kv.height = h * r; g.setTransform(r, 0, 0, r, 0, 0);
      var mx = Math.max.apply(null, ping.concat([40])) * 1.15; g.lineWidth = 1.8; g.lineJoin = 'round'; g.strokeStyle = '#38bdf8'; g.beginPath(); var ned_ = false;
      ping.forEach(function (v, i) { var x = b - (ping.length - 1 - i) * b / 59; if (!v) { ned_ = false; g.fillStyle = '#ef5350'; g.fillRect(x - 1, h - 9, 2, 9); return; } if (ned_) g.lineTo(x, h - 1 - v / mx * (h - 4)); else g.moveTo(x, h - 1 - v / mx * (h - 4)); ned_ = true; }); g.stroke();
    }
    function hent() {
      w.fetch(location.origin + '/api/status', { cache: 'no-store' }).then(function (r) { if (!r.ok) throw 0; return r.json(); }).then(function (s) {
        var n = s.naa || {}, a = s.lokal && s.lokal.dish, fersk = n.Tid && Date.now() / 1000 - n.Tid < 2 * (s.ping_hver || 5) + 10, v = fersk ? n.A || n.B || 0 : 0;
        var kl = s.pause ? 'pause' : !fersk ? '' : n.Brudd ? 'bad' : 'ok';
        prikk.className = kl; dom.textContent = s.pause ? 'Satt på pause' : !fersk ? 'Venter på måling' : n.Brudd ? 'Nettet er borte' : 'Nettet er oppe';
        pi.textContent = v ? Math.round(v) : '–'; if (fersk) { ping.push(v); ping = ping.slice(-60); } graf();
        ned.textContent = '↓ ' + (a ? k(a.ned || 0, 1) + ' Mbit/s' : '–'); opp.textContent = '↑ ' + (a ? k(a.opp || 0, 1) + ' Mbit/s' : '–'); under.hidden = !a;
      }).catch(function () { prikk.className = ''; dom.textContent = 'Programmet svarer ikke'; pi.textContent = '–'; });
    }
    hent(); var id = w.setInterval(hent, 5000); w.addEventListener('pagehide', function () { w.clearInterval(id); }); w.addEventListener('resize', graf);
  }
  if (document.body && document.body.getAttribute('data-mini')) { start(window); return; }
  var knapp = document.getElementById('b-mini'); if (!knapp) return;
  function lite() { if (!window.open('/mini.html', 'starlink-vakt-mini', 'popup,width=300,height=200') && window.vaktToast) window.vaktToast('Nettleseren stoppet vinduet. Tillat sprettoppvinduer for denne siden, og prøv igjen.'); }
  knapp.addEventListener('click', function () {
    var pip = window.documentPictureInPicture;
    if (!pip) { lite(); return; }
    if (pip.window) { pip.window.close(); return; }
    pip.requestWindow({ width: 300, height: 190 }).then(function (w) {
      var l = w.document.createElement('link'); l.rel = 'stylesheet'; l.href = location.origin + '/style.css'; w.document.head.appendChild(l); w.document.documentElement.lang = 'nb'; start(w);
    }).catch(lite);
  });
})();
