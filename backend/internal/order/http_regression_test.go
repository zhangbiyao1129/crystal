package order

import (
	"net/http/httptest"
	"testing"
)

func TestNativeAssociationFromHeadersPreservesAttestationToken(t *testing.T) {
	request := httptest.NewRequest("POST", "/checkout/payment-intent", nil)
	request.Header.Set("X-Native-Build-Id", "ios-build-1")
	request.Header.Set("X-Native-Platform", "ios")
	request.Header.Set("X-Native-Device-Id-SHA256", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	request.Header.Set("X-Native-Is-Physical", "true")
	request.Header.Set("X-Native-Attestation", "attestation-token-1")

	association, err := nativeAssociationFromHeaders(request)
	if err != nil {
		t.Fatalf("native association: %v", err)
	}
	if association == nil {
		t.Fatal("native association is nil")
	}
	if association.AttestationToken != "attestation-token-1" {
		t.Fatalf("attestation token = %q, want preserved token", association.AttestationToken)
	}
}
