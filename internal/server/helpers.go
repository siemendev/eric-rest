package server

import (
	"context"
	"encoding/xml"
	"errors"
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

// rejection is the 422 body when ERiC turned the input down; any other error is the service's and gets logged.
func (s *Server) rejection(ctx context.Context, err error) *api.Error {
	var e *eric.Error
	if errors.As(err, &e) && e.Code != codeCommonDataMissing {
		return &api.Error{Error: e.Message, Code: &e.Code}
	}
	s.log(ctx).Error("eric", "err", err)
	return nil
}

func failed(err error) api.FailedJSONResponse { return api.FailedJSONResponse{Error: err.Error()} }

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
		return cancelled{}, nil
	}
	if err != nil {
		s.log(ctx).Error("eric", "err", err)
		return api.Version500JSONResponse{FailedJSONResponse: failed(err)}, nil
	}
	var doc struct {
		Libraries []struct {
			Name    string `xml:"Name"`
			Product string `xml:"Produktversion"`
			File    string `xml:"Dateiversion"`
		} `xml:"Bibliothek"`
	}
	if err := xml.Unmarshal([]byte(out), &doc); err != nil {
		return api.Version500JSONResponse{FailedJSONResponse: failed(err)}, nil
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
	req := request.Body
	if req == nil || strings.TrimSpace(req.Value) == "" {
		return api.Check400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse{Error: "kind and value are required"}}, nil
	}
	kind, ok := checks[req.Kind]
	if !ok {
		return api.Check400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse{Error: "unknown kind " + strconv.Quote(string(req.Kind))}}, nil
	}
	err := s.ERiC.Check(ctx, kind, strings.TrimSpace(req.Value))
	if ended(err) {
		return cancelled{}, nil
	}
	if err == nil {
		return api.Check200JSONResponse{Valid: true}, nil
	}
	if e := s.rejection(ctx, err); e != nil {
		return api.Check200JSONResponse{Valid: false, Code: e.Code, Message: &e.Error}, nil
	}
	return api.Check500JSONResponse{FailedJSONResponse: failed(err)}, nil
}

func (s *Server) TaxNumber(ctx context.Context, request api.TaxNumberRequestObject) (api.TaxNumberResponseObject, error) {
	req := request.Body
	if req == nil {
		req = &api.TaxNumberRequest{}
	}
	elster, notice := value(req.Elster), value(req.Notice)
	state, office := value(req.State), value(req.TaxOffice)
	bad := func(msg string) (api.TaxNumberResponseObject, error) {
		return api.TaxNumber400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse{Error: msg}}, nil
	}
	switch {
	case (elster == "") == (notice == ""):
		return bad("either elster or notice is required")
	case notice != "" && state == "" && office == "":
		return bad("notice needs state or taxOffice")
	case elster != "" && (state != "" || office != ""):
		return bad("state and taxOffice only go with notice")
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
	if ended(err) {
		return cancelled{}, nil
	}
	if err != nil {
		if e := s.rejection(ctx, err); e != nil {
			return api.TaxNumber422JSONResponse{RejectedJSONResponse: api.RejectedJSONResponse(*e)}, nil
		}
		return api.TaxNumber500JSONResponse{FailedJSONResponse: failed(err)}, nil
	}
	return api.TaxNumber200JSONResponse{Elster: elster, Notice: notice}, nil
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
	out, err := s.ERiC.TaxOfficeStates(ctx)
	if ended(err) {
		return cancelled{}, nil
	}
	if err != nil {
		s.log(ctx).Error("eric", "err", err)
		return api.TaxOfficeStates500JSONResponse{FailedJSONResponse: failed(err)}, nil
	}
	list, err := parseOffices(out)
	if err != nil {
		return api.TaxOfficeStates500JSONResponse{FailedJSONResponse: failed(err)}, nil
	}
	return api.TaxOfficeStates200JSONResponse(list), nil
}

