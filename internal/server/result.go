package server

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/siemendev/eric-rest/api"
)

// ericResult is EricBearbeiteVorgang's result XML, after ERiC's EricBearbeiteVorgang.xsd.
type ericResult struct {
	XMLName xml.Name
	Success *struct {
		TeleNumbers []string `xml:"Telenummer"`
		References  []string `xml:"Ordnungsbegriff"`
	} `xml:"Erfolg"`
	Findings []ericFinding `xml:",any"`
}

type ericFinding struct {
	XMLName    xml.Name
	Ticket     string `xml:"Nutzdatenticket"`
	Field      string `xml:"Feldidentifikator"`
	Repetition string `xml:"Mehrfachzeilenindex"`
	Form       string `xml:"LfdNrVordruck"`
	Line       string `xml:"VordruckZeilennummer"`
	Context    []struct {
		Name  string `xml:"name,attr"`
		Value string `xml:",chardata"`
	} `xml:"SemantischerIndex"`
	SubArea string `xml:"Untersachbereich"`
	Alias   string `xml:"PrivateKennnummer"`
	Rule    string `xml:"RegelName"`
	ErrorID string `xml:"FachlicheFehlerId"`
	HintID  string `xml:"FachlicheHinweisId"`
	Text    string `xml:"Text"`
}

// serverAnswer is the ELSTER server's answer to a send: the delivery with return codes in its headers.
type serverAnswer struct {
	XMLName  xml.Name
	Ticket   string   `xml:"TransferHeader>TransferTicket"`
	Received string   `xml:"TransferHeader>EingangsDatum"`
	Code     string   `xml:"TransferHeader>RC>Rueckgabe>Code"`
	Text     string   `xml:"TransferHeader>RC>Rueckgabe>Text"`
	Info     []string `xml:"TransferHeader>Zusatz>ElsterInfo"`
	Blocks   []struct {
		Ticket string `xml:"NutzdatenHeader>NutzdatenTicket"`
		Code   string `xml:"NutzdatenHeader>RC>Rueckgabe>Code"`
		Text   string `xml:"NutzdatenHeader>RC>Rueckgabe>Text"`
	} `xml:"DatenTeil>Nutzdatenblock"`
}

// readResult puts ERiC's result XML into out's JSON fields.
func readResult(out *api.ProcessResult, data string) error {
	var doc ericResult
	if err := xml.Unmarshal([]byte(data), &doc); err != nil {
		return err
	}
	if doc.XMLName.Local != "EricBearbeiteVorgang" {
		return fmt.Errorf("unexpected root element %q", doc.XMLName.Local)
	}
	if s := doc.Success; s != nil {
		out.TeleNumbers = list(s.TeleNumbers)
		out.RegistrationReferences = list(s.References)
	}
	var findings []api.Finding
	for _, f := range doc.Findings {
		var sev api.FindingSeverity
		id := f.ErrorID
		switch f.XMLName.Local {
		case "FehlerRegelpruefung":
			sev = api.FindingSeverityError
		case "Hinweis":
			sev, id = api.FindingSeverityHint, f.HintID
		default:
			continue
		}
		item := api.Finding{
			Severity:      sev,
			Text:          text(f.Text),
			Id:            text(id),
			Rule:          text(f.Rule),
			Field:         text(f.Field),
			Form:          number(f.Form),
			Line:          text(f.Line),
			Repetition:    number(f.Repetition),
			SubArea:       text(f.SubArea),
			Alias:         text(f.Alias),
			PayloadTicket: text(f.Ticket),
		}
		var ctx []api.FindingContext
		for _, c := range f.Context {
			ctx = append(ctx, api.FindingContext{Name: strings.TrimSpace(c.Name), Value: strings.TrimSpace(c.Value)})
		}
		if ctx != nil {
			item.Context = &ctx
		}
		findings = append(findings, item)
	}
	if findings != nil {
		out.Findings = &findings
	}
	return nil
}

// readServerResponse puts the server's answer into out's JSON fields.
func readServerResponse(out *api.ProcessResult, data string) error {
	var doc serverAnswer
	if err := xml.Unmarshal([]byte(data), &doc); err != nil {
		return err
	}
	if doc.XMLName.Local != "Elster" {
		return fmt.Errorf("unexpected root element %q", doc.XMLName.Local)
	}
	out.Ticket = text(doc.Ticket)
	a := api.ServerAnswer{Code: text(doc.Code), Text: text(doc.Text), Received: text(doc.Received), Info: list(doc.Info)}
	var payloads []api.PayloadAnswer
	for _, b := range doc.Blocks {
		if strings.TrimSpace(b.Code) == "" && strings.TrimSpace(b.Text) == "" {
			continue
		}
		payloads = append(payloads, api.PayloadAnswer{PayloadTicket: text(b.Ticket), Code: text(b.Code), Text: text(b.Text)})
	}
	if payloads != nil {
		a.Payloads = &payloads
	}
	if a != (api.ServerAnswer{}) {
		out.Server = &a
	}
	return nil
}

func text(s string) *string { return nonEmpty(strings.TrimSpace(s)) }

func number(s string) *int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return nil
	}
	return &n
}

func list(in []string) *[]string {
	var out []string
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	if out == nil {
		return nil
	}
	return &out
}
