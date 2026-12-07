package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/siemendev/eric-rest/api"
	"github.com/siemendev/eric-rest/internal/eric"
)

type fakeERiC struct {
	got  *eric.Request
	cert *eric.Certificate
	// out answers the helper calls by method name; err, when set, is what they fail with.
	out   map[string]string
	err   error
	calls []string
	// pdf, when set, is what Process prints; code is its return code, result and server its XML answers.
	pdf            []byte
	code           int32
	result, server string
}

func (f *fakeERiC) answer(ctx context.Context, call string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	f.calls = append(f.calls, call)
	if f.err != nil {
		return "", f.err
	}
	name, _, _ := strings.Cut(call, " ")
	return f.out[name], nil
}

func (f *fakeERiC) Version(ctx context.Context) (string, error) { return f.answer(ctx, "Version") }
func (f *fakeERiC) Check(ctx context.Context, kind eric.Check, value string) error {
	_, err := f.answer(ctx, fmt.Sprintf("Check %d %s", kind, value))
	return err
}
func (f *fakeERiC) FormatTaxNumber(ctx context.Context, elster string) (string, error) {
	return f.answer(ctx, "FormatTaxNumber "+elster)
}
func (f *fakeERiC) ElsterTaxNumber(ctx context.Context, notice, state, taxOffice string) (string, error) {
	return f.answer(ctx, "ElsterTaxNumber "+notice+"|"+state+"|"+taxOffice)
}
func (f *fakeERiC) TaxOfficeStates(ctx context.Context) (string, error) {
	return f.answer(ctx, "TaxOfficeStates")
}
func (f *fakeERiC) TaxOffices(ctx context.Context, state string) (string, error) {
	return f.answer(ctx, "TaxOffices "+state)
}
func (f *fakeERiC) TestTaxOffices(ctx context.Context) (string, error) {
	return f.answer(ctx, "TestTaxOffices")
}
func (f *fakeERiC) TaxOffice(ctx context.Context, number string) (string, error) {
	return f.answer(ctx, "TaxOffice "+number)
}
func (f *fakeERiC) SelectionLists(ctx context.Context, dataTypeVersion, field string) (string, error) {
	return f.answer(ctx, "SelectionLists "+dataTypeVersion+"|"+field)
}
func (f *fakeERiC) CertificateDetails(ctx context.Context, cert eric.Certificate) (string, error) {
	return f.answer(ctx, "CertificateDetails "+string(cert.PKCS12)+"|"+cert.PIN)
}
func (f *fakeERiC) Decode(ctx context.Context, cert eric.Certificate, base64 string) (string, error) {
	return f.answer(ctx, "Decode "+string(cert.PKCS12)+"|"+cert.PIN+"|"+base64)
}

func (f *fakeERiC) Process(ctx context.Context, req eric.Request, cert *eric.Certificate) (eric.Result, error) {
	if err := ctx.Err(); err != nil {
		return eric.Result{}, err
	}
	f.got, f.cert = &req, cert
	if f.err != nil {
		return eric.Result{}, f.err
	}
	if f.pdf != nil && req.PDFPath != "" {
		if err := os.WriteFile(req.PDFPath, f.pdf, 0o600); err != nil {
			return eric.Result{}, err
		}
	}
	return eric.Result{Code: f.code, Result: f.result, ServerResponse: f.server}, nil
}

const withMarker = `<Elster><TransferHeader><Testmerker>700000004</Testmerker><DatenLieferant>x</DatenLieferant></TransferHeader></Elster>`
const withoutMarker = `<Elster><TransferHeader><DatenLieferant>x</DatenLieferant></TransferHeader></Elster>`

