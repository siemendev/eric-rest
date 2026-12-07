package server

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/siemendev/eric-rest/api"
)

const sendBody = `{"dataTypeVersion":"UStVA_2026","xml":"` + withoutMarker + `","certificate":"Y2VydA==","pin":"123456","live":true}`

const sentResult = `<?xml version="1.0" encoding="UTF-8"?>
<EricBearbeiteVorgang xmlns="http://www.elster.de/EricXML/1.2/EricBearbeiteVorgang">
  <Erfolg>
    <Telenummer>NK9</Telenummer>
  </Erfolg>
</EricBearbeiteVorgang>`

const acceptedAnswer = `<?xml version="1.0" encoding="UTF-8"?>
<Elster xmlns="http://www.elster.de/elsterxml/schema/v11">
  <TransferHeader version="11">
    <Verfahren>ElsterAnmeldung</Verfahren>
    <DatenArt>UStVA</DatenArt>
    <Vorgang>send-Auth</Vorgang>
    <TransferTicket>
      eh18036z6wkeow6h785tf2taqgfgt8pz
    </TransferTicket>
    <HerstellerID>12345</HerstellerID>
    <DatenLieferant>Muster GmbH</DatenLieferant>
    <EingangsDatum>20260629182959</EingangsDatum>
    <Datei>
      <Verschluesselung>CMSEncryptedData</Verschluesselung>
      <Kompression>GZIP</Kompression>
      <TransportSchluessel/>
    </Datei>
    <RC>
      <Rueckgabe>
        <Code>0</Code>
        <Text>Daten wurden erfolgreich angenommen.</Text>
      </Rueckgabe>
      <Stack>
        <Code>0</Code>
        <Text>OK</Text>
      </Stack>
    </RC>
    <Zusatz>
      <ElsterInfo>Ihr Zertifikat läuft in 30 Tagen ab.</ElsterInfo>
    </Zusatz>
  </TransferHeader>
  <DatenTeil>
    <Nutzdatenblock>
      <NutzdatenHeader version="11">
        <NutzdatenTicket>1</NutzdatenTicket>
        <Empfaenger id="F">9198</Empfaenger>
        <RC>
          <Rueckgabe>
            <Code>0</Code>
            <Text>Verarbeitung fehlerfrei.</Text>
          </Rueckgabe>
        </RC>
      </NutzdatenHeader>
      <Nutzdaten/>
    </Nutzdatenblock>
  </DatenTeil>
</Elster>`

const findingsResult = `<?xml version="1.0" encoding="UTF-8"?>
<EricBearbeiteVorgang xmlns="http://www.elster.de/EricXML/1.1/EricBearbeiteVorgang">
  <FehlerRegelpruefung>
    <Nutzdatenticket>1</Nutzdatenticket>
    <Feldidentifikator>Kz81</Feldidentifikator>
    <LfdNrVordruck>1</LfdNrVordruck>
    <VordruckZeilennummer>20</VordruckZeilennummer>
    <RegelName>KZ81_Steuer</RegelName>
    <FachlicheFehlerId>100046</FachlicheFehlerId>
    <Text>Die Steuer zu Kennzahl 81 weicht zu stark vom Produkt aus Bemessungsgrundlage und Steuersatz ab.</Text>
  </FehlerRegelpruefung>
  <Hinweis>
    <Nutzdatenticket>1</Nutzdatenticket>
    <Feldidentifikator>/E10/Kind/Ang_Kind/E1000801</Feldidentifikator>
    <Mehrfachzeilenindex>2</Mehrfachzeilenindex>
    <LfdNrVordruck>0</LfdNrVordruck>
    <VordruckZeilennummer>4a</VordruckZeilennummer>
    <SemantischerIndex name="Person">PersonA</SemantischerIndex>
    <SemantischerIndex name="Kind">2</SemantischerIndex>
    <Untersachbereich>5</Untersachbereich>
    <PrivateKennnummer>kind-2-geburtsdatum</PrivateKennnummer>
    <RegelName>Hinweis_Kind</RegelName>
    <FachlicheHinweisId>9995</FachlicheHinweisId>
    <Text>Weitere Angaben können erforderlich sein.</Text>
  </Hinweis>
  <FehlerRegelpruefung>
    <Nutzdatenticket>1</Nutzdatenticket>
    <Text>Der Datensatz enthält keinen Zeitraum.</Text>
  </FehlerRegelpruefung>
</EricBearbeiteVorgang>`

