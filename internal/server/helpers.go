package server

import (
	"context"
	"encoding/xml"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/siemendev/eric-rest/api"
	"github.com/siemendev/eric-rest/internal/eric"
)

const (
	codeNoData            = 610001008
	codeUnknownDataType   = 610001042
	codeCommonDataMissing = 610001045
)

// rejection is the 422 when ERiC turned the input down; any other error is the service's and gets logged.
func (s *Server) rejection(ctx context.Context, err error) (problem, bool) {
	var e *eric.Error
	if errors.As(err, &e) && e.Code != codeCommonDataMissing {
		return problem{status: http.StatusUnprocessableEntity, typ: errRejected, detail: e.Message, code: e.Code}, true
	}
	s.log(ctx).Error("eric", "err", err)
	return problem{}, false
}

func failed(err error) problem {
	return problem{status: http.StatusInternalServerError, detail: err.Error(), code: code(err)}
}

func badRequest(detail string) problem { return httpProblem(http.StatusBadRequest, detail) }

func noData(err error) problem {
	return problem{status: http.StatusNotFound, typ: errNoData, detail: err.Error(), code: code(err)}
}

func code(err error) int32 {
	var e *eric.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return 0
}

func (s *Server) Version(ctx context.Context, _ api.VersionRequestObject) (api.VersionResponseObject, error) {
	out, err := s.ERiC.Version(ctx)
	if ended(err) {
		return cancelled, nil
	}
	if err != nil {
		s.log(ctx).Error("eric", "err", err)
		return failed(err), nil
	}
	var doc struct {
		Libraries []struct {
			Name    string `xml:"Name"`
			Product string `xml:"Produktversion"`
			File    string `xml:"Dateiversion"`
		} `xml:"Bibliothek"`
	}
	if err := xml.Unmarshal([]byte(out), &doc); err != nil {
		return failed(err), nil
	}
	res := api.Version200JSONResponse{Service: s.ServiceVersion, Package: nonEmpty(s.Package), Libraries: []api.Library{}}
	for _, l := range doc.Libraries {
		res.Libraries = append(res.Libraries, api.Library{Name: l.Name, ProductVersion: dotted(l.Product), FileVersion: dotted(l.File)})
	}
	return res, nil
}

// dotted turns ERiC's "45, 2, 4, 0" into "45.2.4.0".
func dotted(v string) string { return strings.ReplaceAll(strings.ReplaceAll(v, " ", ""), ",", ".") }

var checks = map[api.CheckRequestKind]eric.Check{
	api.CheckRequestKindTaxNumber:       eric.CheckTaxNumber,
	api.CheckRequestKindTaxOfficeNumber: eric.CheckTaxOffice,
	api.CheckRequestKindTaxId:           eric.CheckTaxID,
	api.CheckRequestKindBusinessId:      eric.CheckBusinessID,
	api.CheckRequestKindIban:            eric.CheckIBAN,
	api.CheckRequestKindBic:             eric.CheckBIC,
	api.CheckRequestKindEwAz:            eric.CheckEWAz,
}

func (s *Server) Check(ctx context.Context, request api.CheckRequestObject) (api.CheckResponseObject, error) {
	out, p := s.check(ctx, request.Body)
	if p != nil {
		return *p, nil
	}
	return api.Check200JSONResponse(out), nil
}

func (s *Server) CheckIdentifier(ctx context.Context, request api.CheckIdentifierRequestObject) (api.CheckIdentifierResponseObject, error) {
	out, p := s.check(ctx, request.Body)
	if p != nil {
		return *p, nil
	}
	return api.CheckIdentifier200JSONResponse(out), nil
}

func (s *Server) check(ctx context.Context, req *api.CheckRequest) (api.CheckResult, *problem) {
	if req == nil || strings.TrimSpace(req.Value) == "" {
		return fail[api.CheckResult](badRequest("kind and value are required"))
	}
	kind, ok := checks[req.Kind]
	if !ok {
		return fail[api.CheckResult](badRequest("unknown kind " + strconv.Quote(string(req.Kind))))
	}
	err := s.ERiC.Check(ctx, kind, strings.TrimSpace(req.Value))
	if ended(err) {
		return fail[api.CheckResult](cancelled)
	}
	if err == nil {
		return api.CheckResult{Valid: true}, nil
	}
	if p, ok := s.rejection(ctx, err); ok {
		return api.CheckResult{Valid: false, Code: &p.code, Message: &p.detail}, nil
	}
	return fail[api.CheckResult](failed(err))
}

