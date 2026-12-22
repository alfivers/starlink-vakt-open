# Sikkerhet

Fant du et sikkerhetsproblem i Starlink-vakt, for eksempel noe som kan få programmet til å gjøre mer enn det skal, eller en svakhet i oppdateringene? Send en e-post til post@iversenonline.no med emnet «Sikkerhet Starlink-vakt» før du skriver om det offentlig. Skriv gjerne hvilken versjon og hvilket system det gjelder.

Vi svarer så fort vi kan. Dette er et hobbyprosjekt, så det kan gå noen dager.

## Slik tester vi
- Testene går automatisk på Windows, Linux og begge typer Mac, ved endringer på hovedgrenen og versjonsgrenene, og på alle forslag. CodeQL søker etter sikkerhetsfeil.
- Hovedgrenen er beskyttet, og verktøyene i testene er låst til faste versjoner.
- Windows-fila er kodesignert fra 0.8.0 (Certum, «Open Source Developer Alf Håvard Iversen») og kan etterprøves mot kildekoden. Se README.md.
- Dette er egne kontroller. Ingen uavhengig tredjepart har revidert koden.
- Du kan også melde sårbarheter privat under «Security» på GitHub.

## Slik er programmet bygget
- Programmet lytter bare på `127.0.0.1` som standard, og krever en tilfeldig nøkkel for alt som endrer noe. Slår du på visning på hjemmenettet, eller bruker engangskoden for oppsett, lytter det også der. Da slipper bare private adresser inn. De kan se målingene, men ikke endre noe.
- Nøkkelen for endringer gis til alt som kommer fra maskinen selv. Programmet skiller derfor ikke mellom brukerkontoer på samme maskin: en annen som er logget inn der, eller som har en SSH-tunnel dit, kan lese og endre det samme som deg.
- Det tar aldri imot kommandoer fra serveren. Serveren kan bare gi et hint om at en ny versjon finnes.
- Oppdateringer installeres bare hvis versjonsfila er signert med nøkkelen i `pubkey.go` og filen har riktig kontrollsum. Programmet nekter å gå tilbake til en eldre versjon. Fra 0.8.1 må fila på Windows også være kodesignert av samme utgiver som versjonen som kjører.
- Den hemmelige signeringsnøkkelen ligger ikke i dette arkivet.
- Programmet leser bare fra antennen og ruteren og sender aldri kommandoer dit.
- Når du selv ber om det, leter programmet på hjemmenettet (enheter, ruterens teller med UPnP, klientlista i Starlink-ruteren). Svarene blir på maskinen din. Spilltesten spør datasentre og STUN-tjenere, som da ser IP-adressen din.

## Skjermbildet som egen pakke (fra 1.0.0)

Sidene, tekstene og utseendet kan hentes som en egen pakke, så en endring der ikke krever ny programfil. Se `skjerm.go`.

- Pakken må være signert med den samme nøkkelen som programoppdateringene. Nøkkelen ligger ikke på serveren.
- Manifestet for skjermbildet og manifestet for programmet kan ikke brukes om hverandre.
- Pakken inneholder bare sidefiler uten mapper. Den leses i minnet og pakkes aldri ut på disken.
- Det som er lagret, sjekkes på nytt mot signaturen ved hver start.
- Siden må selv melde at den kom opp. Gjør den ikke det, vises skjermbildet som følger med programfila, og pakken hentes ikke igjen.
- Pakken følger valget for automatisk oppdatering. Er det slått av, hentes den bare når brukeren selv ser etter oppdateringer.
