// Package server implements api.StrictServerInterface on top of ERiC.
package server

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/siemendev/eric-rest/api"
	"github.com/siemendev/eric-rest/internal/eric"
	"github.com/siemendev/eric-rest/internal/metrics"
)

// ERiC is what the server needs from eric.Library.
type ERiC interface {
	Process(ctx context.Context, req eric.Request, cert *eric.Certificate) (eric.Result, error)
	Version(ctx context.Context) (string, error)
	Check(ctx context.Context, kind eric.Check, value string) error
	FormatTaxNumber(ctx context.Context, elster string) (string, error)
	ElsterTaxNumber(ctx context.Context, notice, state, taxOffice string) (string, error)
	TaxOfficeStates(ctx context.Context) (string, error)
	TaxOffices(ctx context.Context, state string) (string, error)
	TestTaxOffices(ctx context.Context) (string, error)
	TaxOffice(ctx context.Context, number string) (string, error)
	SelectionLists(ctx context.Context, dataTypeVersion, field string) (string, error)
	CertificateDetails(ctx context.Context, cert eric.Certificate) (string, error)
	Decode(ctx context.Context, cert eric.Certificate, base64 string) (string, error)
}

type Server struct {
	ERiC ERiC
	// ServiceVersion is eric-rest's own version, reported by /version.
	ServiceVersion string
	// Package is the forms package of the build, reported by /version.
	Package string
	// ManufacturerID is the operator's Hersteller-ID; every data set is sent with it.
	ManufacturerID string
	TmpDir         string
	Log            *slog.Logger
	// MaxBody is the largest request body accepted, DefaultMaxBody when zero.
	MaxBody int64
	// Tokens are the bearer tokens a request may carry; with any, every request except GET /healthz needs one.
	Tokens []string
	// RequireClientCert makes every request except GET /healthz need a verified TLS client certificate.
	RequireClientCert bool
	// Metrics, when set, counts requests and ERiC calls and is served at /metrics.
	Metrics *metrics.Metrics

	specJSON map[string]any
}

var _ api.StrictServerInterface = (*Server)(nil)

func (s *Server) Handler() http.Handler {
	h := *s
	if h.Metrics != nil {
		h.ERiC = instrumented{ERiC: h.ERiC, m: h.Metrics}
	}
	if spec, err := specJSON(h.ServiceVersion); err == nil {
		h.specJSON = spec
	}
	return h.handler()
}

func (s *Server) handler() http.Handler {
	limit := s.MaxBody
	if limit <= 0 {
		limit = DefaultMaxBody
	}
	tooLarge := "the request body is larger than the limit of " + FormatSize(limit)
	strict := api.NewStrictHandlerWithOptions(s, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
				writeError(w, http.StatusRequestEntityTooLarge, tooLarge)
				return
			}
			writeError(w, http.StatusBadRequest, decodeError(err))
		},
		ResponseErrorHandlerFunc: s.responseError,
	})
	mux := http.NewServeMux()
	api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseRouter: mux,
		ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeError(w, http.StatusBadRequest, paramError(err))
		},
	})
	if s.Metrics != nil {
		mux.Handle("GET /metrics", s.Metrics.Handler())
	}
	mux.Handle("/", routeError(mux))
	inner := s.authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > limit {
			writeError(w, http.StatusRequestEntityTooLarge, tooLarge)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		mux.ServeHTTP(w, r)
	}))
	return s.observe(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, r.Pattern = mux.Handler(r)
		inner.ServeHTTP(w, r)
	}))
}

