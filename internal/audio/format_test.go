package audio

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func artwork(t *testing.T, shade byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	img.SetRGBA(0, 0, color.RGBA{R: shade, A: 255})
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func fixture(t *testing.T, ext string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "🎧 中文"+ext)
	args := []string{"-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=1000:duration=1.25", "-metadata", "title=old", "-metadata", "artist=old", "-metadata", "RANDOM_ABC=原标签", "-metadata", "genre=古典"}
	if ext == ".ogg" {
		args = append(args, "-ac", "2", "-c:a", "vorbis", "-strict", "experimental")
	}
	out, err := exec.Command("ffmpeg", append(args, path)...).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return path
}

func streamHash(t *testing.T, path string) []byte {
	t.Helper()
	codec := "copy"
	if filepath.Ext(path) == ".ape" {
		// FFmpeg 会将 APEv2 标签计入最后一个压缩包。
		codec = "pcm_s32le"
	}
	hash, err := exec.Command("ffmpeg", "-loglevel", "error", "-i", path, "-map", "0:a:0", "-c", codec, "-f", "hash", "-").Output()
	if err != nil || len(hash) == 0 {
		t.Fatalf("hash %q: %v", path, err)
	}
	return hash
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func readTrack(t *testing.T, path string) Track {
	t.Helper()
	track, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	return track
}

func TestAudioStreams(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg 未安装")
	}
	for _, ext := range []string{".mp3", ".flac", ".m4a", ".ogg", ".opus", ".wav", ".wv", ".aiff", ".wma"} {
		t.Run(ext, func(t *testing.T) {
			roundTrip(t, fixture(t, ext))
		})
	}
}

func TestTagLibSamples(t *testing.T) {
	dir := os.Getenv("TAGTUNE_TAGLIB_TESTDATA")
	if dir == "" {
		t.Skip("未指定 TagLib tests/data 目录")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg 未安装")
	}
	for _, name := range []string{"mac-399.ape", "mac-399-tagged.ape", "empty10ms.dsf"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(path, readFile(t, filepath.Join(dir, name)), 0644); err != nil {
				t.Fatal(err)
			}
			roundTrip(t, path)
		})
	}
}

func roundTrip(t *testing.T, path string) {
	t.Helper()
	original := readTrack(t, path)
	raw := readFile(t, path)
	hash := streamHash(t, path)
	patch := map[string][]string{
		"ARTIST": {"a", "b"}, "TITLE": {"新标题"}, "DATE": {"2026-12-22"}, "TRACKNUMBER": {"3"}, "ALBUMARTIST": {"山田"},
		"LYRICS": {"[00:00.00]你好；世界\n[00:00.00]Hello; world\n[00:00.125]\n[00:01.00]晚安\n[00:01.85]\n"},
	}
	if original.Format != "asf" {
		patch["CUSTOM"] = []string{"custom"}
	} else {
		if _, err := Save(original, map[string][]string{"CUSTOM": {"value"}}, nil); err == nil {
			t.Fatal("silently dropped unsupported WMA property")
		}
		if !bytes.Equal(readFile(t, path), raw) {
			t.Fatal("changed original after failed WMA write")
		}
		patch["ARTIST"] = []string{"new"}
	}
	img := artwork(t, 75)
	updated, err := Save(original, patch, &img)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.HasCover {
		t.Fatal("missing cover")
	}
	cover, err := updated.Cover()
	if err != nil || !bytes.Equal(cover, img) {
		t.Fatalf("cover: %v", err)
	}
	for key, want := range patch {
		if !slices.Equal(updated.Tags[key], want) {
			t.Errorf("%s = %q, want %q", key, updated.Tags[key], want)
		}
	}
	for key, want := range original.Tags {
		if _, changed := patch[key]; !changed && !slices.Equal(updated.Tags[key], want) {
			t.Errorf("changed %s", key)
		}
	}
	if !bytes.Equal(streamHash(t, path), hash) {
		t.Fatal("audio changed")
	}
	if !bytes.Equal(readFile(t, BackupPath(path)), raw) {
		t.Fatal("backup differs")
	}
	restored, err := Restore(updated)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readFile(t, path), raw) {
		t.Fatal("failed restore")
	}
	restored, err = Restore(restored)
	if err != nil {
		t.Fatal(err)
	}
	noCover := []byte{}
	cleared, err := Save(restored, map[string][]string{"LYRICS": nil}, &noCover)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.HasCover || len(cleared.Tags["LYRICS"]) != 0 {
		t.Fatal("not cleared")
	}
	if !bytes.Equal(streamHash(t, path), hash) {
		t.Fatal("audio changed after clear")
	}
}

func TestPrivateID3Frame(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg 未安装")
	}
	path := fixture(t, ".mp3")
	raw := readFile(t, path)
	if string(raw[:3]) != "ID3" {
		t.Fatal("expected ID3 tag")
	}
	private := []byte("org.example.test\x00\x00\x01\x02\x00\x03")
	frame := append([]byte{'P', 'R', 'I', 'V', 0, 0, 0, byte(len(private)), 0, 0}, private...)
	size := len(frame)
	for i := 9; i >= 6; i-- {
		size += int(raw[i])
		raw[i] = byte(size & 127)
		size >>= 7
	}
	raw = slices.Insert(raw, 10, frame...)
	if err := os.WriteFile(path, raw, 0644); err != nil {
		t.Fatal(err)
	}
	before := readTrack(t, path)
	cover := artwork(t, 33)
	if _, err := Save(before, map[string][]string{"TITLE": {"标题"}}, &cover); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(readFile(t, path), frame) {
		t.Fatal("lost private binary frame")
	}
}
