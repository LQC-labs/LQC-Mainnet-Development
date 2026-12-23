//go:build pqc05cross

package pqc05wallet

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	abci "github.com/cometbft/cometbft/abci/types"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/codec/address"
	sdktx "github.com/cosmos/cosmos-sdk/types/tx"

	pqc05 "github.com/LQC-labs/LQC-Mainnet-Development/app/internal/pqc05lab"
	chainconfig "github.com/LQC-labs/LQC-Mainnet-Development/chain/config"
)

type RotationReceipt struct {
	TxHash [sha256.Size]byte
	WalletKeyState
}

// ConfirmKeyRotation compares the signed transaction, indexed execution result
// and wallet state at the result height using a trusted TEST connection.
func ConfirmKeyRotation(ctx context.Context, conn client.Context, signedTx []byte, genesis [32]byte) (RotationReceipt, error) {
	var envelope sdktx.TxRaw
	var body sdktx.TxBody
	if err := envelope.Unmarshal(signedTx); err != nil {
		return RotationReceipt{}, fmt.Errorf("decode signed rotation: %w", err)
	}
	if err := body.Unmarshal(envelope.BodyBytes); err != nil {
		return RotationReceipt{}, fmt.Errorf("decode signed rotation body: %w", err)
	}
	if len(body.Messages) != 1 || body.Messages[0] == nil || body.Messages[0].TypeUrl != "/lqc.pqc05.v1.MsgRotateWalletKey" ||
		len(envelope.Signatures) != 1 || len(envelope.Signatures[0]) == 0 {
		return RotationReceipt{}, errors.New("expected one signed TEST wallet rotation message")
	}
	var msg pqc05.MsgRotateWalletKey
	if err := msg.Unmarshal(body.Messages[0].Value); err != nil {
		return RotationReceipt{}, fmt.Errorf("decode wallet rotation message: %w", err)
	}
	accountCodec := address.NewBech32Codec(chainconfig.TestOnlyDevnetConfig().Chain.Bech32Prefix)
	account, err := accountCodec.StringToBytes(msg.Submitter)
	if err != nil || len(account) != 20 || len(msg.NewQuantumKey) != mldsa65.PublicKeySize ||
		msg.CurrentKeyVersion == 0 || msg.CurrentKeyVersion == math.MaxUint64 || msg.Sequence == math.MaxUint64 {
		return RotationReceipt{}, errors.New("invalid wallet rotation message in receipt request")
	}
	if conn.Client == nil || genesis == ([32]byte{}) {
		return RotationReceipt{}, errors.New("rotation receipt requires a TEST node connection and genesis commitment")
	}

	hash := sha256.Sum256(signedTx)
	result, err := conn.Client.Tx(ctx, hash[:], false)
	if err != nil {
		return RotationReceipt{}, fmt.Errorf("lookup rotation transaction: %w", err)
	}
	if result == nil || result.Height < 1 || !bytes.Equal(result.Hash, hash[:]) || !bytes.Equal(result.Tx, signedTx) {
		return RotationReceipt{}, errors.New("rotation transaction result does not match the signed transaction")
	}
	if result.TxResult.Code != 0 {
		return RotationReceipt{}, fmt.Errorf("rotation transaction failed with code %d", result.TxResult.Code)
	}
	if uint64(result.Height) >= msg.ExpiryHeight || !matchesRotationEvent(result.TxResult.Events, &msg) {
		return RotationReceipt{}, errors.New("rotation execution result does not match the signed request")
	}
	state, err := QueryWalletKey(queryContextAtHeight(ctx, result.Height), conn.WithHeight(result.Height), account, genesis)
	if err != nil {
		return RotationReceipt{}, err
	}
	if !state.Registered || state.Height != result.Height || state.Version != msg.CurrentKeyVersion+1 ||
		state.RegistrationSequence != msg.Sequence+1 || !bytes.Equal(state.PublicKey[:], msg.NewQuantumKey) {
		return RotationReceipt{}, errors.New("committed wallet key state does not match the rotation transaction")
	}
	return RotationReceipt{TxHash: hash, WalletKeyState: state}, nil
}

func matchesRotationEvent(events []abci.Event, msg *pqc05.MsgRotateWalletKey) bool {
	fingerprint := sha256.Sum256(msg.NewQuantumKey)
	expected := map[string]string{
		"account":               msg.Submitter,
		"key_version":           strconv.FormatUint(msg.CurrentKeyVersion+1, 10),
		"registration_sequence": strconv.FormatUint(msg.Sequence+1, 10),
		"public_key_sha256":     hex.EncodeToString(fingerprint[:]),
		"msg_index":             "0",
	}
	matched := false
	for _, event := range events {
		if event.Type != pqc05.WalletKeyRotatedEventType {
			continue
		}
		if matched || len(event.Attributes) != len(expected) {
			return false
		}
		for _, attr := range event.Attributes {
			value, ok := expected[attr.Key]
			if !ok || value != attr.Value {
				return false
			}
			delete(expected, attr.Key)
		}
		matched = true
	}
	return matched
}
