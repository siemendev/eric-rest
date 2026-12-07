package server

import (
	"context"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/siemendev/eric-rest/api"
	"github.com/siemendev/eric-rest/internal/eric"
)

type errorCase struct {
	name, method, path, body string
	fake                     *fakeERiC
	status                   int
	typ                      problemType
	code                     int32
}

func errorCases() []errorCase {
	rejected := func() *fakeERiC { return &fakeERiC{err: &eric.Error{Code: 610001034, Message: "abgelehnt"}} }
	noData := func() *fakeERiC { return &fakeERiC{err: &eric.Error{Code: codeNoData, Message: "keine Daten"}} }
	broken := func() *fakeERiC { return &fakeERiC{err: errors.New("ERiC is gone")} }
	garbage := func(name string) *fakeERiC { return &fakeERiC{out: map[string]string{name: "<"}} }
	send := `"send":{"certificate":"cGZ4","pin":"1"}`
	process := func(xml, extra string) string {
		return `{"dataTypeVersion":"UStVA_2026","xml":"` + xml + `"` + extra + `}`
	}
	return []errorCase{
		{"unknown endpoint", "GET", "/nope", "", &fakeERiC{}, 404, problemType{}, 0},
		{"wrong method", "DELETE", "/process", "", &fakeERiC{}, 405, problemType{}, 0},
		{"too large by length", "POST", "/process", strings.Repeat(" ", 2048), &fakeERiC{}, 413, problemType{}, 0},
		{"bad json", "POST", "/process", "{", &fakeERiC{}, 400, problemType{}, 0},
		{"bad parameter", "GET", "/tax-offices?test=maybe", "", &fakeERiC{}, 400, problemType{}, 0},

		{"process incomplete", "POST", "/process", `{}`, &fakeERiC{}, 400, problemType{}, 0},
		{"process no TransferHeader", "POST", "/process", process("<Elster/>", ""), &fakeERiC{}, 400, problemType{}, 0},
		{"process no certificate", "POST", "/process", process(withMarker, `,"send":{"pin":"1"}`), &fakeERiC{}, 400, problemType{}, 0},
		{"process no Testmerker", "POST", "/process", process(withoutMarker, ","+send), &fakeERiC{}, 400, errNoTestmerker, 0},
		{"process live with Testmerker", "POST", "/process", process(withMarker, `,"send":{"certificate":"cGZ4","pin":"1","live":true}`), &fakeERiC{}, 400, errLiveTestmerker, 0},
		{"process ERiC fails", "POST", "/process", process(withMarker, ""), broken(), 500, problemType{}, 0},

		{"version ERiC fails", "GET", "/version", "", broken(), 500, problemType{}, 0},
		{"version garbage", "GET", "/version", "", garbage("Version"), 500, problemType{}, 0},

		{"check incomplete", "POST", "/check", `{}`, &fakeERiC{}, 400, problemType{}, 0},
		{"check unknown kind", "POST", "/check", `{"kind":"vat","value":"x"}`, &fakeERiC{}, 400, problemType{}, 0},
		{"check without common data", "POST", "/check", `{"kind":"iban","value":"x"}`, &fakeERiC{err: &eric.Error{Code: codeCommonDataMissing, Message: "fehlt"}}, 500, problemType{}, codeCommonDataMissing},

		{"tax number incomplete", "POST", "/tax-numbers", `{}`, &fakeERiC{}, 400, problemType{}, 0},
		{"tax number rejected", "POST", "/tax-numbers", `{"elster":"1"}`, rejected(), 422, errRejected, 610001034},
		{"tax number ERiC fails", "POST", "/tax-numbers", `{"elster":"1"}`, broken(), 500, problemType{}, 0},

		{"states ERiC fails", "GET", "/tax-offices/states", "", broken(), 500, problemType{}, 0},
		{"states garbage", "GET", "/tax-offices/states", "", garbage("TaxOfficeStates"), 500, problemType{}, 0},

		{"offices incomplete", "GET", "/tax-offices", "", &fakeERiC{}, 400, problemType{}, 0},
		{"offices rejected", "GET", "/tax-offices?state=99", "", rejected(), 422, errRejected, 610001034},
		{"offices ERiC fails", "GET", "/tax-offices?state=28", "", broken(), 500, problemType{}, 0},
		{"offices garbage", "GET", "/tax-offices?state=28", "", garbage("TaxOffices"), 500, problemType{}, 0},

		{"office no data", "GET", "/tax-offices/1096", "", noData(), 404, errNoData, codeNoData},
		{"office rejected", "GET", "/tax-offices/1", "", rejected(), 422, errRejected, 610001034},
		{"office ERiC fails", "GET", "/tax-offices/9181", "", broken(), 500, problemType{}, 0},
		{"office garbage", "GET", "/tax-offices/9181", "", garbage("TaxOffice"), 500, problemType{}, 0},

		{"lists no data", "GET", "/selection-lists/UStVA_2026", "", noData(), 404, errNoData, codeNoData},
		{"lists unknown data type", "GET", "/selection-lists/Nope_1", "", &fakeERiC{err: &eric.Error{Code: codeUnknownDataType, Message: "unbekannt"}}, 404, errNoData, codeUnknownDataType},
		{"lists rejected", "GET", "/selection-lists/ESt_2025", "", rejected(), 422, errRejected, 610001034},
		{"lists ERiC fails", "GET", "/selection-lists/ESt_2025", "", broken(), 500, problemType{}, 0},
		{"lists garbage", "GET", "/selection-lists/ESt_2025", "", garbage("SelectionLists"), 500, problemType{}, 0},

		{"certificate incomplete", "POST", "/certificate", `{"certificate":"","pin":"1"}`, &fakeERiC{}, 400, problemType{}, 0},
		{"certificate rejected", "POST", "/certificate", `{"certificate":"cGZ4","pin":"1"}`, rejected(), 422, errRejected, 610001034},
		{"certificate ERiC fails", "POST", "/certificate", `{"certificate":"cGZ4","pin":"1"}`, broken(), 500, problemType{}, 0},
		{"certificate garbage", "POST", "/certificate", `{"certificate":"cGZ4","pin":"1"}`, garbage("CertificateDetails"), 500, problemType{}, 0},

		{"decrypt incomplete", "POST", "/decrypt", `{"certificate":"cGZ4","pin":"1","data":" "}`, &fakeERiC{}, 400, problemType{}, 0},
		{"decrypt rejected", "POST", "/decrypt", `{"certificate":"cGZ4","pin":"1","data":"MIIB"}`, rejected(), 422, errRejected, 610001034},
		{"decrypt ERiC fails", "POST", "/decrypt", `{"certificate":"cGZ4","pin":"1","data":"MIIB"}`, broken(), 500, problemType{}, 0},

		{"validate incomplete", "POST", "/data-sets/validate", `{}`, &fakeERiC{}, 400, problemType{}, 0},
		{"validate no TransferHeader", "POST", "/data-sets/validate", `{"dataTypeVersion":"UStVA_2026","xml":"<Elster/>"}`, &fakeERiC{}, 400, problemType{}, 0},
		{"validate no dataTypeVersion", "POST", "/data-sets/validate", `{"xml":"` + withMarker + `"}`, &fakeERiC{}, 400, problemType{}, 0},
		{"validate ERiC fails", "POST", "/data-sets/validate", process(withMarker, ""), broken(), 500, problemType{}, 0},
		{"send incomplete", "POST", "/data-sets/send", process(withMarker, ""), &fakeERiC{}, 400, problemType{}, 0},
		{"send no Testmerker", "POST", "/data-sets/send", process(withoutMarker, `,"certificate":"cGZ4","pin":"1"`), &fakeERiC{}, 400, errNoTestmerker, 0},
		{"send live with Testmerker", "POST", "/data-sets/send", process(withMarker, `,"certificate":"cGZ4","pin":"1","live":true`), &fakeERiC{}, 400, errLiveTestmerker, 0},
		{"send ERiC fails", "POST", "/data-sets/send", process(withMarker, `,"certificate":"cGZ4","pin":"1"`), broken(), 500, problemType{}, 0},
		{"print incomplete", "POST", "/data-sets/print", `{}`, &fakeERiC{}, 400, problemType{}, 0},
		{"print ERiC fails", "POST", "/data-sets/print", process(withMarker, ""), broken(), 500, problemType{}, 0},
		{"print no PDF", "POST", "/data-sets/print", process(withMarker, ""), &fakeERiC{}, 500, problemType{}, 0},
		{"identifier incomplete", "POST", "/identifiers/check", `{}`, &fakeERiC{}, 400, problemType{}, 0},
		{"convert rejected", "POST", "/tax-numbers/convert", `{"elster":"1"}`, rejected(), 422, errRejected, 610001034},
		{"states garbage", "GET", "/states", "", garbage("TaxOfficeStates"), 500, problemType{}, 0},
		{"state offices rejected", "GET", "/states/99/tax-offices", "", rejected(), 422, errRejected, 610001034},
		{"test offices ERiC fails", "GET", "/test-tax-offices", "", broken(), 500, problemType{}, 0},
		{"data type lists no data", "GET", "/data-types/Nope_1/selection-lists", "", noData(), 404, errNoData, codeNoData},
		{"inspect rejected", "POST", "/certificates/inspect", `{"certificate":"cGZ4","pin":"1"}`, rejected(), 422, errRejected, 610001034},
		{"decrypt data incomplete", "POST", "/data-retrieval/decrypt", `{"certificate":"cGZ4","pin":"1","data":" "}`, &fakeERiC{}, 400, problemType{}, 0},
	}
}

