package server

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/siemendev/eric-rest/api"
)

// ustva2026 is a data set that names its datenartVersion, UStVA_2026.
const ustva2026 = `<Elster xmlns="http://www.elster.de/elsterxml/schema/v11"><TransferHeader version="11"><Verfahren>ElsterAnmeldung</Verfahren><DatenArt>UStVA</DatenArt><Vorgang>send-Auth</Vorgang><Testmerker>700000004</Testmerker><DatenLieferant>x</DatenLieferant></TransferHeader><DatenTeil><Nutzdatenblock><NutzdatenHeader version="11"><NutzdatenTicket>1</NutzdatenTicket></NutzdatenHeader><Nutzdaten><Anmeldungssteuern xmlns="http://finkonsens.de/elster/elsteranmeldung/ustva/v2026" version="2026"><Erstellungsdatum>20260110</Erstellungsdatum></Anmeldungssteuern></Nutzdaten></Nutzdatenblock></DatenTeil></Elster>`

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// raw answers a request and returns the status, headers and body as they are.
func raw(t *testing.T, s *Server, method, path, body string) (int, http.Header, []byte) {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(requestIDHeader, "req-1")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w.Code, w.Header(), w.Body.Bytes()
}

func decoded(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	return m
}

func TestValidateDataSet(t *testing.T) {
	f := &fakeERiC{}
	status, _, b := raw(t, newServer(t, f), "POST", "/data-sets/validate", `{"dataTypeVersion":"UStVA_2026","xml":`+jsonString(withoutMarker)+`}`)
	out := decoded(t, b)
	if status != 200 || f.got.Send || f.cert != nil || f.got.DataTypeVersion != "UStVA_2026" {
		t.Fatalf("status %d out %v req %+v", status, out, f.got)
	}
	if out["code"] != float64(0) {
		t.Errorf("body %s", b)
	}
}

func TestValidateDataSetWithPreview(t *testing.T) {
	f := &fakeERiC{pdf: []byte("%PDF-1.7")}
	status, _, b := raw(t, newServer(t, f), "POST", "/data-sets/validate", `{"xml":`+jsonString(ustva2026)+`,"pdf":true}`)
	out := decoded(t, b)
	if status != 200 || out["pdf"] != "JVBERi0xLjc=" || f.got.PDFPath == "" || f.got.Send {
		t.Fatalf("status %d out %v req %+v", status, out, f.got)
	}
}

func TestValidationErrorsAre422WithFindings(t *testing.T) {
	f := &fakeERiC{code: 610001002, result: findingsResult}
	status, h, b := raw(t, newServer(t, f), "POST", "/data-sets/validate", `{"xml":`+jsonString(ustva2026)+`}`)
	if status != 422 || h.Get("Content-Type") != "application/problem+json" {
		t.Fatalf("status %d: %s", status, b)
	}
	var got api.RejectedDataSet
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Type != errRejected.uri || got.Title != errRejected.title || got.Status != 422 || got.Code == nil || *got.Code != 610001002 || got.RequestId != "req-1" || got.Detail == "" {
		t.Errorf("problem %s", b)
	}
	if got.Findings == nil || len(*got.Findings) != 3 || (*got.Findings)[0].Id == nil || *(*got.Findings)[0].Id != "100046" {
		t.Errorf("findings %s", b)
	}
	if got.Result == nil || *got.Result != findingsResult || got.Ticket != nil || got.Server != nil {
		t.Errorf("body %s", b)
	}
}

func sendBodyFor(xml, extra string) string {
	return `{"xml":` + jsonString(xml) + `,"certificate":"Y2VydA==","pin":"123456"` + extra + `}`
}

