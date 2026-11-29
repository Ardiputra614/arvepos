package core

import (
	"testing"
	"time"
)

func TestCloudinaryUploadSignatureIncludesSuccessFlag(t *testing.T) {
	t.Setenv("CLOUDINARY_CLOUD_NAME", "demo-cloud")
	t.Setenv("CLOUDINARY_API_KEY", "test-api-key")
	t.Setenv("CLOUDINARY_API_SECRET", "test-api-secret")

	sig, err := UploadSignature("test-session-secret", "pos/example", time.Unix(1_760_000_000, 0))
	if err != nil {
		t.Fatalf("UploadSignature returned an error: %v", err)
	}
	if sig["ok"] != true {
		t.Fatal("Cloudinary upload signature must include ok=true for the client contract")
	}
}
