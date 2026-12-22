package preview

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/leslie-wang/govips/pkg/vips"
	"github.com/lomorage/lomod/common/avutil"
)

// videoEngine stands in for ffmpeg extracting a 320x180 frame of a video.
type videoEngine struct {
	avutil.Engine
	webp bool
	err  error
	outs []string
}

func (v *videoEngine) CanEncodeWebP() bool { return v.webp }

func (v *videoEngine) XcodeVideoToImage(_, out string, _, _ uint, _ *avutil.MediaStream) error {
	v.outs = append(v.outs, out)
	if v.err != nil {
		return v.err
	}
	return writePPM(out, 320, 180)
}

func still(t *testing.T, engine *videoEngine, name string) (string, error) {
	dir := t.TempDir()
	src := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(src, []byte("video"), 0644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, name)
	r := &Runner{avengine: engine}
	return dst, r.generatePreview(context.Background(), src, dst, "mp4", 320, 0, false, nil, nil)
}

func TestVideoStillWithoutFfmpegWebP(t *testing.T) {
	engine := &videoEngine{}
	dst, err := still(t, engine, "p.webp")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		t.Fatalf("not a WebP file: %q", data[:12])
	}
	img, err := vips.NewImageFromFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer img.Close()
	if img.Width() != 320 || img.Height() != 180 {
		t.Errorf("got %dx%d, want 320x180", img.Width(), img.Height())
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(dst), ".*")); len(left) != 0 {
		t.Errorf("temp files left: %v", left)
	}
}

func TestVideoStillWrittenByFfmpeg(t *testing.T) {
	for name, engine := range map[string]*videoEngine{"p.webp": {webp: true}, "p.jpg": {}} {
		dst, err := still(t, engine, name)
		if err != nil {
			t.Fatal(err)
		}
		if len(engine.outs) != 1 || engine.outs[0] != dst {
			t.Errorf("%s: ffmpeg wrote %v", name, engine.outs)
		}
	}
}

func TestVideoStillFailureLeavesNothing(t *testing.T) {
	dst, err := still(t, &videoEngine{err: errors.New("broken video")}, "p.webp")
	if err == nil {
		t.Fatal("no error for a broken video")
	}
	if files, _ := os.ReadDir(filepath.Dir(dst)); len(files) != 1 {
		t.Errorf("files left: %v", files)
	}
}
