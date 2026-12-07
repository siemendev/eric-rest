package server

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// naming is how ERiC's Datenartversionmatrix names the datenartVersion of a Verfahren and DatenArt: stem alone, or
// stem, "_" and the version attribute of the Nutzdaten root element when version is set. The schema of each data
// type fixes that attribute to the matrix's year or version.
type naming struct {
	stem    string
	version *regexp.Regexp
}

var (
	yearVersion   = regexp.MustCompile(`^20\d\d$`)
	numberVersion = regexp.MustCompile(`^[1-9]\d{0,2}$`)
	// KapEStInvStG is named by year only from 2022; earlier years have numbers of their own.
	kapEStInvStGYear = regexp.MustCompile(`^20(2[2-9]|[3-9]\d)$`)
	fseYear          = regexp.MustCompile(`^20\d\d01$`)
)

func fixed(name string) naming    { return naming{stem: name} }
func byYear(stem string) naming   { return naming{stem: stem, version: yearVersion} }
func byNumber(stem string) naming { return naming{stem: stem, version: numberVersion} }
func numbered(names ...string) []naming {
	out := make([]naming, len(names))
	for i, n := range names {
		out[i] = byNumber(n)
	}
	return out
}

// dataTypes follows ERiC 45's Datenartversionmatrix. Keys are Verfahren/DatenArt, Verfahren/* for every DatenArt of
// a Verfahren, and Verfahren/DatenArt/root where the Nutzdaten root element tells the datenartVersions apart. Left
// out are the data types whose year or version is not in the XML: E-Bilanz (its taxonomy), IBANMeldung and the
// ElsterLohn2 notifications (no version attribute), and the years before the new Nutzdaten structure.
var dataTypes = func() map[string]naming {
	m := map[string]naming{
		"ElsterKontoabfrage/*": byNumber("ElsterKontoabfrage"),
		"ElsterLohn/*":         fixed("ElsterLohn"),
		"ElsterKMV/*":          fixed("ElsterKMV"),

		"ElsterAnmeldung/LStA":     byYear("LStA"),
		"ElsterAnmeldung/StAbS50a": byYear("StAbS50a"),
		"ElsterAnmeldung/UStVA":    byYear("UStVA"),

		"ElsterErklaerung/ESt":                     byYear("ESt"),
		"ElsterErklaerung/EStbeschraenkt":          byYear("EStbeschraenkt"),
		"ElsterErklaerung/34a":                     byYear("34a"),
		"ElsterErklaerung/EUER":                    byYear("EUER"),
		"ElsterErklaerung/FEIN/E90":                byYear("FEIN_90"),
		"ElsterErklaerung/FEIN/E95":                byYear("FEIN_95"),
		"ElsterErklaerung/GewSt":                   byYear("GewSt"),
		"ElsterErklaerung/GewStZ":                  byYear("GewStZ"),
		"ElsterErklaerung/KSt/E30":                 byYear("KSt_30"),
		"ElsterErklaerung/KStZ":                    byYear("KStZ"),
		"ElsterErklaerung/USt":                     byYear("USt"),
		"ElsterErklaerung/Gewinnermittlung13aEStG": byYear("Gewinnermittlung13aEStG"),

		"ElsterKapESt/KapEStA":      byYear("KapEStA"),
		"ElsterKapESt/KapEStInvStG": {stem: "KapEStInvStG", version: kapEStInvStGYear},

		"ElsterExtern/ZMDO": fixed("ZMDO"),

		"ElsterSignatur/Kontoinformation": fixed("Kontoinformation"),

		"ElsterLavendel/ELeVErmaessigung": byYear("ELeVErmaessigung"),

		"ElsterBereitstellung/EPAntwort":        fixed("EPAntwort"),
		"ElsterBereitstellung/EPBescheid":       fixed("ElsterBereitstellung"),
		"ElsterBereitstellung/EPKurzmitteilung": fixed("EPKurzmitteilung"),
		"ElsterBereitstellung/EPMitteilung":     fixed("ElsterBereitstellung"),
		"ElsterBereitstellung/OZGPPNachricht":   fixed("OZGPPNachricht"),

		"ElsterFSE/FsEVerein": {stem: "ElsterFSE_Verein", version: fseYear},
	}
	for _, n := range []string{"FZLMitteilung", "NGNMitteilung", "VAGMitteilung"} {
		m["ElsterKMV/"+n] = fixed(n)
	}
	for _, n := range []string{"SpezRechtAntrag", "SpezRechtTeilnahme", "SpezRechtFreischaltung", "SpezRechtListe", "SpezRechtStorno"} {
		m["ElsterBRM/"+n] = fixed(n)
	}
	for _, n := range []string{"EUn", "PersG", "KapG", "KapGAus"} {
		m["ElsterFSE/"+n] = naming{stem: "ElsterFSE_" + n, version: fseYear}
	}
	for verfahren, list := range map[string][]naming{
		"ElsterAnmeldung": numbered("BauleistungStAbAnmeldung", "BauleistungStAbErstattung", "VGNAnmeldungHB",
			"WTBAnmeldungHB", "KTTAnmeldungHH", "UENSTAnmeldungBE", "VGNAnmeldungBE", "VGNAnmeldungHH", "UStAKfzEinzel",
			"MindestStUnternehmenEU"),
		"ElsterErklaerung": numbered("AStGHZB", "Erbschaftsteuer", "FEINBeteiligtendaten", "InvStG51Feststellung",
			"Grundsteuerwert", "GrundsteuerBW", "GrundsteuerBY", "GrundsteuerHE", "GrundsteuerHH", "GrundsteuerNI",
			"Schenkungsteuer"),
		"ElsterDatenabholung": numbered("ElsterVaStDaten", "Statusabfrage", "PostfachAnfrage", "PostfachBestaetigung",
			"PostfachStatus"),
		"ElsterBRM": numbered("DivaEinwilligungUpdateBRM", "DivaEinwilligungAnlageBRM", "DivaEinwilligungFreisch",
			"DivaWiderrufBRM", "DivaErgebnisliste", "LStHVVMAnlage", "LStHVVMUpdate", "VMWiderruf", "VollmachtDetails",
			"AbrufvollmachtAnlage", "VollfAAnlage", "VollfAUpdate", "VMoVMVStBAnlage", "VMoVMVStBUpdate",
			"VMoVMVFreischaltung"),
		"ElsterBRMOrg":      numbered("LStHVDivaAdresseBRM", "VNoVMVRegistrierung", "VNoVMVUpdate", "VNoVMVLoeschung"),
		"ElsterVollmachtDB": numbered("VMErgebnisListeVNSicht"),
		"ElsterSignatur":    numbered("DauerPostBeStAntrag", "DauerPostBeStWiderruf"),
		"ElsterNachricht": numbered("AntrAnsaessigkeitBesch", "Einspruch", "EinspruchNachtrag", "EinspruchRuecknahme",
			"Fristverlaengerung", "AnpassungVorauszahlung", "SonstigeNachrichten", "AenderungBankverbindung",
			"AenderungAdresse", "Belegnachreichung", "AntragUStVerguetung4a", "BZSt2", "Aufzeichnung146a",
			"KStZerlegungVZ", "KStAntragOptionPersG", "UENSTAnzeigeBE", "KTTAnzeigeHH", "VGNAnzeigeBE", "VGNAnzeigeHH",
			"GrundsteuerAendAZ", "GrundsteuerAendAZBW", "GrundsteuerAendAZBY", "GrundsteuerAendAZHE",
			"GrundsteuerAendAZHH", "GrundsteuerAendAZNI", "KStAntragEinlagenrueck", "StundungAntrag",
			"Strafakteneinsichtsantrag", "Strafanzeige", "StrafNachricht"),
		"ElsterRabe": numbered("RabeExtDatenhaltungCheck", "RabeExtDatenhaltungPflege"),
	} {
		for _, n := range list {
			m[verfahren+"/"+n.stem] = n
		}
	}
	return m
}()

