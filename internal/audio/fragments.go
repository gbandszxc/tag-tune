package audio

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
)

var errFragmentLayout = errors.New("无法安全调整此 MP4 的分片索引，原文件未修改")

func (t Track) replaceMP4Header(stage, header string) error {
	in, err := os.Open(header)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(stage, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer out.Close()
	n, err := io.Copy(out, in)
	if err != nil {
		return err
	}
	offset := t.mp4.movie.end
	delta := n - offset
	if delta == 0 {
		return nil
	}
	source, err := os.Open(t.Path)
	if err != nil {
		return err
	}
	defer source.Close()
	remaining := t.Size - offset
	if _, err := io.CopyN(out, io.NewSectionReader(source, offset, remaining), remaining); err != nil {
		return err
	}
	end := t.Size + delta
	if err := out.Truncate(end); err != nil {
		return err
	}
	for pos := n; pos < end; {
		box, err := readBox(out, pos, end)
		if err != nil {
			return err
		}
		switch box.kind {
		case "moof":
			if err := checkFragment(out, box); err != nil {
				return err
			}
		case "mfra":
			if err := updateFragmentIndex(out, box, delta); err != nil {
				return err
			}
		case "mdat", "sidx", "styp", "free", "skip", "emsg", "prft":
		default:
			return errFragmentLayout
		}
		pos = box.end
	}
	return nil
}

func checkFragment(r io.ReaderAt, moof mp4Box) error {
	for pos := moof.body; pos < moof.end; {
		box, err := readBox(r, pos, moof.end)
		if err != nil {
			return err
		}
		pos = box.end
		if box.kind != "traf" {
			continue
		}
		tfhd, err := box.child(r, "tfhd")
		if err != nil {
			return err
		}
		var flags [4]byte
		if err := tfhd.read(r, 0, flags[:]); err != nil {
			return err
		}
		if flags[3]&1 != 0 {
			return errFragmentLayout
		}
	}
	return nil
}

func updateFragmentIndex(f *os.File, mfra mp4Box, delta int64) error {
	for pos := mfra.body; pos < mfra.end; {
		box, err := readBox(f, pos, mfra.end)
		if err != nil {
			return err
		}
		pos = box.end
		if box.kind == "mfro" {
			continue
		}
		if box.kind != "tfra" {
			return errFragmentLayout
		}
		var header [16]byte
		if err := box.read(f, 0, header[:]); err != nil {
			return err
		}
		if header[0] > 1 {
			return errFragmentLayout
		}
		width := int64(4 + 4*header[0])
		sizes := header[11]
		trafSize := 1 + int64(sizes>>4&3)
		trunSize := 1 + int64(sizes>>2&3)
		sampleSize := 1 + int64(sizes&3)
		stride := 2*width + trafSize + trunSize + sampleSize
		count := int64(binary.BigEndian.Uint32(header[12:]))
		if count*stride != box.end-box.body-16 {
			return errFragmentLayout
		}
		for i := range count {
			var buf [8]byte
			entry := buf[8-width:]
			offset := 16 + i*stride + width
			if err := box.read(f, offset, entry); err != nil {
				return err
			}
			old := binary.BigEndian.Uint64(buf[:])
			if old > uint64(mfra.start-delta) {
				return errFragmentLayout
			}
			next := int64(old) + delta
			if next < 0 || width == 4 && next >= 1<<32 {
				return errFragmentLayout
			}
			target, err := readBox(f, next, mfra.start)
			if err != nil || target.kind != "moof" {
				return errFragmentLayout
			}
			binary.BigEndian.PutUint64(buf[:], uint64(next))
			if _, err := f.WriteAt(entry, box.body+offset); err != nil {
				return err
			}
		}
	}
	return nil
}
