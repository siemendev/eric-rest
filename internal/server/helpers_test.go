package server

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/siemendev/eric-rest/internal/eric"
)

func call(t *testing.T, f *fakeERiC, method, path, body string) (int, any) {
	t.Helper()
	srv := httptest.NewServer((&Server{ERiC: f, ManufacturerID: "12345", ServiceVersion: "v1.2.3", Package: "small-business", TmpDir: t.TempDir(), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).Handler())
	defer srv.Close()
	req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(requestIDHeader, "req-1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func jsonOf(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func expect(t *testing.T, gotStatus int, got any, wantStatus int, want string) {
	t.Helper()
	if gotStatus != wantStatus || !reflect.DeepEqual(got, jsonOf(t, want)) {
		b, _ := json.Marshal(got)
		t.Fatalf("got %d %s\nwant %d %s", gotStatus, b, wantStatus, want)
	}
}

func TestVersion(t *testing.T) {
	f := &fakeERiC{out: map[string]string{"Version": `<?xml version="1.0" encoding="UTF-8"?>
<EricVersion xmlns="http://www.elster.de/EricXML/1.0/EricVersion">
	<Bibliothek><Name>libericapi.so</Name><Produktversion>45, 2, 4, 0</Produktversion><Dateiversion>2026, 45, 2, 4</Dateiversion></Bibliothek>
</EricVersion>`}}
	status, out := call(t, f, "GET", "/version", "")
	expect(t, status, out, 200, `{"service":"v1.2.3","package":"small-business","libraries":[{"name":"libericapi.so","productVersion":"45.2.4.0","fileVersion":"2026.45.2.4"}]}`)
}

func TestCheck(t *testing.T) {
	f := &fakeERiC{}
	status, out := call(t, f, "POST", "/check", `{"kind":"iban","value":" DE02120300000000202051 "}`)
	expect(t, status, out, 200, `{"valid":true}`)
	if want := []string{"Check 4 DE02120300000000202051"}; !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls %v", f.calls)
	}

	f = &fakeERiC{err: &eric.Error{Code: 610001034, Message: "Ungültige Steuernummer."}}
	status, out = call(t, f, "POST", "/check", `{"kind":"taxNumber","value":"9181081508156"}`)
	expect(t, status, out, 200, `{"valid":false,"code":610001034,"message":"Ungültige Steuernummer."}`)

	status, _ = call(t, &fakeERiC{}, "POST", "/check", `{"kind":"vat","value":"x"}`)
	if status != 400 {
		t.Fatalf("unknown kind: %d", status)
	}
}

func TestCheckWithoutCommonDataIsTheServicesFault(t *testing.T) {
	f := &fakeERiC{err: &eric.Error{Code: codeCommonDataMissing, Message: "commonData fehlt"}}
	status, _ := call(t, f, "POST", "/check", `{"kind":"iban","value":"DE02120300000000202051"}`)
	if status != 500 {
		t.Fatalf("status %d", status)
	}
}

func TestTaxNumber(t *testing.T) {
	f := &fakeERiC{out: map[string]string{"ElsterTaxNumber": "9181081508155", "FormatTaxNumber": "181/815/08155"}}
	status, out := call(t, f, "POST", "/tax-numbers", `{"notice":"181/815/08155","taxOffice":"9181"}`)
	expect(t, status, out, 200, `{"elster":"9181081508155","notice":"181/815/08155"}`)
	if want := []string{"ElsterTaxNumber 181/815/08155||9181", "FormatTaxNumber 9181081508155"}; !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls %v", f.calls)
	}

	f = &fakeERiC{out: map[string]string{"FormatTaxNumber": "181/815/08155"}}
	status, out = call(t, f, "POST", "/tax-numbers", `{"elster":"9181081508155"}`)
	expect(t, status, out, 200, `{"elster":"9181081508155","notice":"181/815/08155"}`)
	if want := []string{"Check 0 9181081508155", "FormatTaxNumber 9181081508155"}; !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls %v", f.calls)
	}

	f = &fakeERiC{err: &eric.Error{Code: 610001034, Message: "Ungültige Steuernummer."}}
	status, out = call(t, f, "POST", "/tax-numbers", `{"elster":"9181081508156"}`)
	expect(t, status, out, 422, `{"type":"https://github.com/siemendev/eric-rest#error-rejected","title":"ERiC rejected the input","status":422,
		"detail":"Ungültige Steuernummer.","requestId":"req-1","error":"Ungültige Steuernummer.","code":610001034}`)

	for _, body := range []string{`{}`, `{"notice":"181/815/08155"}`, `{"elster":"1","notice":"2","state":"91"}`, `{"elster":"9181081508155","state":"91"}`} {
		if status, _ := call(t, &fakeERiC{}, "POST", "/tax-numbers", body); status != 400 {
			t.Errorf("%s: %d", body, status)
		}
	}
}

