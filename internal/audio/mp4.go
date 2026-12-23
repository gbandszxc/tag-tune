package audio

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"time"

	"go.senan.xyz/taglib"
)

var errMP4 = errors.New("MP4 封装不完整或无法识别音轨")

type mp4Box struct {
	kind             string
	start, body, end int64
}

func readBox(r io.ReaderAt, pos, end int64) (mp4Box, error) {
	var header [8]byte
	if end-pos < 8 {
		return mp4Box{}, errMP4
	}
	if _, err := r.ReadAt(header[:], pos); err != nil {
		return mp4Box{}, err
	}
	box := mp4Box{kind: string(header[4:]), start: pos, body: pos + 8}
	size := int64(binary.BigEndian.Uint32(header[:4]))
	switch size {
	case 0:
		size = end - pos
	case 1:
		if end-pos < 16 {
			return mp4Box{}, errMP4
		}
		if _, err := r.ReadAt(header[:], pos+8); err != nil {
			return mp4Box{}, err
		}
		size = int64(binary.BigEndian.Uint64(header[:]))
		box.body += 8
	}
	if size < box.body-pos || size > end-pos {
		return mp4Box{}, errMP4
	}
	box.end = pos + size
	return box, nil
}

func (b mp4Box) child(r io.ReaderAt, kind string) (mp4Box, error) {
	for pos := b.body; pos < b.end; {
		item, err := readBox(r, pos, b.end)
		if err != nil {
			return mp4Box{}, err
		}
		if item.kind == kind {
			return item, nil
		}
		pos = item.end
	}
	return mp4Box{}, errMP4
}

func (b mp4Box) read(r io.ReaderAt, offset int64, dst []byte) error {
	if offset < 0 || offset > b.end-b.body-int64(len(dst)) {
		return errMP4
	}
	_, err := r.ReadAt(dst, b.body+offset)
	return err
}

type mp4Info struct {
	fileType, movie       mp4Box
	fragmented            bool
	rate, channels, depth uint
	duration              time.Duration
}

func probeMP4(f io.ReaderAt, size int64) (*mp4Info, error) {
	ftyp, err := readBox(f, 0, size)
	if err != nil || ftyp.kind != "ftyp" || ftyp.end > 1<<20 {
		return nil, errMP4
	}
	root := mp4Box{body: ftyp.end, end: size}
	movie, err := root.child(f, "moov")
	if err != nil {
		return nil, ErrUnsupported
	}
	if movie.end-movie.start > 128<<20 {
		return nil, errMP4
	}
	entry, err := audioEntry(f, movie)
	if err != nil {
		return nil, err
	}
	media, err := root.child(f, "mdat")
	if err != nil || media.body == media.end {
		return nil, errMP4
	}
	m := &mp4Info{fileType: ftyp, movie: movie}
	_, err = movie.child(f, "mvex")
	m.fragmented = err == nil
	switch entry.kind {
	case "fLaC":
		if err := m.readFLAC(f, entry); err != nil {
			return nil, err
		}
	case "alac", "mp4a":
	default:
		return nil, ErrUnsupported
	}
	if m.duration == 0 && m.fragmented {
		m.duration = indexDuration(f, root)
	}
	return m, nil
}

func audioEntry(r io.ReaderAt, movie mp4Box) (mp4Box, error) {
	var audio mp4Box
	for pos := movie.body; pos < movie.end; {
		track, err := readBox(r, pos, movie.end)
		if err != nil {
			return mp4Box{}, err
		}
		pos = track.end
		if track.kind != "trak" {
			continue
		}
		mdia, err := track.child(r, "mdia")
		if err != nil {
			return mp4Box{}, err
		}
		handler, err := mdia.child(r, "hdlr")
		var kind [4]byte
		if err != nil || handler.read(r, 8, kind[:]) != nil {
			return mp4Box{}, errMP4
		}
		switch string(kind[:]) {
		case "vide":
			return mp4Box{}, ErrUnsupported
		case "soun":
			if audio.kind == "" {
				audio = mdia
			}
		}
	}
	if audio.kind == "" {
		return mp4Box{}, ErrUnsupported
	}
	for _, kind := range []string{"minf", "stbl", "stsd"} {
		box, err := audio.child(r, kind)
		if err != nil {
			return mp4Box{}, err
		}
		audio = box
	}
	return readBox(r, audio.body+8, audio.end)
}