func newServer(t *testing.T, f *fakeERiC) *Server {
	t.Helper()
	return &Server{ERiC: f, ManufacturerID: "12345", TmpDir: t.TempDir(), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func request(t *testing.T, s *Server, method, path string, body io.Reader) (int, http.Header, map[string]any) {
	t.Helper()
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	req, err := http.NewRequest(method, srv.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, resp.Header, out
}

func post(t *testing.T, f *fakeERiC, body string) (int, map[string]any) {
	t.Helper()
	status, _, out := request(t, newServer(t, f), http.MethodPost, "/process", strings.NewReader(body))
	return status, out
}

func TestValidateOnly(t *testing.T) {
	f := &fakeERiC{}
	status, out := post(t, f, `{"dataTypeVersion":"UStVA_2026","xml":"`+strings.ReplaceAll(withoutMarker, `"`, `\"`)+`"}`)
	if status != 200 || out["ok"] != true || f.got.Send || f.cert != nil {
		t.Fatalf("status %d out %v req %+v", status, out, f.got)
	}
}

func TestSendNeedsTestMarkerUnlessLive(t *testing.T) {
	cases := []struct {
		name, xml, live string
		want            int
	}{
		{"test send", withMarker, "false", 200},
		{"real send without live", withoutMarker, "false", 400},
		{"real send with live", withoutMarker, "true", 200},
		{"live with test marker", withMarker, "true", 400},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeERiC{}
			body := `{"dataTypeVersion":"UStVA_2026","xml":"` + c.xml + `","send":{"certificate":"cGZ4","pin":"123456","live":` + c.live + `}}`
			status, out := post(t, f, body)
			if status != c.want {
				t.Fatalf("status %d, want %d: %v", status, c.want, out)
			}
			if status == 200 && (!f.got.Send || string(f.cert.PKCS12) != "pfx" || f.cert.PIN != "123456") {
				t.Fatalf("request %+v cert %+v", f.got, f.cert)
			}
		})
	}
}

func TestSpecIsServedWithTheServiceVersion(t *testing.T) {
	for _, version := range []string{"v1.4.2", "dev"} {
		t.Run(version, func(t *testing.T) {
			srv := httptest.NewServer((&Server{ERiC: &fakeERiC{}, ServiceVersion: version, Log: slog.Default()}).Handler())
			defer srv.Close()
			resp, err := http.Get(srv.URL + "/openapi.yaml")
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != http.StatusOK || !strings.HasPrefix(string(body), "openapi: 3") {
				t.Fatalf("status %d", resp.StatusCode)
			}
			want := "info:\n  title: eric-rest\n  version: \"" + version + "\"\n"
			if !strings.Contains(string(body), want) {
				t.Fatalf("no %q in\n%.200s", want, body)
			}
			if strings.Count(string(body), "\n") != strings.Count(string(api.Spec), "\n") {
				t.Fatal("more than the version changed")
			}
		})
	}
}

func TestManufacturerIDIsTheService(t *testing.T) {
	cases := map[string]string{
		"inserted": `<Elster xmlns="x"><TransferHeader version="11"><Vorgang>send-Auth</Vorgang><DatenLieferant>d</DatenLieferant></TransferHeader></Elster>`,
		"replaced": `<Elster xmlns="x"><TransferHeader version="11"><Vorgang>send-Auth</Vorgang><HerstellerID>74931</HerstellerID><DatenLieferant>d</DatenLieferant></TransferHeader></Elster>`,
		"empty":    `<Elster xmlns="x"><TransferHeader version="11"><Vorgang>send-Auth</Vorgang><HerstellerID/><DatenLieferant>d</DatenLieferant></TransferHeader></Elster>`,
	}
	want := `<Elster xmlns="x"><TransferHeader version="11"><Vorgang>send-Auth</Vorgang><HerstellerID>12345</HerstellerID><DatenLieferant>d</DatenLieferant></TransferHeader></Elster>`
	for name, in := range cases {
		got, err := withManufacturer(in, "12345")
		if err != nil || got != want {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	prefixed := `<e:Elster xmlns:e="x"><e:TransferHeader><e:DatenLieferant>d</e:DatenLieferant></e:TransferHeader><e:DatenTeil><e:HerstellerID>keep</e:HerstellerID></e:DatenTeil></e:Elster>`
	got, _ := withManufacturer(prefixed, "12345")
	if got != `<e:Elster xmlns:e="x"><e:TransferHeader><e:HerstellerID>12345</e:HerstellerID><e:DatenLieferant>d</e:DatenLieferant></e:TransferHeader><e:DatenTeil><e:HerstellerID>keep</e:HerstellerID></e:DatenTeil></e:Elster>` {
		t.Errorf("prefixed: %q", got)
	}
	if _, err := withManufacturer(`<Elster/>`, "12345"); err == nil {
		t.Error("no TransferHeader accepted")
	}
}

func TestSentDataSetCarriesTheManufacturerID(t *testing.T) {
	f := &fakeERiC{}
	post(t, f, `{"dataTypeVersion":"UStVA_2026","xml":"`+withoutMarker+`"}`)
	if !strings.Contains(f.got.XML, "<HerstellerID>12345</HerstellerID><DatenLieferant>") {
		t.Fatalf("xml %s", f.got.XML)
	}
}

func TestBadRequestsSayWhyWithoutQuotingTheBody(t *testing.T) {
	cases := []struct {
		name, method, path, body string
		status                   int
		want                     string
	}{
		{"empty body", "POST", "/process", ``, 400, "the request body is empty"},
		{"syntax", "POST", "/process", `{"xml": SECRET}`, 400, "syntax error at byte 9"},
		{"truncated", "POST", "/process", `{"xml": "SECRET`, 400, "ends in the middle"},
		{"not an object", "POST", "/check", `["SECRET"]`, 400, "must be a JSON object"},
		{"wrong type", "POST", "/process", `{"dataTypeVersion":"x","xml":"<a/>","send":{"certificate":"cGZ4","pin":"1","live":"SECRET"}}`, 400, "send.live must be a boolean, not a string"},
		{"number for string", "POST", "/certificate", `{"certificate":"cGZ4","pin":123456789}`, 400, "pin must be a string, not a number"},
		{"bad base64", "POST", "/certificate", `{"certificate":"SECRET!!","pin":"1"}`, 400, "not valid base64 (illegal data at byte 6)"},
		{"bad query parameter", "GET", "/tax-offices?test=SECRET", ``, 400, "parameter test has an invalid format"},
		{"unknown endpoint", "GET", "/SECRET", ``, 404, "no such endpoint"},
		{"wrong method", "DELETE", "/process", ``, 405, "this endpoint accepts POST only"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			status, header, out := request(t, newServer(t, &fakeERiC{}), c.method, c.path, strings.NewReader(c.body))
			msg, _ := out["error"].(string)
			if status != c.status || !strings.Contains(msg, c.want) {
				t.Fatalf("status %d, error %q; want %d, %q", status, msg, c.status, c.want)
			}
			if strings.Contains(msg, "SECRET") {
				t.Fatalf("error quotes the request: %q", msg)
			}
			if ct := header.Get("Content-Type"); ct != "application/json" {
				t.Fatalf("Content-Type %q", ct)
			}
		})
	}
}

func TestWrongMethodNamesTheAllowedOnes(t *testing.T) {
	status, header, _ := request(t, newServer(t, &fakeERiC{}), http.MethodPost, "/version", nil)
	if status != http.StatusMethodNotAllowed || header.Get("Allow") != "GET" {
		t.Fatalf("status %d, Allow %q", status, header.Get("Allow"))
	}
}

type unsized struct{ io.Reader }

func TestBodyOverTheLimitIs413(t *testing.T) {
	body := `{"dataTypeVersion":"UStVA_2026","xml":"` + strings.Repeat("x", 2048) + `"}`
	cases := map[string]io.Reader{
		"with Content-Length": strings.NewReader(body),
		"chunked":             unsized{strings.NewReader(body)},
	}
	for name, r := range cases {
		t.Run(name, func(t *testing.T) {
			s := newServer(t, &fakeERiC{})
			s.MaxBody = 1 << 10
			status, header, out := request(t, s, http.MethodPost, "/process", r)
			if status != http.StatusRequestEntityTooLarge || out["error"] != "the request body is larger than the limit of 1 KB" {
				t.Fatalf("status %d, %v", status, out)
			}
			if header.Get("Content-Type") != "application/json" {
				t.Fatalf("Content-Type %q", header.Get("Content-Type"))
			}
		})
	}
}

func TestDefaultLimitTakesLargeDataSets(t *testing.T) {
	f := &fakeERiC{}
	xml := strings.Replace(withoutMarker, "x", strings.Repeat("x", 20<<20), 1)
	status, out := post(t, f, `{"dataTypeVersion":"Bilanz_6.9","xml":"`+xml+`"}`)
	if status != http.StatusOK || f.got == nil {
		t.Fatalf("status %d, %v", status, out)
	}
}

func TestParseSize(t *testing.T) {
	good := map[string]int64{
		"1048576": 1 << 20,
		"512KB":   512 << 10,
		"16MB":    16 << 20,
		"16 mb":   16 << 20,
		"16MiB":   16 << 20,
		"2g":      2 << 30,
		"100b":    100,
	}
	for in, want := range good {
		if got, err := ParseSize(in); err != nil || got != want {
			t.Errorf("%q: %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "MB", "0", "-1MB", "1.5MB", "16TB", "99999999999GB"} {
		if got, err := ParseSize(in); err == nil {
			t.Errorf("%q accepted as %d", in, got)
		}
	}
	for n, want := range map[int64]string{32 << 20: "32 MB", 1 << 30: "1 GB", 3 << 10: "3 KB", 1536: "1536 bytes"} {
		if got := FormatSize(n); got != want {
			t.Errorf("%d: %q, want %q", n, got, want)
		}
	}
}

func TestPDFThatCannotBeReadIsReported(t *testing.T) {
	body := `{"dataTypeVersion":"UStVA_2026","xml":"` + withoutMarker + `","pdf":true}`
	cases := []struct {
		name      string
		f         *fakeERiC
		pdf, hint bool
	}{
		{"printed", &fakeERiC{pdf: []byte("%PDF-1.7")}, true, false},
		{"not printed", &fakeERiC{}, false, true},
		{"empty", &fakeERiC{pdf: []byte{}}, false, true},
		{"not printed after a failed validation", &fakeERiC{code: 610301200}, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var log bytes.Buffer
			s := newServer(t, c.f)
			s.Log = slog.New(slog.NewTextHandler(&log, nil))
			status, _, out := request(t, s, http.MethodPost, "/process", strings.NewReader(body))
			_, hasPDF := out["pdf"]
			_, hasHint := out["pdfError"]
			if status != http.StatusOK || hasPDF != c.pdf || hasHint != c.hint {
				t.Fatalf("status %d, %v", status, out)
			}
			if logged := strings.Contains(log.String(), "level=ERROR msg=pdf"); logged != c.hint {
				t.Fatalf("logged %v: %s", logged, log.String())
			}
		})
	}
}

func TestCancelledRequestSendsNothing(t *testing.T) {
	f := &fakeERiC{}
	var log bytes.Buffer
	s := &Server{ERiC: f, ManufacturerID: "12345", TmpDir: t.TempDir(), Log: slog.New(slog.NewJSONHandler(&log, nil))}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	body := `{"dataTypeVersion":"UStVA_2026","xml":"` + withMarker + `","send":{"certificate":"cGZ4","pin":"123456"}}`
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/process", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != statusClientClosed || f.got != nil {
		t.Fatalf("status %d, request %+v", w.Code, f.got)
	}
	if strings.Contains(log.String(), `"processed"`) || strings.Contains(log.String(), `"level":"ERROR"`) {
		t.Errorf("a cancelled request is no error: %s", log.String())
	}
}

func TestSpecIsServedAsJSON(t *testing.T) {
	srv := httptest.NewServer((&Server{ERiC: &fakeERiC{}, ServiceVersion: "v1.4.2", Log: slog.Default()}).Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("status %d, %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	var spec struct {
		OpenAPI string `json:"openapi"`
		Info    struct {
			Version string `json:"version"`
		} `json:"info"`
		Paths map[string]map[string]struct {
			OperationID string `json:"operationId"`
		} `json:"paths"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&spec); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(spec.OpenAPI, "3.") || spec.Info.Version != "v1.4.2" || spec.Paths["/process"]["post"].OperationID != "process" || spec.Paths["/openapi.json"]["get"].OperationID != "specJSON" {
		t.Fatalf("%+v", spec)
	}
}

func TestKz09StartsWithTheManufacturerID(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"replaced": {
			`<Umsatzsteuervoranmeldung><Jahr>2026</Jahr><Steuernummer>1</Steuernummer><Kz09>74931</Kz09><Kz81>1</Kz81></Umsatzsteuervoranmeldung>`,
			`<Umsatzsteuervoranmeldung><Jahr>2026</Jahr><Steuernummer>1</Steuernummer><Kz09>12345</Kz09><Kz81>1</Kz81></Umsatzsteuervoranmeldung>`,
		},
		"adviser kept": {
			`<Lohnsteueranmeldung><Kz09>74931*Max*Berater*0941*1*Firma</Kz09></Lohnsteueranmeldung>`,
			`<Lohnsteueranmeldung><Kz09>12345*Max*Berater*0941*1*Firma</Kz09></Lohnsteueranmeldung>`,
		},
		"empty": {
			`<Dauerfristverlaengerung><Jahr>2026</Jahr><Kz09/></Dauerfristverlaengerung>`,
			`<Dauerfristverlaengerung><Jahr>2026</Jahr><Kz09>12345</Kz09></Dauerfristverlaengerung>`,
		},
		"inserted after Steuernummer": {
			`<Umsatzsteuersondervorauszahlung><Jahr>2026</Jahr><Steuernummer>1</Steuernummer><Kz38>1</Kz38></Umsatzsteuersondervorauszahlung>`,
			`<Umsatzsteuersondervorauszahlung><Jahr>2026</Jahr><Steuernummer>1</Steuernummer><Kz09>12345</Kz09><Kz38>1</Kz38></Umsatzsteuersondervorauszahlung>`,
		},
		"inserted first": {
			`<a:Lohnsteueranmeldung x="1"><a:Kz42>1</a:Kz42></a:Lohnsteueranmeldung>`,
			`<a:Lohnsteueranmeldung x="1"><a:Kz09>12345</a:Kz09><a:Kz42>1</a:Kz42></a:Lohnsteueranmeldung>`,
		},
		"each case of a batch": {
			`<Umsatzsteuervoranmeldung><Jahr>1</Jahr></Umsatzsteuervoranmeldung><Umsatzsteuervoranmeldung><Kz09>9</Kz09></Umsatzsteuervoranmeldung>`,
			`<Umsatzsteuervoranmeldung><Jahr>1</Jahr><Kz09>12345</Kz09></Umsatzsteuervoranmeldung><Umsatzsteuervoranmeldung><Kz09>12345</Kz09></Umsatzsteuervoranmeldung>`,
		},
		"other forms untouched": {
			`<ESt1A><Kz09>x</Kz09></ESt1A><Umsatzsteuervoranmeldung/>`,
			`<ESt1A><Kz09>x</Kz09></ESt1A><Umsatzsteuervoranmeldung/>`,
		},
	}
	for name, c := range cases {
		if got := withKz09(c.in, "12345"); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
}
