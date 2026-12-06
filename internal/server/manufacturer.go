package server

import (
	"errors"
	"regexp"
)

var (
	transferHeader = regexp.MustCompile(`(?s)<((?:[\w.-]+:)?)TransferHeader\b[^>]*>.*?</(?:[\w.-]+:)?TransferHeader>`)
	herstellerID   = regexp.MustCompile(`(?s)<((?:[\w.-]+:)?)HerstellerID\b[^>]*?(?:/>|>.*?</(?:[\w.-]+:)?HerstellerID>)`)
	datenLieferant = regexp.MustCompile(`<(?:[\w.-]+:)?DatenLieferant\b`)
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
	return data[:loc[0]] + header + data[loc[1]:], nil
}