func TestTaxOffices(t *testing.T) {
	f := &fakeERiC{out: map[string]string{
		"TaxOfficeStates": `<EricHoleFinanzamtLandNummern xmlns="http://www.elster.de/EricXML/1.0/EricHoleFinanzamtLandNummern"><FinanzamtLand><FinanzamtLandNummer>28</FinanzamtLandNummer><Name>Baden-Württemberg</Name></FinanzamtLand></EricHoleFinanzamtLandNummern>`,
		"TaxOffices":      `<EricHoleFinanzaemter xmlns="http://www.elster.de/EricXML/1.0/EricHoleFinanzaemter"><Finanzamt><BuFaNummer>2806</BuFaNummer><Name>Finanzamt Freiburg-Stadt</Name></Finanzamt></EricHoleFinanzaemter>`,
		"TestTaxOffices":  `<EricHoleTestfinanzaemter xmlns="http://www.elster.de/EricXML/1.0/EricHoleTestfinanzaemter"><Finanzamt><BuFaNummer>1096</BuFaNummer><Name>Testfinanzamt Saarland</Name></Finanzamt></EricHoleTestfinanzaemter>`,
	}}
	status, out := call(t, f, "GET", "/tax-offices/states", "")
	expect(t, status, out, 200, `[{"number":"28","name":"Baden-Württemberg"}]`)
	status, out = call(t, f, "GET", "/tax-offices?state=28", "")
	expect(t, status, out, 200, `[{"number":"2806","name":"Finanzamt Freiburg-Stadt"}]`)
	status, out = call(t, f, "GET", "/tax-offices?test=true", "")
	expect(t, status, out, 200, `[{"number":"1096","name":"Testfinanzamt Saarland"}]`)
	for _, q := range []string{"", "?test=false", "?state=28&test=true"} {
		if status, _ := call(t, f, "GET", "/tax-offices"+q, ""); status != 400 {
			t.Errorf("%q: %d", q, status)
		}
	}
}

func TestTaxOffice(t *testing.T) {
	f := &fakeERiC{out: map[string]string{"TaxOffice": `<?xml version="1.0" encoding="UTF-8"?>
<EricHoleFinanzamtsdaten xmlns="http://www.elster.de/EricXML/1.0/EricHoleFinanzamtsdaten" version="1">
<Finanzamtsdaten><BuFaNr>9181</BuFaNr><Name>München (181) Überschusseinkünfte</Name><AdresseListe><Adresse typ="Postfachadresse"><PLZ>80269</PLZ><Ort>München</Ort><Postfachnummer>1440</Postfachnummer></Adresse><Adresse typ="Hausanschrift"><PLZ>80335</PLZ><Ort>München</Ort><Strasse>Deroystr. 18</Strasse></Adresse></AdresseListe><KontaktListe><Kontakt><Bezeichnung>Tel</Bezeichnung><Inhalt>089 1252-0</Inhalt></Kontakt></KontaktListe><BankverbindungListe><Bankverbindung><IBAN>DE05700000000070001506</IBAN><BIC>MARKDEF1700</BIC><Finanzinstitut>DEUTSCHE BUNDESBANK</Finanzinstitut><Kontoinhaber>Freistaat Bayern</Kontoinhaber></Bankverbindung></BankverbindungListe><BemerkungListe><Bemerkung>Termin erforderlich.
</Bemerkung></BemerkungListe><OeffnungszeitListe><Oeffnungszeit>Mo 8-12</Oeffnungszeit></OeffnungszeitListe><Hauptstelle><BuFaNr>9143</BuFaNr><Name>München</Name></Hauptstelle></Finanzamtsdaten>
</EricHoleFinanzamtsdaten>`}}
	status, out := call(t, f, "GET", "/tax-offices/9181", "")
	expect(t, status, out, 200, `{"number":"9181","name":"München (181) Überschusseinkünfte",
		"addresses":[{"type":"Postfachadresse","postcode":"80269","city":"München","postBox":"1440"},{"type":"Hausanschrift","postcode":"80335","city":"München","street":"Deroystr. 18"}],
		"contacts":[{"label":"Tel","value":"089 1252-0"}],
		"bankAccounts":[{"iban":"DE05700000000070001506","bic":"MARKDEF1700","bank":"DEUTSCHE BUNDESBANK","holder":"Freistaat Bayern"}],
		"openingHours":["Mo 8-12"],"remarks":["Termin erforderlich."],"mainOffice":{"number":"9143","name":"München"}}`)

	f = &fakeERiC{err: &eric.Error{Code: codeNoData, Message: "Für den übergebenen Wert sind keine Daten vorhanden."}}
	if status, _ := call(t, f, "GET", "/tax-offices/1096", ""); status != 404 {
		t.Fatalf("test office: %d", status)
	}
}

