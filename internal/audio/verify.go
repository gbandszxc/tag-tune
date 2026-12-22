package audio

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"os"
)

var errAudioMismatch = errors.New("音频数据校验失败，已取消操作")

func verifyAudio(before Track, candidates ...Track) error {
	a, err := payloadHash(before)
	if err != nil {
		return err
	}
	for _, after := range candidates {
		if before.Format != after.Format || before.Duration != after.Duration ||
			before.Channels != after.Channels || before.SampleRate != after.SampleRate || before.BitDepth != after.BitDepth {
			return errAudioMismatch
		}
		b, err := payloadHash(after)
		if err != nil {
			return err
		}
		if !bytes.Equal(a, b) {
			return errAudioMismatch
		}
	}
	return nil
}

func payloadHash(t Track) ([]byte, error) {
	f, err := os.Open(t.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	digest := sha256.New()
	switch t.Format {
	case "ogg":
		err = hashOgg(f, digest)
	case "mp4", "wav", "aiff":
		err = hashChunks(f, digest, t.Size, t.Format)
	default:
		start, end, e := audioBounds(f, t.Size, t.Format)
		if e != nil {
			return nil, e
		}
		if start < 0 || end > t.Size || end <= start {
			return nil, errAudioMismatch
		}
		_, err = io.CopyN(digest, io.NewSectionReader(f, start, end-start), end-start)
	}
	if err != nil {
		return nil, err
	}
	return digest.Sum(nil), nil
}

func audioBounds(f *os.File, end int64, format string) (int64, int64, error) {
	var header [32]byte
	if _, err := f.ReadAt(header[:], 0); err != nil {
		return 0, 0, err
	}
	switch format {
	case "asf":
		return int64(binary.LittleEndian.Uint64(header[16:])), end, nil
	case "dsf":
		if metadata := binary.LittleEndian.Uint64(header[20:]); metadata != 0 {
			end = int64(metadata)
		}
		return 28, end, nil
	case "flac", "ape", "wavpack", "mpeg":
	default:
		return 0, 0, errAudioMismatch
	}
	var start int64
	if string(header[:3]) == "ID3" {
		for _, b := range header[6:10] {
			if b > 127 {
				return 0, 0, errAudioMismatch
			}
			start = (start << 7) | int64(b)
		}
		start += 10
		if header[3] == 4 && header[5]&0x10 != 0 {
			start += 10
		}
	}
	if format == "flac" {
		if _, err := f.ReadAt(header[:4], start); err != nil {
			return 0, 0, err
		}
		if string(header[:4]) != "fLaC" {
			return 0, 0, errAudioMismatch
		}
		start += 4
		for {
			if _, err := f.ReadAt(header[:4], start); err != nil {
				return 0, 0, err
			}
			start += 4 + int64(binary.BigEndian.Uint32(header[:4])&0xffffff)
			if header[0]&0x80 != 0 {
				break
			}
		}
	}
	if end >= 128 {
		if _, err := f.ReadAt(header[:3], end-128); err != nil {
			return 0, 0, err
		}
		if string(header[:3]) == "TAG" {
			end -= 128
		}
	}
	if end >= 32 {
		if _, err := f.ReadAt(header[:], end-32); err != nil {
			return 0, 0, err
		}
		if string(header[:8]) == "APETAGEX" {
			end -= int64(binary.LittleEndian.Uint32(header[12:]))
			if header[23]&0x80 != 0 {
				end -= 32
			}
		}
	}
	return start, end, nil
}

func hashChunks(f *os.File, digest io.Writer, size int64, format string) error {
	var pos, total int64
	if format != "mp4" {
		pos = 12
	}
	var header [8]byte
	for pos < size {
		if _, err := f.ReadAt(header[:], pos); err != nil {
			return err
		}
		pos += 8
		var n int64
		var audio bool
		switch format {
		case "mp4":
			audio = string(header[4:]) == "mdat"
			n = int64(binary.BigEndian.Uint32(header[:]))
			switch n {
			case 0:
				n = size - pos
			case 1:
				if _, err := f.ReadAt(header[:], pos); err != nil {
					return err
				}
				pos += 8
				n = int64(binary.BigEndian.Uint64(header[:])) - 16
			default:
				n -= 8
			}
		case "wav":
			audio = string(header[:4]) == "data"
			n = int64(binary.LittleEndian.Uint32(header[4:]))
		case "aiff":
			audio = string(header[:4]) == "SSND"
			n = int64(binary.BigEndian.Uint32(header[4:]))
		}
		if n < 0 || n > size-pos {
			return errAudioMismatch
		}
		if audio {
			if _, err := io.CopyN(digest, io.NewSectionReader(f, pos, n), n); err != nil {
				return err
			}
			total += n
		}
		pos += n
		if format != "mp4" {
			pos += n & 1
		}
	}
	if total == 0 {
		return errAudioMismatch
	}
	return nil
}

func hashOgg(f *os.File, digest io.Writer) error {
	reader := bufio.NewReaderSize(f, 65536)
	var header [27]byte
	var lengths [255]byte
	var segment [256]byte
	packet := 0
	for {
		_, err := io.ReadFull(reader, header[:])
		if err == io.EOF && packet > 2 {
			return nil
		}
		if err != nil {
			return err
		}
		if string(header[:4]) != "OggS" {
			return errAudioMismatch
		}
		segments := lengths[:header[26]]
		if _, err = io.ReadFull(reader, segments); err != nil {
			return err
		}
		for _, size := range segments {
			segment[0] = size
			part := segment[:1+int(size)]
			if _, err = io.ReadFull(reader, part[1:]); err != nil {
				return err
			}
			if packet != 1 {
				if _, err = digest.Write(part); err != nil {
					return err
				}
			}
			if size < 255 {
				packet++
			}
		}
	}
}
