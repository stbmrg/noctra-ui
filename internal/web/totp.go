package web

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const totpStepSeconds int64 = 30

func randomTOTPSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf), nil
}

func totpCode(secret string, counter int64) string {
	secret = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil || len(key) == 0 {
		return ""
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(counter))
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := int(sum[len(sum)-1] & 0x0f)
	value := (int(sum[offset]&0x7f) << 24) |
		(int(sum[offset+1]) << 16) |
		(int(sum[offset+2]) << 8) |
		int(sum[offset+3])
	return fmt.Sprintf("%06d", value%1000000)
}

// validateTOTP accepts the current step and one step of clock drift. It
// rejects a code whose counter is not newer than lastStep, preventing replay.
func validateTOTP(secret, code string, lastStep int64, now time.Time) (int64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return 0, false
	}
	current := now.Unix() / totpStepSeconds
	for offset := int64(-1); offset <= 1; offset++ {
		step := current + offset
		if step <= lastStep {
			continue
		}
		expected := totpCode(secret, step)
		if expected != "" && subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

func totpProvisioningURL(issuer, account, secret string) string {
	label := url.PathEscape(issuer + ":" + account)
	values := url.Values{}
	values.Set("secret", secret)
	values.Set("issuer", issuer)
	values.Set("algorithm", "SHA1")
	values.Set("digits", "6")
	values.Set("period", strconv.Itoa(int(totpStepSeconds)))
	return "otpauth://totp/" + label + "?" + values.Encode()
}

func recoveryCodeHash(code string) string {
	code = strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(code), "-", ""), " ", ""))
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

func newRecoveryCodes(count int) []string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	out := make([]string, 0, count)
	buf := make([]byte, 10)
	for len(out) < count {
		if _, err := rand.Read(buf); err != nil {
			return out
		}
		var b strings.Builder
		for _, v := range buf {
			b.WriteByte(alphabet[int(v)%len(alphabet)])
		}
		out = append(out, b.String())
	}
	return out
}

func recoveryHashes(codes []string) string {
	hashes := make([]string, 0, len(codes))
	for _, code := range codes {
		hashes = append(hashes, recoveryCodeHash(code))
	}
	b, _ := json.Marshal(hashes)
	return string(b)
}

func consumeRecoveryCode(raw, encodedHashes string) (string, bool) {
	var hashes []string
	if json.Unmarshal([]byte(encodedHashes), &hashes) != nil {
		return encodedHashes, false
	}
	candidate := recoveryCodeHash(raw)
	for i, hash := range hashes {
		if subtle.ConstantTimeCompare([]byte(hash), []byte(candidate)) == 1 {
			hashes = append(hashes[:i], hashes[i+1:]...)
			b, _ := json.Marshal(hashes)
			return string(b), true
		}
	}
	return encodedHashes, false
}