// dataSetHeader is what names a data set's datenartVersion: the TransferHeader's Verfahren and DatenArt, and the
// root element of each Nutzdatenblock's Nutzdaten.
type dataSetHeader struct {
	verfahren, datenArt string
	roots               []xml.StartElement
}

func readDataSetHeader(data string) (dataSetHeader, error) {
	var h dataSetHeader
	d := xml.NewDecoder(strings.NewReader(data))
	var path []string
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return h, nil
		}
		if err != nil {
			return h, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if len(path) > 0 && path[len(path)-1] == "Nutzdaten" {
				// The data set is Nutzdaten's first element; attachments may follow it.
				h.roots = append(h.roots, t.Copy())
				if err := d.Skip(); err != nil {
					return h, err
				}
				if err := d.Skip(); err != nil {
					return h, err
				}
				path = path[:len(path)-1]
				continue
			}
			path = append(path, t.Name.Local)
			if len(path) == 3 && path[1] == "TransferHeader" && (t.Name.Local == "Verfahren" || t.Name.Local == "DatenArt") {
				var v string
				if err := d.DecodeElement(&v, &t); err != nil {
					return h, err
				}
				if t.Name.Local == "Verfahren" {
					h.verfahren = strings.TrimSpace(v)
				} else {
					h.datenArt = strings.TrimSpace(v)
				}
				path = path[:len(path)-1]
			}
		case xml.EndElement:
			if len(path) > 0 {
				path = path[:len(path)-1]
			}
		}
	}
}

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name && a.Name.Space == "" {
			return strings.TrimSpace(a.Value)
		}
	}
	return ""
}

