package server

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"

	"github.com/siemendev/eric-rest/api"
)

const errorTypes = "https://github.com/siemendev/eric-rest#error-"

// The service's own error types; README.md lists them under Errors.
var (
	errRejected       = problemType{errorTypes + "rejected", "ERiC rejected the input"}
	errNoData         = problemType{errorTypes + "no-data", "ERiC has no data for this"}
	errNoTestmerker   = problemType{errorTypes + "testmerker-missing", "The data set has no Testmerker"}
	errLiveTestmerker = problemType{errorTypes + "testmerker-present", "The data set has a Testmerker"}
	problemTypes      = []problemType{errRejected, errNoData, errNoTestmerker, errLiveTestmerker}
)

type problemType struct{ uri, title string }

// problem is every error answer. It satisfies each operation's response interface, so handlers return it in
// place of the generated error responses.
type problem struct {
	status int
	typ    problemType
	detail string
	code   int32
	// dataSet is what ERiC and the tax office server said about a rejected data set.
	dataSet *dataSetDetails
}

// dataSetDetails are the fields api.RejectedDataSet adds to api.Error.
type dataSetDetails struct {
	Result                 *string           `json:"result,omitempty"`
	ServerResponse         *string           `json:"serverResponse,omitempty"`
	Findings               *[]api.Finding    `json:"findings,omitempty"`
	TeleNumbers            *[]string         `json:"teleNumbers,omitempty"`
	RegistrationReferences *[]string         `json:"registrationReferences,omitempty"`
	Ticket                 *string           `json:"ticket,omitempty"`
	Server                 *api.ServerAnswer `json:"server,omitempty"`
}

func httpProblem(status int, detail string) problem { return problem{status: status, detail: detail} }

// body is the wire shape of api.Error, in RFC 9457's order.
type body struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail"`
	RequestID string `json:"requestId"`
	Error     string `json:"error"`
	Code      *int32 `json:"code,omitempty"`
}

func (p problem) write(w http.ResponseWriter) error {
	h := w.Header()
	b := body{Type: p.typ.uri, Title: p.typ.title, Status: p.status, Detail: p.detail, Error: p.detail, RequestID: h.Get(requestIDHeader)}
	if b.Type == "" {
		b.Type, b.Title = "about:blank", statusText(p.status)
	}
	if p.code != 0 {
		b.Code = &p.code
	}
	h.Del("Content-Length")
	h.Set("Content-Type", "application/json")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(p.status)
	return json.NewEncoder(w).Encode(struct {
		body
		*dataSetDetails
	}{b, p.dataSet})
}

func statusText(status int) string {
	if status == statusClientClosed {
		return "Client Closed Request"
	}
	return http.StatusText(status)
}

func writeError(w http.ResponseWriter, status int, msg string) { _ = httpProblem(status, msg).write(w) }

func (p problem) VisitProcessResponse(w http.ResponseWriter) error         { return p.write(w) }
func (p problem) VisitVersionResponse(w http.ResponseWriter) error         { return p.write(w) }
func (p problem) VisitCheckResponse(w http.ResponseWriter) error           { return p.write(w) }
func (p problem) VisitTaxNumberResponse(w http.ResponseWriter) error       { return p.write(w) }
func (p problem) VisitTaxOfficeStatesResponse(w http.ResponseWriter) error { return p.write(w) }
func (p problem) VisitTaxOfficesResponse(w http.ResponseWriter) error      { return p.write(w) }
func (p problem) VisitTaxOfficeResponse(w http.ResponseWriter) error       { return p.write(w) }
func (p problem) VisitSelectionListsResponse(w http.ResponseWriter) error  { return p.write(w) }
func (p problem) VisitCertificateResponse(w http.ResponseWriter) error     { return p.write(w) }
func (p problem) VisitDecryptResponse(w http.ResponseWriter) error         { return p.write(w) }

