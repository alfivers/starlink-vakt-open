# Sikkerhet

Fant du et sikkerhetsproblem i Starlink-vakt, for eksempel noe som kan få programmet til å gjøre mer enn det skal, eller en svakhet i oppdateringene? Send en e-post til post@iversenonline.no med emnet «Sikkerhet Starlink-vakt» før du skriver om det offentlig. Skriv gjerne hvilken versjon og hvilket system det gjelder.

Vi svarer så fort vi kan. Dette er et hobbyprosjekt, så det kan gå noen dager.

## Slik er programmet bygget
- Programmet lytter bare på `127.0.0.1` og krever en tilfeldig nøkkel for alt som endrer noe.
- Det tar aldri imot kommandoer fra serveren. Serveren kan bare gi et hint om at en ny versjon finnes.
- Oppdateringer installeres bare hvis versjonsfila er signert med nøkkelen i `pubkey.go` og filen har riktig kontrollsum. Programmet nekter å gå tilbake til en eldre versjon.
- Den hemmelige signeringsnøkkelen ligger ikke i dette arkivet.
- Programmet leser bare fra antennen og ruteren og sender aldri kommandoer dit.
