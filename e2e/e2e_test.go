//go:build e2e

// Package e2e runs against a running eric-rest with real ERiC and, for /data-sets/send, ELSTER's servers. See
// README.md in this directory.
package e2e

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	certificateFile = "testdata/test-softidnr-pse.pfx"
	certificatePIN  = "123456"
	testTaxOffice   = "9198"
	testTaxNumber   = "9198011310010"
)

var (
	baseURL        = strings.TrimSuffix(env("ERIC_E2E_URL", "http://localhost:8080"), "/")
	manufacturerID = os.Getenv("ERIC_E2E_MANUFACTURER_ID")
	client         = &http.Client{Timeout: 3 * time.Minute}
)

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// anmeldung is a pre-return for one of ELSTER's test tax offices. Its TransferHeader carries ERiC's sample
// manufacturer ID, which the service has to replace with its own, in the TransferHeader and in Kz09.
func anmeldung(t *testing.T, datenArt string, testmerker bool, steuerfall string) string {
	t.Helper()
	if manufacturerID == "" {
		t.Skip("ERIC_E2E_MANUFACTURER_ID is not set")
	}
	marker := "<Testmerker>700000004</Testmerker>"
	if !testmerker {
		marker = ""
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<Elster xmlns="http://www.elster.de/elsterxml/schema/v11">
  <TransferHeader version="11">
    <Verfahren>ElsterAnmeldung</Verfahren>
    <DatenArt>%s</DatenArt>
    <Vorgang>send-Auth</Vorgang>
    %s
    <HerstellerID>74931</HerstellerID>
    <DatenLieferant>eric-rest e2e</DatenLieferant>
    <Datei>
      <Verschluesselung>CMSEncryptedData</Verschluesselung>
      <Kompression>GZIP</Kompression>
      <TransportSchluessel/>
    </Datei>
  </TransferHeader>
  <DatenTeil>
    <Nutzdatenblock>
      <NutzdatenHeader version="11">
        <NutzdatenTicket>1</NutzdatenTicket>
        <Empfaenger id="F">%s</Empfaenger>
      </NutzdatenHeader>
      <Nutzdaten>
        <Anmeldungssteuern xmlns="http://finkonsens.de/elster/elsteranmeldung/%s/v2026" version="2026">
          <Erstellungsdatum>%s</Erstellungsdatum>
          <DatenLieferant>
            <Name>eric-rest e2e</Name>
            <Strasse>Teststr. 1</Strasse>
            <PLZ>93047</PLZ>
            <Ort>Regensburg</Ort>
          </DatenLieferant>
          <Steuerfall>
            %s
          </Steuerfall>
        </Anmeldungssteuern>
      </Nutzdaten>
    </Nutzdatenblock>
  </DatenTeil>
</Elster>`, datenArt, marker, testTaxOffice, strings.ToLower(datenArt), time.Now().Format("20060102"), steuerfall)
}

// ustva carries ERiC's sample manufacturer ID in Kz09 too, with an adviser's details behind it.
func ustva(t *testing.T, testmerker bool) string {
	return anmeldung(t, "UStVA", testmerker, `<Umsatzsteuervoranmeldung>
              <Jahr>2026</Jahr>
              <Zeitraum>11</Zeitraum>
              <Steuernummer>`+testTaxNumber+`</Steuernummer>
              <Kz09>74931*Erika Muster*Steuerberaterin*0941*123456*Muster GmbH</Kz09>
              <Kz81>1000</Kz81>
              <Kz83>190.00</Kz83>
            </Umsatzsteuervoranmeldung>`)
}

func certificate(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(certificateFile)
	if err != nil {
		t.Fatalf("%v; export it with: docker buildx build --target testdata --output type=local,dest=e2e/testdata .", err)
	}
	return base64.StdEncoding.EncodeToString(b)
}

type response struct {
	status int
	header http.Header
	body   []byte
}

func (r response) json(t *testing.T) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(r.body, &v); err != nil {
		t.Fatalf("%d %s: %v", r.status, r.body, err)
	}
	return v
}

func (r response) list(t *testing.T) []map[string]any {
	t.Helper()
	var v []map[string]any
	if err := json.Unmarshal(r.body, &v); err != nil {
		t.Fatalf("%d %s: %v", r.status, r.body, err)
	}
	return v
}

func (r response) want(t *testing.T, status int) response {
	t.Helper()
	if r.status != status {
		t.Fatalf("status %d, want %d: %s", r.status, status, r.body)
	}
	return r
}

func call(t *testing.T, method, path string, body any) response {
	t.Helper()
	var in io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		in = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, baseURL+path, in)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token := os.Getenv("ERIC_E2E_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response{res.StatusCode, res.Header, b}
}

func problem(t *testing.T, r response, status int, kind string) map[string]any {
	t.Helper()
	p := r.want(t, status).json(t)
	if p["type"] != "https://github.com/siemendev/eric-rest#"+kind {
		t.Fatalf("type %v, want %s: %s", p["type"], kind, r.body)
	}
	return p
}

func numbers(entries []map[string]any) []string {
	var out []string
	for _, e := range entries {
		out = append(out, fmt.Sprint(e["number"]))
	}
	return out
}

func TestHealth(t *testing.T) {
	call(t, http.MethodGet, "/healthz", nil).want(t, http.StatusNoContent)
}

func TestVersion(t *testing.T) {
	v := call(t, http.MethodGet, "/version", nil).want(t, http.StatusOK).json(t)
	if v["service"] == "" || v["package"] == "" {
		t.Errorf("service or package missing: %v", v)
	}
	libs, _ := v["libraries"].([]any)
	for _, l := range libs {
		if l.(map[string]any)["name"] == "libericapi.so" {
			return
		}
	}
	t.Errorf("libericapi.so not among the libraries: %v", libs)
}

func TestOpenAPI(t *testing.T) {
	r := call(t, http.MethodGet, "/openapi.yaml", nil).want(t, http.StatusOK)
	if !bytes.HasPrefix(r.body, []byte("openapi:")) {
		t.Errorf("not an OpenAPI document: %.80s", r.body)
	}
	if spec := call(t, http.MethodGet, "/openapi.json", nil).want(t, http.StatusOK).json(t); spec["paths"] == nil {
		t.Error("no paths in /openapi.json")
	}
}

func TestRequestID(t *testing.T) {
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, baseURL+"/healthz", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Request-ID", "e2e-request-1")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if got := res.Header.Get("X-Request-ID"); got != "e2e-request-1" {
		t.Errorf("X-Request-ID %q", got)
	}
}

func TestIdentifiers(t *testing.T) {
	for _, c := range []struct {
		kind, value string
		valid       bool
	}{
		{"taxNumber", testTaxNumber, true},
		{"taxNumber", "9198011310011", false},
		{"taxOfficeNumber", "9181", true},
		{"iban", "DE02120300000000202051", true},
		{"iban", "DE02120300000000202052", false},
	} {
		t.Run(c.kind+" "+c.value, func(t *testing.T) {
			r := call(t, http.MethodPost, "/identifiers/check", map[string]string{"kind": c.kind, "value": c.value})
			got := r.want(t, http.StatusOK).json(t)
			if got["valid"] != c.valid {
				t.Errorf("valid %v, want %v: %s", got["valid"], c.valid, r.body)
			}
			if !c.valid && got["code"] == nil {
				t.Errorf("no ERiC code for an invalid value: %s", r.body)
			}
		})
	}
}

func TestTaxNumberConvert(t *testing.T) {
	got := call(t, http.MethodPost, "/tax-numbers/convert", map[string]string{"notice": "181/815/08155", "state": "91"}).
		want(t, http.StatusOK).json(t)
	if got["elster"] != "9181081508155" || got["notice"] != "181/815/08155" {
		t.Errorf("notice to ELSTER: %v", got)
	}
	got = call(t, http.MethodPost, "/tax-numbers/convert", map[string]string{"elster": "9181081508155"}).
		want(t, http.StatusOK).json(t)
	if got["notice"] != "181/815/08155" {
		t.Errorf("ELSTER to notice: %v", got)
	}
}

func TestTaxOffices(t *testing.T) {
	if states := numbers(call(t, http.MethodGet, "/states", nil).want(t, http.StatusOK).list(t)); !slices.Contains(states, "91") {
		t.Errorf("91 not among the states: %v", states)
	}
	if offices := numbers(call(t, http.MethodGet, "/states/91/tax-offices", nil).want(t, http.StatusOK).list(t)); !slices.Contains(offices, "9181") {
		t.Errorf("9181 not among state 91's tax offices: %v", offices)
	}
	if tests := numbers(call(t, http.MethodGet, "/test-tax-offices", nil).want(t, http.StatusOK).list(t)); !slices.Contains(tests, testTaxOffice) {
		t.Errorf("%s not among the test tax offices: %v", testTaxOffice, tests)
	}
	office := call(t, http.MethodGet, "/tax-offices/9181", nil).want(t, http.StatusOK).json(t)
	if office["name"] == "" || len(office["addresses"].([]any)) == 0 || len(office["bankAccounts"].([]any)) == 0 {
		t.Errorf("tax office 9181 incomplete: %v", office)
	}
	problem(t, call(t, http.MethodGet, "/tax-offices/"+testTaxOffice, nil), http.StatusNotFound, "error-no-data")
}

func TestSelectionLists(t *testing.T) {
	lists := call(t, http.MethodGet, "/data-types/ESt_2025/selection-lists", nil).want(t, http.StatusOK).list(t)
	if len(lists) == 0 || len(lists[0]["values"].([]any)) == 0 {
		t.Errorf("no selection lists for ESt_2025: %v", lists)
	}
	problem(t, call(t, http.MethodGet, "/data-types/UStVA_2026/selection-lists", nil), http.StatusNotFound, "error-no-data")
}

func TestCertificate(t *testing.T) {
	cert := certificate(t)
	got := call(t, http.MethodPost, "/certificates/inspect", map[string]string{"certificate": cert, "pin": certificatePIN}).
		want(t, http.StatusOK).json(t)
	sig, _ := got["signature"].(map[string]any)
	if sig["test"] != true || !strings.HasPrefix(fmt.Sprint(sig["subject"]), "CN=") {
		t.Errorf("signature key: %v", got)
	}
	p := problem(t, call(t, http.MethodPost, "/certificates/inspect", map[string]string{"certificate": cert, "pin": "000000"}),
		http.StatusUnprocessableEntity, "error-rejected")
	if p["code"] != float64(610201106) {
		t.Errorf("wrong PIN: %v", p)
	}
}

func TestDecryptRejectsGarbage(t *testing.T) {
	r := call(t, http.MethodPost, "/data-retrieval/decrypt",
		map[string]string{"certificate": certificate(t), "pin": certificatePIN, "data": "aGVsbG8="})
	problem(t, r, http.StatusUnprocessableEntity, "error-rejected")
}

func TestValidate(t *testing.T) {
	xml := ustva(t, true)
	got := call(t, http.MethodPost, "/data-sets/validate", map[string]any{"xml": xml, "pdf": true}).want(t, http.StatusOK).json(t)
	if got["code"] != float64(0) {
		t.Errorf("code %v", got["code"])
	}
	pdf, err := base64.StdEncoding.DecodeString(fmt.Sprint(got["pdf"]))
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Errorf("no PDF preview (%v), pdfError %v", err, got["pdfError"])
	}
}

func TestValidateNamesTheDataType(t *testing.T) {
	r := call(t, http.MethodPost, "/data-sets/validate", map[string]any{"xml": ustva(t, true), "dataTypeVersion": "UStVA_2026"})
	r.want(t, http.StatusOK)
	r = call(t, http.MethodPost, "/data-sets/validate", map[string]any{"xml": ustva(t, true), "dataTypeVersion": "UStVA_2025"})
	r.want(t, http.StatusBadRequest)
}

func TestValidateReportsFindings(t *testing.T) {
	xml := strings.Replace(ustva(t, true), "<Kz83>190.00</Kz83>", "<Kz83>190</Kz83>", 1)
	p := problem(t, call(t, http.MethodPost, "/data-sets/validate", map[string]any{"xml": xml}), http.StatusUnprocessableEntity, "error-rejected")
	findings, _ := p["findings"].([]any)
	if len(findings) == 0 || findings[0].(map[string]any)["severity"] != "error" {
		t.Errorf("no error finding: %v", p)
	}
}

func TestPrint(t *testing.T) {
	r := call(t, http.MethodPost, "/data-sets/print", map[string]any{"xml": ustva(t, true)}).want(t, http.StatusOK)
	if ct := r.header.Get("Content-Type"); ct != "application/pdf" || !bytes.HasPrefix(r.body, []byte("%PDF-")) {
		t.Errorf("%s, %.20q", ct, r.body)
	}
}

func TestSendGuardsRealReturns(t *testing.T) {
	cert := certificate(t)
	problem(t, call(t, http.MethodPost, "/data-sets/send", map[string]any{"xml": ustva(t, false), "certificate": cert, "pin": certificatePIN}),
		http.StatusBadRequest, "error-testmerker-missing")
	problem(t, call(t, http.MethodPost, "/data-sets/send", map[string]any{"xml": ustva(t, true), "certificate": cert, "pin": certificatePIN, "live": true}),
		http.StatusBadRequest, "error-testmerker-present")
}

// TestSend sends a test case to ELSTER: it passes only once ELSTER accepts the service's manufacturer ID.
func TestSend(t *testing.T) {
	r := call(t, http.MethodPost, "/data-sets/send", map[string]any{"xml": ustva(t, true), "certificate": certificate(t), "pin": certificatePIN, "pdf": true})
	if r.status == http.StatusUnprocessableEntity {
		p := r.json(t)
		server, _ := p["server"].(map[string]any)
		t.Fatalf("ELSTER turned the send down: %v (server %v %v, ticket %v)", p["detail"], server["code"], server["text"], p["ticket"])
	}
	got := r.want(t, http.StatusOK).json(t)
	if got["ticket"] == nil || got["serverResponse"] == nil {
		t.Errorf("no ticket or server response: %s", r.body)
	}
	if server, _ := got["server"].(map[string]any); server["code"] != "0" {
		t.Errorf("server %v", got["server"])
	}
	if !strings.Contains(fmt.Sprint(got["serverResponse"]), "<HerstellerID>"+manufacturerID+"</HerstellerID>") {
		t.Errorf("the server did not see manufacturer ID %s", manufacturerID)
	}
	pdf, err := base64.StdEncoding.DecodeString(fmt.Sprint(got["pdf"]))
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Errorf("no PDF (%v), pdfError %v", err, got["pdfError"])
	}
}

func TestKz09IsInsertedWhereMissing(t *testing.T) {
	xml := anmeldung(t, "UStVA", true, `<Dauerfristverlaengerung><Jahr>2026</Jahr><Steuernummer>`+testTaxNumber+`</Steuernummer></Dauerfristverlaengerung>`)
	call(t, http.MethodPost, "/data-sets/validate", map[string]any{"xml": xml}).want(t, http.StatusOK)
}

func TestLStA(t *testing.T) {
	v := call(t, http.MethodGet, "/version", nil).want(t, http.StatusOK)
	if !bytes.Contains(v.body, []byte(`"libchecklsta_2026.so"`)) {
		t.Skip("the instance has no LStA_2026; it comes with the company package")
	}
	xml := anmeldung(t, "LStA", true, `<Lohnsteueranmeldung>
              <Jahr>2026</Jahr>
              <Zeitraum>11</Zeitraum>
              <Steuernummer>`+testTaxNumber+`</Steuernummer>
              <Kz42_lfdJahr>100.00</Kz42_lfdJahr>
              <Kz42>100.00</Kz42>
              <Kz48>100.00</Kz48>
              <Kz49>0.00</Kz49>
              <Kz83>100.00</Kz83>
              <Kz86>1</Kz86>
            </Lohnsteueranmeldung>`)
	call(t, http.MethodPost, "/data-sets/validate", map[string]any{"xml": xml}).want(t, http.StatusOK)
}

func TestMetrics(t *testing.T) {
	body := string(call(t, http.MethodGet, "/metrics", nil).want(t, http.StatusOK).body)
	for _, m := range []string{"eric_rest_http_requests_total", "eric_rest_eric_calls_total"} {
		if !strings.Contains(body, m) {
			t.Errorf("%s missing", m)
		}
	}
}