func (p problem) VisitValidateDataSetResponse(w http.ResponseWriter) error        { return p.write(w) }
func (p problem) VisitSendDataSetResponse(w http.ResponseWriter) error            { return p.write(w) }
func (p problem) VisitPrintDataSetResponse(w http.ResponseWriter) error           { return p.write(w) }
func (p problem) VisitCheckIdentifierResponse(w http.ResponseWriter) error        { return p.write(w) }
func (p problem) VisitConvertTaxNumberResponse(w http.ResponseWriter) error       { return p.write(w) }
func (p problem) VisitStatesResponse(w http.ResponseWriter) error                 { return p.write(w) }
func (p problem) VisitStateTaxOfficesResponse(w http.ResponseWriter) error        { return p.write(w) }
func (p problem) VisitTestTaxOfficesResponse(w http.ResponseWriter) error         { return p.write(w) }
func (p problem) VisitDataTypeSelectionListsResponse(w http.ResponseWriter) error { return p.write(w) }
func (p problem) VisitInspectCertificateResponse(w http.ResponseWriter) error     { return p.write(w) }
func (p problem) VisitDecryptDataResponse(w http.ResponseWriter) error            { return p.write(w) }

// decodeError explains why a request body could not be decoded without quoting any of it: bodies carry
// certificates, PINs and tax data.
func decodeError(err error) string {
	var syntax *json.SyntaxError
	var typ *json.UnmarshalTypeError
	var b64 base64.CorruptInputError
	switch {
	case errors.Is(err, io.EOF):
		return "the request body is empty"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "the request body ends in the middle of the JSON"
	case errors.As(err, &syntax):
		return fmt.Sprintf("the request body is not valid JSON (syntax error at byte %d)", syntax.Offset)
	case errors.As(err, &typ):
		if typ.Field == "" {
			return "the request body must be a JSON object"
		}
		msg := typ.Field + " must be " + jsonKind(typ.Type)
		if got, ok := jsonValueKinds[strings.Fields(typ.Value + " ")[0]]; ok {
			msg += ", not " + got
		}
		return msg
	case errors.As(err, &b64):
		return fmt.Sprintf("a base64 value is not valid base64 (illegal data at byte %d)", int64(b64))
	}
	return "the request body could not be decoded as JSON"
}

var jsonValueKinds = map[string]string{
	"string": "a string",
	"number": "a number",
	"bool":   "a boolean",
	"object": "an object",
	"array":  "an array",
}

func jsonKind(t reflect.Type) string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.String:
		return "a string"
	case reflect.Bool:
		return "a boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "an integer"
	case reflect.Float32, reflect.Float64:
		return "a number"
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return "a base64 string"
		}
		return "an array"
	case reflect.Struct, reflect.Map:
		return "an object"
	}
	return "of another type"
}

// paramError explains a bad path or query parameter without quoting its value.
func paramError(err error) string {
	var format *api.InvalidParamFormatError
	var required *api.RequiredParamError
	switch {
	case errors.As(err, &format):
		return "parameter " + format.ParamName + " has an invalid format"
	case errors.As(err, &required):
		return "parameter " + required.ParamName + " is required"
	}
	return "invalid parameters"
}

// routeError answers requests no operation matches: 405 when the path exists for another method, else 404.
func routeError(mux *http.ServeMux) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var allow []string
		for _, m := range []string{http.MethodGet, http.MethodPost} {
			probe := r.Clone(r.Context())
			probe.Method = m
			if _, pattern := mux.Handler(probe); pattern != "/" && pattern != "" {
				allow = append(allow, m)
			}
		}
		if len(allow) == 0 {
			writeError(w, http.StatusNotFound, "no such endpoint")
			return
		}
		w.Header().Set("Allow", strings.Join(allow, ", "))
		writeError(w, http.StatusMethodNotAllowed, "this endpoint accepts "+strings.Join(allow, " and ")+" only")
	}
}
