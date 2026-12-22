package audio

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestFLACInMP4(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg 未安装")
	}
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"分片.flac", []string{"-movflags", "+dash+global_sidx+skip_trailer", "-frag_duration", "3000000"}},
		{"多段索引.flac", []string{"-movflags", "+dash", "-frag_duration", "3000000"}},
		{"带尾部索引.flac", []string{"-movflags", "+dash+global_sidx", "-frag_duration", "3000000"}},
		{"普通.flac", []string{"-movflags", "+faststart"}},
		{"普通.m4a", []string{"-movflags", "+faststart"}},
		{"尾部标签.flac", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tc.name)
			args := []string{
				"-v", "error", "-f", "lavfi", "-i", "sine=frequency=330:sample_rate=48000:duration=12",
				"-ac", "2", "-sample_fmt", "s32", "-bits_per_raw_sample", "24", "-c:a", "flac", "-strict", "experimental",
				"-metadata", "title=source", "-metadata", "description=hello",
			}
			args = append(args, tc.args...)
			if out, err := exec.Command("ffmpeg", append(args, "-f", "mp4", path)...).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			raw := readFile(t, path)
			track := readTrack(t, path)
			if track.Format != "mp4" || track.SampleRate != 48000 || track.Channels != 2 || track.BitDepth != 24 || track.Duration != 12*time.Second {
				t.Fatalf("音频参数错误：%+v", track)
			}
			if !slices.Equal(track.Tags["TITLE"], []string{"source"}) || !slices.Equal(track.Tags["PODCASTDESC"], []string{"hello"}) {
				t.Fatalf("原标签读取错误：%v", track.Tags)
			}
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != 1 || files[0].Name() != tc.name || track.Path != path || !bytes.Equal(readFile(t, path), raw) {
				t.Fatalf("导入改变了文件或目录：%v, %v", files, err)
			}
			pcm := decodedAudioHash(t, path)
			roundTrip(t, path)
			if !bytes.Equal(decodedAudioHash(t, path), pcm) {
				t.Fatal("标签或封面写入后，解码音频发生变化")
			}
		})
	}
}

func decodedAudioHash(t *testing.T, path string) []byte {
	t.Helper()
	hash, err := exec.Command("ffmpeg", "-v", "error", "-xerror", "-i", path, "-map", "0:a:0", "-c:a", "pcm_s32le", "-f", "hash", "-").CombinedOutput()
	if err != nil || !bytes.HasPrefix(hash, []byte("SHA256=")) {
		t.Fatalf("音频解码失败：%v, %s", err, hash)
	}
	return hash
}
