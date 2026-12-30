# Linjevakt (tidligere Starlink-vakt)

Lite program som måler internettlinja di hele døgnet og viser det i en oversikt på `http://127.0.0.1:8790`, bare på din egen maskin. Laget for Starlink, men virker også på fiber, mobilt bredbånd og andre nett. Brukes på eget ansvar.

Nedlasting og veiledning: <https://starlink.iversenonline.no/vakt.html>

Utviklet og vedlikeholdt av Alf Håvard Iversen ([@alfivers](https://github.com/alfivers)).

*English: Linjevakt (formerly Starlink-vakt) is an open source (MIT) internet connection monitor, developed and maintained by Alf Håvard Iversen ([@alfivers](https://github.com/alfivers)).*

Programmet finnes for Windows, macOS (Apple-brikke og Intel) og Linux/Raspberry Pi. Det er uavhengig av Starlink/SpaceX og har ingen tilknytning til dem.

## Hva det gjør (og bare det)
1. Pinger `1.1.1.1`, `8.8.8.8`, `vg.no` og ruteren din, aldri samtidig, så ofte du velger (2, 5, 10, 30 eller 60 sekunder, standard 5). `vg.no` pinges høyst hvert 30. sekund, og hvert 10. mens oversikten er åpen. ICMP når systemet tillater det, ellers TCP. Svarer ikke målene, spørres `9.9.9.9` før det regnes som brudd. To ganger i minuttet måles et navneoppslag, hvert femte minutt en kryptert tilkobling til `vg.no`, og har maskinen IPv6, sammenlignes tiden det tar å koble til Cloudflare over IPv4 og IPv6 (`1.1.1.1` og `2606:4700:4700::1111`) én gang i minuttet. På Starlink pinges også første punkt i Starlinks nett (`100.64.0.1`).
2. Leser fra Starlink-antennen (`192.168.100.1`) hvis den finnes på nettet ditt: status hvert 10. sekund, og bruddlogg, strømforbruk og hindringskart hvert 5. minutt. Det er tre faste lesespørsmål (`get_status`, `get_history`, `dish_get_obstruction_map`). Koden inneholder ingen kommandoer til antennen, og en test (`TestSporsmalTilAntennenErBareLesing`) passer på det. Posisjonen leses ikke. Serienummeret brukes bare til et avtrykk med en tilfeldig nøkkel som ligger på maskinen (`antenner.go`), så programmet kjenner igjen antennen når du har flere. Serienummeret lagres og sendes ikke, og avtrykket forlater ikke maskinen. Det som leses her, blir på maskinen, bortsett fra tallene nevnt i punkt 4.
3. Tester farten mot Cloudflare (`speed.cloudflare.com`) så ofte du velger, automatisk høyst én gang i timen. Standard er tre ganger i døgnet, rundt kl. 04:00, 08:15 og 20:30. Du kan også starte tester selv.
4. Sender anonyme sammendrag til `https://starlink.iversenonline.no` én gang i timen, og et øyeblikksbilde av timen så langt hvert kvarter (hvert minutt de tre første minuttene etter start): tall per time (ping, jitter, tap, brudd og ruterens svartid), fartstestene, nettype, abonnement, antennetype, postnummer og en tilfeldig enhets-ID med egen nøkkel. Har du valgt et sted på kartet eller lagt inn adressen, sendes også en rute på ca. 3 x 5 km. Om programmet sendes versjon, system, ping-metode, hvor ofte det pinges, om automatisk oppdatering er på og om siste forsøk feilet, og når du godtok vilkårene og hvilken utgave av dem. Fra antennen: hindring, egen ping og årsak til brudd, og hvis du sier ja til det, antall GPS-satellitter, avvik fra ideell retning i grader, andel av timen med snøsmelting og programvareversjonen. Sier du ja til det (eget spørsmål, avslått til du svarer), sendes også om maskinen går på kabel eller Wi-Fi, bånd, avrundet signal og fart på koblingen, og siste «Ping jorda rundt» (`delhjem.go`). Ikke navn, e-post, adresse, IP-adresse, ruteradresse eller nettnavn. Det som sendes, er definert i `sender.go`. Du velger dette i veiviseren, og kan slette alt fra programmet. Tar du bort krysset, brukes programmet bare lokalt og ingenting sendes.
5. Ser etter nye versjoner hver time og installerer bare filer som er signert med nøkkelen i `pubkey.go` (Ed25519) og har riktig kontrollsum.
6. Viser oversikten lokalt, på `127.0.0.1`. Slår du på «Vis på hjemmenettet», kan andre hjemme se målingene, men ikke endre noe. De ser også forbruket og navnene på enhetene, til du slår av «Vis forbruket på andre enheter».

Legger du inn adressen din (valgfritt), søkes den opp hos Kartverket, og været hentes rett fra Meteorologisk institutt. Adressen og den nøyaktige posisjonen blir på maskinen din. Er værvarsler slått på, spør programmet Meteorologisk institutt om farevarsler for stedet ditt (omtrentlig hvis du ikke har lagt inn adressen). Programmet henter også prisfilen `priser.json` fra nettstedet én gang i døgnet.

Raspberry Pi uten skjerm: `pi.sh` installerer programmet, slår på autostart og viser en engangskode. Koden gjelder i 30 minutter, og så lenge den virker, kan maskiner på hjemmenettet åpne oppsettet.

Ingen eksterne Go-biblioteker, bare standardbiblioteket. Programmet leser bare fra antennen og ruteren og sender aldri kommandoer. Det tar aldri imot kommandoer fra nettstedet. Det trenger ikke administrator.

## Slå av deling, slette og avinstallere
- **Bare lokalt:** I veiviseren og under Innstillinger kan du slå av «Del målingene anonymt». Da sendes ingen målinger, og alt blir på maskinen din. Programmet ser fortsatt etter nye versjoner (kan også slås av).
- **Slett det som er sendt:** «Slett alt og avslutt» i Innstillinger sletter målingene dine hos oss og på maskinen.
- **Avinstaller på Windows:** Innstillinger > Apper > Linjevakt > Avinstaller, eller kjør `starlink-vakt.exe -avinstaller`.
- **Avinstaller på Mac:** kjør `Starlink-vakt.app/Contents/MacOS/starlink-vakt -avinstaller`, og slett appen. Du blir spurt om målingene og innstillingene på maskinen også skal slettes.
- **Linux og Raspberry Pi:** kjør `~/starlink-vakt/starlink-vakt -avinstaller`. Brukte du .deb-pakken, kjører du `sudo apt remove starlink-vakt` etterpå.

Personvern og hva som sendes er beskrevet på <https://starlink.iversenonline.no/vakt.html>.

## Filer
| Fil | Innhold |
|---|---|
| `main.go`, `app.go` | oppstart, innstillinger, samtykke |
| `maaler.go`, `ping_*.go` | ping, minuttsammendrag, brudd |
| `vei*.go` | ledd for ledd: ruter, antenne, Wi-Fi |
| `lokal.go`, `antenne.go` | ruteren og Starlink-antennen (bare lesing) |
| `dns.go` | hvem som svarer på navneoppslag, og om skadevarefilteret (1.1.1.2) er på. Testoppslag én gang i timen (`o-o.myaddr.l.google.com`, `malware.testcategory.com` og tre vanlige navn), vises bare lokalt |
| `strom.go` | hva antennen koster i strøm denne måneden, med Norgespris og spotpris. Henter dagens timepriser fra nettstedet én gang i døgnet, regner ut lokalt |
| `varsler.go` | varsler ved klokka: regler, grenser og logg. Regnes ut lokalt |
| `hendelser.go` | loggen over alt som skjer, og varsel når varmen på antennen går på og av. Bare lokalt |
| `mer.go` | oppetid per dag, hindring som øker, ny IP-adresse eller nytt Starlink-punkt (lagrer bare en kontrollsum av adressen) |
| `delhjem.go` | tallene fra hjemmenettet som deles når brukeren har sagt ja til det |
| `jorda.go` | målingene i «Ping jorda rundt» over tid. Bare på maskinen |
| `fartlive.go` | tallene fra fartstesten mens den går |
| `intervall.go` | hvor ofte antennen og Wi-Fi leses, og hva programmet selv bruker av maskinen |
| `minip.go` | den offentlige adressen din, IPv4 og IPv6. Spør `/cdn-cgi/trace` hos Cloudflare (`1.1.1.1` og `2606:4700:4700::1111`) én gang i timen, etter brudd og når maskinen bytter nett. Bare i minnet, vises bare på maskinen selv, sendes aldri til oss |
| `rutersvar.go` | måler rutere som ikke svarer på ping: levetid 1 mot internett, eller en tilkobling som bare åpnes og lukkes |
| `ruterdata.go` | tall fra Starlink-ruteren og Starlinks egen hendelseslogg. Bare lesing, og ingenting sendes |
| `hook.go` | melding til din egen kanal i Discord eller Slack etter et brudd. Av til du slår den på. Går rett fra maskinen din, ikke innom oss |
| `nytt087.go` | spoling, fortelling, månedsrapport og kart over himmelen dag for dag. Regnes ut og lagres lokalt |
| `minivindu*.go` | minivinduet: når det kommer og går, og hva som er viktig nok til å vises der |
| `levende.go` | den levende forsiden: ett tall per sekund for det siste kvarteret. Måler tett bare mens vinduet er åpent på maskinen selv. Lagres ikke og sendes aldri |
| `reserve.go` | ser om linja går ut et annet sted enn Starlink (4G/5G-reserve, mobildeling, VPN). Slår opp navnet på den offentlige adressen hos din egen navnetjener. Bare lokalt |
| `merker.go` | merker du setter når du endrer noe, med før og etter. Sendes aldri |
| `nokkel*.go` | enhetsnøkkelen i Windows (DPAPI) eller nøkkelringen på Mac |
| `krasj.go` | krasjrapport uten personlige opplysninger. Sendes bare hvis du trykker på knappen |
| `batteri*.go` | måler sjeldnere når maskinen går på batteri |
| `spor.go`, `vei_darwin.go`, `vei_linux.go` | sporing ledd for ledd på Mac (`traceroute`) og Linux (UDP med kort levetid, uten root) |
| `meny_mac.go` | ikon med meny i menylinja på Mac, tegnet med systemets `osascript` |
| `fart.go`, `rekord.go` | fartstest, og varselet når den slår rekorden |
| `kortebrudd.go` | korte brudd i loggen, samlet når det kommer mange |
| `skriving.go`, `minnekort_*.go` | skriver sjeldnere til disken når dataene ligger på et minnekort |
| `datakvalitet.go` | hva som regnes med: annen linje enn Starlink, eldre dager, mislykkede tester og strømpriser |
| `nattstille.go` | stille om natta, og hvor lenge trafikken gikk utenom Starlink |
| `kvote.go` | datakvoten: hvor mye som er igjen, og når den er brukt opp. Bare lokalt |
| `hoybruk.go`, `hvembruker.go` | varsel om høy trafikk, og hvilke enheter som bruker mest akkurat da. Navnene blir på maskinen |
| `strombrudd.go`, `maskintid_*.go` | skiller strømbrudd fra brudd på linja. Bare lokalt |
| `pingmetode.go` | bytter til TCP når nettet sperrer vanlig ping, og tilbake igjen |
| `lager.go` | lokal lagring (JSON-linjer per dag, 400 dager hvis du ikke velger noe annet) |
| `sender.go` | timesammendrag, øyeblikksbilder og sendeløkka |
| `oppdater.go`, `bytt_*.go` | signerte oppdateringer |
| `web.go`, `web/` | oversikten (lokal webserver og side) |
| `installer_windows.go`, `kurv_windows.go`, `mac_darwin.go`, `autostart_*.go` | installasjon, ikon ved klokka og oppstart per system |
| `pubkey.go` | offentlig signeringsnøkkel (ikke hemmelig) |
| `diagnose.go`, `varsel_mac.go` | tekst brukeren kan kopiere til support, og varsler på Mac |
| `cmd/mkres.ps1` | versjonsinformasjon (produktnavn og versjon) som bygges inn i Windows-fila |
| `saker.go` | sakene: det programmet har funnet, og hva du har gjort med det. Bare lokalt |
| `undersok.go`, `undersok_*.go` | «Finn ut hvorfor nettet er tregt»: rapporten som lages lokalt, og som bare sendes hvis du ber om det |
| `oppsettkode.go` | engangskoden for oppsett fra en annen maskin på hjemmenettet (`-kode`) |
| `historikk.go` | tallene til Historikk-siden |
| `hjemme.go` | leter på hjemmenettet når du selv ber om det. Svarene blir på maskinen |
| `pi.sh` | installasjon på Raspberry Pi og Linux med én linje |
| `cmd/deb-pakke.ps1`, `cmd/mac-pakke.ps1` | lager .deb-pakken og Mac-appen (krever PowerShell 7) |
| `cmd/oppgradering` | test som installerer en eldre versjon og lar den oppdatere seg selv |
| `cmd/*.ps1`, `.github/workflows` | automatiske tester på ekte Windows-, Linux- og Mac-maskiner hos GitHub, også oppgradering fra eldre versjoner |

## Bygge selv
Krever Go (se `go.mod`). Ingen andre avhengigheter.

```
go vet ./...
go test ./...
go build -trimpath -ldflags "-s -w -X main.versjon=0.0.0-lokal -X main.versjonNr=0" .
```

Selvbygde programmer kan ikke oppdatere seg fra oss, fordi de ikke er signert med vår nøkkel, og det er meningen.

## Kjøre og prøve lokalt
Start programfila. Oversikten åpnes på `http://127.0.0.1:8790`. Vil du prøve uten å røre en installasjon du alt har, bruker du egen mappe og port:

```
./starlink-vakt -mappe /tmp/vakt-prove -port 8795 -ikke-aapne
```

| Valg | Hva det gjør |
|---|---|
| `-port N` | port for oversikten (standard 8790) |
| `-mappe STI` | mappe for data (standard: mappen `data` ved siden av programmet) |
| `-ikke-aapne` | ikke åpne nettleseren ved oppstart |
| `-kode` | lag en kode for oppsett fra en annen maskin på hjemmenettet, og avslutt |
| `-autostart` | start av seg selv etter omstart, og avslutt |
| `-avinstaller` | fjern programmet fra maskinen |
| `-flyttbar` | ikke installer: kjør fra mappen fila ligger i (Windows) |
| `-versjon` | vis versjon og avslutt |

## Bidra
- Grenen `neste` er der neste versjon samles. `main` er det som er sluppet.
- Programmet bruker bare Go sitt standardbibliotek. Oversikten i `web/` er ren JavaScript (ES5) uten byggesteg, og skriver bare med `textContent`.
- Tester som hører til en versjon, heter `nyttNNN_test.go` (nytt i versjonen) og `rettetNNN_test.go` (feil som ble rettet).
- Kommentarer og tekster er på norsk.

## Kodesignering
Fra versjon 0.8.0 er Windows-fila kodesignert med et sertifikat fra Certum. Utgiveren er «Open Source Developer Alf Håvard Iversen». Slik sjekker du: høyreklikk fila, velg Egenskaper og fanen Digitale signaturer. I PowerShell:

```
Get-AuthenticodeSignature starlink-vakt-windows-amd64.exe
```

Status skal være `Valid`. Signaturen viser hvem fila kommer fra, og at den ikke er endret. Den er ingen garanti for at programmet er feilfritt. Mac-appen og Linux-filene er ikke kodesignert. Automatiske oppdateringer har i tillegg vår egen signatur (Ed25519) på alle systemer.

## Kontroller at utgivelsen stemmer med koden
Windows-fila bygges automatisk av denne kildekoden hos GitHub (arbeidsflyten «Utgivelse»), uten noe fra noens egen PC. Hver kjøring skriver ut kontrollsummen (SHA-256) til fila.

Fra 0.8.1 lager GitHub også et signert bevis på hvor fila er bygget. Det gjelder den usignerte fila fra arbeidsflyten, ikke den du laster ned, for kodesignaturen legges på etterpå:

```
gh attestation verify starlink-vakt-windows-amd64.exe -R alfivers/starlink-vakt-open
```

Vil du kontrollere selv, lager du først versjonsinformasjonen og bygger med samme versjon og nummer som utgivelsen:

```
pwsh cmd/mkres.ps1 -Versjon 0.3.4 -Nr 10
go build -trimpath -buildvcs=false -ldflags "-H=windowsgui -X main.versjon=0.3.4 -X main.versjonNr=10" -o starlink-vakt-windows-amd64.exe .
```

Til og med 0.7.10 skal kontrollsummen være den samme som utgivelsen oppgir, med samme Go-versjon som i `go.mod`.

Fra 0.8.0 legger vi på kodesignaturen etterpå, så den vanlige kontrollsummen blir en annen. Bruk Authenticode-summen i stedet. Den regner ikke med selve signaturen, og skal være lik for din fil og vår (Windows PowerShell 5.1):

```
(Get-AppLockerFileInformation .\starlink-vakt-windows-amd64.exe).Hash
```

## Sikkerhet
Fant du et sikkerhetsproblem? Se [SECURITY.md](SECURITY.md).

## Lisens
MIT. Se [LICENSE](LICENSE).

Hva som er nytt i hver versjon: [web/changelog.txt](web/changelog.txt).

## Bilde

`web/verden.jpg` er et fotografi tatt fra den internasjonale romstasjonen (NASA, iss066e116300). Det er ikke omfattet av MIT-lisensen, og bruken følger [NASAs retningslinjer](https://www.nasa.gov/nasa-brand-center/images-and-media/).