// fail is an operation's answer when it ends in p.
func fail[T any](p problem) (T, *problem) {
	var zero T
	return zero, &p
}

// answered turns error answers from ERiC into problems: a rejection or, otherwise, the service's failure.
func (s *Server) answered(ctx context.Context, err error) *problem {
	if ended(err) {
		return &cancelled
	}
	if p, ok := s.rejection(ctx, err); ok {
		return &p
	}
	p := failed(err)
	return &p
}

func (s *Server) TaxNumber(ctx context.Context, request api.TaxNumberRequestObject) (api.TaxNumberResponseObject, error) {
	out, p := s.taxNumber(ctx, request.Body)
	if p != nil {
		return *p, nil
	}
	return api.TaxNumber200JSONResponse(out), nil
}

func (s *Server) ConvertTaxNumber(ctx context.Context, request api.ConvertTaxNumberRequestObject) (api.ConvertTaxNumberResponseObject, error) {
	out, p := s.taxNumber(ctx, request.Body)
	if p != nil {
		return *p, nil
	}
	return api.ConvertTaxNumber200JSONResponse(out), nil
}

func (s *Server) taxNumber(ctx context.Context, req *api.TaxNumberRequest) (api.TaxNumber, *problem) {
	if req == nil {
		req = &api.TaxNumberRequest{}
	}
	elster, notice := value(req.Elster), value(req.Notice)
	state, office := value(req.State), value(req.TaxOffice)
	switch {
	case (elster == "") == (notice == ""):
		return fail[api.TaxNumber](badRequest("either elster or notice is required"))
	case notice != "" && state == "" && office == "":
		return fail[api.TaxNumber](badRequest("notice needs state or taxOffice"))
	case elster != "" && (state != "" || office != ""):
		return fail[api.TaxNumber](badRequest("state and taxOffice only go with notice"))
	}

	var err error
	if notice != "" {
		elster, err = s.ERiC.ElsterTaxNumber(ctx, notice, state, office)
	} else {
		err = s.ERiC.Check(ctx, eric.CheckTaxNumber, elster)
	}
	if err == nil {
		notice, err = s.ERiC.FormatTaxNumber(ctx, elster)
	}
	if err != nil {
		return api.TaxNumber{}, s.answered(ctx, err)
	}
	return api.TaxNumber{Elster: elster, Notice: notice}, nil
}

type officeList struct {
	States []struct {
		Number string `xml:"FinanzamtLandNummer"`
		Name   string `xml:"Name"`
	} `xml:"FinanzamtLand"`
	Offices []struct {
		Number string `xml:"BuFaNummer"`
		Name   string `xml:"Name"`
	} `xml:"Finanzamt"`
}

func (l officeList) entries() []api.TaxOfficeEntry {
	out := []api.TaxOfficeEntry{}
	for _, e := range l.States {
		out = append(out, api.TaxOfficeEntry{Number: e.Number, Name: e.Name})
	}
	for _, e := range l.Offices {
		out = append(out, api.TaxOfficeEntry{Number: e.Number, Name: e.Name})
	}
	return out
}

func parseOffices(data string) ([]api.TaxOfficeEntry, error) {
	var l officeList
	if err := xml.Unmarshal([]byte(data), &l); err != nil {
		return nil, err
	}
	return l.entries(), nil
}

func (s *Server) TaxOfficeStates(ctx context.Context, _ api.TaxOfficeStatesRequestObject) (api.TaxOfficeStatesResponseObject, error) {
	list, p := s.states(ctx)
	if p != nil {
		return *p, nil
	}
	return api.TaxOfficeStates200JSONResponse(list), nil
}

func (s *Server) States(ctx context.Context, _ api.StatesRequestObject) (api.StatesResponseObject, error) {
	list, p := s.states(ctx)
	if p != nil {
		return *p, nil
	}
	return api.States200JSONResponse(list), nil
}

