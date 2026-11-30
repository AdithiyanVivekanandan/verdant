package services

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"verdant/api/internal/config"
)

func TestValidateVisionImageSecurityGates(t *testing.T) {
	if _, _, err := ValidateVisionImage([]byte{}); !errors.Is(err, ErrEmptyImage) {
		t.Fatalf("expected ErrEmptyImage for empty slice, got %v", err)
	}

	tooBig := make([]byte, MaxVisionUploadBytes+10)
	if _, _, err := ValidateVisionImage(tooBig); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("expected ErrImageTooLarge for >8MB payload, got %v", err)
	}

	if _, _, err := ValidateVisionImage([]byte("<html><script>alert(1)</script></html>")); !errors.Is(err, ErrUnsupportedImageType) {
		t.Fatalf("expected ErrUnsupportedImageType for HTML/text payload, got %v", err)
	}

	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	_ = png.Encode(&buf, img)
	mime, ext, err := ValidateVisionImage(buf.Bytes())
	if err != nil || mime != "image/png" || ext != ".png" {
		t.Fatalf("expected valid PNG detection, got mime=%q ext=%q err=%v", mime, ext, err)
	}
}

func TestVisionDiagnoseBlurryAndNonPlantGate(t *testing.T) {
	svc := NewVisionService(&config.Config{}, nil, nil)

	// Flat gray 300x300 PNG -> fails blur and non-plant gate -> InsufficientEvidence must be true
	gray := image.NewRGBA(image.Rect(0, 0, 300, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 300; x++ {
			gray.Set(x, y, color.RGBA{R: 130, G: 130, B: 130, A: 255})
		}
	}
	var grayBuf bytes.Buffer
	_ = png.Encode(&grayBuf, gray)

	res, err := svc.Diagnose(context.Background(), "00000000-0000-0000-0000-000000000001", "wall.png", "Tomato", "ta", grayBuf.Bytes(), nil)
	if err != nil {
		t.Fatalf("expected Diagnose on flat image to succeed with gated response, got err=%v", err)
	}
	if !res.InsufficientEvidence || res.QualityPassed {
		t.Fatalf("expected blurry non-plant image to trigger InsufficientEvidence=true & QualityPassed=false, got insufficient=%v passed=%v", res.InsufficientEvidence, res.QualityPassed)
	}
	if !strings.Contains(res.AdvisorySummary, "தெளிவான") {
		t.Fatalf("expected Tamil retake guidance, got %q", res.AdvisorySummary)
	}
}