const rejectedAnswer = `<?xml version="1.0" encoding="UTF-8"?>
<Elster xmlns="http://www.elster.de/elsterxml/schema/v11">
  <TransferHeader version="11">
    <Verfahren>ElsterAnmeldung</Verfahren>
    <DatenArt>UStVA</DatenArt>
    <Vorgang>send-Auth</Vorgang>
    <TransferTicket>et1227bo7pqisu04oysdw31e9waeov1f</TransferTicket>
    <HerstellerID>12345</HerstellerID>
    <DatenLieferant>Muster GmbH</DatenLieferant>
    <EingangsDatum>20260630091500</EingangsDatum>
    <Datei>
      <Verschluesselung>CMSEncryptedData</Verschluesselung>
      <Kompression>GZIP</Kompression>
    </Datei>
    <RC>
      <Rueckgabe>
        <Code>0</Code>
        <Text>Daten wurden erfolgreich angenommen.</Text>
      </Rueckgabe>
    </RC>
  </TransferHeader>
  <DatenTeil>
    <Nutzdatenblock>
      <NutzdatenHeader version="11">
        <NutzdatenTicket>1</NutzdatenTicket>
        <Empfaenger id="F">9198</Empfaenger>
        <RC>
          <Rueckgabe>
            <Code>371000013</Code>
            <Text>Die Steuernummer ist dem Finanzamt nicht bekannt.</Text>
          </Rueckgabe>
        </RC>
      </NutzdatenHeader>
      <Nutzdaten/>
    </Nutzdatenblock>
    <Nutzdatenblock>
      <NutzdatenHeader version="11">
        <NutzdatenTicket>2</NutzdatenTicket>
        <Empfaenger id="F">9198</Empfaenger>
      </NutzdatenHeader>
      <Nutzdaten/>
    </Nutzdatenblock>
  </DatenTeil>
</Elster>`

func ptr[T any](v T) *T { return &v }

// ran posts body to path and reads the answer, passed or rejected, as a DataSetResult.
func ran(t *testing.T, f *fakeERiC, path, body string, want int) (api.DataSetResult, string) {
	t.Helper()
	var log bytes.Buffer
	s := newServer(t, f)
	s.Log = slog.New(slog.NewTextHandler(&log, nil))
	status, _, out := request(t, s, http.MethodPost, path, strings.NewReader(body))
	if status != want {
		t.Fatalf("status %d, %v", status, out)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var res api.DataSetResult
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	return res, log.String()
}

func same(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		g, _ := json.MarshalIndent(got, "", "  ")
		w, _ := json.MarshalIndent(want, "", "  ")
		t.Errorf("%s:\ngot  %s\nwant %s", name, g, w)
	}
}

func TestSendShowsTicketAndServerAnswer(t *testing.T) {
	res, log := ran(t, &fakeERiC{result: sentResult, server: acceptedAnswer}, "/data-sets/send", sendBody, http.StatusOK)
	same(t, "ticket", res.Ticket, ptr("eh18036z6wkeow6h785tf2taqgfgt8pz"))
	same(t, "teleNumbers", res.TeleNumbers, &[]string{"NK9"})
	same(t, "server", res.Server, &api.ServerAnswer{
		Code:     ptr("0"),
		Text:     ptr("Daten wurden erfolgreich angenommen."),
		Received: ptr("20260629182959"),
		Info:     &[]string{"Ihr Zertifikat läuft in 30 Tagen ab."},
		Payloads: &[]api.PayloadAnswer{{PayloadTicket: ptr("1"), Code: ptr("0"), Text: ptr("Verarbeitung fehlerfrei.")}},
	})
	if res.Findings != nil || res.RegistrationReferences != nil {
		t.Errorf("unexpected fields: %+v", res)
	}
	if res.Result == nil || *res.Result != sentResult || res.ServerResponse == nil || *res.ServerResponse != acceptedAnswer {
		t.Error("raw XML is not passed on unchanged")
	}
	if strings.Contains(log, "level=WARN") {
		t.Errorf("warned: %s", log)
	}
}

