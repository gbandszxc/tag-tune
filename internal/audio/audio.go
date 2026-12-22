package audio

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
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
	HasCover   bool

	images []taglib.ImageDesc
	info   os.FileInfo
	mp4    *flacMP4
}

var ErrChanged = errors.New("文件已被其他程序修改，请重新导入后再操作")

func Supported(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3", ".flac", ".m4a", ".ape", ".wav", ".ogg", ".opus", ".aiff", ".aif", ".wv", ".dsf", ".wma":
		return true
	}
	return false
}

func Read(path string) (track Track, err error) {
	defer catchTaglib(&err)
	if !Supported(path) {
		return Track{}, errors.New("不支持该音频格式")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return Track{}, err
	}
	if !info.Mode().IsRegular() {
		return Track{}, errors.New("仅支持普通文件")
	}
	var mp4 *flacMP4
	if strings.EqualFold(filepath.Ext(path), ".flac") {
		mp4, err = probeFLACMP4(path, info.Size())
		if err != nil {
			return Track{}, err
		}
	}
	metadata := path
	if mp4 != nil {
		metadata, err = mp4.metadata(path)
		if err != nil {
			return Track{}, err
		}
		defer os.Remove(metadata)
	}
	props, err := taglib.ReadProperties(metadata)
	if err != nil {
		return Track{}, err
	}
	if props.Format == "mp4" && (props.SampleRate == 0 || props.Channels == 0) && mp4 == nil {
		mp4, err = probeFLACMP4(path, info.Size())
		if err != nil {
			return Track{}, err
		}
	}
	if mp4 != nil {
		mp4.apply(&props, info.Size())
	}
	if props.SampleRate == 0 || props.Channels == 0 || props.Format == "" {
		return Track{}, errors.New("无法识别音频内容")
	}
	tags, err := taglib.ReadTags(metadata)
	if err != nil {
		return Track{}, err
	}
	track = Track{
		Path:       path,
		Tags:       tags,
		Duration:   props.Length,
		Bitrate:    int(props.BitRate),
		SampleRate: int(props.SampleRate),
		BitDepth:   int(props.BitDepth),
		Channels:   int(props.Channels),
		Size:       info.Size(),
		ModTime:    info.ModTime(),
		Format:     props.Format,
		HasCover:   coverIndex(props.Images) < len(props.Images),
		images:     props.Images,
		info:       info,
		mp4:        mp4,
	}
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
	if current.info.Sys().(*syscall.Stat_t).Ctimespec != t.info.Sys().(*syscall.Stat_t).Ctimespec {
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
	if t.mp4 == nil {
		return taglib.ReadImageOptions(t.Path, index)
	}
	path, err := t.mp4.metadata(t.Path)
	if err != nil {
		return nil, err
	}
	defer os.Remove(path)
	return taglib.ReadImageOptions(path, index)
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
