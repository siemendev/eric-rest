// Package eric loads ELSTER's ERiC library (libericapi.so) without cgo and runs its single-threaded API on one
// locked OS thread.
package eric

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	flagValidate = 1 << 1
	flagSend     = 1 << 2
	flagPrint    = 1 << 5

	statusOK = 0
)

//nolint:unused // mirrors ERiC's eriPrintParameterT, every field keeps the C layout
type printParams struct {
	version     uint32
	preview     uint32
	duplex      uint32
	pdfName     *byte
	footer      *byte
	callback    uintptr
	callbackArg uintptr
}

type cryptoParams struct {
	version     uint32
	certificate uint32
	pin         *byte
}

type api struct {
	initialise       func(pluginPath, logPath string) int32
	shutdown         func() int32
	registerLog      func(callback uintptr, writeFile uint32, userData uintptr) int32
	process          func(data, dataTypeVersion string, flags uint32, printing *printParams, crypto *cryptoParams, result, serverResponse uintptr) int32
	errorText        func(code int32, buffer uintptr) int32
	openCertificate  func(handle *uint32, container *byte, size uint32, password string) int32
	closeCertificate func(handle uint32) int32
	bufferCreate     func() uintptr
	bufferFree       func(buffer uintptr) int32
	bufferContent    func(buffer uintptr) *byte
	bufferLength     func(buffer uintptr) uint32

	version            func(buffer uintptr) int32
	checkTaxNumber     func(taxNumber string) int32
	checkTaxOffice     func(number string) int32
	checkTaxID         func(id string) int32
	checkBusinessID    func(id string) int32
	checkIBAN          func(iban string) int32
	checkBIC           func(bic string) int32
	checkEWAz          func(ewAz string) int32
	formatTaxNumber    func(elster string, buffer uintptr) int32
	makeTaxNumber      func(notice, state, taxOffice string, buffer uintptr) int32
	states             func(buffer uintptr) int32
	taxOffices         func(state string, buffer uintptr) int32
	testTaxOffices     func(buffer uintptr) int32
	taxOffice          func(number string, buffer uintptr) int32
	selectionLists     func(dataTypeVersion string, field *byte, buffer uintptr) int32
	certificateDetails func(handle uint32, pin string, buffer uintptr) int32
	decode             func(handle uint32, pin, data string, buffer uintptr) int32
}

// Request is one EricBearbeiteVorgang call.
type Request struct {
	XML             string
	DataTypeVersion string
	Send            bool
	PDFPath         string
}

// Result is what ERiC returned. Code 0 means success; a validation or server error has a code and its text.
type Result struct {
	Code           int32
	Message        string
	Result         string
	ServerResponse string
}

// Certificate is an ELSTER software certificate (PKCS#12) and its PIN, used to sign and authenticate a send.
type Certificate struct {
	PKCS12 []byte
	PIN    string
}

// Library is a loaded ERiC. All calls go through one goroutine locked to its OS thread.
type Library struct {
	jobs    chan func(*api)
	closing chan struct{}
	stopped chan struct{}
	once    sync.Once
	obs     Observer
}

// Observer follows the jobs through the queue in front of ERiC's thread. A job is enqueued, then either started
// and finished, or abandoned when its context ends or ERiC shuts down before it ran. The methods must be quick and
// safe for concurrent use.
type Observer interface {
	Enqueued()
	Started(waited time.Duration)
	Abandoned(waited time.Duration)
	Finished()
}

type noObserver struct{}

func (noObserver) Enqueued()               {}
func (noObserver) Started(time.Duration)   {}
func (noObserver) Abandoned(time.Duration) {}
func (noObserver) Finished()               {}

// Observe reports the queue to o. Call it before the first call to the library.
func (l *Library) Observe(o Observer) {
	if o == nil {
		o = noObserver{}
	}
	l.obs = o
}

// ErrClosed is returned for calls made or still waiting after Close.
var ErrClosed = errors.New("ERiC is shut down")

