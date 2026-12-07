package server

import (
	"context"
	"errors"
	"net/http"
)

// statusClientClosed is nginx's 499: the client gave up before ERiC got to its request, so nothing ran. Nobody
// reads it but the access log.
const statusClientClosed = 499

func ended(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// cancelled answers any operation whose request ended while it waited for ERiC.
type cancelled struct{}

func (cancelled) visit(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusClientClosed)
	_, err := w.Write([]byte(`{"error":"request ended before ERiC ran it"}`))
	return err
}

func (c cancelled) VisitProcessResponse(w http.ResponseWriter) error         { return c.visit(w) }
func (c cancelled) VisitVersionResponse(w http.ResponseWriter) error         { return c.visit(w) }
func (c cancelled) VisitCheckResponse(w http.ResponseWriter) error           { return c.visit(w) }
func (c cancelled) VisitTaxNumberResponse(w http.ResponseWriter) error       { return c.visit(w) }
func (c cancelled) VisitTaxOfficeStatesResponse(w http.ResponseWriter) error { return c.visit(w) }
func (c cancelled) VisitTaxOfficesResponse(w http.ResponseWriter) error      { return c.visit(w) }
func (c cancelled) VisitTaxOfficeResponse(w http.ResponseWriter) error       { return c.visit(w) }
func (c cancelled) VisitSelectionListsResponse(w http.ResponseWriter) error  { return c.visit(w) }
func (c cancelled) VisitCertificateResponse(w http.ResponseWriter) error     { return c.visit(w) }
func (c cancelled) VisitDecryptResponse(w http.ResponseWriter) error         { return c.visit(w) }