func (s *Server) states(ctx context.Context) ([]api.TaxOfficeEntry, *problem) {
	out, err := s.ERiC.TaxOfficeStates(ctx)
	if ended(err) {
		return fail[[]api.TaxOfficeEntry](cancelled)
	}
	if err != nil {
		s.log(ctx).Error("eric", "err", err)
		return fail[[]api.TaxOfficeEntry](failed(err))
	}
	return offices(out)
}

func (s *Server) TaxOffices(ctx context.Context, request api.TaxOfficesRequestObject) (api.TaxOfficesResponseObject, error) {
	state, test := value(request.Params.State), request.Params.Test != nil && *request.Params.Test
	if (state == "") == !test {
		return badRequest("either state or test=true is required"), nil
	}
	list, p := s.taxOffices(ctx, state, test)
	if p != nil {
		return *p, nil
	}
	return api.TaxOffices200JSONResponse(list), nil
}

func (s *Server) StateTaxOffices(ctx context.Context, request api.StateTaxOfficesRequestObject) (api.StateTaxOfficesResponseObject, error) {
	list, p := s.taxOffices(ctx, strings.TrimSpace(request.State), false)
	if p != nil {
		return *p, nil
	}
	return api.StateTaxOffices200JSONResponse(list), nil
}

func (s *Server) TestTaxOffices(ctx context.Context, _ api.TestTaxOfficesRequestObject) (api.TestTaxOfficesResponseObject, error) {
	list, p := s.taxOffices(ctx, "", true)
	if p != nil {
		return *p, nil
	}
	return api.TestTaxOffices200JSONResponse(list), nil
}

func (s *Server) taxOffices(ctx context.Context, state string, test bool) ([]api.TaxOfficeEntry, *problem) {
	var out string
	var err error
	if test {
		out, err = s.ERiC.TestTaxOffices(ctx)
	} else {
		out, err = s.ERiC.TaxOffices(ctx, state)
	}
	if err != nil {
		return nil, s.answered(ctx, err)
	}
	return offices(out)
}

func offices(data string) ([]api.TaxOfficeEntry, *problem) {
	list, err := parseOffices(data)
	if err != nil {
		return fail[[]api.TaxOfficeEntry](failed(err))
	}
	return list, nil
}

func (s *Server) TaxOffice(ctx context.Context, request api.TaxOfficeRequestObject) (api.TaxOfficeResponseObject, error) {
	out, err := s.ERiC.TaxOffice(ctx, request.Number)
	if ended(err) {
		return cancelled, nil
	}
	if err != nil {
		if code(err) == codeNoData {
			return noData(err), nil
		}
		if p, ok := s.rejection(ctx, err); ok {
			return p, nil
		}
		return failed(err), nil
	}
	var doc struct {
		Data struct {
			Number    string `xml:"BuFaNr"`
			Name      string `xml:"Name"`
			Addresses []struct {
				Type     string `xml:"typ,attr"`
				Postcode string `xml:"PLZ"`
				City     string `xml:"Ort"`
				Street   string `xml:"Strasse"`
				PostBox  string `xml:"Postfachnummer"`
			} `xml:"AdresseListe>Adresse"`
			Contacts []struct {
				Label string `xml:"Bezeichnung"`
				Value string `xml:"Inhalt"`
			} `xml:"KontaktListe>Kontakt"`
			Accounts []struct {
				IBAN   string `xml:"IBAN"`
				BIC    string `xml:"BIC"`
				Bank   string `xml:"Finanzinstitut"`
				Holder string `xml:"Kontoinhaber"`
			} `xml:"BankverbindungListe>Bankverbindung"`
			OpeningHours []string `xml:"OeffnungszeitListe>Oeffnungszeit"`
			Remarks      []string `xml:"BemerkungListe>Bemerkung"`
			MainOffice   *struct {
				Number string `xml:"BuFaNr"`
				Name   string `xml:"Name"`
			} `xml:"Hauptstelle"`
		} `xml:"Finanzamtsdaten"`
	}
	if err := xml.Unmarshal([]byte(out), &doc); err != nil {
		return failed(err), nil
	}
	d := doc.Data
	res := api.TaxOffice200JSONResponse{
		Number: d.Number, Name: d.Name,
		Addresses: []api.TaxOfficeAddress{}, Contacts: []api.TaxOfficeContact{}, BankAccounts: []api.BankAccount{},
		OpeningHours: trimmed(d.OpeningHours), Remarks: trimmed(d.Remarks),
	}
	if m := d.MainOffice; m != nil {
		res.MainOffice = &api.TaxOfficeEntry{Number: m.Number, Name: m.Name}
	}
	for _, a := range d.Addresses {
		res.Addresses = append(res.Addresses, api.TaxOfficeAddress{Type: a.Type, Postcode: nonEmpty(a.Postcode), City: nonEmpty(a.City), Street: nonEmpty(a.Street), PostBox: nonEmpty(a.PostBox)})
	}
	for _, c := range d.Contacts {
		res.Contacts = append(res.Contacts, api.TaxOfficeContact{Label: c.Label, Value: c.Value})
	}
	for _, a := range d.Accounts {
		res.BankAccounts = append(res.BankAccounts, api.BankAccount{Iban: nonEmpty(a.IBAN), Bic: nonEmpty(a.BIC), Bank: nonEmpty(a.Bank), Holder: nonEmpty(a.Holder)})
	}
	return res, nil
}

