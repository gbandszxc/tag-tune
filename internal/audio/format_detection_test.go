package audio

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestIgnoreVideoTracks(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg 未安装")
	}
	for _, tc := range []struct{ format, video, audio string }{
		{"mp4", "mpeg4", "aac"}, {"asf", "wmv2", "wmav2"},
	} {
		t.Run(tc.format, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "video.bin")
			cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=duration=0.4",
				"-f", "lavfi", "-i", "color=red:size=96x96:duration=0.4", "-map", "0:a", "-map", "1:v",
				"-c:a", tc.audio, "-c:v", tc.video, "-f", tc.format, path)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			if _, err := Read(path); !errors.Is(err, ErrUnsupported) {
				t.Fatalf("将视频当作音乐导入 %v", err)
			}
		})
	}
}

func TestDetectPastID3(t *testing.T) {
	const headerSize = 1 << 20
	data := make([]byte, 10+headerSize+48)
	copy(data, []byte{'I', 'D', '3', 4, 0, 0, 0, 64, 0, 0})
	copy(data[10:], "OggS")
	copy(data[10+headerSize:], "fLaC")
	kind, err := readSignature(bytes.NewReader(data), int64(len(data)))
	if err != nil || kind.format != "flac" {
		t.Fatal(kind, err)
	}
	for _, n := range []int{0, 1, 3, 8, 9, 10, 16, 47, headerSize + 10} {
		if _, err := readSignature(bytes.NewReader(data[:n]), int64(n)); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("不能用空 ID3 标签推断为音频，长度 %d，错误 %v", n, err)
		}
	}
}

func TestDetectByContent(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg 未安装")
	}
	for _, tc := range []struct {
		name, ext, wrong, format string
	}{
		{"MP3", ".mp3", ".flac", "mpeg"},
		{"FLAC", ".flac", ".mp3", "flac"},
		{"AAC", ".m4a", ".flac", "mp4"},
		{"ALAC", ".m4a", ".wav", "mp4"},
		{"WAV", ".wav", ".aiff", "wav"},
		{"APE", ".ape", ".wv", "ape"},
		{"Vorbis", ".ogg", ".opus", "ogg"},
		{"Opus", ".opus", ".ogg", "ogg"},
		{"WavPack", ".wv", ".ape", "wavpack"},
		{"AIFF", ".aiff", ".wav", "aiff"},
		{"WMA", ".wma", ".mp3", "asf"},
		{"DSF", ".dsf", ".m4a", "dsf"},
		{"MP2", ".mp2", ".wav", "mpeg"},
		{"ADTS", ".aac", ".mp3", "aac"},
		{"OggFLAC", ".oga", ".flac", "ogg"},
		{"FragmentedAAC", ".m4a", ".aac", "mp4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := detectionFixture(t, tc.name, tc.ext)
			want := readTrack(t, source)
			if want.Format != tc.format || want.Duration <= 0 {
				t.Fatalf("格式为 %q，期望 %q，时长 %s", want.Format, tc.format, want.Duration)
			}
			if want.ExtensionMismatch() || want.SuggestedExtension() != tc.ext {
				t.Fatalf("扩展名 %q 与建议 %q 不一致", tc.ext, want.SuggestedExtension())
			}
			raw := readFile(t, source)
			for _, name := range []string{"无后缀", "未知后缀.bin", "错误后缀" + tc.wrong} {
				t.Run(name, func(t *testing.T) {
					path := filepath.Join(t.TempDir(), name)
					if err := os.WriteFile(path, raw, 0600); err != nil {
						t.Fatal(err)
					}
					got := readTrack(t, path)
					if got.Path != path || got.Format != want.Format || got.Codec != want.Codec || got.Duration != want.Duration ||
						got.Bitrate != want.Bitrate || got.Channels != want.Channels || got.SampleRate != want.SampleRate ||
						got.BitDepth != want.BitDepth || got.HasCover != want.HasCover ||
						!maps.EqualFunc(got.Tags, want.Tags, slices.Equal[[]string]) {
						t.Fatalf("读取结果不同，得到 %+v，期望 %+v", got, want)
					}
					if !bytes.Equal(readFile(t, path), raw) {
						t.Fatal("导入修改了文件")
					}
					if filepath.Ext(path) == tc.wrong {
						checkMisnamedEdit(t, got, source)
						return
					}
					if !got.ExtensionMismatch() {
						t.Fatal("未标记缺失或未知的扩展名")
					}
					renamed, err := Rename(got, "修正"+got.SuggestedExtension())
					if err != nil {
						t.Fatal(err)
					}
					fixed := readTrack(t, renamed.Path)
					if fixed.ExtensionMismatch() || fixed.Format != want.Format || fixed.Codec != want.Codec ||
						!os.SameFile(got.info, fixed.info) || !bytes.Equal(readFile(t, fixed.Path), raw) {
						t.Fatal("仅改扩展名后文件或编码发生变化")
					}
				})
			}
		})
	}
}

