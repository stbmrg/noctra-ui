package rules

import "testing"

func TestMirroredSourcesAreLicenseApproved(t *testing.T) {
	for _, source := range Sources {
		if source.Mirror && source.License != "MIT" {
			t.Fatalf("source %s is mirrored with license %q", source.Key, source.License)
		}
	}
}

func TestValidPayload(t *testing.T) {
	if validPayload("srs", []byte("SRS\x03payload")) != true {
		t.Fatal("valid SRS rejected")
	}
	if validPayload("mrs", []byte{0x28, 0xb5, 0x2f, 0xfd, 0}) != true {
		t.Fatal("valid MRS rejected")
	}
	if validPayload("srs", []byte("bad")) {
		t.Fatal("invalid SRS accepted")
	}
	if validPayload("mrs", []byte("bad")) {
		t.Fatal("invalid MRS accepted")
	}
}