func TestValidationFindingsAreListed(t *testing.T) {
	res, _ := ran(t, &fakeERiC{code: 610001002, result: findingsResult}, "/data-sets/validate", `{"dataTypeVersion":"UStVA_2026","xml":"`+withoutMarker+`"}`, http.StatusUnprocessableEntity)
	if res.Code != 610001002 {
		t.Fatalf("code %d", res.Code)
	}
	same(t, "findings", res.Findings, &[]api.Finding{
		{
			Severity:      api.FindingSeverityError,
			Text:          ptr("Die Steuer zu Kennzahl 81 weicht zu stark vom Produkt aus Bemessungsgrundlage und Steuersatz ab."),
			Id:            ptr("100046"),
			Rule:          ptr("KZ81_Steuer"),
			Field:         ptr("Kz81"),
			Form:          ptr(1),
			Line:          ptr("20"),
			PayloadTicket: ptr("1"),
		},
		{
			Severity:      api.FindingSeverityHint,
			Text:          ptr("Weitere Angaben können erforderlich sein."),
			Id:            ptr("9995"),
			Rule:          ptr("Hinweis_Kind"),
			Field:         ptr("/E10/Kind/Ang_Kind/E1000801"),
			Form:          ptr(0),
			Line:          ptr("4a"),
			Repetition:    ptr(2),
			Context:       &[]api.FindingContext{{Name: "Person", Value: "PersonA"}, {Name: "Kind", Value: "2"}},
			SubArea:       ptr("5"),
			Alias:         ptr("kind-2-geburtsdatum"),
			PayloadTicket: ptr("1"),
		},
		{
			Severity:      api.FindingSeverityError,
			Text:          ptr("Der Datensatz enthält keinen Zeitraum."),
			PayloadTicket: ptr("1"),
		},
	})
	if res.Ticket != nil || res.Server != nil || res.TeleNumbers != nil {
		t.Errorf("unexpected fields: %+v", res)
	}
}

func TestServerRejectionKeepsTicketAndCodes(t *testing.T) {
	res, _ := ran(t, &fakeERiC{code: 610101292, server: rejectedAnswer}, "/data-sets/send", sendBody, http.StatusUnprocessableEntity)
	same(t, "ticket", res.Ticket, ptr("et1227bo7pqisu04oysdw31e9waeov1f"))
	same(t, "server", res.Server, &api.ServerAnswer{
		Code:     ptr("0"),
		Text:     ptr("Daten wurden erfolgreich angenommen."),
		Received: ptr("20260630091500"),
		Payloads: &[]api.PayloadAnswer{{
			PayloadTicket: ptr("1"),
			Code:          ptr("371000013"),
			Text:          ptr("Die Steuernummer ist dem Finanzamt nicht bekannt."),
		}},
	})
}

func TestUnreadableXMLIsPassedOnAndLogged(t *testing.T) {
	cases := []struct{ name, result, server, warning string }{
		{"broken result", "<EricBearbeiteVorgang><Erfolg>", "", "msg=\"result unreadable\""},
		{"unknown result", "<Something/>", "", "msg=\"result unreadable\""},
		{"broken server response", sentResult, "<Elster><TransferHeader>", "msg=\"server response unreadable\""},
		{"unknown server response", sentResult, "not xml at all", "msg=\"server response unreadable\""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, log := ran(t, &fakeERiC{result: c.result, server: c.server}, "/data-sets/send", sendBody, http.StatusOK)
			if res.Result == nil || *res.Result != c.result {
				t.Errorf("result %v", res.Result)
			}
			if c.server != "" && (res.ServerResponse == nil || *res.ServerResponse != c.server) {
				t.Errorf("serverResponse %v", res.ServerResponse)
			}
			if res.Ticket != nil || res.Server != nil || res.Findings != nil {
				t.Errorf("unexpected fields: %+v", res)
			}
			if !strings.Contains(log, "level=WARN "+c.warning) {
				t.Errorf("no warning: %s", log)
			}
		})
	}
}
