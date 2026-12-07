package eric

import (
	"context"
	"errors"
	"runtime"
)

// Error is a non-zero ERiC return code and its text.
type Error struct {
	Code    int32
	Message string
}

func (e *Error) Error() string { return e.Message }

// Check is a formal check ERiC offers for an identifier.
type Check int

const (
	CheckTaxNumber Check = iota
	CheckTaxOffice
	CheckTaxID
	CheckBusinessID
	CheckIBAN
	CheckBIC
	CheckEWAz
)

func (a *api) err(rc int32) error {
	if rc == statusOK {
		return nil
	}
	return &Error{Code: rc, Message: a.text(rc)}
}

// output calls fn with a fresh return buffer and returns what ERiC wrote into it.
func (a *api) output(fn func(buffer uintptr) int32) (string, error) {
	buf := a.bufferCreate()
	defer a.bufferFree(buf)
	if err := a.err(fn(buf)); err != nil {
		return "", err
	}
	return a.read(buf), nil
}

func (l *Library) output(ctx context.Context, fn func(a *api, buffer uintptr) int32) (string, error) {
	var out string
	var err error
	if cancelled := l.do(ctx, func(a *api) { out, err = a.output(func(buf uintptr) int32 { return fn(a, buf) }) }); cancelled != nil {
		return "", cancelled
	}
	return out, err
}

// Version lists the product and file versions of the loaded ERiC libraries (EricVersion XML).
func (l *Library) Version(ctx context.Context) (string, error) {
	return l.output(ctx, func(a *api, buf uintptr) int32 { return a.version(buf) })
}

// Check runs one of ERiC's formal checks on value; an invalid value is an *Error.
func (l *Library) Check(ctx context.Context, kind Check, value string) error {
	var err error
	if cancelled := l.do(ctx, func(a *api) {
		fn := map[Check]func(string) int32{
			CheckTaxNumber:  a.checkTaxNumber,
			CheckTaxOffice:  a.checkTaxOffice,
			CheckTaxID:      a.checkTaxID,
			CheckBusinessID: a.checkBusinessID,
			CheckIBAN:       a.checkIBAN,
			CheckBIC:        a.checkBIC,
			CheckEWAz:       a.checkEWAz,
		}[kind]
		if fn == nil {
			err = errors.New("unknown check")
			return
		}
		err = a.err(fn(value))
	}); cancelled != nil {
		return cancelled
	}
	return err
}

// FormatTaxNumber turns a 13-digit ELSTER tax number into the format its state prints on notices.
func (l *Library) FormatTaxNumber(ctx context.Context, elster string) (string, error) {
	return l.output(ctx, func(a *api, buf uintptr) int32 { return a.formatTaxNumber(elster, buf) })
}

// ElsterTaxNumber turns a tax number as printed on a notice into the 13-digit ELSTER format. It needs the
// state's two-digit number or the four-digit tax office number; Bavaria and Berlin need the tax office.
func (l *Library) ElsterTaxNumber(ctx context.Context, notice, state, taxOffice string) (string, error) {
	return l.output(ctx, func(a *api, buf uintptr) int32 { return a.makeTaxNumber(notice, state, taxOffice, buf) })
}

// TaxOfficeStates lists the states' tax office numbers (EricHoleFinanzamtLandNummern XML).
func (l *Library) TaxOfficeStates(ctx context.Context) (string, error) {
	return l.output(ctx, func(a *api, buf uintptr) int32 { return a.states(buf) })
}

// TaxOffices lists one state's tax offices (EricHoleFinanzaemter XML).
func (l *Library) TaxOffices(ctx context.Context, state string) (string, error) {
	return l.output(ctx, func(a *api, buf uintptr) int32 { return a.taxOffices(state, buf) })
}

// TestTaxOffices lists the tax offices for test data sets (EricHoleTestfinanzaemter XML).
func (l *Library) TestTaxOffices(ctx context.Context) (string, error) {
	return l.output(ctx, func(a *api, buf uintptr) int32 { return a.testTaxOffices(buf) })
}

// TaxOffice returns a tax office's address and contact data (EricHoleFinanzamtsdaten XML).
func (l *Library) TaxOffice(ctx context.Context, number string) (string, error) {
	return l.output(ctx, func(a *api, buf uintptr) int32 { return a.taxOffice(number, buf) })
}

// SelectionLists returns the selection lists of a data type version, or of one of its fields
// (EricGetAuswahlListen XML).
func (l *Library) SelectionLists(ctx context.Context, dataTypeVersion, field string) (string, error) {
	var f []byte
	if field != "" {
		f = cString(field)
	}
	return l.output(ctx, func(a *api, buf uintptr) int32 {
		var p *byte
		if f != nil {
			p = &f[0]
		}
		rc := a.selectionLists(dataTypeVersion, p, buf)
		runtime.KeepAlive(f)
		return rc
	})
}

// CertificateDetails returns the properties of cert's signature and encryption keys
// (EricHoleZertifikatEigenschaften XML).
func (l *Library) CertificateDetails(ctx context.Context, cert Certificate) (string, error) {
	return l.withCertificate(ctx, cert, func(a *api, handle uint32, buf uintptr) int32 {
		return a.certificateDetails(handle, cert.PIN, buf)
	})
}

// Decode decrypts data fetched with ElsterDatenabholung (a Datenpaket or an attachment's Dateiinhalt, base64) with
// the certificate it was encrypted for.
func (l *Library) Decode(ctx context.Context, cert Certificate, base64 string) (string, error) {
	return l.withCertificate(ctx, cert, func(a *api, handle uint32, buf uintptr) int32 {
		return a.decode(handle, cert.PIN, base64, buf)
	})
}

func (l *Library) withCertificate(ctx context.Context, cert Certificate, fn func(a *api, handle uint32, buffer uintptr) int32) (string, error) {
	if len(cert.PKCS12) == 0 {
		return "", errors.New("no certificate")
	}
	var out string
	var err error
	if cancelled := l.do(ctx, func(a *api) {
		var handle uint32
		rc := a.openCertificate(&handle, &cert.PKCS12[0], uint32(len(cert.PKCS12)), cert.PIN)
		runtime.KeepAlive(cert.PKCS12)
		if err = a.err(rc); err != nil {
			return
		}
		defer a.closeCertificate(handle)
		out, err = a.output(func(buf uintptr) int32 { return fn(a, handle, buf) })
	}); cancelled != nil {
		return "", cancelled
	}
	return out, err
}
