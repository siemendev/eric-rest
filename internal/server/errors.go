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

func writeError(w http.ResponseWriter, status int, msg string) {
	h := w.Header()
	h.Del("Content-Length")
	h.Set("Content-Type", "application/json")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(api.Error{Error: msg})
}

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
