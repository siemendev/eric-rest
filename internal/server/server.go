// Package server implements api.StrictServerInterface on top of ERiC.
package server

import (
	"bytes"
	"context"
	"encoding/xml"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/siemendev/eric-rest/api"
	"github.com/siemendev/eric-rest/internal/eric"
)

const maxBody = 4 << 20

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
}

var _ api.StrictServerInterface = (*Server)(nil)

func (s *Server) Handler() http.Handler {
	h := api.Handler(api.NewStrictHandlerWithOptions(s, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			s.log(r.Context()).Error("response", "err", err)
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		},
	}))
	return s.observe(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		h.ServeHTTP(w, r)
	}))
}

func (s *Server) Health(context.Context, api.HealthRequestObject) (api.HealthResponseObject, error) {
	return api.Health204Response{}, nil
}

func (s *Server) Spec(context.Context, api.SpecRequestObject) (api.SpecResponseObject, error) {
	return api.Spec200ApplicationyamlResponse{Body: bytes.NewReader(api.Spec), ContentLength: int64(len(api.Spec))}, nil
}

func (s *Server) Process(ctx context.Context, request api.ProcessRequestObject) (api.ProcessResponseObject, error) {
	req := request.Body
	if req == nil || req.DataTypeVersion == "" || req.Xml == "" {
		return api.Process400JSONResponse{Error: "dataTypeVersion and xml are required"}, nil
	}

	if s.ManufacturerID == "" {
		return api.Process500JSONResponse{Error: "the service has no manufacturer ID (--manufacturer-id or ERIC_MANUFACTURER_ID)"}, nil
	}
	data, err := withManufacturer(req.Xml, s.ManufacturerID)
	if err != nil {
		return api.Process400JSONResponse{Error: err.Error()}, nil
	}

	ereq := eric.Request{XML: data, DataTypeVersion: req.DataTypeVersion}
	var cert *eric.Certificate
	if send := req.Send; send != nil {
		if len(send.Certificate) == 0 {
			return api.Process400JSONResponse{Error: "send.certificate is required"}, nil
		}
		live := send.Live != nil && *send.Live
		hasMarker := testMarker(data) != ""
		if !live && !hasMarker {
			return api.Process400JSONResponse{Error: "the data set has no Testmerker; set send.live to file a real return"}, nil
		}
		if live && hasMarker {
			return api.Process400JSONResponse{Error: "send.live is set but the data set has a Testmerker"}, nil
		}
		ereq.Send = true
		cert = &eric.Certificate{PKCS12: send.Certificate, PIN: send.Pin}
	}

	if req.Pdf != nil && *req.Pdf {
		dir, err := os.MkdirTemp(s.TmpDir, "print-")
		if err != nil {
			return api.Process500JSONResponse{Error: err.Error()}, nil
		}
		defer os.RemoveAll(dir)
		ereq.PDFPath = filepath.Join(dir, "return.pdf")
	}

	res, err := s.ERiC.Process(ctx, ereq, cert)
	if ended(err) {
		return cancelled{}, nil
	}
	if err != nil {
		s.log(ctx).Error("eric", "err", err)
		return api.Process500JSONResponse{Error: err.Error()}, nil
	}
	out := api.Process200JSONResponse{Ok: res.Code == 0, Code: res.Code}
	out.Message = nonEmpty(res.Message)
	out.Result = nonEmpty(res.Result)
	out.ServerResponse = nonEmpty(res.ServerResponse)
	if ereq.PDFPath != "" {
		if pdf, err := os.ReadFile(ereq.PDFPath); err == nil {
			out.Pdf = &pdf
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
