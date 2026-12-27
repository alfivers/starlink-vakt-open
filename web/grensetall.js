// Grensene for grønt, gult og rødt. Dette er det eneste stedet de står: programmet leser den samme fila (grensetall.go).
// Første tall er grensen for grønt, det andre for gult. Alt etter likhetstegnet må være gyldig JSON.
window.vaktTall = {
  "nett": {
    "sl": { "ping": [60, 100], "jitter": [30, 50], "dns": [60, 100] },
    "fiber": { "ping": [25, 50], "jitter": [10, 25], "dns": [30, 60] },
    "kabel": { "ping": [35, 70], "jitter": [15, 30], "dns": [40, 80] },
    "mobil": { "ping": [80, 130], "jitter": [35, 60], "dns": [80, 130] },
    "annet": { "ping": [45, 90], "jitter": [20, 40], "dns": [50, 90] }
  },
  "tap": [1, 3],
  "tapKort": [2, 5],
  "hindring": [1, 2],
  "ruter": [15, 30],
  "oppetid": [99.5, 99],
  "wifi": [60, 40],
  "nok": 5,
  "klar": {
    "samtale": { "ping": [100, 200], "jitter": [30, 50], "tap": [2, 5], "opp": [3, 1.5] },
    "spill": { "ping": [50, 100], "jitter": [15, 30], "tap": [1, 2] },
    "film": { "ned": [25, 8], "tap": [5, 10] }
  }
};
