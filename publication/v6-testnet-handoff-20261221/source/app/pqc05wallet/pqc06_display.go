//go:build pqc05cross && pqc06cross

package pqc05wallet

import (
	"encoding/json"
	"errors"
	"strconv"
)

// PQC06PreviewDisplay is a presentation-only DTO for the synthetic TEST
// preview. Decimal strings preserve the full Go integer precision in clients
// such as JavaScript. It is not a recovery request, receipt or authorization.
type PQC06PreviewDisplay struct {
	Schema               string `json:"schema"`
	Scope                string `json:"scope"`
	Height               string `json:"height"`
	Version              string `json:"version"`
	RegistrationSequence string `json:"registrationSequence"`
	Disposition          string `json:"disposition"`
}

// Display returns a new, read-only projection for client presentation.
// It does not establish the authenticity of a view, contact a service, or
// modify the value. Callers must not use it as an authorization decision.
func (v PQC06RecoveryQueryView) Display() (PQC06PreviewDisplay, error) {
	if v.Disposition != "PREVIEW_ONLY" || v.Height < 1 ||
		v.Version == 0 || v.RegistrationSequence == 0 ||
		v.Version == ^uint64(0) || v.RegistrationSequence == ^uint64(0) {
		return PQC06PreviewDisplay{}, errors.New("invalid synthetic preview display data")
	}
	return PQC06PreviewDisplay{
		Schema:               "PQC06-TEST-PREVIEW-DISPLAY-V1",
		Scope:                pqc06ReadOnlyScope,
		Height:               strconv.FormatInt(v.Height, 10),
		Version:              strconv.FormatUint(v.Version, 10),
		RegistrationSequence: strconv.FormatUint(v.RegistrationSequence, 10),
		Disposition:          "PREVIEW_ONLY",
	}, nil
}

// MarshalDisplayJSON encodes only the display DTO rather than the raw SDK
// view. It exposes no account, key material, transaction or signature.
func (v PQC06RecoveryQueryView) MarshalDisplayJSON() ([]byte, error) {
	d, err := v.Display()
	if err != nil {
		return nil, err
	}
	return json.Marshal(d)
}
