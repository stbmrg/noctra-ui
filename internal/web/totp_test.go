package web

import (
	"encoding/base32"
	"testing"
	"time"
)

func TestTOTP(t *testing.T) {
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	cases := []struct {
		unix int64
		code string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
		{20000000000, "353130"},
	}
	for _, tc := range cases {
		if got := totpCode(secret, tc.unix/totpStepSeconds); got != tc.code {
			t.Fatalf("TOTP at %d = %q, want %q", tc.unix, got, tc.code)
		}
	}
}

func TestValidateTOTPRejectsReplay(t *testing.T) {
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	now := time.Unix(1234567890, 0)
	code := totpCode(secret, now.Unix()/totpStepSeconds)
	step, ok := validateTOTP(secret, code, 0, now)
	if !ok {
		t.Fatal("current code must be accepted")
	}
	if _, ok := validateTOTP(secret, code, step, now); ok {
		t.Fatal("replayed code must be rejected")
	}
}

func TestRecoveryCodeSingleUse(t *testing.T) {
	codes := []string{"ABCDEFGHJK", "LMNPQRSTUV"}
	encoded := recoveryHashes(codes)
	remaining, ok := consumeRecoveryCode("ABCDEFGHJK", encoded)
	if !ok {
		t.Fatal("recovery code must be accepted")
	}
	if _, ok := consumeRecoveryCode("ABCDEFGHJK", remaining); ok {
		t.Fatal("recovery code must not work twice")
	}
	if _, ok := consumeRecoveryCode("LMNPQRSTUV", remaining); !ok {
		t.Fatal("second recovery code must still work")
	}
}
