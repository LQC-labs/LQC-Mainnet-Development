//go:build pqc04cross

package app_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	abci "github.com/cometbft/cometbft/abci/types"
	"github.com/cometbft/cometbft/p2p"
	"github.com/cometbft/cometbft/store"
	cmttypes "github.com/cometbft/cometbft/types"
	gogotypes "github.com/cosmos/gogoproto/types"

	pqc04 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc04lab"
)

const (
	snapshotProofChannel    = 0x62
	snapshotProofMaxPayload = 256 << 10
	snapshotProofFrameSize  = 9
	snapshotProofRequest    = 1
	snapshotProofResponse   = 2
	snapshotProofReactorID  = "QSHIELD_TEST_SNAPSHOT_PROOF"
)

// The TEST channel contains one bounded proof response for a requested height.
// Trust in the response comes from the checkpoint and signatures, independently
// of the identity of the connected peer that relays it.
type snapshotProofReactor struct {
	*p2p.BaseReactor
	responses map[p2p.ID]chan []byte
	primary   bool
	blocks    *store.BlockStore
	app       abci.Application
	root      string
}

func newSnapshotProofReactor(application abci.Application, root string, primary bool, donors ...p2p.ID) *snapshotProofReactor {
	r := &snapshotProofReactor{responses: make(map[p2p.ID]chan []byte, len(donors)), app: application, root: root, primary: primary}
	for _, donor := range donors {
		r.responses[donor] = make(chan []byte, 1)
	}
	r.BaseReactor = p2p.NewBaseReactor(snapshotProofReactorID, r)
	return r
}

func (r *snapshotProofReactor) GetChannels() []*p2p.ChannelDescriptor {
	return []*p2p.ChannelDescriptor{{
		ID: snapshotProofChannel, Priority: 3, MessageType: &gogotypes.BytesValue{},
		SendQueueCapacity: 2, RecvMessageCapacity: snapshotProofMaxPayload + snapshotProofFrameSize + 16,
	}}
}

func (r *snapshotProofReactor) Receive(env p2p.Envelope) {
	msg, ok := env.Message.(*gogotypes.BytesValue)
	if !ok || len(msg.Value) < snapshotProofFrameSize {
		return
	}
	height := binary.BigEndian.Uint64(msg.Value[1:snapshotProofFrameSize])
	if height == 0 || height >= math.MaxInt64 {
		return
	}
	switch msg.Value[0] {
	case snapshotProofRequest:
		if r.blocks != nil && len(msg.Value) == snapshotProofFrameSize {
			r.serve(env.Src, int64(height))
		}
	case snapshotProofResponse:
		response := r.responses[env.Src.ID()]
		if response == nil || len(msg.Value) <= snapshotProofFrameSize || len(msg.Value) > snapshotProofFrameSize+snapshotProofMaxPayload {
			return
		}
		select {
		case response <- bytes.Clone(msg.Value):
		default:
		}
	}
}

func (r *snapshotProofReactor) request(ctx context.Context, donorID p2p.ID, height uint64) (p2pSnapshotAuthorization, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var proof p2pSnapshotAuthorization
	response := r.responses[donorID]
	if response == nil {
		return proof, fmt.Errorf("unconfigured snapshot proof peer")
	}
	donor := r.Switch.Peers().Get(donorID)
	frame := binary.BigEndian.AppendUint64([]byte{snapshotProofRequest}, height)
	if donor == nil || !donor.TrySend(p2p.Envelope{ChannelID: snapshotProofChannel, Message: &gogotypes.BytesValue{Value: frame}}) {
		return proof, fmt.Errorf("snapshot proof peer unavailable")
	}
	for {
		select {
		case <-ctx.Done():
			return proof, fmt.Errorf("snapshot proof response unavailable: %w", ctx.Err())
		case frame := <-response:
			if binary.BigEndian.Uint64(frame[1:snapshotProofFrameSize]) != height {
				continue
			}
			if err := json.Unmarshal(frame[snapshotProofFrameSize:], &proof); err != nil {
				return proof, fmt.Errorf("invalid snapshot proof encoding: %w", err)
			}
			return proof, nil
		}
	}
}

func (r *snapshotProofReactor) serve(peer p2p.Peer, height int64) {
	rawMode, _ := os.ReadFile(filepath.Join(r.root, "pqc04-p2p-proof-mode"))
	mode := string(rawMode)
	if r.primary {
		switch mode {
		case "primary-timeout":
			mode = "missing"
		case "primary-invalid":
			mode = "bad-proof"
		}
	}
	if mode == "missing" {
		return
	}
	block := r.blocks.LoadBlock(height + 1)
	commit := r.blocks.LoadBlockExtendedCommit(height + 1)
	if block == nil || commit == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	readiness, err := r.app.Query(ctx, &abci.RequestQuery{
		Path: "/store/" + pqc04.ReadinessStoreName + "/key",
		Data: []byte("registered"), Height: height, Prove: true,
	})
	if err != nil || readiness == nil || readiness.Code != 0 {
		return
	}
	switch mode {
	case "under":
		copy := *commit
		copy.ExtendedSignatures = append([]cmttypes.ExtendedCommitSig(nil), commit.ExtendedSignatures...)
		signed := 0
		for i, sig := range copy.ExtendedSignatures {
			if sig.BlockIDFlag == cmttypes.BlockIDFlagCommit {
				signed++
				if signed > 2 {
					copy.ExtendedSignatures[i] = cmttypes.NewExtendedCommitSigAbsent()
				}
			}
		}
		commit = &copy
	case "bad-proof":
		readiness.Value = bytes.Clone(readiness.Value)
		if len(readiness.Value) == 0 {
			return
		}
		readiness.Value[0] ^= 1
	}
	payload, err := json.Marshal(p2pSnapshotAuthorization{Header: block.Header, Commit: commit, Readiness: *readiness})
	if err != nil || len(payload) > snapshotProofMaxPayload {
		return
	}
	frame := binary.BigEndian.AppendUint64([]byte{snapshotProofResponse}, uint64(height))
	frame = append(frame, payload...)
	peer.TrySend(p2p.Envelope{ChannelID: snapshotProofChannel, Message: &gogotypes.BytesValue{Value: frame}})
}