func errorServer(t *testing.T, f *fakeERiC) *Server {
	return &Server{ERiC: f, ManufacturerID: "12345", TmpDir: t.TempDir(), MaxBody: 1024, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

// checkProblem asserts an error answer has every field of the documented shape and nothing else.
func checkProblem(t *testing.T, w *httptest.ResponseRecorder, status int, typ problemType, code int32) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status %d, want %d: %s", w.Code, status, w.Body)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type %q", ct)
	}
	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	want := map[string]any{
		"type": "about:blank", "title": statusText(status), "status": float64(status),
		"detail": got["detail"], "error": got["detail"], "requestId": w.Header().Get(requestIDHeader),
	}
	if typ.uri != "" {
		want["type"], want["title"] = typ.uri, typ.title
	}
	if code != 0 {
		want["code"] = float64(code)
	}
	if d, _ := got["detail"].(string); d == "" || want["title"] == "" || want["requestId"] == "" || !reflect.DeepEqual(got, want) {
		b, _ := json.Marshal(want)
		t.Errorf("body %s\nwant %s", w.Body, b)
	}
}

func answer(s *Server, r *http.Request) *httptest.ResponseRecorder {
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(requestIDHeader, "req-1")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func TestEveryErrorIsAProblem(t *testing.T) {
	for _, c := range errorCases() {
		t.Run(c.name, func(t *testing.T) {
			w := answer(errorServer(t, c.fake), httptest.NewRequest(c.method, c.path, strings.NewReader(c.body)))
			checkProblem(t, w, c.status, c.typ, c.code)
		})
	}
}

func TestTooLargeWithoutLengthIsAProblem(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/process", unsized{strings.NewReader(`{"xml":"` + strings.Repeat("x", 2048) + `"}`)})
	r.ContentLength = -1
	checkProblem(t, answer(errorServer(t, &fakeERiC{}), r), 413, problemType{}, 0)
}

func TestNoTempDirIsAProblem(t *testing.T) {
	s := errorServer(t, &fakeERiC{})
	s.TmpDir = filepath.Join(t.TempDir(), "gone")
	r := httptest.NewRequest(http.MethodPost, "/process", strings.NewReader(`{"dataTypeVersion":"UStVA_2026","xml":"`+withMarker+`","pdf":true}`))
	checkProblem(t, answer(s, r), 500, problemType{}, 0)
}

func TestCancelledIsAProblemOnEveryOperation(t *testing.T) {
	ops := []struct{ method, path, body string }{
		{"POST", "/process", `{"dataTypeVersion":"UStVA_2026","xml":"` + withMarker + `"}`},
		{"GET", "/version", ""},
		{"POST", "/check", `{"kind":"iban","value":"x"}`},
		{"POST", "/tax-numbers", `{"elster":"1"}`},
		{"GET", "/tax-offices/states", ""},
		{"GET", "/tax-offices?test=true", ""},
		{"GET", "/tax-offices/9181", ""},
		{"GET", "/selection-lists/ESt_2025", ""},
		{"POST", "/certificate", `{"certificate":"cGZ4","pin":"1"}`},
		{"POST", "/decrypt", `{"certificate":"cGZ4","pin":"1","data":"MIIB"}`},
		{"POST", "/data-sets/validate", `{"dataTypeVersion":"UStVA_2026","xml":"` + withMarker + `"}`},
		{"POST", "/data-sets/send", `{"dataTypeVersion":"UStVA_2026","xml":"` + withMarker + `","certificate":"cGZ4","pin":"1"}`},
		{"POST", "/data-sets/print", `{"dataTypeVersion":"UStVA_2026","xml":"` + withMarker + `"}`},
		{"POST", "/identifiers/check", `{"kind":"iban","value":"x"}`},
		{"POST", "/tax-numbers/convert", `{"elster":"1"}`},
		{"GET", "/states", ""},
		{"GET", "/states/28/tax-offices", ""},
		{"GET", "/test-tax-offices", ""},
		{"GET", "/data-types/ESt_2025/selection-lists", ""},
		{"POST", "/certificates/inspect", `{"certificate":"cGZ4","pin":"1"}`},
		{"POST", "/data-retrieval/decrypt", `{"certificate":"cGZ4","pin":"1","data":"MIIB"}`},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, op := range ops {
		t.Run(op.path, func(t *testing.T) {
			r := httptest.NewRequestWithContext(ctx, op.method, op.path, strings.NewReader(op.body))
			checkProblem(t, answer(errorServer(t, &fakeERiC{}), r), statusClientClosed, problemType{}, 0)
		})
	}
}

func TestResponseErrorIsAProblem(t *testing.T) {
	w := httptest.NewRecorder()
	w.Header().Set(requestIDHeader, "req-1")
	errorServer(t, &fakeERiC{}).responseError(w, httptest.NewRequest(http.MethodGet, "/version", nil), errors.New("boom"))
	checkProblem(t, w, 500, problemType{}, 0)
}

func TestProblemBodyIsTheSpecsError(t *testing.T) {
	keys := func(t reflect.Type) []string {
		var out []string
		for f := range t.Fields() {
			out = append(out, f.Tag.Get("json"))
		}
		slices.Sort(out)
		return out
	}
	if got, want := keys(reflect.TypeFor[body]()), keys(reflect.TypeFor[api.Error]()); !slices.Equal(got, want) {
		t.Fatalf("body %v, api.Error %v", got, want)
	}
	got := append(keys(reflect.TypeFor[body]()), keys(reflect.TypeFor[dataSetDetails]())...)
	slices.Sort(got)
	if want := keys(reflect.TypeFor[api.RejectedDataSet]()); !slices.Equal(got, want) {
		t.Fatalf("body and dataSetDetails %v, api.RejectedDataSet %v", got, want)
	}
}

// TestNoErrorBypassesTheProblemWriter keeps handlers off the generated error responses, which would answer in the
// old shape, and off writing statuses of their own.
func TestNoErrorBypassesTheProblemWriter(t *testing.T) {
	generated := regexp.MustCompile(`^(Error|\w+[45]\d\d\w*Response|(BadRequest|TooLarge|Rejected|Failed)JSONResponse)$`)
	files, _ := filepath.Glob("*.go")
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "api" && generated.MatchString(sel.Sel.Name) {
				t.Errorf("%s: api.%s answers outside the problem writer", fset.Position(sel.Pos()), sel.Sel.Name)
			}
			if sel.Sel.Name == "WriteHeader" && name != "errors.go" && name != "middleware.go" {
				t.Errorf("%s: writes a status outside the problem writer", fset.Position(sel.Pos()))
			}
			return true
		})
	}
}

func TestREADMEListsEveryErrorType(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problemTypes {
		anchor := strings.TrimPrefix(p.uri, "https://github.com/siemendev/eric-rest#")
		if !regexp.MustCompile(`(?m)^#+ ` + regexp.QuoteMeta(anchor) + `$`).Match(readme) {
			t.Errorf("README.md has no heading %q", anchor)
		}
	}
}
