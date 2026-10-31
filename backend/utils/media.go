package utils

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// iPhone Voice Memos with spatial audio save as .qta: a QuickTime file holding a
// stereo AAC track next to an Apple spatial (APAC) track and a metadata track.
// Browsers refuse the whole file, so keep only the stereo track as .m4a. This
// copies the AAC stream without re-encoding.
//
// It returns the new file name, or the original name when nothing was changed.
func MakeBrowserPlayable(dir, filename string) (string, error) {
	ext := filepath.Ext(filename)
	if !strings.EqualFold(ext, ".qta") {
		return filename, nil
	}
	out := strings.TrimSuffix(filename, ext) + ".m4a"
	src := filepath.Join(dir, filename)
	dst := filepath.Join(dir, out)
	cmd := exec.Command("ffmpeg", "-v", "error", "-y", "-i", src,
		"-map", "0:a:0", "-c", "copy", "-movflags", "+faststart", dst)
	if msg, err := cmd.CombinedOutput(); err != nil {
		os.Remove(dst)
		return filename, fmt.Errorf("remuxing %v: %w: %s", filename, err, msg)
	}
	if err := os.Remove(src); err != nil {
		return out, fmt.Errorf("removing %v after remux: %w", filename, err)
	}
	return out, nil
}
