package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func boxBytes(kind string, payload ...[]byte) []byte {
	b := make([]byte, 8)
	copy(b[4:], kind)
	for _, part := range payload {
		b = append(b, part...)
	}
	binary.BigEndian.PutUint32(b, uint32(len(b)))
	return b
}

func flacMovie(samples uint64, flags uint32) []byte {
	config := make([]byte, 42)
	binary.BigEndian.PutUint32(config[4:], 0x80000022)
	binary.BigEndian.PutUint64(config[18:], 48000<<44|1<<41|23<<36|samples)
	entry := make([]byte, 28)
	entry[7], entry[17], entry[19] = 1, 2, 24
	binary.BigEndian.PutUint32(entry[24:], 48000<<16)
	stsd := boxBytes("stsd", []byte{0, 0, 0, 0, 0, 0, 0, 1}, boxBytes("fLaC", entry, boxBytes("dfLa", config)))
	stbl := boxBytes("stbl", stsd, boxBytes("stco", make([]byte, 8)))
	mdhd := make([]byte, 24)
	binary.BigEndian.PutUint32(mdhd[12:], 48000)
	handler := boxBytes("hdlr", make([]byte, 8), []byte("soun"), make([]byte, 12))
	mdia := boxBytes("mdia", boxBytes("mdhd", mdhd), handler, boxBytes("minf", stbl))
	movie := boxBytes("moov", boxBytes("mvhd", make([]byte, 100)), boxBytes("trak", mdia), boxBytes("mvex"))
	file := boxBytes("ftyp", []byte("isom\x00\x00\x02\x00isomiso5"))
	tfhd := make([]byte, 16)
	binary.BigEndian.PutUint32(tfhd, flags)
	fragment := boxBytes("moof", boxBytes("traf", boxBytes("tfhd", tfhd)))
	return bytes.Join([][]byte{file, movie, fragment, boxBytes("mdat", []byte{1, 2, 3, 4})}, nil)
}

func TestLargeUntaggedFLACInMP4(t *testing.T) {
	const size = 1<<30 + 1<<25
	path := filepath.Join(t.TempDir(), "无标签～.FLAC")
	header := flacMovie(432000000, 0x20022)
	binary.BigEndian.PutUint32(header[len(header)-12:], size-uint32(len(header))+12)
	if err := os.WriteFile(path, header, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, size); err != nil {
		t.Fatal(err)
	}
	track := readTrack(t, path)
	if track.Format != "mp4" || track.Size != size || track.Duration != 150*time.Minute || track.SampleRate != 48000 || track.BitDepth != 24 || track.Channels != 2 || len(track.Tags) != 0 || track.HasCover {
		t.Fatalf("音频参数错误 %+v", track)
	}
	if err := track.check(); err != nil {
		t.Fatal(err)
	}
}

func TestUnsafeFragmentOffsetKeepsOriginal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absolute.flac")
	data := flacMovie(48000, 1)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	track := readTrack(t, path)
	_, err := Save(track, map[string][]string{"TITLE": {"新标题"}}, nil)
	if !errors.Is(err, errFragmentLayout) || !bytes.Equal(data, readFile(t, path)) {
		t.Fatalf("未保护绝对偏移分片文件 %v", err)
	}
}

func TestRejectBrokenMP4Headers(t *testing.T) {
	data := flacMovie(48000, 0x20022)
	for _, kind := range []string{"ftyp", "moov", "stsd", "dfLa", "mdat"} {
		t.Run(kind, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bad.flac")
			broken := bytes.Clone(data)
			pos := bytes.Index(broken, []byte(kind)) - 4
			binary.BigEndian.PutUint32(broken[pos:], 0xffffffff)
			if err := os.WriteFile(path, broken, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := Read(path); err == nil {
				t.Fatal("接受了超出边界的 MP4 数据块")
			}
		})
	}
}
