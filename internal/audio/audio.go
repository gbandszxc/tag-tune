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
	props, err := taglib.ReadProperties(path)
	if err != nil {
		return Track{}, err
	}
	if props.SampleRate == 0 || props.Channels == 0 || props.Format == "" {
		return Track{}, errors.New("无法识别音频内容")
	}
	tags, err := taglib.ReadTags(path)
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

func Cover(path string) (data []byte, err error) {
	defer catchTaglib(&err)
	props, err := taglib.ReadProperties(path)
	if err != nil {
		return nil, err
	}
	index := coverIndex(props.Images)
	if index == len(props.Images) {
		return nil, nil
	}
	return taglib.ReadImageOptions(path, index)
}

func (t Track) Cover() (data []byte, err error) {
	defer catchTaglib(&err)
	if err := t.check(); err != nil {
		return nil, err
	}
	if !t.HasCover {
		return nil, nil
	}
	return taglib.ReadImageOptions(t.Path, coverIndex(t.images))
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
