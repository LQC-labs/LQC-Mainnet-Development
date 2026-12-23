//go:build pqc05cross

package pqc05

import (
	"context"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *TestEnrollmentService) WalletKey(goCtx context.Context, request *QueryWalletKeyRequest) (*QueryWalletKeyResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	if request == nil || ctx.BlockHeight() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "wallet key query requires a committed TEST height")
	}
	address, err := sdk.AccAddressFromBech32(request.Account)
	if err != nil || len(address) != 20 {
		return nil, status.Error(codes.InvalidArgument, "invalid TEST account address")
	}
	state, found, err := s.Enrollment(ctx, [20]byte(address))
	if err != nil {
		return nil, status.Error(codes.Internal, "invalid committed wallet key state")
	}
	response := &QueryWalletKeyResponse{
		Account: address.String(), GenesisCommitment: s.store.genesis[:], EvmChainId: s.store.chainID,
		Height: ctx.BlockHeight(), Registered: found,
	}
	if found {
		response.QuantumKey = state.QuantumKey[:]
		response.KeyVersion = state.KeyVersion
		response.RegistrationSequence = state.EnrollmentSequence
	}
	return response, nil
}