func TestSelectionLists(t *testing.T) {
	f := &fakeERiC{out: map[string]string{"SelectionLists": `<EricGetAuswahlListen xmlns="http://www.elster.de/EricXML/1.0/EricGetAuswahlListen"><AuswahlListe><Feldkennung>0104110</Feldkennung><ListenElement>Elterngeld</ListenElement><ListenElement>Krankengeld</ListenElement></AuswahlListe></EricGetAuswahlListen>`}}
	status, out := call(t, f, "GET", "/selection-lists/ESt_2025?field=0104110", "")
	expect(t, status, out, 200, `[{"field":"0104110","values":["Elterngeld","Krankengeld"]}]`)
	if f.calls[0] != "SelectionLists ESt_2025|0104110" {
		t.Fatalf("calls %v", f.calls)
	}

	f = &fakeERiC{err: &eric.Error{Code: codeNoData, Message: "keine Daten"}}
	if status, _ := call(t, f, "GET", "/selection-lists/UStVA_2026", ""); status != 404 {
		t.Fatalf("no lists: %d", status)
	}
}

func TestCertificate(t *testing.T) {
	f := &fakeERiC{out: map[string]string{"CertificateDetails": `<EricHoleZertifikatEigenschaften xmlns="http://www.elster.de/EricXML/2.0/EricHoleZertifikatEigenschaften">
	<Signaturzertifikateigenschaften>
		<AusgestelltAm>20250710092307Z</AusgestelltAm>
		<GueltigBis>280710092307Z</GueltigBis>
		<Signaturalgorithmus>rsassaPss(1.2.840.113549.1.1.10)</Signaturalgorithmus>
		<PublicKeyMD5>629893D698E33083F7F6A25DC678AFC6</PublicKeyMD5>
		<PublicKeySHA1>6FE74B309F8413D000D1E79052332DDA9227AAE6</PublicKeySHA1>
		<PublicKeyBitLength>3072</PublicKeyBitLength>
		<Issuer><Info><Name>CN</Name><Wert>ElsterIdNrSoftTestCA</Wert></Info><Info><Name>O</Name><Wert>Elster</Wert></Info></Issuer>
		<Subjekt><Info><Name>CN</Name><Wert>1005578570</Wert></Info></Subjekt>
		<Identifikationsmerkmaltyp>Identifikationsnummer</Identifikationsmerkmaltyp>
		<Registrierertyp>Person</Registrierertyp>
		<Verifikationsart>Postweg</Verifikationsart>
		<TokenTyp>Software</TokenTyp>
		<Testzertifikat>true</Testzertifikat>
	</Signaturzertifikateigenschaften>
</EricHoleZertifikatEigenschaften>`}}
	status, out := call(t, f, "POST", "/certificate", `{"certificate":"cGZ4","pin":"123456"}`)
	expect(t, status, out, 200, `{"signature":{"issuedAt":"2025-07-10T09:23:07Z","validUntil":"2028-07-10T09:23:07Z",
		"signatureAlgorithm":"rsassaPss(1.2.840.113549.1.1.10)","publicKeyMd5":"629893D698E33083F7F6A25DC678AFC6",
		"publicKeySha1":"6FE74B309F8413D000D1E79052332DDA9227AAE6","publicKeyBits":3072,
		"issuer":"CN=ElsterIdNrSoftTestCA, O=Elster","subject":"CN=1005578570","idType":"Identifikationsnummer",
		"registrantType":"Person","verification":"Postweg","tokenType":"Software","test":true}}`)
	if f.calls[0] != "CertificateDetails pfx|123456" {
		t.Fatalf("calls %v", f.calls)
	}

	f = &fakeERiC{err: &eric.Error{Code: 610201106, Message: "falsche PIN"}}
	status, out = call(t, f, "POST", "/certificate", `{"certificate":"cGZ4","pin":"000000"}`)
	expect(t, status, out, 422, `{"type":"https://github.com/siemendev/eric-rest#error-rejected","title":"ERiC rejected the input","status":422,
		"detail":"falsche PIN","requestId":"req-1","error":"falsche PIN","code":610201106}`)

	if status, _ := call(t, &fakeERiC{}, "POST", "/certificate", `{"certificate":"","pin":"1"}`); status != 400 {
		t.Fatalf("no certificate: %d", status)
	}
}

func TestDecrypt(t *testing.T) {
	f := &fakeERiC{out: map[string]string{"Decode": "%PDF-1.7\x00\xff"}}
	status, out := call(t, f, "POST", "/decrypt", `{"certificate":"cGZ4","pin":"123456","data":"MIIB"}`)
	expect(t, status, out, 200, `{"data":"`+base64.StdEncoding.EncodeToString([]byte("%PDF-1.7\x00\xff"))+`"}`)
	if f.calls[0] != "Decode pfx|123456|MIIB" {
		t.Fatalf("calls %v", f.calls)
	}
	if status, _ := call(t, &fakeERiC{}, "POST", "/decrypt", `{"certificate":"cGZ4","pin":"1","data":" "}`); status != 400 {
		t.Fatalf("no data: %d", status)
	}
}
