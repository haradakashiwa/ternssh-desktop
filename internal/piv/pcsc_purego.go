// PC/SC on macOS and Linux without cgo: the system's PC/SC library is
// loaded at run time with purego, in place of piv-go's cgo pcsc_unix.go,
// as MyGo builds with CGO_ENABLED=0.

//go:build darwin || linux

package piv

import (
	"bytes"
	"errors"
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
)

const (
	rcSuccess             = 0
	scardScopeSystem      = 2
	scardShareExclusive   = 1
	scardLeaveCard        = 0
	scardProtocolT1       = 2
	maxBufferSizeExtended = 4 + 3 + (1 << 16) + 3 + 2
	rcNoReaders           = 0x8010002E
)

var (
	pcscOnce sync.Once
	pcscErr  error

	scardEstablishContext func(scope dword, r1, r2 uintptr, ctx *handle) rcode
	scardReleaseContext   func(ctx handle) rcode
	scardListReaders      func(ctx handle, groups uintptr, readers *byte, n *dword) rcode
	scardConnect          func(ctx handle, reader string, share, protocols dword, h *handle, active *dword) rcode
	scardDisconnect       func(h handle, disposition dword) rcode
	scardBeginTransaction func(h handle) rcode
	scardEndTransaction   func(h handle, disposition dword) rcode
	scardTransmit         func(h handle, sendPci uintptr, req *byte, reqN dword, recvPci uintptr, resp *byte, respN *dword) rcode
	scardPCIT1            uintptr // &g_rgSCardT1Pci
)

// loadPCSC loads the system's PC/SC library once.
func loadPCSC() error {
	pcscOnce.Do(func() {
		lib, err := purego.Dlopen(pcscLibrary, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			pcscErr = fmt.Errorf("loading PC/SC (%s): %w", pcscLibrary, err)
			return
		}
		pci, err := purego.Dlsym(lib, "g_rgSCardT1Pci")
		if err != nil {
			pcscErr = fmt.Errorf("loading PC/SC: %w", err)
			return
		}
		scardPCIT1 = pci
		defer func() {
			// RegisterLibFunc panics on a missing symbol.
			if r := recover(); r != nil {
				pcscErr = fmt.Errorf("loading PC/SC: %v", r)
			}
		}()
		purego.RegisterLibFunc(&scardEstablishContext, lib, "SCardEstablishContext")
		purego.RegisterLibFunc(&scardReleaseContext, lib, "SCardReleaseContext")
		purego.RegisterLibFunc(&scardListReaders, lib, "SCardListReaders")
		purego.RegisterLibFunc(&scardConnect, lib, "SCardConnect")
		purego.RegisterLibFunc(&scardDisconnect, lib, "SCardDisconnect")
		purego.RegisterLibFunc(&scardBeginTransaction, lib, "SCardBeginTransaction")
		purego.RegisterLibFunc(&scardEndTransaction, lib, "SCardEndTransaction")
		purego.RegisterLibFunc(&scardTransmit, lib, "SCardTransmit")
	})
	return pcscErr
}

func scCheck(rc rcode) error {
	if rc == rcSuccess {
		return nil
	}
	// A return code is a LONG, 32 bits on macOS: 0x8010…, negative there.
	return &scErr{int64(uint32(rc))}
}

func isRCNoReaders(rc rcode) bool {
	return uint32(rc) == rcNoReaders
}

type scContext struct {
	ctx handle
}

func newSCContext() (*scContext, error) {
	if err := loadPCSC(); err != nil {
		return nil, err
	}
	var ctx handle
	if err := scCheck(scardEstablishContext(scardScopeSystem, 0, 0, &ctx)); err != nil {
		return nil, err
	}
	return &scContext{ctx: ctx}, nil
}

func (c *scContext) Close() error {
	return scCheck(scardReleaseContext(c.ctx))
}

func (c *scContext) ListReaders() ([]string, error) {
	var n dword
	rc := scardListReaders(c.ctx, 0, nil, &n)
	if isRCNoReaders(rc) {
		return nil, nil
	}
	if err := scCheck(rc); err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, nil
	}
	d := make([]byte, n)
	rc = scardListReaders(c.ctx, 0, &d[0], &n)
	if isRCNoReaders(rc) {
		return nil, nil
	}
	if err := scCheck(rc); err != nil {
		return nil, err
	}
	var readers []string
	for _, r := range bytes.Split(d[:n], []byte{0}) {
		if len(r) > 0 {
			readers = append(readers, string(r))
		}
	}
	return readers, nil
}

type scHandle struct {
	h handle
}

func (c *scContext) Connect(reader string) (*scHandle, error) {
	var (
		h      handle
		active dword
	)
	rc := scardConnect(c.ctx, reader, scardShareExclusive, scardProtocolT1, &h, &active)
	if err := scCheck(rc); err != nil {
		return nil, err
	}
	return &scHandle{h}, nil
}

func (h *scHandle) Close() error {
	return scCheck(scardDisconnect(h.h, scardLeaveCard))
}

type scTx struct {
	h handle
}

func (h *scHandle) Begin() (*scTx, error) {
	if err := scCheck(scardBeginTransaction(h.h)); err != nil {
		return nil, err
	}
	return &scTx{h.h}, nil
}

func (t *scTx) Close() error {
	return scCheck(scardEndTransaction(t.h, scardLeaveCard))
}

func (t *scTx) transmit(req []byte) (more bool, b []byte, err error) {
	if len(req) == 0 {
		return false, nil, errors.New("empty request")
	}
	resp := make([]byte, maxBufferSizeExtended)
	respN := dword(len(resp))
	rc := scardTransmit(t.h, scardPCIT1, &req[0], dword(len(req)), 0, &resp[0], &respN)
	if err := scCheck(rc); err != nil {
		return false, nil, fmt.Errorf("transmitting request: %w", err)
	}
	if respN < 2 {
		return false, nil, fmt.Errorf("scard response too short: %d", respN)
	}
	sw1, sw2 := resp[respN-2], resp[respN-1]
	if sw1 == 0x90 && sw2 == 0x00 {
		return false, resp[:respN-2], nil
	}
	if sw1 == 0x61 {
		return true, resp[:respN-2], nil
	}
	return false, nil, &apduErr{sw1, sw2}
}
