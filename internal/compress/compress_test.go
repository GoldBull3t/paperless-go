package compress

import (
	"strings"
	"testing"
)

func TestCompressAndDecompressText(t *testing.T) {
	short := "short text"
	if got := CompressText(short); got != short {
		t.Errorf("expected short text unchanged, got %q", got)
	}
	if got := DecompressText(short); got != short {
		t.Errorf("expected plain text unchanged on DecompressText, got %q", got)
	}

	repetitive := strings.Repeat("Paperless-Go document OCR text compression test. ", 30)
	comp := CompressText(repetitive)
	if !strings.HasPrefix(comp, Prefix) {
		t.Fatalf("expected %q prefix on compressed output, got %q", Prefix, comp[:min(20, len(comp))])
	}
	if len(comp) >= len(repetitive) {
		t.Errorf("expected compressed size (%d) < original size (%d)", len(comp), len(repetitive))
	}

	decomp := DecompressText(comp)
	if decomp != repetitive {
		t.Errorf("roundtrip mismatch: got %d chars, want %d chars", len(decomp), len(repetitive))
	}

	corrupt := Prefix + "not-valid-base64!!!"
	if got := DecompressText(corrupt); got != corrupt {
		t.Errorf("expected invalid base64 to return input unchanged, got %q", got)
	}
}
