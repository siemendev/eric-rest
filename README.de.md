# eric-rest

[![ci](https://github.com/siemendev/eric-rest/actions/workflows/ci.yaml/badge.svg)](https://github.com/siemendev/eric-rest/actions/workflows/ci.yaml)
[![Release](https://img.shields.io/github/v/release/siemendev/eric-rest)](https://github.com/siemendev/eric-rest/releases/latest)
[![Go Report Card](https://goreportcard.com/badge/github.com/siemendev/eric-rest)](https://goreportcard.com/report/github.com/siemendev/eric-rest)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[English](README.md) · **Deutsch**

Ein kleiner HTTP-Dienst mit OpenAPI-Vertrag um ERiC, die C-Bibliothek, mit der die Steuerverwaltung das Übermitteln
von Steuerdaten an ELSTER ermöglicht. Deine Anwendung spricht JSON über HTTP; eric-rest prüft den Datensatz, druckt
ihn auf Wunsch als PDF und sendet ihn.

Der gesamte eigene Code von eric-rest liegt in diesem Repository, du kannst also genau nachlesen, was neben deinen
Zertifikaten läuft. ERiC selbst liegt nicht hier: Der Build lädt das offizielle Paket vom Downloadserver der
Steuerverwaltung und prüft es gegen einen festen SHA-256.

- Zustandslos. Das Zertifikat und seine PIN kommen mit jeder Sendeanfrage; nichts wird gespeichert.
- Von Haus aus sicher. Ein Datensatz ohne `Testmerker` (eine echte Erklärung) wird nur mit `send.live: true`
  gesendet.
- Deine Hersteller-ID wird einmal am Dienst gesetzt und in jeden Datensatz geschrieben.

Die Projektseite: <https://siemendev.github.io/eric-rest/de/>. Die API-Referenz dort ist englisch.

## Warum es eric-rest gibt

ERiC ist der einzige Weg, Steuerdaten an ELSTER zu senden, und kommt als C-Bibliothek, gebaut für x86-64 und
PowerPC. Um sie zu nutzen, muss ein Programm sie laden, ihre Funktionen mit dem richtigen Speicherlayout aufrufen und
sie in einem eigenen Prozess am Laufen halten. Die meiste Software ist heute in Sprachen geschrieben, die das nicht
direkt können, oder läuft auf Maschinen, für die ERiC nie gebaut wurde, etwa auf arm64-Servern. Unsere eigenen
Anwendungen gehörten dazu, also haben wir ERiC einmal hinter HTTP gestellt, und jede Anwendung spricht mit diesem
Dienst. Alles, was eine HTTP-Anfrage senden kann, kann jetzt Steuerdaten prüfen und senden.

## Bevor du anfängst: selbst betrieben, unter deiner eigenen Lizenz

ERiC wird vom Bayerischen Landesamt für Steuern lizenziert, nicht von diesem Projekt. Die Lizenz erlaubt einem
Softwarehersteller, ERiC nur als Teil seiner eigenen Software zu nutzen, und nicht, dieses Recht an andere
weiterzugeben. Deshalb gibt es kein gehostetes eric-rest: Jeder betreibt es für sein eigenes Produkt, auf eigener
Infrastruktur, unter eigener ERiC-Lizenz und mit eigener Hersteller-ID. Dieses Produkt darf ein gehosteter Dienst
sein; eric-rest selbst darf anderen nicht angeboten werden.

1. Zugang zum ELSTER-Entwicklerbereich beantragen (<https://www.elster.de/elsterweb/entwickler>).
2. Dort den Lizenzvertrag von ERiC annehmen. Er liegt auch jedem Release und Image als `ERiC-lizenz.pdf` bei.
3. Eine eigene Hersteller-ID beantragen. Ohne sie startet eric-rest nicht.
4. eric-rest neben deiner Anwendung starten, wie unten beschrieben.

Die ERiC-Lizenz legt auch deiner Anwendung Pflichten auf, die eric-rest nicht übernehmen kann, weil es keine
Oberfläche hat:

- Zeig deinen Nutzern vor der Nutzung den Datenschutzhinweis der Steuerverwaltung und ihr
  Informationsschreiben zur DSGVO, und weise darauf hin, dass ERiC Logdateien schreibt. Die Texte schreibt die
  Lizenz vor.
- Der Name deines Produkts darf „ELSTER“ nicht enthalten. Du darfst sagen, dass es mit ELSTER funktioniert.

## Starten

eric-rest gibt es in vier Paketen, die sich nur in den mitgelieferten Formularen unterscheiden, jedes auch als
`-slim`-Variante mit nur den aktuellen Steuerjahren; siehe [Pakete](#pakete). `latest` ist `small-business`, `slim`
ist `small-business-slim`.

Docker (`linux/amd64` nativ, `linux/arm64` unter Emulation, siehe unten):

```bash
docker run --rm -p 8080:8080 -e ERIC_MANUFACTURER_ID=12345 ghcr.io/siemendev/eric-rest:small-business
curl -s localhost:8080/openapi.yaml
```

Binary (Linux x86-64): `eric-rest_<version>_<variante>_linux_amd64.tar.gz` (zum Beispiel `small-business` oder
`small-business-slim`) aus den [Releases](https://github.com/siemendev/eric-rest/releases) herunterladen; es enthält
das Binary, die ERiC-Bibliotheken in `lib/` und die ERiC-Lizenz. Jede Datei und jedes Image trägt eine
Build-Provenance-Attestierung; siehe [Verifying a release](SECURITY.md#verifying-a-release).

```bash
tar xzf eric-rest_*_small-business_linux_amd64.tar.gz && cd eric-rest_*_small-business_linux_amd64
./eric-rest --manufacturer-id 12345
```

### Optionen

Jede Option ist ein Flag oder eine Umgebungsvariable; das Flag gewinnt.

| Flag                | Umgebung               | Standard                 |
|---------------------|------------------------|--------------------------|
| `--manufacturer-id` | `ERIC_MANUFACTURER_ID` | Pflicht, fünf Ziffern    |
| `--listen`          | `ERIC_REST_LISTEN`     | `:8080`                  |
| `--lib-dir`         | `ERIC_LIB_DIR`         | `lib` neben dem Programm |
| `--log-level`       | `ERIC_LOG_LEVEL`       | `info`                   |
| `--log-dir`         | `ERIC_LOG_DIR`         | nicht gesetzt            |

eric-rest schreibt JSON-Zeilen nach stdout, das Log von ERiC eingeschlossen. `logger` unterscheidet sie: `eric-rest`
für die Einträge des Dienstes, `eric` für die von ERiC, die dessen Level und, nach dem Start, seine `category`
tragen. `ERIC_LOG_LEVEL` filtert die Einträge von ERiC (`trace`, `debug`, `info`, `warn`, `error`); `warn` behält
seine Fehler, etwa Prüfergebnisse, und lässt die Aufrufverfolgung weg. Ist `ERIC_LOG_DIR` gesetzt, schreibt ERiC
stattdessen sein eigenes `eric.log` in dieses Verzeichnis, und keine ERiC-Einträge erreichen stdout.

## API

Der Vertrag ist [`api/openapi.yaml`](api/openapi.yaml), auch unter `GET /openapi.yaml` ausgeliefert. `GET /healthz`
antwortet mit 204, sobald ERiC geladen ist.

`POST /process` prüft einen vollständigen ELSTER-XML-Datensatz, druckt ihn auf Wunsch und sendet ihn:

```bash
curl -s localhost:8080/process -H 'Content-Type: application/json' -d @- <<EOF
{
  "dataTypeVersion": "UStVA_2026",
  "xml": $(jq -Rs . < ustva.xml),
  "pdf": true,
  "send": { "certificate": "$(base64 -w0 < certificate.pfx)", "pin": "123456" }
}
EOF
```

Die Antwort enthält den Rückgabecode von ERiC (`ok`, `code`, `message`), sein Ergebnis-XML (Prüfergebnisse,
Transferticket) und, nach dem Senden, die Antwort des Servers der Finanzverwaltung. Die Formate der Datensätze sind
im ELSTER-Entwicklerbereich dokumentiert.

Dazu die Hilfsfunktionen von ERiC, beantwortet als JSON:

| Endpunkt                                      | Was er tut                                                                          |
|-----------------------------------------------|-------------------------------------------------------------------------------------|
| `GET /version`                                | Version von eric-rest, sein Paket und die Versionen der geladenen ERiC-Bibliotheken |
| `POST /check`                                 | prüft Steuernummer, Finanzamtsnummer, Steuer-ID, W-IdNr, IBAN, BIC oder EW-Az       |
| `POST /tax-numbers`                           | wandelt eine Steuernummer zwischen ELSTERs 13 Stellen und dem Bescheidformat um     |
| `GET /tax-offices/states`                     | die Finanzamtsnummern der Länder                                                    |
| `GET /tax-offices?state=28` oder `?test=true` | die Finanzämter eines Landes oder die Testfinanzämter                               |
| `GET /tax-offices/{number}`                   | Anschriften, Kontakte, Bankverbindungen und Öffnungszeiten eines Finanzamts         |
| `GET /selection-lists/{dataTypeVersion}`      | die Auswahllisten der offenen Aufzählungsfelder einer Datenart                      |
| `POST /certificate`                           | die Eigenschaften eines Zertifikats; sagt auch, ob die PIN stimmt                   |
| `POST /decrypt`                               | entschlüsselt Daten, die mit der ElsterDatenabholung geholt wurden                  |

`/process` und `/selection-lists` kennen nur die Formulare des laufenden [Pakets](#pakete).

```bash
curl -s localhost:8080/tax-numbers -H 'Content-Type: application/json' -d '{"notice":"181/815/08155","state":"91"}'
# {"elster":"9181081508155","notice":"181/815/08155"}
```

Lehnt ERiC die Eingabe ab, ist die Antwort ein `422` mit dem Rückgabecode und dem Text von ERiC.

## Pakete

Die ERiC-Plugins für alle Formulare und Steuerjahre kommen auf etwa 1,4 GB. Jedes Paket enthält `libericapi`, seine
Abhängigkeiten, `commonData` und die Plugins für seine Formulare. Jedes Paket baut auf dem vorigen auf. Die Größen
gelten entpackt, die ERiC-Bibliotheken eingeschlossen.

Die Formulare, die ERiC pro Steuerjahr mitbringt, reichen bis 2016 zurück. Die `-slim`-Variante eines Pakets behält
sie nur ab 2025, genug für aktuelle Erklärungen und Umsatzsteuer-Voranmeldungen; für ältere Jahre und Korrekturen
nimm die volle Variante.

| Paket            | Fügt hinzu                                                                                              | Größe  | `-slim` |
|------------------|---------------------------------------------------------------------------------------------------------|--------|---------|
| `private`        | Einkommensteuer (`ESt`), Datenabholung und Bescheiddaten, `Vollmachten`, `Einspruch`, `ElsterNachricht` | 200 MB | 90 MB   |
| `small-business` | Umsatzsteuer (`UStVA`, `USt`), `EUER`, Gewerbesteuer (`GewSt`), `ZMDO`                                  | 450 MB | 140 MB  |
| `company`        | Körperschaftsteuer (`KSt`, `KStZ`, `GewStZ`), E-Bilanz (`Bilanz`), `FEIN`, `LStA`, `KapEStA`            | 1,1 GB | 390 MB  |
| `full`           | alle übrigen Plugins                                                                                    | 1,5 GB | 600 MB  |

Images heißen `<version>-<variante>`, `<major>.<minor>-<variante>`, `<major>-<variante>` und `<variante>`, wobei die
Variante ein Paket mit oder ohne `-slim` ist. Die reinen Versions-Tags und `latest` sind `small-business`;
`<version>-slim` und `slim` sind `small-business-slim`. `<variante>`, `latest` und `slim` folgen der neuesten
Major-Version; wer `<major>-<variante>` festlegt, bekommt jedes kompatible Update und nichts, was bricht.
`GET /version` nennt die Variante. Ein eigenes Image bauen:

```bash
docker buildx build --build-arg ERIC_PACKAGE=company --build-arg ERIC_SLIM=true -t eric-rest .
docker buildx build --build-arg ERIC_PLUGINS="UStVA_* ESt_*" --build-arg ERIC_SLIM=true --build-arg ERIC_FROM_YEAR=2024 -t eric-rest .
```

ERiC gibt es nur für x86-64. Das `arm64`-Image führt das amd64-Binary im Container unter dem User-Mode-Emulator von
qemu aus, neben einem amd64-glibc-Root; der Host braucht keine binfmt-Einrichtung. Das ist langsamer, aber schnell
genug zum Prüfen und Senden von Erklärungen.

## ERiC aktualisieren

Die Steuerverwaltung hebt jedes Frühjahr die Mindestversion von ERiC an; ältere Versionen können dann nicht mehr
senden. Neue Formulare für das kommende Jahr kommen mit dem Herbst-Release. Für ein neues ERiC setzt du
`ERIC_VERSION`, `ERIC_RELEASE` und `ERIC_SHA256` oben im [`Dockerfile`](Dockerfile) und schneidest ein Release. Sind
die Erklärungen eines Steuerjahrs erledigt, wird `ERIC_FROM_YEAR`, das erste Jahr der `-slim`-Varianten, um eins
erhöht.

## Versionen

eric-rest folgt Semantic Versioning und bleibt innerhalb einer Major-Version abwärtskompatibel; was das umfasst,
steht in [VERSIONING.md](VERSIONING.md). Zu jeder Major-Version gibt es eine `UPGRADING-X.0.md`, die sagt, was zu
ändern ist. Gepflegt: `1.x`.

## Entwicklung

```bash
go test ./...
golangci-lint run
go generate ./...   # nach Änderungen an api/openapi.yaml
docker buildx build --target bundle --output type=local,dest=dist .
```

Die Projektseite liegt in [`site/`](site), die deutsche Fassung in `site/de/`; der `pages`-Workflow veröffentlicht
sie mit der API-Referenz, die aus `api/openapi.yaml` erzeugt wird.

Beiträge sind willkommen, Issues gern auch auf Deutsch; siehe [CONTRIBUTING.md](CONTRIBUTING.md), und
[SECURITY.md](SECURITY.md) zum Melden von Sicherheitslücken. Was sich in jedem Release geändert hat, steht in
[CHANGELOG.md](CHANGELOG.md).

Releases baut GitHub Actions aus einem `v*`-Tag: ein Tarball und ein Multi-Arch-Image auf
`ghcr.io/siemendev/eric-rest` für jedes Paket, mit und ohne `-slim`, jeweils mit Build-Provenance-Attestierung, die
Images zusätzlich mit SBOM. Wie ein Release geschnitten wird, steht in [RELEASING.md](RELEASING.md).

## Lizenz

Der Code von eric-rest steht unter der MIT-Lizenz ([LICENSE](LICENSE)). ERiC gehört nicht zu dieser Lizenz; siehe
oben und [NOTICE](NOTICE). eric-rest ist weder mit der Steuerverwaltung verbunden noch von ihr unterstützt.
