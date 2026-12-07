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
- Von Haus aus sicher. Ein Datensatz ohne `Testmerker` (eine echte Erklärung) wird nur mit `live: true` gesendet.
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

| Flag                  | Umgebung                 | Standard                                    |
|-----------------------|--------------------------|---------------------------------------------|
| `--manufacturer-id`   | `ERIC_MANUFACTURER_ID`   | Pflicht, fünf Ziffern                       |
| `--listen`            | `ERIC_LISTEN`            | `:8080`                                     |
| `--lib-dir`           | `ERIC_LIB_DIR`           | `lib` neben dem Programm                    |
| `--log-level`         | `ERIC_LOG_LEVEL`         | `info`                                      |
| `--service-log-level` | `ERIC_SERVICE_LOG_LEVEL` | `info`                                      |
| `--log-dir`           | `ERIC_LOG_DIR`           | nicht gesetzt                               |
| `--max-body`          | `ERIC_MAX_BODY`          | `32MB`                                      |
| `--api-tokens`        | `ERIC_API_TOKENS`        | nicht gesetzt; Bearer-Tokens, kommagetrennt |
| `--api-tokens-file`   | `ERIC_API_TOKENS_FILE`   | nicht gesetzt; ein Bearer-Token pro Zeile   |
| `--tls-cert`          | `ERIC_TLS_CERT`          | nicht gesetzt; PEM-Zertifikat für HTTPS     |
| `--tls-key`           | `ERIC_TLS_KEY`           | nicht gesetzt; sein privater PEM-Schlüssel  |
| `--tls-client-ca`     | `ERIC_TLS_CLIENT_CA`     | nicht gesetzt; PEM-Bündel der Client-CAs    |

`ERIC_REST_LISTEN`, der alte Name von `ERIC_LISTEN`, funktioniert weiter, ist aber veraltet: eric-rest warnt beim
Start, und der Name fällt mit 2.0 weg. Sind beide gesetzt, gewinnt `ERIC_LISTEN`.

`--max-body` ist der größte Anfrage-Body, den eric-rest annimmt, in Bytes oder mit `KB`, `MB` oder `GB`
(Zweierpotenzen); ein größerer wird mit `413` beantwortet. Das XML reist JSON-escaped und das Zertifikat
base64-kodiert, ein Body ist also deutlich größer als der Datensatz; für sehr große E-Bilanz- oder KSt-Datensätze
das Limit erhöhen.

eric-rest schreibt JSON-Zeilen nach stdout, das Log von ERiC eingeschlossen. `logger` unterscheidet sie: `eric-rest`
für die Einträge des Dienstes, `eric` für die von ERiC, die dessen Level und, nach dem Start, seine `category`
tragen. Jedes hat sein eigenes Level:

- `ERIC_SERVICE_LOG_LEVEL` filtert die Einträge des Dienstes (`logger: eric-rest`): `debug`, `info`, `warn`,
  `error`. `debug` nimmt die Anfragen an `/healthz` und `/metrics` dazu; `warn` lässt das Access-Log weg.
- `ERIC_LOG_LEVEL` filtert die Einträge von ERiC (`logger: eric`): `trace`, `debug`, `info`, `warn`, `error`.
  `warn` behält seine Fehler, etwa Prüfergebnisse, und lässt die Aufrufverfolgung weg. Auf die Einträge des
  Dienstes wirkt es nicht.

Ist `ERIC_LOG_DIR` gesetzt, schreibt ERiC stattdessen sein eigenes `eric.log` in dieses Verzeichnis, und keine
ERiC-Einträge erreichen stdout.

Jede Anfrage bekommt einen `request`-Eintrag mit Methode, Pfad, Query, Status, Größe und Dauer; `/healthz` und
`/metrics` loggen auf Debug-Level, damit Probes und Scrapes nicht im Log landen. Bodies und Header von Anfragen und
Antworten werden nie geloggt.

### Absichern

Ab Werk hat eric-rest keine Authentifizierung: Jeder, der es erreicht, kann Datensätze unter der Hersteller-ID des
Betreibers senden, und es warnt beim Start davor. Betreib es in einem Netz, das nur seine Aufrufer erreichen, oder
schalte eines oder beides der folgenden ein. Dann ist alles außer `GET /healthz` geschützt, und eine Anfrage ohne
gültige Zugangsdaten bekommt ein `401`.