func newLibrary() *Library {
	return &Library{jobs: make(chan func(*api)), closing: make(chan struct{}), stopped: make(chan struct{}), obs: noObserver{}}
}

// serve runs jobs until Close.
func (l *Library) serve(a *api) {
	for {
		select {
		case job := <-l.jobs:
			job(a)
		case <-l.closing:
			return
		}
	}
}

// Open loads libericapi.so from libDir and keeps it loaded until Close. ERiC's log goes to log, one record per
// line; with logDir set, ERiC writes its own eric.log there instead.
func Open(libDir, logDir string, log *slog.Logger) (*Library, error) {
	ready := make(chan error, 1)
	l := newLibrary()
	go l.run(libDir, logDir, log, ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return l, nil
}

func (l *Library) run(libDir, logDir string, log *slog.Logger, ready chan<- error) {
	runtime.LockOSThread()
	handle, err := purego.Dlopen(filepath.Join(libDir, "libericapi.so"), purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		ready <- fmt.Errorf("load libericapi.so: %w", err)
		return
	}
	a := &api{}
	for name, fn := range map[string]any{
		"EricInitialisiere":             &a.initialise,
		"EricBeende":                    &a.shutdown,
		"EricRegistriereLogCallback":    &a.registerLog,
		"EricBearbeiteVorgang":          &a.process,
		"EricHoleFehlerText":            &a.errorText,
		"EricZertifikatOeffnenAusBytes": &a.openCertificate,
		"EricCloseHandleToCertificate":  &a.closeCertificate,
		"EricRueckgabepufferErzeugen":   &a.bufferCreate,
		"EricRueckgabepufferFreigeben":  &a.bufferFree,
		"EricRueckgabepufferInhalt":     &a.bufferContent,
		"EricRueckgabepufferLaenge":     &a.bufferLength,

		"EricVersion":                      &a.version,
		"EricPruefeSteuernummer":           &a.checkTaxNumber,
		"EricPruefeBuFaNummer":             &a.checkTaxOffice,
		"EricPruefeIdentifikationsMerkmal": &a.checkTaxID,
		"EricPruefeWIdNr":                  &a.checkBusinessID,
		"EricPruefeIBAN":                   &a.checkIBAN,
		"EricPruefeBIC":                    &a.checkBIC,
		"EricPruefeEWAz":                   &a.checkEWAz,
		"EricFormatStNr":                   &a.formatTaxNumber,
		"EricMakeElsterStnr":               &a.makeTaxNumber,
		"EricHoleFinanzamtLandNummern":     &a.states,
		"EricHoleFinanzaemter":             &a.taxOffices,
		"EricHoleTestfinanzaemter":         &a.testTaxOffices,
		"EricHoleFinanzamtsdaten":          &a.taxOffice,
		"EricGetAuswahlListen":             &a.selectionLists,
		"EricHoleZertifikatEigenschaften":  &a.certificateDetails,
		"EricDekodiereDaten":               &a.decode,
	} {
		purego.RegisterLibFunc(fn, handle, name)
	}
	// ERiC takes the log callback only once initialised, so the start goes to an eric.log that is replayed.
	var stream *logStream
	if logDir == "" {
		dir, err := os.MkdirTemp("", "eric-rest-")
		if err != nil {
			ready <- err
			return
		}
		logDir = dir
		stream = &logStream{log: log, holding: true}
	}
	if rc := a.initialise(libDir, logDir); rc != statusOK {
		stream.replay(logDir)
		ready <- fmt.Errorf("EricInitialisiere: %d %s", rc, a.text(rc))
		return
	}
	if stream != nil {
		rc := a.registerLog(purego.NewCallback(stream.callback), 0, 0)
		stream.replay(logDir)
		if rc != statusOK {
			err := fmt.Errorf("EricRegistriereLogCallback: %d %s", rc, a.text(rc))
			a.shutdown()
			ready <- err
			return
		}
	}
	ready <- nil
	defer close(l.stopped)
	l.serve(a)
	if stream != nil {
		a.registerLog(0, 0, 0)
	}
	a.shutdown()
}

// Close lets a running call finish, turns away the waiting ones and shuts ERiC down.
func (l *Library) Close() {
	l.once.Do(func() { close(l.closing) })
	<-l.stopped
}

// do runs fn on ERiC's thread once the jobs before it are done. A job whose ctx ends while it waits never runs and
// do returns ctx's error; a job that has started runs to the end.
func (l *Library) do(ctx context.Context, fn func(*api)) error {
	done := make(chan struct{})
	var skipped error
	queued := time.Now()
	l.obs.Enqueued()
	job := func(a *api) {
		defer close(done)
		if skipped = ctx.Err(); skipped != nil {
			l.obs.Abandoned(time.Since(queued))
			return
		}
		l.obs.Started(time.Since(queued))
		defer l.obs.Finished()
		fn(a)
	}
	select {
	case l.jobs <- job:
	case <-ctx.Done():
		l.obs.Abandoned(time.Since(queued))
		return ctx.Err()
	case <-l.closing:
		l.obs.Abandoned(time.Since(queued))
		return ErrClosed
	}
	<-done
	return skipped
}

// Process validates the data set and, with Send, transmits it signed with cert. With PDFPath set, ERiC prints the
// return (a preview watermark unless it was sent). If ctx ends before ERiC gets to it, nothing is validated or sent.
func (l *Library) Process(ctx context.Context, req Request, cert *Certificate) (Result, error) {
	if req.Send && (cert == nil || len(cert.PKCS12) == 0) {
		return Result{}, errors.New("sending needs a certificate")
	}
	var res Result
	var err error
	if cancelled := l.do(ctx, func(a *api) { res, err = a.run(req, cert) }); cancelled != nil {
		return Result{}, cancelled
	}
	return res, err
}

func (a *api) run(req Request, cert *Certificate) (Result, error) {
	flags := uint32(flagValidate)
	var printing *printParams
	var pdfName []byte
	if req.PDFPath != "" {
		flags |= flagPrint
		pdfName = cString(req.PDFPath)
		printing = &printParams{version: 4, pdfName: &pdfName[0]}
		if !req.Send {
			printing.preview = 1
		}
	}

	var crypto *cryptoParams
	var pin []byte
	if req.Send {
		flags |= flagSend
		var handle uint32
		rc := a.openCertificate(&handle, &cert.PKCS12[0], uint32(len(cert.PKCS12)), cert.PIN)
		runtime.KeepAlive(cert.PKCS12)
		if rc != statusOK {
			return Result{Code: rc, Message: a.text(rc)}, nil
		}
		defer a.closeCertificate(handle)
		pin = cString(cert.PIN)
		crypto = &cryptoParams{version: 3, certificate: handle, pin: &pin[0]}
	}

	result := a.bufferCreate()
	defer a.bufferFree(result)
	var server uintptr
	if req.Send {
		server = a.bufferCreate()
		defer a.bufferFree(server)
	}

	rc := a.process(req.XML, req.DataTypeVersion, flags, printing, crypto, result, server)
	runtime.KeepAlive(pdfName)
	runtime.KeepAlive(pin)

	res := Result{Code: rc, Result: a.read(result)}
	if server != 0 {
		res.ServerResponse = a.read(server)
	}
	if rc != statusOK {
		res.Message = a.text(rc)
	}
	return res, nil
}

func (a *api) text(code int32) string {
	buf := a.bufferCreate()
	defer a.bufferFree(buf)
	if a.errorText(code, buf) != statusOK {
		return ""
	}
	return a.read(buf)
}

func (a *api) read(buf uintptr) string {
	n := a.bufferLength(buf)
	p := a.bufferContent(buf)
	if n == 0 || p == nil {
		return ""
	}
	return string(unsafe.Slice(p, n))
}

func goString(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

func cString(s string) []byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return b
}
