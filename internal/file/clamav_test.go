package file_test

import (
	"bytes"
	"errors"
	"testing"

	"inventaris-kantor.local/internal/file"
)

func TestClamAV_CleanStreamPasses(t *testing.T) {
	scanner := file.NewClamAV(requireEnv(t, "CLAMAV_ADDR"))
	content := bytes.Repeat([]byte("data bersih "), 20000)
	if err := scanner.Scan(t.Context(), bytes.NewReader(content)); err != nil {
		t.Fatalf("scan clean: %v", err)
	}
}

func TestClamAV_EICARDetected(t *testing.T) {
	scanner := file.NewClamAV(requireEnv(t, "CLAMAV_ADDR"))
	err := scanner.Scan(t.Context(), bytes.NewReader(eicar()))
	if !errors.Is(err, file.ErrInfected) {
		t.Fatalf("scan eicar err = %v, want ErrInfected", err)
	}
}

func TestClamAV_UnreachableIsUnavailable(t *testing.T) {
	scanner := file.NewClamAV("127.0.0.1:1")
	err := scanner.Scan(t.Context(), bytes.NewReader([]byte("isi")))
	if !errors.Is(err, file.ErrScannerUnavailable) {
		t.Fatalf("scan err = %v, want ErrScannerUnavailable", err)
	}
}