func (s *Server) TaxOffices(ctx context.Context, request api.TaxOfficesRequestObject) (api.TaxOfficesResponseObject, error) {
	state, test := value(request.Params.State), request.Params.Test != nil && *request.Params.Test
	if (state == "") == !test {
		return api.TaxOffices400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse{Error: "either state or test=true is required"}}, nil
	}
	var out string
	var err error
	if test {
		out, err = s.ERiC.TestTaxOffices(ctx)
	} else {
		out, err = s.ERiC.TaxOffices(ctx, state)
	}
	if ended(err) {
		return cancelled{}, nil
	}
	if err != nil {
		if e := s.rejection(ctx, err); e != nil {
			return api.TaxOffices422JSONResponse{RejectedJSONResponse: api.RejectedJSONResponse(*e)}, nil
		}
		return api.TaxOffices500JSONResponse{FailedJSONResponse: failed(err)}, nil
	}
	list, err := parseOffices(out)
	if err != nil {
		return api.TaxOffices500JSONResponse{FailedJSONResponse: failed(err)}, nil
	}
	return api.TaxOffices200JSONResponse(list), nil
}

func (s *Server) TaxOffice(ctx context.Context, request api.TaxOfficeRequestObject) (api.TaxOfficeResponseObject, error) {
	out, err := s.ERiC.TaxOffice(ctx, request.Number)
	if ended(err) {
		return cancelled{}, nil
	}
	if err != nil {
		if code(err) == codeNoData {
			return api.TaxOffice404JSONResponse{Error: err.Error()}, nil
		}
		if e := s.rejection(ctx, err); e != nil {
			return api.TaxOffice422JSONResponse{RejectedJSONResponse: api.RejectedJSONResponse(*e)}, nil
		}
		return api.TaxOffice500JSONResponse{FailedJSONResponse: failed(err)}, nil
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
		return api.TaxOffice500JSONResponse{FailedJSONResponse: failed(err)}, nil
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
	out, err := s.ERiC.SelectionLists(ctx, request.DataTypeVersion, value(request.Params.Field))
	if ended(err) {
		return cancelled{}, nil
	}
	if err != nil {
		if c := code(err); c == codeNoData || c == codeUnknownDataType {
			return api.SelectionLists404JSONResponse{Error: err.Error()}, nil
		}
		if e := s.rejection(ctx, err); e != nil {
			return api.SelectionLists422JSONResponse{RejectedJSONResponse: api.RejectedJSONResponse(*e)}, nil
		}
		return api.SelectionLists500JSONResponse{FailedJSONResponse: failed(err)}, nil
	}
	var doc struct {
		Lists []struct {
			Field  string   `xml:"Feldkennung"`
			Values []string `xml:"ListenElement"`
		} `xml:"AuswahlListe"`
	}
	if err := xml.Unmarshal([]byte(out), &doc); err != nil {
		return api.SelectionLists500JSONResponse{FailedJSONResponse: failed(err)}, nil
	}
	res := api.SelectionLists200JSONResponse{}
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
	req := request.Body
	if req == nil || len(req.Certificate) == 0 {
		return api.Certificate400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse{Error: "certificate is required"}}, nil
	}
	out, err := s.ERiC.CertificateDetails(ctx, eric.Certificate{PKCS12: req.Certificate, PIN: req.Pin})
	if ended(err) {
		return cancelled{}, nil
	}
	if err != nil {
		if e := s.rejection(ctx, err); e != nil {
			return api.Certificate422JSONResponse{RejectedJSONResponse: api.RejectedJSONResponse(*e)}, nil
		}
		return api.Certificate500JSONResponse{FailedJSONResponse: failed(err)}, nil
	}
	var doc struct {
		Signature  *certificateKey `xml:"Signaturzertifikateigenschaften"`
		Encryption *certificateKey `xml:"Verschluesselungszertifikateigenschaften"`
	}
	if err := xml.Unmarshal([]byte(out), &doc); err != nil {
		return api.Certificate500JSONResponse{FailedJSONResponse: failed(err)}, nil
	}
	return api.Certificate200JSONResponse{Signature: doc.Signature.api(), Encryption: doc.Encryption.api()}, nil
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
	req := request.Body
	if req == nil || len(req.Certificate) == 0 || strings.TrimSpace(req.Data) == "" {
		return api.Decrypt400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse{Error: "certificate and data are required"}}, nil
	}
	out, err := s.ERiC.Decode(ctx, eric.Certificate{PKCS12: req.Certificate, PIN: req.Pin}, strings.TrimSpace(req.Data))
	if ended(err) {
		return cancelled{}, nil
	}
	if err != nil {
		if e := s.rejection(ctx, err); e != nil {
			return api.Decrypt422JSONResponse{RejectedJSONResponse: api.RejectedJSONResponse(*e)}, nil
		}
		return api.Decrypt500JSONResponse{FailedJSONResponse: failed(err)}, nil
	}
	return api.Decrypt200JSONResponse{Data: []byte(out)}, nil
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