func (s *Server) SelectionLists(ctx context.Context, request api.SelectionListsRequestObject) (api.SelectionListsResponseObject, error) {
	lists, p := s.selectionLists(ctx, request.DataTypeVersion, value(request.Params.Field))
	if p != nil {
		return *p, nil
	}
	return api.SelectionLists200JSONResponse(lists), nil
}

func (s *Server) DataTypeSelectionLists(ctx context.Context, request api.DataTypeSelectionListsRequestObject) (api.DataTypeSelectionListsResponseObject, error) {
	lists, p := s.selectionLists(ctx, request.DataTypeVersion, value(request.Params.Field))
	if p != nil {
		return *p, nil
	}
	return api.DataTypeSelectionLists200JSONResponse(lists), nil
}

func (s *Server) selectionLists(ctx context.Context, dataTypeVersion, field string) ([]api.SelectionList, *problem) {
	out, err := s.ERiC.SelectionLists(ctx, dataTypeVersion, field)
	if err != nil {
		if c := code(err); !ended(err) && (c == codeNoData || c == codeUnknownDataType) {
			return fail[[]api.SelectionList](noData(err))
		}
		return nil, s.answered(ctx, err)
	}
	var doc struct {
		Lists []struct {
			Field  string   `xml:"Feldkennung"`
			Values []string `xml:"ListenElement"`
		} `xml:"AuswahlListe"`
	}
	if err := xml.Unmarshal([]byte(out), &doc); err != nil {
		return fail[[]api.SelectionList](failed(err))
	}
	res := []api.SelectionList{}
	for _, l := range doc.Lists {
		values := l.Values
		if values == nil {
			values = []string{}
		}
		res = append(res, api.SelectionList{Field: l.Field, Values: values})
	}
	return res, nil
}

func (s *Server) Certificate(ctx context.Context, request api.CertificateRequestObject) (api.CertificateResponseObject, error) {
	out, p := s.certificate(ctx, request.Body)
	if p != nil {
		return *p, nil
	}
	return api.Certificate200JSONResponse(out), nil
}

func (s *Server) InspectCertificate(ctx context.Context, request api.InspectCertificateRequestObject) (api.InspectCertificateResponseObject, error) {
	out, p := s.certificate(ctx, request.Body)
	if p != nil {
		return *p, nil
	}
	return api.InspectCertificate200JSONResponse(out), nil
}

func (s *Server) certificate(ctx context.Context, req *api.CertificateRequest) (api.Certificate, *problem) {
	if req == nil || len(req.Certificate) == 0 {
		return fail[api.Certificate](badRequest("certificate is required"))
	}
	out, err := s.ERiC.CertificateDetails(ctx, eric.Certificate{PKCS12: req.Certificate, PIN: req.Pin})
	if err != nil {
		return api.Certificate{}, s.answered(ctx, err)
	}
	var doc struct {
		Signature  *certificateKey `xml:"Signaturzertifikateigenschaften"`
		Encryption *certificateKey `xml:"Verschluesselungszertifikateigenschaften"`
	}
	if err := xml.Unmarshal([]byte(out), &doc); err != nil {
		return fail[api.Certificate](failed(err))
	}
	return api.Certificate{Signature: doc.Signature.api(), Encryption: doc.Encryption.api()}, nil
}

