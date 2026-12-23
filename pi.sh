#!/bin/sh
# Installerer Starlink-vakt på Raspberry Pi eller Linux, uten root:
#   curl -fsSL https://starlink.iversenonline.no/pi.sh | sh
# Laster ned programfila, sjekker kontrollsummen, legger den i ~/starlink-vakt, slår på autostart
# og viser en kode for å fullføre oppsettet fra PC-en eller mobilen.
set -eu

# Alt ligger i en funksjon som kjøres til slutt, så et avbrutt nedlastet skript ikke kjøres halvveis.
hoved() {
  nett="https://starlink.iversenonline.no"
  # Programmet skal ligge hos brukeren, ikke hos root. Med sudo havner alt i /root og starter ikke for deg.
  if [ "$(id -u)" = "0" ]; then echo "Kjør uten sudo, som din egen bruker."; exit 1; fi
  if ! command -v curl >/dev/null 2>&1; then echo "Mangler curl. Installer det først: sudo apt install curl"; exit 1; fi
  case "$(uname -m)" in
    aarch64|arm64) fil="starlink-vakt-linux-arm64" ;;
    armv6l|armv7l) fil="starlink-vakt-linux-armv6" ;;
    x86_64) fil="starlink-vakt-linux-amd64" ;;
    *) echo "Ukjent maskintype: $(uname -m)"; exit 1 ;;
  esac
  # 64-bit kjerne med 32-bit system trenger 32-bit-fila.
  if [ "$fil" = "starlink-vakt-linux-arm64" ] && [ "$(getconf LONG_BIT)" = "32" ]; then fil="starlink-vakt-linux-armv6"; fi
  mappe="$HOME/starlink-vakt"
  mkdir -p "$mappe"
  tmp="$(mktemp -d)"
  # Programfila lastes ned ved siden av den gamle og byttes inn til slutt, så en kjørende versjon aldri står halvskrevet.
  ny="$mappe/starlink-vakt.ny"
  trap 'rm -rf "$tmp" "$ny"' EXIT

  echo "Laster ned $fil ..."
  if ! curl -fsSL -o "$ny" "$nett/vakt.php?last=$fil" || ! curl -fsSL -o "$tmp/SHA256SUMS.txt" "$nett/vakt/SHA256SUMS.txt"; then
    echo "Fikk ikke lastet ned programmet. Sjekk at maskinen har nett, og prøv igjen. Ingenting er installert."
    exit 1
  fi
  ventet="$(awk -v f="$fil" '$2 == f || $2 == "*" f { print $1 }' "$tmp/SHA256SUMS.txt" | head -n 1)"
  faktisk="$(sha256sum "$ny" | awk '{ print $1 }')"
  if [ -z "$ventet" ] || [ "$ventet" != "$faktisk" ]; then
    echo "Kontrollsummen stemmer ikke. Ingenting er installert."
    exit 1
  fi

  chmod +x "$ny"
  mv -f "$ny" "$mappe/starlink-vakt"
  rm -f "$mappe/starlink-vakt.old" # en gammel kopi skal ikke kunne legges tilbake senere
  if "$mappe/starlink-vakt" -autostart; then
    # Koden lages før programmet startes, og vises helt til slutt, så den ikke forsvinner oppover i vinduet.
    kode="$("$mappe/starlink-vakt" -kode | grep -v systemctl || true)"
    startet=ja
    if ! systemctl --user restart starlink-vakt.service; then
      startet=nei
      echo "Fikk ikke startet tjenesten. Logg inn direkte som denne brukeren (ikke med su), eller start programmet selv: $mappe/starlink-vakt -ikke-aapne"
    fi
    if loginctl enable-linger "$(id -un)" 2>/dev/null; then
      echo "Programmet går også når du ikke er logget inn, og starter etter omstart."
    else
      echo "VIKTIG: uten dette stopper programmet når du logger ut. Kjør én gang: sudo loginctl enable-linger $(id -un)"
    fi
    port="$(sed -n 's/.*"port": *\([0-9][0-9]*\).*/\1/p' "$mappe/data/innstillinger.json" 2>/dev/null | head -n 1)"
    if [ -z "$port" ] || [ "$port" = "0" ]; then port=8790; fi
    n=0
    if [ "$startet" = "ja" ]; then
      while [ "$n" -lt 20 ] && ! curl -fs -o /dev/null "http://127.0.0.1:$port/api/status"; do sleep 1; n=$((n + 1)); done
    fi
    echo ""
    if [ "$startet" = "nei" ]; then
      echo "Programmet er installert, men er ikke startet."
    elif [ "$n" -lt 20 ]; then
      echo "Ferdig. Starlink-vakt kjører."
    else
      echo "Programmet er installert, men svarer ikke ennå. Se hva som står i: systemctl --user status starlink-vakt"
    fi
    echo "$kode"
  else
    echo "Start programmet slik: $mappe/starlink-vakt -kode && $mappe/starlink-vakt -ikke-aapne"
  fi
}

hoved
