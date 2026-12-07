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
	"strings"
	"testing"

	"github.com/siemendev/eric-rest/internal/eric"
)

type fakeERiC struct {
	got  *eric.Request
	cert *eric.Certificate
	// out answers the helper calls by method name; err, when set, is what they fail with.
	out   map[string]string
	err   error
	calls []string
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
	return eric.Result{Code: 0, Result: "<ok/>"}, nil
}

const withMarker = `<Elster><TransferHeader><Testmerker>700000004</Testmerker><DatenLieferant>x</DatenLieferant></TransferHeader></Elster>`
const withoutMarker = `<Elster><TransferHeader><DatenLieferant>x</DatenLieferant></TransferHeader></Elster>`

func post(t *testing.T, f *fakeERiC, body string) (int, map[string]any) {
	t.Helper()
	srv := httptest.NewServer((&Server{ERiC: f, ManufacturerID: "12345", TmpDir: t.TempDir(), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).Handler())
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/process", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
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

func TestSpecIsServed(t *testing.T) {
	srv := httptest.NewServer((&Server{ERiC: &fakeERiC{}, Log: slog.Default()}).Handler())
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

func TestNoManufacturerIDNoProcessing(t *testing.T) {
	srv := httptest.NewServer((&Server{ERiC: &fakeERiC{}, TmpDir: t.TempDir(), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).Handler())
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/process", "application/json", strings.NewReader(`{"dataTypeVersion":"UStVA_2026","xml":"<Elster/>"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

func TestSentDataSetCarriesTheManufacturerID(t *testing.T) {
	f := &fakeERiC{}
	post(t, f, `{"dataTypeVersion":"UStVA_2026","xml":"`+withoutMarker+`"}`)
	if !strings.Contains(f.got.XML, "<HerstellerID>12345</HerstellerID><DatenLieferant>") {
		t.Fatalf("xml %s", f.got.XML)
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