type distinguishedName struct {
	Parts []struct {
		Name  string `xml:"Name"`
		Value string `xml:"Wert"`
	} `xml:"Info"`
}

func (d distinguishedName) String() string {
	parts := make([]string, len(d.Parts))
	for i, p := range d.Parts {
		parts[i] = p.Name + "=" + p.Value
	}
	return strings.Join(parts, ", ")
}

type certificateKey struct {
	IssuedAt       string            `xml:"AusgestelltAm"`
	ValidUntil     string            `xml:"GueltigBis"`
	Algorithm      string            `xml:"Signaturalgorithmus"`
	MD5            string            `xml:"PublicKeyMD5"`
	SHA1           string            `xml:"PublicKeySHA1"`
	Bits           string            `xml:"PublicKeyBitLength"`
	Issuer         distinguishedName `xml:"Issuer"`
	Subject        distinguishedName `xml:"Subjekt"`
	IDType         string            `xml:"Identifikationsmerkmaltyp"`
	RegistrantType string            `xml:"Registrierertyp"`
	Verification   string            `xml:"Verifikationsart"`
	TokenType      string            `xml:"TokenTyp"`
	Test           string            `xml:"Testzertifikat"`
}

func (k *certificateKey) api() *api.CertificateKey {
	if k == nil {
		return nil
	}
	out := &api.CertificateKey{
		IssuedAt:           asn1Time(k.IssuedAt),
		ValidUntil:         asn1Time(k.ValidUntil),
		SignatureAlgorithm: nonEmpty(k.Algorithm),
		PublicKeyMd5:       nonEmpty(k.MD5),
		PublicKeySha1:      nonEmpty(k.SHA1),
		Issuer:             nonEmpty(k.Issuer.String()),
		Subject:            nonEmpty(k.Subject.String()),
		IdType:             nonEmpty(k.IDType),
		RegistrantType:     nonEmpty(k.RegistrantType),
		Verification:       nonEmpty(k.Verification),
		TokenType:          nonEmpty(k.TokenType),
	}
	if bits, err := strconv.Atoi(k.Bits); err == nil {
		out.PublicKeyBits = &bits
	}
	if test, err := strconv.ParseBool(k.Test); err == nil {
		out.Test = &test
	}
	return out
}

// asn1Time reads a certificate's GeneralizedTime (20250710092307Z) or UTCTime (250710092307Z).
func asn1Time(v string) *time.Time {
	for _, layout := range []string{"20060102150405Z", "060102150405Z"} {
		if t, err := time.Parse(layout, v); err == nil {
			return &t
		}
	}
	return nil
}

func (s *Server) Decrypt(ctx context.Context, request api.DecryptRequestObject) (api.DecryptResponseObject, error) {
	out, p := s.decrypt(ctx, request.Body)
	if p != nil {
		return *p, nil
	}
	return api.Decrypt200JSONResponse(out), nil
}

func (s *Server) DecryptData(ctx context.Context, request api.DecryptDataRequestObject) (api.DecryptDataResponseObject, error) {
	out, p := s.decrypt(ctx, request.Body)
	if p != nil {
		return *p, nil
	}
	return api.DecryptData200JSONResponse(out), nil
}

func (s *Server) decrypt(ctx context.Context, req *api.DecryptRequest) (api.Decrypted, *problem) {
	if req == nil || len(req.Certificate) == 0 || strings.TrimSpace(req.Data) == "" {
		return fail[api.Decrypted](badRequest("certificate and data are required"))
	}
	out, err := s.ERiC.Decode(ctx, eric.Certificate{PKCS12: req.Certificate, PIN: req.Pin}, strings.TrimSpace(req.Data))
	if err != nil {
		return api.Decrypted{}, s.answered(ctx, err)
	}
	return api.Decrypted{Data: []byte(out)}, nil
}

func trimmed(lines []string) []string {
	out := []string{}
	for _, l := range lines {
		out = append(out, strings.TrimSpace(l))
	}
	return out
}

func value(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}
