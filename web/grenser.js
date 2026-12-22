// Grensene for grønt, gult og rødt, samlet på ett sted (0.8.6).
// Bygger på det Starlink selv oppgir (ping 25–60 ms på land, tilgjengelighet minst 99 %) og på det som er vanlig
// i målingene fra Starlink-vakt og hastighetstestene på starlink.iversenonline.no i 2026.
// Grønt skal bety «som det pleier å være på Starlink», gult «dårligere enn vanlig», rødt «noe er galt».
// De samme tallene står i undersok.go.
'use strict';
window.vaktGrense = (function () {
  function trinn(god, grei) { return function (v) { return v <= god ? 'godt' : v <= grei ? 'middels' : 'daarlig'; }; }
  return {
    ping: trinn(60, 100),      // 96 av 100 timer ligger under 60 ms
    jitter: trinn(30, 50),     // halvparten av timene ligger over 15 ms, men 96 av 100 er under 30 ms
    tap: trinn(1, 3),          // snitt over timer eller dager. 95 av 100 timer er under 1 %
    tapKort: trinn(2, 5),      // siste kvarter: én tapt ping alene er rundt 1 %
    hindring: trinn(1, 2),
    ruter: trinn(15, 30),
    dns: trinn(60, 100),       // et oppslag kan ikke gå raskere enn pingen
    oppetid: function (p) { return p >= 99.5 ? 'godt' : p >= 99 ? 'middels' : 'daarlig'; }, // Starlink oppgir minst 99 %
    wifi: function (p) { return p >= 60 ? 'godt' : p >= 40 ? 'middels' : 'daarlig'; },
    verst: function (a, b) { var r = ['godt', 'middels', 'daarlig']; return r[Math.max(r.indexOf(a), r.indexOf(b))]; }
  };
})();
