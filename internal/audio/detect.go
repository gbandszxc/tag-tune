package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"path/filepath"
	"strings"
)

var ErrUnsupported = errors.New("未识别到支持的音频格式")

type fileType struct {
	ext, format, codec string
}

func AudioExtension(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3", ".mp2", ".aac", ".flac", ".m4a", ".m4b", ".ape", ".wav", ".ogg", ".oga", ".opus", ".aiff", ".aif", ".aifc", ".wv", ".dsf", ".wma":
		return true
	}
	return false
}

func id3Size(header []byte) (int64, error) {
	if string(header[:3]) != "ID3" {
		return 0, nil
	}
	if header[3] < 2 || header[3] > 4 {
		return 0, ErrUnsupported
	}
	var n int64
	for _, v := range header[6:10] {
		if v > 127 {
			return 0, ErrUnsupported
		}
		n = n<<7 | int64(v)
	}
	if header[3] == 4 && header[5]&0x10 != 0 {
		n += 10
	}
	return n + 10, nil
}

func readSignature(r io.ReaderAt, size int64) (fileType, error) {
	var header [48]byte
	n, err := r.ReadAt(header[:], 0)
	if err != nil && err != io.EOF {
		return fileType{}, err
	}
	if n < 16 {
		return fileType{}, ErrUnsupported
	}
	pos, err := id3Size(header[:])
	if err != nil || pos >= size {
		return fileType{}, ErrUnsupported
	}
	if pos != 0 {
		n, err = r.ReadAt(header[:], pos)
		if err != nil && err != io.EOF {
			return fileType{}, err
		}
		if n < 16 {
			return fileType{}, ErrUnsupported
		}
	}
	h := header[:n]
	switch string(h[:4]) {
	case "fLaC":
		return fileType{".flac", "flac", "flac"}, nil
	case "MAC ":
		return fileType{".ape", "ape", "ape"}, nil
	case "wvpk":
		return fileType{".wv", "wavpack", "wavpack"}, nil
	case "DSD ":
		return fileType{".dsf", "dsf", "dsd"}, nil
	case "RIFF", "RF64":
		if string(h[8:12]) == "WAVE" {
			return fileType{".wav", "wav", ""}, nil
		}
	case "FORM":
		if form := string(h[8:12]); form == "AIFF" || form == "AIFC" {
			return fileType{".aiff", "aiff", ""}, nil
		}
	case "OggS":
		if len(h) < 27 || h[4] != 0 || h[26] == 0 {
			return fileType{}, ErrUnsupported
		}
		var packet [8]byte
		if _, err := r.ReadAt(packet[:], pos+27+int64(h[26])); err != nil {
			return fileType{}, ErrUnsupported
		}
		switch {
		case string(packet[:]) == "OpusHead":
			return fileType{".opus", "ogg", "opus"}, nil
		case string(packet[:7]) == "\x01vorbis":
			return fileType{".ogg", "ogg", "vorbis"}, nil
		case string(packet[:5]) == "\x7fFLAC":
			return fileType{".oga", "ogg", "flac"}, nil
		}
	}
	if len(h) >= 30 && string(h[:16]) == "\x30\x26\xb2\x75\x8e\x66\xcf\x11\xa6\xd9\x00\xaa\x00\x62\xce\x6c" {
		if err := checkASF(r, size, h[:]); err != nil {
			return fileType{}, err
		}
		return fileType{".wma", "asf", ""}, nil
	}
	if string(h[4:8]) == "ftyp" {
		return fileType{".m4a", "mp4", ""}, nil
	}
	if pos > 0 {
		h = bytes.TrimLeft(h, "\x00")
	}
	return frameType(h)
}

func frameType(h []byte) (fileType, error) {
	if len(h) < 7 || h[0] != 0xff || h[1]&0xe0 != 0xe0 {
		return fileType{}, ErrUnsupported
	}
	if h[1]&0xf6 == 0xf0 && h[2]>>2&15 < 13 {
		length := uint16(h[3]&3)<<11 | uint16(h[4])<<3 | uint16(h[5]>>5)
		if length >= 7 {
			return fileType{".aac", "aac", "aac"}, nil
		}
	}
	if h[1]&0x18 == 8 || h[2]&0xf0 == 0xf0 || h[2]&12 == 12 {
		return fileType{}, ErrUnsupported
	}
	switch h[1] & 6 {
	case 2:
		return fileType{".mp3", "mpeg", "mp3"}, nil
	case 4:
		return fileType{".mp2", "mpeg", "mp2"}, nil
	}
	return fileType{}, ErrUnsupported
}

func oggSamples(r io.ReaderAt, size int64) uint64 {
	const maxPage = 27 + 255 + 255*255
	tail := make([]byte, min(size, maxPage))
	if _, err := r.ReadAt(tail, size-int64(len(tail))); err != nil {
		return 0
	}
	for end := len(tail); end >= 27; {
		start := bytes.LastIndex(tail[:end], []byte("OggS"))
		if start < 0 {
			break
		}
		end = start
		page := tail[start:]
		if len(page) < 27 || page[4] != 0 || page[5]&4 == 0 {
			continue
		}
		length := 27 + int(page[26])
		if length > len(page) {
			continue
		}
		for _, n := range page[27:length] {
			length += int(n)
		}
		if length == len(page) {
			return binary.LittleEndian.Uint64(page[6:14])
		}
	}
	return 0
}

func checkASF(r io.ReaderAt, size int64, h []byte) error {
	const streamProperties = "\x91\x07\xdc\xb7\xb7\xa9\xcf\x11\x8e\xe6\x00\xc0\x0c\x20\x53\x65"
	const video = "\xc0\xef\x19\xbc\x4d\x5b\xcf\x11\xa8\xfd\x00\x80\x5f\x5c\x44\x2b"
	end := int64(binary.LittleEndian.Uint64(h[16:]))
	if end < 30 || end > size {
		return ErrUnsupported
	}
	pos := int64(30)
	for range binary.LittleEndian.Uint32(h[24:]) {
		var object [40]byte
		if end-pos < 24 {
			return ErrUnsupported
		}
		if _, err := r.ReadAt(object[:], pos); err != nil {
			return err
		}
		n := int64(binary.LittleEndian.Uint64(object[16:]))
		if n < 24 || n > end-pos || string(object[:16]) == streamProperties && string(object[24:]) == video {
			return ErrUnsupported
		}
		pos += n
	}
	return nil
}
