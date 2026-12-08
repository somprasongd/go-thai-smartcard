package smc

import (
	"github.com/somprasongd/go-thai-smartcard/v6/pkg/transport"
	"github.com/somprasongd/go-thai-smartcard/v6/pkg/transport/pcsc"
)

// defaultTransport returns the PC/SC backed transport.
func defaultTransport() (transport.Transport, error) {
	return pcsc.New()
}