func TestSendDataSet(t *testing.T) {
	f := &fakeERiC{result: sentResult, server: acceptedAnswer}
	status, _, b := raw(t, newServer(t, f), "POST", "/data-sets/send", sendBodyFor(ustva2026, ""))
	if status != 200 {
		t.Fatalf("status %d: %s", status, b)
	}
	var got api.DataSetResult
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if !f.got.Send || string(f.cert.PKCS12) != "cert" || f.cert.PIN != "123456" || f.got.DataTypeVersion != "UStVA_2026" {
		t.Fatalf("request %+v cert %+v", f.got, f.cert)
	}
	same(t, "ticket", got.Ticket, ptr("eh18036z6wkeow6h785tf2taqgfgt8pz"))
	same(t, "teleNumbers", got.TeleNumbers, &[]string{"NK9"})
	if got.Server == nil || got.ServerResponse == nil || *got.ServerResponse != acceptedAnswer {
		t.Errorf("body %s", b)
	}
}

// A send the server turned down went out: its ticket and the server's answer must reach the caller.
func TestSendRejectedByTheServerKeepsTicketAndAnswer(t *testing.T) {
	f := &fakeERiC{code: 610101292, server: rejectedAnswer, result: sentResult}
	f.result = sentResult
	s := newServer(t, f)
	status, _, b := raw(t, s, "POST", "/data-sets/send", sendBodyFor(withoutMarker, `,"live":true,"dataTypeVersion":"UStVA_2026"`))
	if status != 422 {
		t.Fatalf("status %d: %s", status, b)
	}
	var got api.RejectedDataSet
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Type != errRejected.uri || got.Code == nil || *got.Code != 610101292 {
		t.Errorf("problem %s", b)
	}
	same(t, "ticket", got.Ticket, ptr("et1227bo7pqisu04oysdw31e9waeov1f"))
	same(t, "payloads", got.Server.Payloads, &[]api.PayloadAnswer{{
		PayloadTicket: ptr("1"),
		Code:          ptr("371000013"),
		Text:          ptr("Die Steuernummer ist dem Finanzamt nicht bekannt."),
	}})
	if got.ServerResponse == nil || *got.ServerResponse != rejectedAnswer || got.TeleNumbers == nil {
		t.Errorf("body %s", b)
	}
}

func TestSendDataSetTestmerker(t *testing.T) {
	cases := []struct {
		name, xml, extra string
		status           int
		typ              problemType
		detail           string
	}{
		{"test send", ustva2026, "", 200, problemType{}, ""},
		{"real send without live", withoutMarker, `,"dataTypeVersion":"UStVA_2026"`, 400, errNoTestmerker, "set live to file a real return"},
		{"real send with live", withoutMarker, `,"dataTypeVersion":"UStVA_2026","live":true`, 200, problemType{}, ""},
		{"live with test marker", ustva2026, `,"live":true`, 400, errLiveTestmerker, "live is set but"},
		{"no certificate", ustva2026, `,"certificate":""`, 400, problemType{}, "certificate are required"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeERiC{}
			body := sendBodyFor(c.xml, c.extra)
			if c.name == "no certificate" {
				body = `{"xml":` + jsonString(c.xml) + `,"certificate":"","pin":"1"}`
			}
			status, _, b := raw(t, newServer(t, f), "POST", "/data-sets/send", body)
			if status != c.status {
				t.Fatalf("status %d: %s", status, b)
			}
			if c.status != 200 {
				out := decoded(t, b)
				if c.typ.uri != "" && out["type"] != c.typ.uri {
					t.Errorf("type %v", out["type"])
				}
				if d, _ := out["detail"].(string); !strings.Contains(d, c.detail) {
					t.Errorf("detail %q", d)
				}
				if f.got != nil {
					t.Error("ERiC was called")
				}
			}
		})
	}
}

func TestPrintDataSet(t *testing.T) {
	f := &fakeERiC{pdf: []byte("%PDF-1.7 printed")}
	status, h, b := raw(t, newServer(t, f), "POST", "/data-sets/print", `{"xml":`+jsonString(ustva2026)+`}`)
	if status != 200 || string(b) != "%PDF-1.7 printed" {
		t.Fatalf("status %d: %q", status, b)
	}
	if h.Get("Content-Type") != "application/pdf" || h.Get("Content-Length") != "16" {
		t.Errorf("headers %v", h)
	}
	if f.got.Send || f.cert != nil || f.got.PDFPath == "" || f.got.DataTypeVersion != "UStVA_2026" {
		t.Errorf("request %+v", f.got)
	}
}

