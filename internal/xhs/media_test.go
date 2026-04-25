package xhs

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestPickUploadPermitPrefersStorageType5(t *testing.T) {
	permit := PickUploadPermit([]UploadPermit{
		{UploadAddr: "ros-upload.xiaohongshu.com", Token: "a", FileIDs: []string{"spectrum/a"}, StorageType: 1},
		{UploadAddr: "ros-upload-d4.xhscdn.com", Token: "b", FileIDs: []string{"spectrum/b"}, StorageType: 5},
	})
	if permit == nil {
		t.Fatal("permit nil")
	}
	if permit.StorageType != 5 || permit.FileIDs[0] != "spectrum/b" {
		t.Fatalf("unexpected permit: %+v", permit)
	}
}

func TestInspectImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "card.png")
	img := image.NewRGBA(image.Rect(0, 0, 12, 18))
	img.Set(1, 1, color.RGBA{R: 255, A: 255})
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := InspectImage(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != 12 || info.Height != 18 || info.MIMEType != "image/png" {
		t.Fatalf("unexpected image info: %+v", info)
	}
}