func (m *mp4Info) readFLAC(f io.ReaderAt, entry mp4Box) error {
	entry.body += 28
	b, err := entry.child(f, "dfLa")
	if err != nil {
		return err
	}
	var header [42]byte
	if err := b.read(f, 0, header[:]); err != nil {
		return err
	}
	if header[0] != 0 || binary.BigEndian.Uint32(header[4:8])&0x7fffffff != 34 {
		return errMP4
	}
	stream := binary.BigEndian.Uint64(header[18:26])
	m.rate = uint(stream >> 44)
	m.channels = uint(stream>>41&7) + 1
	m.depth = uint(stream>>36&31) + 1
	if m.rate == 0 || m.rate > 655350 || m.depth < 4 {
		return errMP4
	}
	m.duration = mediaDuration(stream&((1<<36)-1), uint64(m.rate))
	return nil
}

func mediaDuration(samples, rate uint64) time.Duration {
	if rate == 0 || samples/rate >= (1<<63-1)/uint64(time.Second) {
		return 0
	}
	return time.Duration(samples/rate)*time.Second + time.Duration(samples%rate)*time.Second/time.Duration(rate)
}

func indexDuration(r io.ReaderAt, root mp4Box) time.Duration {
	var total uint64
	var rate, id uint32
	for root.body < root.end {
		index, err := root.child(r, "sidx")
		if err != nil {
			break
		}
		root.body = index.end
		var header [32]byte
		if index.read(r, 0, header[:]) != nil || header[0] > 1 {
			return 0
		}
		track := binary.BigEndian.Uint32(header[4:])
		if rate != 0 && track != id {
			continue
		}
		scale := binary.BigEndian.Uint32(header[8:])
		if scale == 0 || rate != 0 && scale != rate {
			return 0
		}
		id, rate = track, scale
		offset := 24 + int(header[0])*8
		count := int(binary.BigEndian.Uint16(header[offset-2 : offset]))
		if count == 0 || index.end-index.body != int64(offset+12*count) {
			return 0
		}
		entries := make([]byte, count*12)
		if index.read(r, int64(offset), entries) != nil {
			return 0
		}
		for len(entries) > 0 {
			if entries[0]&0x80 == 0 {
				total += uint64(binary.BigEndian.Uint32(entries[4:8]))
			}
			entries = entries[12:]
		}
	}
	return mediaDuration(total, uint64(rate))
}

func (m *mp4Info) apply(props *taglib.Properties, size int64) {
	if m.rate != 0 {
		props.InnerCodec = "flac"
		props.SampleRate = m.rate
		props.Channels = m.channels
		props.BitDepth = m.depth
	}
	if m.duration != 0 {
		props.Length = m.duration
	}
	if props.Length > 0 && (m.rate != 0 || props.BitRate == 0) {
		props.BitRate = uint(float64(size)*8/props.Length.Seconds()/1000 + 0.5)
	}
}

func (m *mp4Info) metadata(path string) (string, error) {
	in, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.CreateTemp("", "tagtune-*.m4a")
	if err != nil {
		return "", err
	}
	for _, box := range []mp4Box{m.fileType, m.movie} {
		n := box.end - box.start
		if _, err = io.CopyN(out, io.NewSectionReader(in, box.start, n), n); err != nil {
			break
		}
	}
	if err = errors.Join(err, out.Close()); err != nil {
		os.Remove(out.Name())
		return "", err
	}
	return out.Name(), nil
}