func TestPrintDataSetFailures(t *testing.T) {
	t.Run("invalid", func(t *testing.T) {
		f := &fakeERiC{code: 610001002, result: findingsResult}
		status, _, b := raw(t, newServer(t, f), "POST", "/data-sets/print", `{"xml":`+jsonString(ustva2026)+`}`)
		out := decoded(t, b)
		if status != 422 || out["type"] != errRejected.uri || out["findings"] == nil {
			t.Fatalf("status %d: %s", status, b)
		}
	})
	t.Run("no PDF", func(t *testing.T) {
		var log bytes.Buffer
		s := newServer(t, &fakeERiC{})
		s.Log = slog.New(slog.NewTextHandler(&log, nil))
		w := answer(s, httptest.NewRequest(http.MethodPost, "/data-sets/print", strings.NewReader(`{"xml":`+jsonString(ustva2026)+`}`)))
		checkProblem(t, w, 500, problemType{}, 0)
		if !strings.Contains(log.String(), "level=ERROR msg=pdf") {
			t.Errorf("not logged: %s", log.String())
		}
	})
}

func TestDataTypeVersionIsDerived(t *testing.T) {
	for _, path := range []string{"/data-sets/validate", "/data-sets/print"} {
		t.Run(path, func(t *testing.T) {
			f := &fakeERiC{pdf: []byte("%PDF")}
			status, _, b := raw(t, newServer(t, f), "POST", path, `{"xml":`+jsonString(ustva2026)+`}`)
			if status != 200 || f.got.DataTypeVersion != "UStVA_2026" {
				t.Fatalf("status %d: %s, request %+v", status, b, f.got)
			}
		})
	}
}

func TestDataTypeVersionMustFit(t *testing.T) {
	cases := []struct {
		name, path, body, detail string
	}{
		{"contradicts", "/data-sets/validate", `{"dataTypeVersion":"UStVA_2025","xml":` + jsonString(ustva2026) + `}`, "contradicts the data set, which is UStVA_2026"},
		{"contradicts on send", "/data-sets/send", sendBodyFor(ustva2026, `,"dataTypeVersion":"ESt_2026"`), "contradicts the data set"},
		{"contradicts on print", "/data-sets/print", `{"dataTypeVersion":"UStVA_2025","xml":` + jsonString(ustva2026) + `}`, "contradicts the data set"},
		{"not derivable", "/data-sets/validate", `{"xml":` + jsonString(withoutMarker) + `}`, "dataTypeVersion is required"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeERiC{}
			w := answer(newServer(t, f), httptest.NewRequest(http.MethodPost, c.path, strings.NewReader(c.body)))
			checkProblem(t, w, 400, problemType{}, 0)
			if d := decoded(t, w.Body.Bytes())["detail"].(string); !strings.Contains(d, c.detail) {
				t.Errorf("detail %q", d)
			}
			if f.got != nil {
				t.Error("ERiC was called")
			}
		})
	}
}

