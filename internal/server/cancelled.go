package server

import (
	"context"
	"errors"
)

// statusClientClosed is nginx's 499: the client gave up before ERiC got to its request, so nothing ran. Nobody
// reads it but the access log.
const statusClientClosed = 499

func ended(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// cancelled answers any operation whose request ended while it waited for ERiC.
var cancelled = httpProblem(statusClientClosed, "request ended before ERiC ran it")
