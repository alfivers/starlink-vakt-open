// Starlink-vakt 0.8.5: «Finn ut hvorfor nettet er tregt». Fire spørsmål, et svar med en gang, og en grundigere
// analyse på e-post for den som vil. Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); };
  var hver = function (sel, f) { Array.prototype.forEach.call(document.querySelectorAll(sel), f); };
  function el(navn, klasse, tekst) { var e = document.createElement(navn); if (klasse) e.className = klasse; if (tekst != null) e.textContent = tekst; return e; }
  function send(sti, data) { return fetch(sti, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: JSON.stringify(data || {}) }).then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); }); }
  var s = null, token = '', jobber = false, sender = false;
  var UTEN_KONTAKT = 'Fikk ikke kontakt med programmet. Prøv igjen.';

  function valgt(navn) { var x = document.querySelector('input[name="' + navn + '"]:checked'); return x ? x.value : ''; }
  function vis(trinn) { ['us-intro', 'us-skjema', 'us-svar'].forEach(function (id) { $(id).hidden = id !== trinn; }); }
  function kan() { return !!(s && s.kan_endre); }
  function klar() {
    $('us-start').disabled = !kan(); $('us-lan').hidden = !s || kan();
    $('us-kjor').disabled = jobber || !kan() || !(valgt('us-hva') && valgt('us-hvem') && valgt('us-naar'));
    $('us-kjor').classList.toggle('jobber', jobber);
  }
  function klarSend() {
    var e = $('us-epost'), adr = e.value.trim();
    $('us-send').disabled = sender || !kan() || !$('us-samtykke').checked || !e.checkValidity() || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(adr);
    $('us-send').classList.toggle('jobber', sender);
  }
  function liste(id, rader) {
    var ul = $(id); ul.textContent = '';
    (rader || []).forEach(function (t) { ul.appendChild(el('li', '', t)); });
    $(id + '-del').hidden = !(rader && rader.length);
  }
  function visDom(d) {
    var dom = d.dom || {};
    $('us-konklusjon').textContent = dom.konklusjon || '';
    liste('us-bra', dom.bra); liste('us-greit', dom.greit); liste('us-ikke', dom.ikke_bra); liste('us-tiltak', dom.tiltak);
    $('us-rapport').textContent = d.rapport || '';
    $('us-mer').disabled = !d.kan_sende;
    $('us-mer-status').textContent = d.sendt_i_dag ? 'Du har allerede sendt en undersøkelse i dag. Du kan sende en ny i morgen.' : '';
    $('us-sendskjema').hidden = false; $('us-sendt').hidden = true; $('us-send-status').textContent = '';
    vis('us-svar'); $('us-konklusjon').scrollIntoView({ block: 'nearest' });
  }

  $('us-start').addEventListener('click', function () { vis('us-skjema'); klar(); });
  $('us-igjen').addEventListener('click', function () { $('us-status').textContent = ''; vis('us-skjema'); klar(); });
  hver('#us-skjema input[type="radio"]', function (r) { r.addEventListener('change', klar); });
  $('us-kjor').addEventListener('click', function () {
    if (jobber) return;
    jobber = true; klar(); $('us-status').textContent = 'Samler tallene. Det tar noen sekunder …';
    send('/api/undersok', { hva: valgt('us-hva'), hvem: valgt('us-hvem'), naar: valgt('us-naar'), endret: $('us-endret').value.trim() }).then(function (d) {
      jobber = false; klar();
      if (!d.ok) { $('us-status').textContent = d.why || UTEN_KONTAKT; return; }
      $('us-status').textContent = ''; visDom(d);
    }).catch(function () { jobber = false; klar(); $('us-status').textContent = UTEN_KONTAKT; });
  });

  // ---------- Analyse på e-post ----------
  var boks = $('us-boks');
  $('us-mer').addEventListener('click', function () { klarSend(); boks.showModal(); });
  $('us-lukk').addEventListener('click', function () { boks.close(); });
  boks.addEventListener('click', function (e) { if (e.target === boks) boks.close(); });
  $('us-epost').addEventListener('input', klarSend);
  $('us-samtykke').addEventListener('change', klarSend);
  $('us-send').addEventListener('click', function () {
    if (sender) return;
    sender = true; klarSend(); $('us-send-status').textContent = 'Sender …';
    send('/api/undersok-send', { epost: $('us-epost').value.trim(), samtykke: $('us-samtykke').checked === true }).then(function (d) {
      sender = false; klarSend();
      if (!d.ok) { $('us-send-status').textContent = d.why || 'Rapporten ble ikke sendt. Prøv igjen senere.'; return; }
      $('us-sendskjema').hidden = true; $('us-sendt').hidden = false; $('us-samtykke').checked = false;
      $('us-mer').disabled = true; $('us-mer-status').textContent = 'Rapporten er sendt. Se etter en e-post med en lenke, og trykk på den for å bekrefte adressen.';
    }).catch(function () { sender = false; klarSend(); $('us-send-status').textContent = UTEN_KONTAKT; });
  });

  document.addEventListener('vakt-status', function (e) { s = e.detail.s; token = e.detail.token; klar(); if (boks.open) klarSend(); });
})();
