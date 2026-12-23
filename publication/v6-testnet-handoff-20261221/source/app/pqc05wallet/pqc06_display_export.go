//go:build pqc05cross && pqc06cross

package pqc05wallet

import (
	"errors"
	"io"
)

// WriteDisplayJSON writes one newline-terminated TEST display record to a
// caller-owned writer. It does not open a file, change the view, contact a
// service, or authorize a recovery. An unavailable view emits no bytes.
func (v PQC06RecoveryQueryView) WriteDisplayJSON(w io.Writer) error {
	if w == nil {
		return errors.New("a display output writer is required")
	}
	data, err := v.MarshalDisplayJSON()
	if err != nil {
		return err
	}
	data = append(data, '\n')
	n, err := w.Write(data)
	if err != nil {
		return err
	}
	if n != len(data) {
		return io.ErrShortWrite
	}
	return nil
}
