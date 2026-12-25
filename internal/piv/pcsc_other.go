//go:build !darwin && !linux && !windows

package piv

import "errors"

var errNoPCSC = errors.New("smart cards are not supported on this system")

type scContext struct{}
type scHandle struct{}
type scTx struct{}

func newSCContext() (*scContext, error)                { return nil, errNoPCSC }
func (c *scContext) Close() error                      { return nil }
func (c *scContext) ListReaders() ([]string, error)    { return nil, errNoPCSC }
func (c *scContext) Connect(string) (*scHandle, error) { return nil, errNoPCSC }
func (h *scHandle) Close() error                       { return nil }
func (h *scHandle) Begin() (*scTx, error)              { return nil, errNoPCSC }
func (t *scTx) Close() error                           { return nil }
func (t *scTx) transmit([]byte) (bool, []byte, error)  { return false, nil, errNoPCSC }