func (s *Server) responseError(w http.ResponseWriter, r *http.Request, err error) {
	s.log(r.Context()).Error("response", "err", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

func (s *Server) Health(context.Context, api.HealthRequestObject) (api.HealthResponseObject, error) {
	return api.Health204Response{}, nil
}

func (s *Server) Spec(context.Context, api.SpecRequestObject) (api.SpecResponseObject, error) {
	spec := specWithVersion(api.Spec, s.ServiceVersion)
	return api.Spec200ApplicationyamlResponse{Body: bytes.NewReader(spec), ContentLength: int64(len(spec))}, nil
}

func (s *Server) SpecJSON(context.Context, api.SpecJSONRequestObject) (api.SpecJSONResponseObject, error) {
	spec := s.specJSON
	if spec == nil {
		var err error
		if spec, err = specJSON(s.ServiceVersion); err != nil {
			return nil, err
		}
	}
	return api.SpecJSON200JSONResponse(spec), nil
}

// specJSON is the spec with the running service's version, decoded to be served as JSON.
func specJSON(version string) (map[string]any, error) {
	var spec map[string]any
	if err := yaml.Unmarshal(specWithVersion(api.Spec, version), &spec); err != nil {
		return nil, err
	}
	return spec, nil
}

var infoVersion = regexp.MustCompile(`(?m)^(info:\n(?:[ #].*\n|\n)*?  version:) .*$`)

// specWithVersion puts the running service's version into the spec's info.version.
func specWithVersion(spec []byte, version string) []byte {
	if version == "" {
		return spec
	}
	m := infoVersion.FindSubmatchIndex(spec)
	if m == nil {
		return spec
	}
	out := append([]byte{}, spec[:m[3]]...)
	out = append(out, " "+strconv.Quote(version)...)
	return append(out, spec[m[1]:]...)
}

func (s *Server) Process(ctx context.Context, request api.ProcessRequestObject) (api.ProcessResponseObject, error) {
	req := request.Body
	if req == nil || req.DataTypeVersion == "" || req.Xml == "" {
		return badRequest("dataTypeVersion and xml are required"), nil
	}

	data, err := withManufacturer(req.Xml, s.ManufacturerID)
	if err != nil {
		return badRequest(err.Error()), nil
	}

	ereq := eric.Request{XML: data, DataTypeVersion: req.DataTypeVersion}
	var cert *eric.Certificate
	if send := req.Send; send != nil {
		if len(send.Certificate) == 0 {
			return badRequest("send.certificate is required"), nil
		}
		live := send.Live != nil && *send.Live
		hasMarker := testMarker(data) != ""
		if !live && !hasMarker {
			return problem{status: http.StatusBadRequest, typ: errNoTestmerker, detail: "the data set has no Testmerker; set send.live to file a real return"}, nil
		}
		if live && hasMarker {
			return problem{status: http.StatusBadRequest, typ: errLiveTestmerker, detail: "send.live is set but the data set has a Testmerker"}, nil
		}
		ereq.Send = true
		cert = &eric.Certificate{PKCS12: send.Certificate, PIN: send.Pin}
	}

	if req.Pdf != nil && *req.Pdf {
		dir, err := os.MkdirTemp(s.TmpDir, "print-")
		if err != nil {
			return failed(err), nil
		}
		defer os.RemoveAll(dir)
		ereq.PDFPath = filepath.Join(dir, "return.pdf")
	}

	res, err := s.ERiC.Process(ctx, ereq, cert)
	if ended(err) {
		return cancelled, nil
	}
	if err != nil {
		s.log(ctx).Error("eric", "err", err)
		return failed(err), nil
	}
	out := api.Process200JSONResponse{Ok: res.Code == 0, Code: res.Code}
	out.Message = nonEmpty(res.Message)
	out.Result = nonEmpty(res.Result)
	out.ServerResponse = nonEmpty(res.ServerResponse)
	if res.Result != "" {
		if err := readResult((*api.ProcessResult)(&out), res.Result); err != nil {
			s.log(ctx).Warn("result unreadable", "err", err)
		}
	}
	if res.ServerResponse != "" {
		if err := readServerResponse((*api.ProcessResult)(&out), res.ServerResponse); err != nil {
			s.log(ctx).Warn("server response unreadable", "err", err)
		}
	}
	if ereq.PDFPath != "" {
		pdf, err := os.ReadFile(ereq.PDFPath)
		switch {
		case err == nil && len(pdf) > 0:
			out.Pdf = &pdf
		case res.Code == 0:
			if err == nil {
				err = errors.New("empty file")
			}
			s.log(ctx).Error("pdf", "dataTypeVersion", req.DataTypeVersion, "send", ereq.Send, "err", err)
			out.PdfError = nonEmpty("ERiC produced no readable PDF")
		}
	}
	s.log(ctx).Info("processed", "dataTypeVersion", req.DataTypeVersion, "send", ereq.Send, "code", res.Code)
	return out, nil
}

func testMarker(data string) string {
	var doc struct {
		Testmerker string `xml:"TransferHeader>Testmerker"`
	}
	if xml.Unmarshal([]byte(data), &doc) != nil {
		return ""
	}
	return strings.TrimSpace(doc.Testmerker)
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
