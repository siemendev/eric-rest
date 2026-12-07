package server

import (
	"context"
	"errors"
	"time"

	"github.com/siemendev/eric-rest/internal/eric"
	"github.com/siemendev/eric-rest/internal/metrics"
)

// instrumented counts every call to ERiC by operation and result.
type instrumented struct {
	ERiC
	m *metrics.Metrics
}

func (e instrumented) observe(operation string, start time.Time, err error) {
	result := metrics.ResultOK
	if _, ok := errors.AsType[*eric.Error](err); ok {
		result = metrics.ResultRejected
	} else if ended(err) {
		result = metrics.ResultCancelled
	} else if err != nil {
		result = metrics.ResultFailed
	}
	e.m.Call(operation, result, time.Since(start))
}

func (e instrumented) Process(ctx context.Context, req eric.Request, cert *eric.Certificate) (eric.Result, error) {
	start := time.Now()
	res, err := e.ERiC.Process(ctx, req, cert)
	switch {
	case err != nil:
		e.observe("process", start, err)
	case res.Code != 0:
		e.m.Call("process", metrics.ResultRejected, time.Since(start))
		e.m.ProcessResult(res.Code)
	default:
		e.m.Call("process", metrics.ResultOK, time.Since(start))
		e.m.ProcessResult(0)
	}
	return res, err
}

func (e instrumented) Version(ctx context.Context) (string, error) {
	start := time.Now()
	out, err := e.ERiC.Version(ctx)
	e.observe("version", start, err)
	return out, err
}

func (e instrumented) Check(ctx context.Context, kind eric.Check, value string) error {
	start := time.Now()
	err := e.ERiC.Check(ctx, kind, value)
	e.observe("check", start, err)
	return err
}

func (e instrumented) FormatTaxNumber(ctx context.Context, elster string) (string, error) {
	start := time.Now()
	out, err := e.ERiC.FormatTaxNumber(ctx, elster)
	e.observe("format_tax_number", start, err)
	return out, err
}

func (e instrumented) ElsterTaxNumber(ctx context.Context, notice, state, taxOffice string) (string, error) {
	start := time.Now()
	out, err := e.ERiC.ElsterTaxNumber(ctx, notice, state, taxOffice)
	e.observe("elster_tax_number", start, err)
	return out, err
}

func (e instrumented) TaxOfficeStates(ctx context.Context) (string, error) {
	start := time.Now()
	out, err := e.ERiC.TaxOfficeStates(ctx)
	e.observe("tax_office_states", start, err)
	return out, err
}

func (e instrumented) TaxOffices(ctx context.Context, state string) (string, error) {
	start := time.Now()
	out, err := e.ERiC.TaxOffices(ctx, state)
	e.observe("tax_offices", start, err)
	return out, err
}

func (e instrumented) TestTaxOffices(ctx context.Context) (string, error) {
	start := time.Now()
	out, err := e.ERiC.TestTaxOffices(ctx)
	e.observe("test_tax_offices", start, err)
	return out, err
}

func (e instrumented) TaxOffice(ctx context.Context, number string) (string, error) {
	start := time.Now()
	out, err := e.ERiC.TaxOffice(ctx, number)
	e.observe("tax_office", start, err)
	return out, err
}

func (e instrumented) SelectionLists(ctx context.Context, dataTypeVersion, field string) (string, error) {
	start := time.Now()
	out, err := e.ERiC.SelectionLists(ctx, dataTypeVersion, field)
	e.observe("selection_lists", start, err)
	return out, err
}

func (e instrumented) CertificateDetails(ctx context.Context, cert eric.Certificate) (string, error) {
	start := time.Now()
	out, err := e.ERiC.CertificateDetails(ctx, cert)
	e.observe("certificate_details", start, err)
	return out, err
}

func (e instrumented) Decode(ctx context.Context, cert eric.Certificate, base64 string) (string, error) {
	start := time.Now()
	out, err := e.ERiC.Decode(ctx, cert, base64)
	e.observe("decode", start, err)
	return out, err
}