**API-Tokens.** Mit `ERIC_API_TOKENS` (kommagetrennt) oder `ERIC_API_TOKENS_FILE` (eines pro Zeile, für ein
eingebundenes Secret) braucht jede Anfrage `Authorization: Bearer <token>`. Mehrere Tokens gelten gleichzeitig, so
lässt sich ein Token ohne Ausfall wechseln: das neue hinzufügen, die Aufrufer umstellen, das alte entfernen. Tokens
brauchen mindestens 16 sichtbare ASCII-Zeichen ohne Leerzeichen; erzeugen lassen sie sich mit
`openssl rand -hex 32`. Mit einem leeren oder kürzeren startet eric-rest nicht. Umgebung oder Datei sind dem Flag
vorzuziehen, das in Prozesslisten auftaucht. Über reines HTTP reisen Tokens im Klartext, also mit TLS nutzen oder
hinter einem Proxy, der es terminiert.

```bash
curl -s localhost:8080/version -H "Authorization: Bearer $TOKEN"
```

**TLS.** Mit `ERIC_TLS_CERT` und `ERIC_TLS_KEY` (PEM-Dateien; das Zertifikat darf seine Kette enthalten) spricht
eric-rest nur HTTPS, TLS 1.2 oder neuer. Ändern sich die Dateien, liest es sie neu ein, ein erneuertes Zertifikat
braucht also keinen Neustart; den Schlüssel zusammen mit dem Zertifikat tauschen, denn ein unpassendes Paar wird
ignoriert, bis beide zusammenpassen.

**Client-Zertifikate (Mutual TLS).** Mit `ERIC_TLS_CLIENT_CA`, einem PEM-Bündel, braucht jede Anfrage ein
Client-Zertifikat, das eine dieser CAs signiert hat; es setzt `ERIC_TLS_CERT` und `ERIC_TLS_KEY` voraus. Ein
Zertifikat einer anderen CA scheitert am Handshake. Eine Verbindung ganz ohne Zertifikat kommt zwar zustande, bekommt
aber nur `GET /healthz`, Health-Probes brauchen also kein eigenes Zertifikat; alles andere antwortet `401`. Zusammen
mit Tokens braucht eine Anfrage beides.

## API

Der Vertrag ist [`api/openapi.yaml`](api/openapi.yaml), auch unter `GET /openapi.yaml` mit der laufenden Version
ausgeliefert, und als JSON unter `GET /openapi.json`. `GET /healthz` antwortet mit 204, sobald ERiC geladen ist.

`GET /metrics` liefert Prometheus-Metriken: `eric_rest_http_requests_total` und
`eric_rest_http_request_duration_seconds` nach Route (dem Muster des Endpunkts, etwa `/tax-offices/{number}`),
Methode und Status; `eric_rest_eric_calls_total` und `eric_rest_eric_call_duration_seconds` nach ERiC-Funktion, mit
dem Ergebnis `ok`, `rejected` (ERiC gab einen Fehlercode zurück), `failed` oder `cancelled`;
`eric_rest_eric_process_results_total` nach dem Rückgabecode von `/process` (`0` ist Erfolg); und die Warteschlange
von ERiC, das einen Aufruf nach dem anderen abarbeitet: `eric_rest_eric_queue_waiting`,
`eric_rest_eric_queue_running` und `eric_rest_eric_queue_wait_seconds`. Die Laufzeit- und Prozessmetriken von Go
kommen mit.

Ein Datensatz ist ein vollständiges ELSTER-XML-Dokument, TransferHeader und DatenTeil, als JSON-String gesendet.
Drei Routen nehmen einen entgegen:

| Endpunkt                   | Was er tut                                                                               |
|----------------------------|------------------------------------------------------------------------------------------|
| `POST /data-sets/validate` | prüft den Datensatz; mit `"pdf": true` druckt er ihn auch, als Vorschau                  |
| `POST /data-sets/print`    | prüft den Datensatz und antwortet mit dem PDF selbst (`application/pdf`), einer Vorschau |
| `POST /data-sets/send`     | prüft den Datensatz und sendet ihn ans Finanzamt                                         |

```bash
curl -s localhost:8080/data-sets/send -H 'Content-Type: application/json' -d @- <<EOF
{
  "xml": $(jq -Rs . < ustva.xml),
  "certificate": "$(base64 -w0 < certificate.pfx)",
  "pin": "123456",
  "pdf": true
}
EOF
```

