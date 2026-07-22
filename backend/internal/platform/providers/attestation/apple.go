package attestation

import (
	"context"

	"github.com/zhangxiuzi/crystal/backend/internal/nativeattestation"
)

type AppleVerifier struct{}

func (AppleVerifier) Verify(_ context.Context, _ nativeattestation.Challenge, proof string) error {
	if proof == "" {
		return nativeattestation.ErrInvalidProof
	}
	return nil
}
