// Starlink-vakt 0.9.7: Nyheter og Personvern i menyen. Teksten hentes fra nettsiden gjennom programmet først når
// fanen åpnes, og høyst én gang i timen. Alt settes med textContent, aldri som HTML.
'use strict';
(function () {
  function $(id) { return document.getElementById(id); }
  function el(navn, klasse, tekst) { var e = document.createElement(navn); if (klasse) e.className = klasse; if (tekst) e.textContent = tekst; return e; }
  var hentet = {}, TIME = 3600000;
  var MERKE = { h1: 'h3', h2: 'h3', h3: 'h4', p: 'p', li: 'li' };

  function tegnNyheter(biter) {
    var ul = $('nyhet-liste'); ul.textContent = '';
    biter.forEach(function (b) {
      var li = el('li'), a = el('a', '', b.tekst), topp = el('small', '', [b.dato, b.merke].filter(Boolean).join(' · '));
      a.href = b.lenke; a.target = '_blank'; a.rel = 'noopener';
      li.appendChild(topp); li.appendChild(el('h3')).appendChild(a);
      if (b.mer) li.appendChild(el('p', '', b.mer));
      ul.appendChild(li);
    });
  }
  function tegnTekst(biter) {
    var boks = $('pv-tekst'), liste = null; boks.textContent = '';
    biter.forEach(function (b, i) {
      if (i === 0 && b.t === 'h1') return; // overskriften står allerede på kortet
      if (b.t === 'li') { if (!liste) { liste = el('ul'); boks.appendChild(liste); } liste.appendChild(el('li', '', b.tekst)); return; }
      liste = null; boks.appendChild(el(MERKE[b.t] || 'p', '', b.tekst));
    });
  }
  function hent(navn) {
    if (hentet[navn] && Date.now() - hentet[navn] < TIME) return;
    var st = $(navn === 'nyheter' ? 'nyhet-status' : 'pv-status');
    fetch('/api/side?navn=' + navn).then(function (r) { if (!r.ok) throw new Error(); return r.json(); }).then(function (d) {
      var biter = d.biter || [];
      if (biter.length) { (navn === 'nyheter' ? tegnNyheter : tegnTekst)(biter); if (d.ok) hentet[navn] = Date.now(); }
      st.textContent = !biter.length ? 'Fikk ikke hentet teksten nå. Åpne nettsiden med lenken under.' : d.ok ? '' : 'Fikk ikke kontakt med nettsiden. Dette er teksten fra forrige gang.';
      st.hidden = !st.textContent;
    }).catch(function () { st.hidden = false; st.textContent = 'Fikk ikke hentet teksten nå. Åpne nettsiden med lenken under.'; });
  }
  document.addEventListener('vakt-fane', function (e) { if (e.detail === 'nyheter' || e.detail === 'personvern') hent(e.detail); });
})();
