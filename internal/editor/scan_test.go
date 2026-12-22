package editor

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"tagtune/internal/audio"
)

func testWAV() []byte {
	const samples = 800
	data := make([]byte, 44+samples*2)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 1)
	binary.LittleEndian.PutUint32(data[24:], 8000)
	binary.LittleEndian.PutUint32(data[28:], 16000)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], samples*2)
	return data
}

func TestScan(t *testing.T) {
	dir := t.TempDir()
	wav := testWAV()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	first := write("a.WAV", wav)
	second := write("专辑/第二碟/b.wav", wav)
	write("._a.wav", wav)
	write(".hidden/c.wav", wav)
	backup := write(".tagtune-backups/b.wav", wav)
	write("ignored.txt", nil)
	write("corrupt.wav", []byte("invalid"))
	if err := os.Link(first, filepath.Join(dir, "link.wav")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, filepath.Join(dir, "专辑", "loop")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(second, filepath.Join(dir, "alias.wav")); err != nil {
		t.Fatal(err)
	}

	var tracks []audio.Track
	var failures []error
	roots := []string{first, dir, first, second, backup, filepath.Join(dir, "missing.mp3")}
	err := Scan(t.Context(), roots, func(track audio.Track, err error) {
		if err != nil {
			failures = append(failures, err)
			return
		}
		tracks = append(tracks, track)
	})
	if err != nil || len(failures) != 2 || len(tracks) != 2 {
		t.Fatalf("扫描错误 %v，读取失败 %v，共读取 %d 个音频", err, failures, len(tracks))
	}
	for _, track := range tracks {
		if track.Path != first && track.Path != second {
			t.Fatal(track.Path)
		}
		if track.SampleRate != 8000 || track.Channels != 1 || track.Duration <= 0 {
			t.Fatal(track)
		}
		d := New(track)
		d.Set("TITLE", "草稿")
		d.Apply(nil, &[]byte{1}, "renamed.wav")
		if len(d.Diff()) != 3 || !d.Undo() {
			t.Fatal(d.Diff())
		}
		actual, err := os.ReadFile(track.Path)
		if err != nil || !bytes.Equal(actual, wav) {
			t.Fatal("扫描或编辑期间修改了源文件", err)
		}
	}
}

func TestScanCancel(t *testing.T) {
	dir := makeAlbum(t, 160)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	report := func(_ audio.Track, err error) {
		if err != nil {
			t.Error(err)
		}
		calls++
		cancel()
	}
	for range 2 {
		if err := Scan(ctx, []string{dir}, report); !errors.Is(err, context.Canceled) || calls != 1 {
			t.Fatalf("取消后仍有回调，调用 %d 次，返回 %v", calls, err)
		}
	}
}

func makeAlbum(t testing.TB, count int) string {
	t.Helper()
	dir := t.TempDir()
	wav := testWAV()
	for i := range count {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.wav", i)), wav, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func BenchmarkScan(b *testing.B) {
	const count = 256
	dir := makeAlbum(b, count)
	for b.Loop() {
		var n int
		err := Scan(b.Context(), []string{dir}, func(_ audio.Track, err error) {
			if err != nil {
				b.Error(err)
			}
			n++
		})
		if err != nil || n != count {
			b.Fatal(err, n)
		}
	}
	b.ReportMetric(float64(count*b.N)/b.Elapsed().Seconds(), "tracks/s")
}
