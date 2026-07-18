package nativeattestation

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeVerifier struct {
	err error
}

func (f fakeVerifier) Verify(_ context.Context, _ Challenge, proof string) error {
	if f.err != nil {
		return f.err
	}
	if proof != "valid-proof" {
		return ErrInvalidProof
	}
	return nil
}

func testBinding() Binding {
	return Binding{
		UserID:       7,
		BuildID:      "ios-build-1",
		Platform:     "ios",
		DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Physical:     true,
	}
}

func TestNativeAttestationFirstUseSucceeds(t *testing.T) {
	service := NewService(fakeVerifier{}, time.Now)
	binding := testBinding()
	challenge, err := service.IssueChallenge(context.Background(), binding)
	if err != nil {
		t.Fatalf("issue challenge: %v", err)
	}

	token, err := service.Verify(context.Background(), challenge.ID, binding, "valid-proof")
	if err != nil {
		t.Fatalf("verify challenge: %v", err)
	}
	if err := service.Consume(context.Background(), token.Value, binding); err != nil {
		t.Fatalf("consume attestation: %v", err)
	}
}

func TestNativeAttestationExpiredChallengeCanBeReissued(t *testing.T) {
	now := time.Now()
	service := NewService(fakeVerifier{}, func() time.Time { return now })
	binding := testBinding()
	first, err := service.IssueChallenge(context.Background(), binding)
	if err != nil {
		t.Fatalf("issue first challenge: %v", err)
	}

	now = now.Add(6 * time.Minute)
	second, err := service.IssueChallenge(context.Background(), binding)
	if err != nil {
		t.Fatalf("reissue challenge: %v", err)
	}
	if first.ID == second.ID {
		t.Fatal("reissued challenge reused the expired challenge ID")
	}
	if _, err := service.Verify(context.Background(), first.ID, binding, "valid-proof"); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired challenge error = %v, want ErrExpired", err)
	}
}

func TestConcurrentNativeAttestationReissueOnlyOneOpen(t *testing.T) {
	service := NewService(fakeVerifier{}, time.Now)
	binding := testBinding()
	start := make(chan struct{})
	results := make(chan Challenge, 2)
	var waitGroup sync.WaitGroup

	for range 2 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			<-start
			challenge, err := service.IssueChallenge(context.Background(), binding)
			if err != nil {
				t.Errorf("issue challenge: %v", err)
				return
			}
			results <- challenge
		}()
	}
	close(start)
	waitGroup.Wait()
	close(results)

	challenges := make([]Challenge, 0, 2)
	for challenge := range results {
		challenges = append(challenges, challenge)
	}
	if got := service.OpenChallengeCount(binding); got != 1 {
		t.Fatalf("open challenge count = %d, want 1", got)
	}
	if len(challenges) != 2 && len(challenges) != 0 {
		t.Fatalf("challenge results = %d, want two successful issues", len(challenges))
	}
}

func TestNativeAttestationReplayRejected(t *testing.T) {
	service := NewService(fakeVerifier{}, time.Now)
	binding := testBinding()
	challenge, _ := service.IssueChallenge(context.Background(), binding)
	token, err := service.Verify(context.Background(), challenge.ID, binding, "valid-proof")
	if err != nil {
		t.Fatalf("verify challenge: %v", err)
	}
	if err := service.Consume(context.Background(), token.Value, binding); err != nil {
		t.Fatalf("consume first time: %v", err)
	}
	if err := service.Consume(context.Background(), token.Value, binding); !errors.Is(err, ErrAlreadyConsumed) {
		t.Fatalf("replay error = %v, want ErrAlreadyConsumed", err)
	}
}

func TestNativeAttestationExpiredRejected(t *testing.T) {
	now := time.Now()
	service := NewService(fakeVerifier{}, func() time.Time { return now })
	binding := testBinding()
	challenge, _ := service.IssueChallenge(context.Background(), binding)
	token, err := service.Verify(context.Background(), challenge.ID, binding, "valid-proof")
	if err != nil {
		t.Fatalf("verify challenge: %v", err)
	}
	now = now.Add(31 * time.Minute)
	if err := service.Consume(context.Background(), token.Value, binding); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired token error = %v, want ErrExpired", err)
	}
}

func TestConcurrentNativeAttestationOnlyOneSucceeds(t *testing.T) {
	service := NewService(fakeVerifier{}, time.Now)
	binding := testBinding()
	challenge, _ := service.IssueChallenge(context.Background(), binding)
	token, _ := service.Verify(context.Background(), challenge.ID, binding, "valid-proof")
	start := make(chan struct{})
	results := make(chan error, 2)
	var waitGroup sync.WaitGroup
	for range 2 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			<-start
			results <- service.Consume(context.Background(), token.Value, binding)
		}()
	}
	close(start)
	waitGroup.Wait()
	close(results)

	var success, replay int
	for err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, ErrAlreadyConsumed):
			replay++
		default:
			t.Fatalf("consume error = %v", err)
		}
	}
	if success != 1 || replay != 1 {
		t.Fatalf("success=%d replay=%d, want one of each", success, replay)
	}
}

func TestNativeAttestationBindingMismatchReturns403(t *testing.T) {
	service := NewService(fakeVerifier{}, time.Now)
	challenge, _ := service.IssueChallenge(context.Background(), testBinding())
	mismatched := testBinding()
	mismatched.DeviceIDHash = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if _, err := service.Verify(context.Background(), challenge.ID, mismatched, "valid-proof"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("binding mismatch error = %v, want ErrForbidden", err)
	}
}
