//go:build pqc05cross

package app_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	abci "github.com/cometbft/cometbft/abci/types"
	"github.com/stretchr/testify/require"
)

type staticPrepareProposalApp struct {
	abci.Application
	response *abci.ResponsePrepareProposal
	err      error
}

func (a staticPrepareProposalApp) PrepareProposal(context.Context, *abci.RequestPrepareProposal) (*abci.ResponsePrepareProposal, error) {
	return a.response, a.err
}

// Exercise the shared proposal hook used by both loopback-dependent Comet
// rotation tests without constructing or starting a Comet node.
func TestWalletRotationPairProposalInternalNoListener(t *testing.T) {
	first, second, other := []byte("first-rotation"), []byte("competing-rotation"), []byte("unrelated")
	base := &abci.ResponsePrepareProposal{Txs: [][]byte{other, first}}
	proposal := &walletRotationPairProposal{Application: staticPrepareProposalApp{response: base}}
	proposal.pair.Store(&walletRotationPair{first: first, second: second})

	response, err := proposal.PrepareProposal(context.Background(), &abci.RequestPrepareProposal{})
	require.NoError(t, err)
	require.Same(t, base, response, "wrapper returns the base proposal it augmented")
	require.Equal(t, [][]byte{other, first, second}, response.Txs)
	require.Equal(t, [][]byte{other, first, second}, base.Txs, "competing rotation is staged in the returned proposal")

	missing := &abci.ResponsePrepareProposal{Txs: [][]byte{other}}
	proposal.Application = staticPrepareProposalApp{response: missing}
	response, err = proposal.PrepareProposal(context.Background(), &abci.RequestPrepareProposal{})
	require.NoError(t, err)
	require.Equal(t, missing.Txs, response.Txs, "a missing primary rotation must not inject its competitor")

	wantErr := errors.New("TEST proposal error")
	errorResponse := &abci.ResponsePrepareProposal{Txs: [][]byte{other, first}}
	proposal.Application = staticPrepareProposalApp{response: errorResponse, err: wantErr}
	response, err = proposal.PrepareProposal(context.Background(), &abci.RequestPrepareProposal{})
	require.ErrorIs(t, err, wantErr)
	require.Same(t, errorResponse, response)
	require.True(t, bytes.Equal(response.Txs[1], first), "base application proposal is preserved on error")
	require.Len(t, response.Txs, 2, "failed proposal must not add a competitor")
}
