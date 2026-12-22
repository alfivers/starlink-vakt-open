#!/bin/sh
# Installerer Starlink-vakt på Raspberry Pi eller Linux, uten root:
#   curl -fsSL https://starlink.iversenonline.no/pi.sh | sh
# Laster ned programfila, sjekker kontrollsummen, legger den i ~/starlink-vakt, slår på autostart
# og viser en kode for å fullføre oppsettet fra PC-en eller mobilen.
set -eu

# Alt ligger i en funksjon som kjøres til slutt, så et avbrutt nedlastet skript ikke kjøres halvveis.
hoved() {
  nett="https://starlink.iversenonline.no"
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
  trap 'rm -rf "$tmp"' EXIT

  echo "Laster ned $fil ..."
  curl -fsSL -o "$tmp/$fil" "$nett/vakt.php?last=$fil"
  curl -fsSL -o "$tmp/SHA256SUMS.txt" "$nett/vakt/SHA256SUMS.txt"
  ventet="$(awk -v f="$fil" '$2 == f || $2 == "*" f { print $1 }' "$tmp/SHA256SUMS.txt" | head -n 1)"
  faktisk="$(sha256sum "$tmp/$fil" | awk '{ print $1 }')"
  if [ -z "$ventet" ] || [ "$ventet" != "$faktisk" ]; then
    echo "Kontrollsummen stemmer ikke. Ingenting er installert."
    exit 1
  fi

  chmod +x "$tmp/$fil"
  mv "$tmp/$fil" "$mappe/starlink-vakt"
  if "$mappe/starlink-vakt" -autostart; then
    # Koden lages før programmet startes, og vises helt til slutt, så den ikke forsvinner oppover i vinduet.
    kode="$("$mappe/starlink-vakt" -kode | grep -v systemctl || true)"
    systemctl --user restart starlink-vakt.service || echo "Fikk ikke startet tjenesten. Start programmet selv: $mappe/starlink-vakt -ikke-aapne"
    if loginctl enable-linger "$(id -un)" 2>/dev/null; then
      echo "Programmet går også når du ikke er logget inn, og starter etter omstart."
    else
      echo "VIKTIG: uten dette stopper programmet når du logger ut. Kjør én gang: sudo loginctl enable-linger $(id -un)"
    fi
    n=0
    while [ "$n" -lt 20 ] && ! curl -fs -o /dev/null http://127.0.0.1:8790/api/status; do sleep 1; n=$((n + 1)); done
    echo ""
    if [ "$n" -lt 20 ]; then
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