func TestDeriveDataTypeVersion(t *testing.T) {
	doc := func(verfahren, datenArt string, nutzdaten ...string) string {
		var blocks string
		for _, n := range nutzdaten {
			blocks += `<Nutzdatenblock><NutzdatenHeader version="11"/><Nutzdaten>` + n + `</Nutzdaten></Nutzdatenblock>`
		}
		return `<?xml version="1.0" encoding="UTF-8"?><Elster xmlns="http://www.elster.de/elsterxml/schema/v11"><TransferHeader version="11"><Verfahren> ` + verfahren + ` </Verfahren><DatenArt>` + datenArt + `</DatenArt></TransferHeader><DatenTeil>` + blocks + `</DatenTeil></Elster>`
	}
	good := map[string]string{
		"UStVA_2026":                   doc("ElsterAnmeldung", "UStVA", `<Anmeldungssteuern version="2026"/>`),
		"LStA_2027":                    doc("ElsterAnmeldung", "LStA", `<Anmeldungssteuern version="2027"/>`),
		"ESt_2025":                     doc("ElsterErklaerung", "ESt", `<E10 xmlns="http://finkonsens.de/elster/elstererklaerung/est/e10/v2025" version="2025"><ESt1A/></E10>`),
		"FEIN_95_2024":                 doc("ElsterErklaerung", "FEIN", `<E95 version="2024"/>`),
		"KSt_30_2026":                  doc("ElsterErklaerung", "KSt", `<E30 version="2026"/>`),
		"Einspruch_23":                 doc("ElsterNachricht", "Einspruch", `<Einspruch version="23"/><Anhaenge version="3"/>`),
		"SonstigeNachrichten_22":       doc("ElsterNachricht", "SonstigeNachrichten", `<Nachricht version="22"/>`),
		"ElsterLohn":                   doc("ElsterLohn", "LStB", `<Lohnsteuerbescheinigung version="202501"/>`, `<LStBStorno version="2"/>`),
		"FZLMitteilung":                doc("ElsterKMV", "FZLMitteilung", `<X/>`),
		"ElsterKontoabfrage_6":         doc("ElsterKontoabfrage", "Kontoabfrage", `<ns4:kontoabfrage xmlns:ns4="urn:x" version="6"/>`),
		"ElsterFSE_Verein_202501":      doc("ElsterFSE", "FsEVerein", `<FsE_Verein version="202501"/>`),
		"ElsterBereitstellung":         doc("ElsterBereitstellung", "EPBescheid"),
		"KapEStInvStG_2026":            doc("ElsterKapESt", "KapEStInvStG", `<KapEStInvStG version="2026"/>`),
		"ZMDO":                         doc("ElsterExtern", "ZMDO", `<zm version="000005"/>`),
		"SpezRechtListe":               doc("ElsterBRM", "SpezRechtListe", `<SpezRechtListe version="7"/>`),
		"BauleistungStAbAnmeldung_1":   doc("ElsterAnmeldung", "BauleistungStAbAnmeldung", `<BauleistungStAbAnmeldung version="1"/>`),
		"UStVA_2026 in a batch":        doc("ElsterAnmeldung", "UStVA", `<Anmeldungssteuern version="2026"/>`, `<Anmeldungssteuern version="2026"/>`),
		"GrundsteuerAendAZBY_2":        doc("ElsterNachricht", "GrundsteuerAendAZBY", `<GrundsteuerAendAZBY version="2"/>`),
		"Gewinnermittlung13aEStG_2026": doc("ElsterErklaerung", "Gewinnermittlung13aEStG", `<E76 version="2026"/>`),
	}
	for want, xml := range good {
		want, _, _ = strings.Cut(want, " ")
		if got, err := deriveDataTypeVersion(xml); got != want || err != nil {
			t.Errorf("%s: %q, %v", want, got, err)
		}
	}
	bad := map[string]string{
		"not XML":                 "<Elster><TransferHeader>",
		"no DatenArt":             doc("ElsterAnmeldung", "", `<Anmeldungssteuern version="2026"/>`),
		"unknown DatenArt":        doc("ElsterAnmeldung", "Nope", `<Nope version="1"/>`),
		"E-Bilanz":                doc("ElsterBilanz", "Bilanz", `<ebilanz:EBilanz xmlns:ebilanz="urn:x" version="000002"/>`),
		"old structure ESt":       doc("ElsterErklaerung", "ESt", `<Jahressteuererklaerung version="2"/>`),
		"old structure KSt":       doc("ElsterErklaerung", "KSt", `<Jahressteuererklaerung version="2"/>`),
		"FEIN without UFA root":   doc("ElsterErklaerung", "FEIN", `<E91 version="2024"/>`),
		"UStVA before 2021":       doc("ElsterAnmeldung", "UStVA", `<Anmeldungssteuern art="UStVA" version="202001"/>`),
		"KapEStInvStG 2021":       doc("ElsterKapESt", "KapEStInvStG", `<KapEStInvStG version="2021"/>`),
		"no version":              doc("ElsterExtern", "IBANMeldung", `<verf:IBANRoot xmlns:verf="urn:x"/>`),
		"no Nutzdaten":            doc("ElsterAnmeldung", "UStVA"),
		"mixed batch":             doc("ElsterAnmeldung", "UStVA", `<Anmeldungssteuern version="2026"/>`, `<Anmeldungssteuern version="2025"/>`),
		"version in a namespace":  doc("ElsterAnmeldung", "UStVA", `<Anmeldungssteuern xmlns:x="urn:x" x:version="2026"/>`),
		"ElsterLohn2 without one": doc("ElsterLohn2", "DUeAnmelden", `<ArbeitnehmerAnmeldenRequest stnrAG="1"/>`),
	}
	for name, xml := range bad {
		if got, err := deriveDataTypeVersion(xml); err == nil {
			t.Errorf("%s: derived %q", name, got)
		}
	}
}

