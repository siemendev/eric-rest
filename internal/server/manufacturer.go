package server

import (
	"errors"
	"regexp"
	"strings"
)

var (
	transferHeader = regexp.MustCompile(`(?s)<((?:[\w.-]+:)?)TransferHeader\b[^>]*>.*?</(?:[\w.-]+:)?TransferHeader>`)
	herstellerID   = regexp.MustCompile(`(?s)<((?:[\w.-]+:)?)HerstellerID\b[^>]*?(?:/>|>.*?</(?:[\w.-]+:)?HerstellerID>)`)
	datenLieferant = regexp.MustCompile(`<(?:[\w.-]+:)?DatenLieferant\b`)

	// The Anmeldungssteuern cases whose Kz09 has to start with the manufacturer ID of the TransferHeader.
	kz09Case     = regexp.MustCompile(`(?s)<((?:[\w.-]+:)?)(?:Umsatzsteuervoranmeldung|Dauerfristverlaengerung|Umsatzsteuersondervorauszahlung|Lohnsteueranmeldung)\b(?:\s[^>]*[^/])?>.*?</(?:[\w.-]+:)?(?:Umsatzsteuervoranmeldung|Dauerfristverlaengerung|Umsatzsteuersondervorauszahlung|Lohnsteueranmeldung)>`)
	kz09         = regexp.MustCompile(`(?s)<(?:[\w.-]+:)?Kz09\b[^>]*?(?:/>|>(.*?)</(?:[\w.-]+:)?Kz09>)`)
	beforeKz09   = regexp.MustCompile(`</(?:[\w.-]+:)?(?:Jahr|Zeitraum|Steuernummer)>`)
	caseStartTag = regexp.MustCompile(`^<[^>]*>`)
)

// withManufacturer puts the service's manufacturer ID into the data set's TransferHeader, replacing any the caller
// sent; without one it goes before DatenLieferant, its place in the schema.
func withManufacturer(data, id string) (string, error) {
	loc := transferHeader.FindStringSubmatchIndex(data)
	if loc == nil {
		return "", errors.New("the data set has no TransferHeader")
	}
	header, prefix := data[loc[0]:loc[1]], data[loc[2]:loc[3]]
	element := "<" + prefix + "HerstellerID>" + id + "</" + prefix + "HerstellerID>"
	switch {
	case herstellerID.MatchString(header):
		header = herstellerID.ReplaceAllLiteralString(header, element)
	case datenLieferant.MatchString(header):
		at := datenLieferant.FindStringIndex(header)[0]
		header = header[:at] + element + header[at:]
	default:
		return "", errors.New("the TransferHeader has no DatenLieferant")
	}
	return data[:loc[0]] + header + withKz09(data[loc[1]:], id), nil
}

// withKz09 puts the manufacturer ID at the start of Kz09 in VAT and wage tax pre-returns, keeping the adviser's
// details after the first '*'; without a Kz09 it goes after Jahr, Zeitraum and Steuernummer, its place in the schema.
func withKz09(data, id string) string {
	return kz09Case.ReplaceAllStringFunc(data, func(c string) string {
		prefix := kz09Case.FindStringSubmatch(c)[1]
		if m := kz09.FindStringSubmatchIndex(c); m != nil {
			value := ""
			if m[2] >= 0 {
				value = c[m[2]:m[3]]
			}
			rest := ""
			if i := strings.IndexByte(value, '*'); i >= 0 {
				rest = value[i:]
			}
			return c[:m[0]] + "<" + prefix + "Kz09>" + id + rest + "</" + prefix + "Kz09>" + c[m[1]:]
		}
		at := caseStartTag.FindStringIndex(c)[1]
		if ends := beforeKz09.FindAllStringIndex(c, -1); ends != nil {
			at = ends[len(ends)-1][1]
		}
		return c[:at] + "<" + prefix + "Kz09>" + id + "</" + prefix + "Kz09>" + c[at:]
	})
}
