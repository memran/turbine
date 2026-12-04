package auth

import (
	"testing"
	"time"
)

func TestTokenIssuerAudienceValidation(t *testing.T) {
	mgr := New("test-secret", time.Hour, nil).SetTokenIdentity("turbine-test", "turbine-api")

	token, err := mgr.GenerateToken("user-1", "user@example.com", []string{"admin"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	claims, err := mgr.ValidateToken(token)
	if err != nil {
		t.Fatalf("validate own token: %v", err)
	}
	if claims.Issuer != "turbine-test" {
		t.Fatalf("issuer = %q", claims.Issuer)
	}
	if len(claims.Audience) != 1 || claims.Audience[0] != "turbine-api" {
		t.Fatalf("audience = %#v", claims.Audience)
	}

	wrongIssuer := New("test-secret", time.Hour, nil).SetTokenIdentity("other", "turbine-api")
	if _, err := wrongIssuer.ValidateToken(token); err == nil {
		t.Fatal("expected wrong issuer to be rejected")
	}

	wrongAudience := New("test-secret", time.Hour, nil).SetTokenIdentity("turbine-test", "other")
	if _, err := wrongAudience.ValidateToken(token); err == nil {
		t.Fatal("expected wrong audience to be rejected")
	}
}

func TestTokenWithoutIdentityClaimsStillValidates(t *testing.T) {
	legacy := New("test-secret", time.Hour, nil)
	token, err := legacy.GenerateToken("user-1", "user@example.com", nil)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	// A manager that requires iss/aud must reject a legacy token, while a
	// manager without those requirements keeps accepting it.
	enforced := New("test-secret", time.Hour, nil).SetTokenIdentity("turbine-test", "turbine-api")
	if _, err := enforced.ValidateToken(token); err == nil {
		t.Fatal("expected token without iss/aud to be rejected")
	}
	if _, err := legacy.ValidateToken(token); err != nil {
		t.Fatalf("legacy validation regressed: %v", err)
	}
}