func detectionFixture(t *testing.T, name, ext string) string {
	t.Helper()
	switch name {
	case "APE", "DSF":
		dir := os.Getenv("TAGTUNE_TAGLIB_TESTDATA")
		if dir == "" {
			t.Skip("未指定 TagLib tests/data 目录")
		}
		file := "mac-399-tagged.ape"
		if name == "DSF" {
			file = "empty10ms.dsf"
		}
		path := filepath.Join(t.TempDir(), file)
		if err := os.WriteFile(path, readFile(t, filepath.Join(dir, file)), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	case "ALAC", "AAC", "OggFLAC", "FragmentedAAC":
		path := filepath.Join(t.TempDir(), "音轨"+ext)
		args := []string{"-v", "error", "-f", "lavfi", "-i", "sine=duration=1.25", "-metadata", "title=old", "-metadata", "artist=甲"}
		switch name {
		case "ALAC":
			args = append(args, "-c:a", "alac")
		case "OggFLAC":
			args = append(args, "-c:a", "flac", "-f", "ogg")
		case "FragmentedAAC":
			args = append(args, "-c:a", "aac", "-movflags", "+dash+global_sidx+skip_trailer", "-frag_duration", "300000", "-f", "mp4")
		default:
			args = append(args, "-c:a", "aac")
		}
		cmd := exec.Command("ffmpeg", append(args, path)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return path
	default:
		return fixture(t, ext)
	}
}

func checkMisnamedEdit(t *testing.T, track Track, source string) {
	t.Helper()
	cover := artwork(t, 92)
	updated, err := Save(track, map[string][]string{"TITLE": {"新标题"}}, &cover)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Path != track.Path {
		t.Fatal("保存改变了文件名")
	}
	reopened := readTrack(t, track.Path)
	if reopened.Format != track.Format || !slices.Equal(reopened.Tags["TITLE"], []string{"新标题"}) {
		t.Fatalf("保存后读取错误 %+v", reopened)
	}
	for key, values := range track.Tags {
		if key != "TITLE" && !slices.Equal(reopened.Tags[key], values) {
			t.Errorf("原标签 %s 已改变", key)
		}
	}
	if picture, err := reopened.Cover(); err != nil || !bytes.Equal(picture, cover) {
		t.Fatalf("封面回读失败 %v", err)
	}
	canonical := filepath.Join(t.TempDir(), filepath.Base(source))
	if err := os.WriteFile(canonical, readFile(t, track.Path), 0600); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(streamHash(t, canonical), streamHash(t, source)) {
		t.Fatal("音频流发生变化")
	}
	original := readFile(t, source)
	if !bytes.Equal(readFile(t, BackupPath(track.Path)), original) {
		t.Fatal("备份与原件不同")
	}
	restored, err := Restore(reopened)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Path != track.Path || !bytes.Equal(readFile(t, track.Path), original) {
		t.Fatal("未恢复原文件名和内容")
	}
}