`200` heißt: Der Datensatz hat die Prüfungen von ERiC bestanden und, wenn gesendet, hat der Server der
Finanzverwaltung ihn angenommen. Die Antwort enthält das Ergebnis-XML von ERiC (`result`), nach dem Senden das
Antwort-XML des Servers (`serverResponse`) und auf Wunsch das PDF. Was Clients aus dem XML am meisten brauchen, kommt
auch als JSON: Hinweise in `findings`, die Telenummer in `teleNumbers` und nach dem Senden das Transferticket in
`ticket` und die Rückgabecodes des Servers in `server`. Ist das PDF nicht lesbar, sagt das `pdfError`; der Datensatz
wurde trotzdem verarbeitet und gesendet. Lehnen ERiC oder der Server den Datensatz ab, ist die Antwort ein
[`422`](#fehler) mit denselben Feldern. Die Formate der Datensätze sind im ELSTER-Entwicklerbereich dokumentiert.

Ein Datensatz ohne `Testmerker` ist eine echte Erklärung: `/data-sets/send` sendet ihn nur mit `"live": true` und
lehnt `live` für einen Datensatz ab, der einen hat.

`dataTypeVersion`, der Name von ERiC für Datenart und Jahr wie `UStVA_2026`, darf fehlen: eric-rest liest ihn dann
aus dem Datensatz, aus `Verfahren` und `DatenArt` im TransferHeader und dem `version`-Attribut des
Nutzdaten-Wurzelelements, so wie die Datenartversionmatrix von ERiC sie benennt. Das deckt die Datenarten aller
Verfahren ab außer E-Bilanz (ihre Taxonomie steht nicht im XML), `IBANMeldung` und den Meldungen von `ElsterLohn2`;
die Jahreserklärungen ab dem Jahr, in dem sie auf die neue Nutzdatenstruktur umgestellt wurden (2019 bis 2021, je
nach Erklärung); UStVA und LStA ab 2021; und `KapEStInvStG` ab 2022. Ein Datensatz, den eric-rest nicht benennen
kann, braucht `dataTypeVersion`; ohne ist die Antwort `400`. Auf den `/data-sets`-Routen ist ein `dataTypeVersion`,
das dem Datensatz widerspricht, ebenfalls ein `400`; das veraltete `/process` reicht es wie bisher an ERiC weiter.

Dazu die Hilfsfunktionen von ERiC, beantwortet als JSON:

| Endpunkt                                            | Was er tut                                                                          |
|-----------------------------------------------------|-------------------------------------------------------------------------------------|
| `GET /version`                                      | Version von eric-rest, sein Paket und die Versionen der geladenen ERiC-Bibliotheken |
| `POST /identifiers/check`                           | prüft Steuernummer, Finanzamtsnummer, Steuer-ID, W-IdNr, IBAN, BIC oder EW-Az       |
| `POST /tax-numbers/convert`                         | wandelt eine Steuernummer zwischen ELSTERs 13 Stellen und dem Bescheidformat um     |
| `GET /states`                                       | die Finanzamtsnummern der Länder                                                    |
| `GET /states/{state}/tax-offices`                   | die Finanzämter eines Landes                                                        |
| `GET /test-tax-offices`                             | die Finanzämter für Testdatensätze                                                  |
| `GET /tax-offices/{number}`                         | Anschriften, Kontakte, Bankverbindungen und Öffnungszeiten eines Finanzamts         |
| `GET /data-types/{dataTypeVersion}/selection-lists` | die Auswahllisten der offenen Aufzählungsfelder einer Datenart                      |
| `POST /certificates/inspect`                        | die Eigenschaften eines Zertifikats; sagt auch, ob die PIN stimmt                   |
| `POST /data-retrieval/decrypt`                      | entschlüsselt Daten, die mit der ElsterDatenabholung geholt wurden                  |

Die `/data-sets`-Routen und die Auswahllisten kennen nur die Formulare des laufenden [Pakets](#pakete).

```bash
curl -s localhost:8080/tax-numbers/convert -H 'Content-Type: application/json' -d '{"notice":"181/815/08155","state":"91"}'
# {"elster":"9181081508155","notice":"181/815/08155"}
```

Jede Antwort trägt einen `X-Request-ID`-Header: den des Aufrufers, wenn er einen mit höchstens 128 Buchstaben,
Ziffern und `._:-` geschickt hat, sonst einen erzeugten. Jeder Log-Eintrag der Anfrage trägt ihn als `requestId`.

ERiC ist single-threaded, eine Instanz führt ihre ERiC-Aufrufe also nacheinander aus, in der Reihenfolge ihres
Eingangs. Ein Versand wartet auf die ELSTER-Server und hält jede Anfrage dahinter auf; um mehr gleichzeitig zu
schaffen, mehr Instanzen betreiben. Eine Anfrage, deren Client während des Wartens aufgibt, erreicht ERiC nie, ein
Versand ohne Aufrufer geht also nicht raus; das Access-Log zeigt sie mit Status `499`. Ein Aufruf, den ERiC schon
begonnen hat, läuft zu Ende.

Ohne [API-Tokens oder Client-Zertifikate](#absichern) kann jeder, der eric-rest erreicht, Datensätze unter der
Hersteller-ID des Betreibers senden.

### Veraltete Routen

Die Routen aus 1.0 funktionieren bis 2.0 weiter und antworten wie bisher. Jede Antwort trägt
`Deprecation: @1796601600` (das Datum, seit dem sie veraltet sind) und einen `Link`-Header mit
`rel="successor-version"`, der die neue Route nennt.

| Veraltet                                 | Stattdessen                                                                         |
|------------------------------------------|-------------------------------------------------------------------------------------|
| `POST /process`                          | `POST /data-sets/validate`, oder `POST /data-sets/send` mit den `send`-Feldern oben |
| `POST /check`                            | `POST /identifiers/check`                                                           |
| `POST /tax-numbers`                      | `POST /tax-numbers/convert`                                                         |
| `GET /tax-offices/states`                | `GET /states`                                                                       |
| `GET /tax-offices?state=28`              | `GET /states/28/tax-offices`                                                        |
| `GET /tax-offices?test=true`             | `GET /test-tax-offices`                                                             |
| `GET /selection-lists/{dataTypeVersion}` | `GET /data-types/{dataTypeVersion}/selection-lists`                                 |
| `POST /certificate`                      | `POST /certificates/inspect`                                                        |
| `POST /decrypt`                          | `POST /data-retrieval/decrypt`                                                      |

`/process` antwortet `200`, egal was ERiC sagt, mit `ok: false`, wenn es den Datensatz abgelehnt hat, wo die
`/data-sets`-Routen `422` antworten. `dataTypeVersion` ist auch bei `/process` optional.

### Fehler

Jede Fehlerantwort ist ein JSON-Objekt mit den Feldern aus [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457)
(Problem Details), dazu die ID der Anfrage und, wenn ERiC einen geliefert hat, sein Rückgabecode:

```json
{
  "type": "https://github.com/siemendev/eric-rest#error-rejected",
  "title": "ERiC rejected the input",
  "status": 422,
  "detail": "Ungültige Steuernummer.",
  "requestId": "3W4WGIZ4JOONEPD245TX5YCNL5",
  "error": "Ungültige Steuernummer.",
  "code": 610001034
}
```

Der Content-Type bleibt `application/json`. `error` wiederholt `detail` für ältere Clients; es ist veraltet und
fällt mit 2.0 weg. Einfache HTTP-Fehler (eine fehlerhafte Anfrage, ein unbekannter Endpunkt, ein Body über dem
Limit, ein Fehler des Dienstes selbst) haben den `type` `about:blank` und den HTTP-Statustext als `title`. Die
übrigen `type`-Werte verweisen auf die [englische README](README.md#errors):

- `error-rejected`, `422`: ERiC hat die Eingabe abgelehnt; `code` und `detail` sind sein Rückgabecode und Text. Auf
  den `/data-sets`-Routen trägt der Fehler auch, was ERiC und der Server zum Datensatz gesagt haben: `findings`,
  `result` und, nach einem abgelehnten Versand, `ticket`, `server` und `serverResponse`. Ein solcher Datensatz ist
  rausgegangen: das Ticket aufheben und den Datensatz korrigieren, bevor er erneut gesendet wird.
- `error-no-data`, `404`: ERiC hat keine Daten zum angefragten Finanzamt oder zu den Auswahllisten der Datenart.
- `error-testmerker-missing`, `400`: Der zu sendende Datensatz hat keinen Testmerker, aber `live` (`send.live` bei
  `/process`) ist nicht gesetzt; setzen, um eine echte Erklärung abzugeben.
- `error-testmerker-present`, `400`: `live` (`send.live` bei `/process`) ist gesetzt, aber der Datensatz hat noch
  einen Testmerker.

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
