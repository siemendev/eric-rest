package server

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/siemendev/eric-rest/api"
	"github.com/siemendev/eric-rest/internal/eric"
)

// dataSet is one data set to validate and, with cert, to send; /process and the /data-sets routes share it.
type dataSet struct {
	dataTypeVersion, xml string
	pdf                  bool
	cert                 *eric.Certificate
	live                 bool
	// liveField names the live flag in messages: send.live on /process, live on /data-sets/send.
	liveField string
	// trustGiven passes a given dataTypeVersion to ERiC as 1.0's /process did, even where the data set says otherwise.
	trustGiven bool
}

// run hands the data set to ERiC and reads what it answered into a ProcessResult; Ok is left to the caller.
func (s *Server) run(ctx context.Context, d dataSet) (api.ProcessResult, *problem) {
	data, err := withManufacturer(d.xml, s.ManufacturerID)
	if err != nil {
		p := badRequest(err.Error())
		return api.ProcessResult{}, &p
	}
	dtv, p := strings.TrimSpace(d.dataTypeVersion), (*problem)(nil)
	if dtv == "" || !d.trustGiven {
		dtv, p = dataTypeVersion(dtv, d.xml)
	}
	if p != nil {
		return api.ProcessResult{}, p
	}

	ereq := eric.Request{XML: data, DataTypeVersion: dtv}
	if d.cert != nil {
		hasMarker := testMarker(data) != ""
		if !d.live && !hasMarker {
			return api.ProcessResult{}, &problem{status: http.StatusBadRequest, typ: errNoTestmerker, detail: "the data set has no Testmerker; set " + d.liveField + " to file a real return"}
		}
		if d.live && hasMarker {
			return api.ProcessResult{}, &problem{status: http.StatusBadRequest, typ: errLiveTestmerker, detail: d.liveField + " is set but the data set has a Testmerker"}
		}
		ereq.Send = true
	}

	if d.pdf {
		dir, err := os.MkdirTemp(s.TmpDir, "print-")
		if err != nil {
			p := failed(err)
			return api.ProcessResult{}, &p
		}
		defer os.RemoveAll(dir)
		ereq.PDFPath = filepath.Join(dir, "return.pdf")
	}

	res, err := s.ERiC.Process(ctx, ereq, d.cert)
	if ended(err) {
		return api.ProcessResult{}, &cancelled
	}
	if err != nil {
		s.log(ctx).Error("eric", "err", err)
		p := failed(err)
		return api.ProcessResult{}, &p
	}
	out := api.ProcessResult{Code: res.Code}
	out.Message = nonEmpty(res.Message)
	out.Result = nonEmpty(res.Result)
	out.ServerResponse = nonEmpty(res.ServerResponse)
	if res.Result != "" {
		if err := readResult(&out, res.Result); err != nil {
			s.log(ctx).Warn("result unreadable", "err", err)
		}
	}
	if res.ServerResponse != "" {
		if err := readServerResponse(&out, res.ServerResponse); err != nil {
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
			s.log(ctx).Error("pdf", "dataTypeVersion", dtv, "send", ereq.Send, "err", err)
			out.PdfError = nonEmpty("ERiC produced no readable PDF")
		}
	}
	s.log(ctx).Info("processed", "dataTypeVersion", dtv, "send", ereq.Send, "code", res.Code)
	return out, nil
}

// rejected is the 422 for a data set ERiC or the tax office server turned down, with all they said about it.
func rejected(r api.ProcessResult) problem {
	detail := value(r.Message)
	if detail == "" {
		detail = "ERiC rejected the data set"
	}
	return problem{
		status: http.StatusUnprocessableEntity, typ: errRejected, detail: detail, code: r.Code,
		dataSet: &dataSetDetails{
			Result: r.Result, ServerResponse: r.ServerResponse, Findings: r.Findings, TeleNumbers: r.TeleNumbers,
			RegistrationReferences: r.RegistrationReferences, Ticket: r.Ticket, Server: r.Server,
		},
	}
}

func passed(r api.ProcessResult) api.DataSetResult {
	return api.DataSetResult{
		Code: r.Code, Result: r.Result, ServerResponse: r.ServerResponse, Findings: r.Findings,
		TeleNumbers: r.TeleNumbers, RegistrationReferences: r.RegistrationReferences, Ticket: r.Ticket,
		Server: r.Server, Pdf: r.Pdf, PdfError: r.PdfError,
	}
}

func (s *Server) Process(ctx context.Context, request api.ProcessRequestObject) (api.ProcessResponseObject, error) {
	req := request.Body
	if req == nil || req.Xml == "" {
		return badRequest("xml is required"), nil
	}
	d := dataSet{dataTypeVersion: value(req.DataTypeVersion), xml: req.Xml, pdf: req.Pdf != nil && *req.Pdf, liveField: "send.live", trustGiven: true}
	if send := req.Send; send != nil {
		if len(send.Certificate) == 0 {
			return badRequest("send.certificate is required"), nil
		}
		d.cert = &eric.Certificate{PKCS12: send.Certificate, PIN: send.Pin}
		d.live = send.Live != nil && *send.Live
	}
	out, p := s.run(ctx, d)
	if p != nil {
		return *p, nil
	}
	out.Ok = out.Code == 0
	return api.Process200JSONResponse(out), nil
}

func (s *Server) ValidateDataSet(ctx context.Context, request api.ValidateDataSetRequestObject) (api.ValidateDataSetResponseObject, error) {
	req := request.Body
	if req == nil || req.Xml == "" {
		return badRequest("xml is required"), nil
	}
	out, p := s.run(ctx, dataSet{dataTypeVersion: value(req.DataTypeVersion), xml: req.Xml, pdf: req.Pdf != nil && *req.Pdf})
	if p != nil {
		return *p, nil
	}
	if out.Code != 0 {
		return rejected(out), nil
	}
	return api.ValidateDataSet200JSONResponse(passed(out)), nil
}

func (s *Server) SendDataSet(ctx context.Context, request api.SendDataSetRequestObject) (api.SendDataSetResponseObject, error) {
	req := request.Body
	if req == nil || req.Xml == "" || len(req.Certificate) == 0 {
		return badRequest("xml and certificate are required"), nil
	}
	out, p := s.run(ctx, dataSet{
		dataTypeVersion: value(req.DataTypeVersion), xml: req.Xml, pdf: req.Pdf != nil && *req.Pdf,
		cert: &eric.Certificate{PKCS12: req.Certificate, PIN: req.Pin}, live: req.Live != nil && *req.Live, liveField: "live",
	})
	if p != nil {
		return *p, nil
	}
	if out.Code != 0 {
		return rejected(out), nil
	}
	return api.SendDataSet200JSONResponse(passed(out)), nil
}

func (s *Server) PrintDataSet(ctx context.Context, request api.PrintDataSetRequestObject) (api.PrintDataSetResponseObject, error) {
	req := request.Body
	if req == nil || req.Xml == "" {
		return badRequest("xml is required"), nil
	}
	out, p := s.run(ctx, dataSet{dataTypeVersion: value(req.DataTypeVersion), xml: req.Xml, pdf: true})
	if p != nil {
		return *p, nil
	}
	if out.Code != 0 {
		return rejected(out), nil
	}
	if out.Pdf == nil {
		return httpProblem(http.StatusInternalServerError, "ERiC produced no readable PDF"), nil
	}
	return api.PrintDataSet200ApplicationpdfResponse{Body: bytes.NewReader(*out.Pdf), ContentLength: int64(len(*out.Pdf))}, nil
}
