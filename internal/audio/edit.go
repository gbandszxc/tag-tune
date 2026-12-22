package audio

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"go.senan.xyz/taglib"
)

func Save(original Track, changes map[string][]string, cover *[]byte) (updated Track, err error) {
	defer catchTaglib(&err)
	writeLock.Lock()
	defer writeLock.Unlock()

	if err := original.check(); err != nil {
		return Track{}, err
	}
	patch, err := diff(original.Tags, changes)
	if err != nil {
		return Track{}, err
	}
	if cover != nil {
		if len(*cover) == 0 && !original.HasCover {
			cover = nil
		} else if len(*cover) > 0 {
			if _, _, err := image.DecodeConfig(bytes.NewReader(*cover)); err != nil {
				return Track{}, errors.New("封面必须是有效的 JPEG、PNG 或 GIF 图片")
			}
		}
	}
	if len(patch) == 0 && cover == nil {
		return original, nil
	}
	return original.replace(func(path string) (Track, error) {
		if len(patch) > 0 {
			if err := taglib.WriteTags(path, patch, 0); err != nil {
				return Track{}, fmt.Errorf("标签写入失败：%w", err)
			}
		}
		if cover != nil {
			slot := coverIndex(original.images)
			var description string
			if slot < len(original.images) {
				description = original.images[slot].Description
			}
			if err := taglib.WriteImageOptions(path, *cover, slot, "Front Cover", description, ""); err != nil {
				return Track{}, fmt.Errorf("封面写入失败：%w", err)
			}
		}
		edited, err := Read(path)
		if err != nil {
			return Track{}, err
		}
		if err := checkTags(original.Tags, patch, edited.Tags); err != nil {
			return Track{}, err
		}
		if err := checkImages(original, edited, cover); err != nil {
			return Track{}, err
		}
		return edited, nil
	})
}

func diff(tags, changes map[string][]string) (map[string][]string, error) {
	patch := make(map[string][]string, len(changes))
	for key, values := range changes {
		if key == "" || !utf8.ValidString(key) || strings.TrimSpace(key) != key || strings.ToUpper(key) != key || strings.ContainsAny(key, "\t\n\r\x00\v=") {
			return nil, fmt.Errorf("无效的标签名 %q", key)
		}
		if len(values) == 1 && values[0] == "" {
			values = nil
		}
		for _, v := range values {
			if !utf8.ValidString(v) || strings.ContainsAny(v, "\x00\v") {
				return nil, fmt.Errorf("%s 含有无法写入的字符", key)
			}
		}
		if !slices.Equal(tags[key], values) {
			patch[key] = values
		}
	}
	return patch, nil
}

func checkTags(before, changes, after map[string][]string) error {
	expected := maps.Clone(before)
	maps.Copy(expected, changes)
	for key, values := range expected {
		if !slices.Equal(values, after[key]) {
			if _, changed := changes[key]; changed {
				return fmt.Errorf("当前格式无法完整保存 %s，原文件未修改", key)
			}
			return fmt.Errorf("原标签 %s 将被改动，已取消保存", key)
		}
	}
	for key := range after {
		if _, ok := expected[key]; !ok {
			return fmt.Errorf("意外增加标签 %s，已取消保存", key)
		}
	}
	return nil
}

var errImageMismatch = errors.New("封面或其他内嵌图片校验失败，已取消保存")

func checkImages(before, after Track, cover *[]byte) error {
	slot := coverIndex(before.images)
	count := len(before.images)
	if cover != nil {
		if len(*cover) == 0 {
			count--
		} else {
			if slot == count {
				count++
			}
			saved, err := taglib.ReadImageOptions(after.Path, slot)
			if err != nil {
				return err
			}
			if !bytes.Equal(saved, *cover) || coverIndex(after.images) != slot {
				return errImageMismatch
			}
		}
	}
	if len(after.images) != count {
		return errImageMismatch
	}
	for i, meta := range before.images {
		if cover != nil && i == slot {
			continue
		}
		j := i
		if cover != nil && len(*cover) == 0 && i > slot {
			j--
		}
		if after.images[j] != meta {
			return errImageMismatch
		}
		old, err := taglib.ReadImageOptions(before.Path, i)
		if err != nil {
			return err
		}
		saved, err := taglib.ReadImageOptions(after.Path, j)
		if err != nil {
			return err
		}
		if !bytes.Equal(old, saved) {
			return errImageMismatch
		}
	}
	return nil
}