func TestOneZeroRoutesAreGone(t *testing.T) {
	routes := []struct {
		method, path string
		status       int
	}{
		{"POST", "/process", 404},
		{"POST", "/check", 404},
		{"POST", "/tax-numbers", 404},
		{"GET", "/tax-offices?state=28", 404},
		{"GET", "/tax-offices?test=true", 404},
		{"GET", "/selection-lists/ESt_2025", 404},
		{"POST", "/certificate", 404},
		{"POST", "/decrypt", 404},
		{"POST", "/tax-offices/states", 405},
	}
	for _, r := range routes {
		t.Run(r.method+" "+r.path, func(t *testing.T) {
			f := &fakeERiC{}
			w := answer(newServer(t, f), httptest.NewRequest(r.method, r.path, strings.NewReader("{}")))
			checkProblem(t, w, r.status, problemType{}, 0)
			if f.calls != nil {
				t.Errorf("ERiC was called: %v", f.calls)
			}
		})
	}
}

func TestRoutesNeedAuthAndKeepTheBodyLimit(t *testing.T) {
	routes := []struct{ method, path string }{
		{"POST", "/data-sets/validate"}, {"POST", "/data-sets/send"}, {"POST", "/data-sets/print"},
		{"POST", "/identifiers/check"}, {"POST", "/tax-numbers/convert"}, {"GET", "/states"},
		{"GET", "/states/28/tax-offices"}, {"GET", "/test-tax-offices"}, {"GET", "/data-types/ESt_2025/selection-lists"},
		{"POST", "/certificates/inspect"}, {"POST", "/data-retrieval/decrypt"},
	}
	for _, r := range routes {
		t.Run(r.method+" "+r.path, func(t *testing.T) {
			s, _ := logged(&fakeERiC{}, slog.LevelInfo)
			s.Tokens = []string{tokenA}
			w := serve(s, httptest.NewRequest(r.method, r.path, strings.NewReader("{}")))
			if w.Code != 401 || w.Header().Get(requestIDHeader) == "" {
				t.Errorf("without token: %d", w.Code)
			}
			if r.method != "POST" {
				return
			}
			s.MaxBody = 1024
			req := withToken(httptest.NewRequest(r.method, r.path, strings.NewReader(`{"xml":"`+strings.Repeat("x", 2048)+`"}`)), tokenA)
			if w := serve(s, req); w.Code != 413 {
				t.Errorf("over the limit: %d", w.Code)
			}
		})
	}
}

func TestPrintIsServedAsPDFNotJSON(t *testing.T) {
	srv := httptest.NewServer(newServer(t, &fakeERiC{pdf: []byte("%PDF-1.7")}).Handler())
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/data-sets/print", "application/json", strings.NewReader(`{"xml":`+jsonString(ustva2026)+`}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/pdf" || string(b) != "%PDF-1.7" {
		t.Fatalf("%d %q %q", resp.StatusCode, resp.Header.Get("Content-Type"), b)
	}
}
