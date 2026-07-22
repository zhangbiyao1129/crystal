package order

import (
	"encoding/json"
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

func TestWriteCheckoutErrorUsesPaymentProviderCode(t *testing.T) {
	request := httptest.NewRequest("POST", "/checkout/payment-intent", nil)
	response := httptest.NewRecorder()

	writeCheckoutError(response, request, ErrPaymentProviderUnavailable)

	if response.Code != 503 {
		t.Fatalf("status = %d, want 503", response.Code)
	}
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error.Code != "PAYMENT_PROVIDER_UNAVAILABLE" {
		t.Fatalf("error code = %q, want PAYMENT_PROVIDER_UNAVAILABLE", body.Error.Code)
	}
}