// deriveDataTypeVersion reads the datenartVersion off the data set; the error says why it cannot.
func deriveDataTypeVersion(data string) (string, error) {
	h, err := readDataSetHeader(data)
	if err != nil {
		return "", errors.New("the XML could not be read")
	}
	if h.verfahren == "" || h.datenArt == "" {
		return "", errors.New("its TransferHeader has no Verfahren or DatenArt")
	}
	kind := h.verfahren + "/" + h.datenArt
	if len(h.roots) == 0 {
		if n, ok := lookup(kind, ""); ok && n.version == nil {
			return n.stem, nil
		}
		return "", errors.New("the data set has no Nutzdaten to read the version from")
	}
	var found string
	for _, root := range h.roots {
		n, ok := lookup(kind, root.Name.Local)
		if !ok {
			return "", errors.New("the service cannot tell the datenartVersion of this Verfahren and DatenArt from the XML")
		}
		name := n.stem
		if n.version != nil {
			v := attr(root, "version")
			if !n.version.MatchString(v) {
				return "", fmt.Errorf("the version attribute of the Nutzdaten root element does not name a datenartVersion of %s", kind)
			}
			name += "_" + v
		}
		if found != "" && found != name {
			return "", errors.New("its data sets have different datenartVersions")
		}
		found = name
	}
	return found, nil
}

func lookup(kind, root string) (naming, bool) {
	if root != "" {
		if n, ok := dataTypes[kind+"/"+root]; ok {
			return n, true
		}
	}
	if n, ok := dataTypes[kind]; ok {
		return n, true
	}
	verfahren, _, _ := strings.Cut(kind, "/")
	n, ok := dataTypes[verfahren+"/*"]
	return n, ok
}

// dataTypeVersion is the request's datenartVersion: the one given, which must agree with the data set where the
// data set names one, or else the data set's.
func dataTypeVersion(given, data string) (string, *problem) {
	derived, err := deriveDataTypeVersion(data)
	switch {
	case given == "" && err != nil:
		p := badRequest("dataTypeVersion is required: " + err.Error())
		return "", &p
	case given == "":
		return derived, nil
	case err == nil && derived != given:
		p := badRequest("dataTypeVersion contradicts the data set, which is " + derived)
		return "", &p
	}
	return given, nil
}
