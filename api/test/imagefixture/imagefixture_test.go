package imagefixture

import (
	"bytes"
	"image/png"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestBombRejectsInvalidDimensions(t *testing.T) {
	if os.Getenv("IMAGE_FIXTURE_INVALID") == "1" {
		RGBABombPNG(t, -1, 1)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestBombRejectsInvalidDimensions$")
	cmd.Env = append(os.Environ(), "IMAGE_FIXTURE_INVALID=1")
	output, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "invalid PNG dimensions") {
		t.Fatalf("expected invalid dimensions error, got %v: %s", err, output)
	}
}

func TestBombVariantsProduceValidPNG(t *testing.T) {
	for name, makePNG := range map[string]func(testing.TB, int, int) []byte{
		"gray": BombPNG, "rgba": RGBABombPNG, "rgba64": RGBA64BombPNG,
	} {
		t.Run(name, func(t *testing.T) {
			img, err := png.Decode(bytes.NewReader(makePNG(t, 9, 3)))
			if err != nil {
				t.Fatal(err)
			}
			if got := img.Bounds(); got.Dx() != 9 || got.Dy() != 3 {
				t.Fatalf("unexpected bounds: %v", got)
			}
		})
	}
}
