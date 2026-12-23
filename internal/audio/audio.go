package audio

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.senan.xyz/taglib"
)

type Track struct {
	Path       string
	Tags       map[string][]string
	Duration   time.Duration
	Bitrate    int
	SampleRate int
	BitDepth   int
	Channels   int
	Size       int64
	ModTime    time.Time
	Format     string
	Codec      string
	HasCover   bool

	images []taglib.ImageDesc
	info   os.FileInfo
	stamp  fileStamp
	mp4    *mp4Info
}

var ErrChanged = errors.New("文件已被其他程序修改，请重新导入后再操作")

func Read(path string) (track Track, err error) {
	defer catchTaglib(&err)
	info, err := os.Lstat(path)
	if err != nil {
		return Track{}, err
	}
	if !info.Mode().IsRegular() {
		return Track{}, errors.New("仅支持普通文件")
	}
	f, err := os.Open(path)
	if err != nil {
		return Track{}, err
	}
	defer f.Close()
	kind, err := readSignature(f, info.Size())
	if err != nil {
		return Track{}, err
	}
	track = Track{
		Path: path, Size: info.Size(), ModTime: info.ModTime(),
		Format: kind.format, Codec: kind.codec, info: info, stamp: newStamp(path, info),
	}
	if kind.format == "mp4" {
		track.mp4, err = probeMP4(f, info.Size())
		if err != nil {
			return Track{}, err
		}
	}
	metadata, cleanup, err := track.metadataPath()
	if err != nil {
		return Track{}, err
	}
	defer cleanup()
	props, err := taglib.ReadProperties(metadata)
	if err != nil {
		return Track{}, err
	}
	if track.mp4 != nil {
		track.mp4.apply(&props, track.Size)
	}
	if props.SampleRate == 0 || props.Channels == 0 {
		return Track{}, errors.New("无法读取采样率或声道信息")
	}
	if props.Format != kind.format || kind.codec != "" && props.InnerCodec != "" && props.InnerCodec != kind.codec {
		return Track{}, errors.New("文件头与音轨的格式信息不一致")
	}
	track.Tags, err = taglib.ReadTags(metadata)
	if err != nil {
		return Track{}, err
	}
	if props.InnerCodec != "" {
		track.Codec = props.InnerCodec
	}
	track.Duration = props.Length
	if track.Duration == 0 && track.Format == "ogg" && track.Codec == "flac" {
		track.Duration = mediaDuration(oggSamples(f, track.Size), uint64(props.SampleRate))
	}
	track.Bitrate = int(props.BitRate)
	track.SampleRate = int(props.SampleRate)
	track.BitDepth = int(props.BitDepth)
	track.Channels = int(props.Channels)
	track.images = props.Images
	track.HasCover = coverIndex(props.Images) < len(props.Images)
	if err := track.check(); err != nil {
		return Track{}, err
	}
	return track, nil
}

func (t Track) check() error {
	current, err := t.moved(t.Path)
	if err != nil {
		return err
	}
	if current.stamp != t.stamp {
		return ErrChanged
	}
	return nil
}

func Cover(path string) ([]byte, error) {
	track, err := Read(path)
	if err != nil {
		return nil, err
	}
	return track.Cover()
}

func (t Track) Cover() (data []byte, err error) {
	defer catchTaglib(&err)
	if err := t.check(); err != nil {
		return nil, err
	}
	if !t.HasCover {
		return nil, nil
	}
	return t.image(coverIndex(t.images))
}

func (t Track) image(index int) ([]byte, error) {
	path, cleanup, err := t.metadataPath()
	if err != nil {
		return nil, err
	}
	defer cleanup()
	return taglib.ReadImageOptions(path, index)
}

func (t Track) metadataPath() (string, func(), error) {
	if t.mp4 != nil && t.mp4.fragmented {
		path, err := t.mp4.metadata(t.Path)
		if err != nil {
			return "", nil, err
		}
		return path, func() { os.Remove(path) }, nil
	}
	ext := t.SuggestedExtension()
	if strings.EqualFold(filepath.Ext(t.Path), ext) {
		return t.Path, func() {}, nil
	}
	abs, err := filepath.Abs(t.Path)
	if err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp("", "tagtune-")
	if err != nil {
		return "", nil, err
	}
	alias := filepath.Join(dir, "track"+ext)
	if err := os.Symlink(abs, alias); err != nil {
		if copyErr := copyFile(abs, alias, 0600); copyErr != nil {
			os.Remove(dir)
			return "", nil, errors.Join(err, copyErr)
		}
	}
	return alias, func() {
		os.Remove(alias)
		os.Remove(dir)
	}, nil
}

func coverIndex(images []taglib.ImageDesc) int {
	i := slices.IndexFunc(images, func(img taglib.ImageDesc) bool {
		return strings.EqualFold(img.Type, "Front Cover")
	})
	if i >= 0 {
		return i
	}
	for i, img := range images {
		if img.Type == "" || strings.EqualFold(img.Type, "Other") {
			return i
		}
	}
	return len(images)
}

func catchTaglib(err *error) {
	if v := recover(); v != nil {
		*err = fmt.Errorf("TagLib 无法解析音频数据：%v", v)
	}
}
