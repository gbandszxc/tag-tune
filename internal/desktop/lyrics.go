package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"tagtune/internal/editor"
	"tagtune/internal/lyrics"

	"github.com/egoist/mygo"
)

var lyricFormats = []string{"LRC", "SRT", "ASS", "SSA", "VTT", "TXT"}

type lyricSource struct {
	name     string
	external bool
	doc      lyrics.Document
}

func lyricFormat(path string) string {
	ext := strings.TrimPrefix(filepath.Ext(path), ".")
	if slices.Contains(lyricFormats, strings.ToUpper(ext)) {
		return strings.ToLower(ext)
	}
	return ""
}

func (a *workspace) readLyrics(path string) (*lyricSource, error) {
	if path == "" {
		extensions := make([]string, len(lyricFormats))
		for i, format := range lyricFormats {
			extensions[i] = strings.ToLower(format)
		}
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.window, Title: "打开歌词或字幕",
			Filters: []mygo.FileFilter{{Name: "歌词和字幕", Extensions: extensions}},
		})
		if err != nil || len(paths) == 0 {
			return nil, err
		}
		path = paths[0]
	}
	format := lyricFormat(path)
	if format == "" {
		return nil, errors.New("请选择 LRC、SRT、ASS、SSA、VTT 或 TXT 文件")
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("请选择普通歌词或字幕文件")
	}
	data, err := readLocal(path, lyrics.MaxBytes)
	if err != nil {
		return nil, err
	}
	doc, err := lyrics.Decode(data, format)
	if err != nil {
		return nil, err
	}
	return &lyricSource{name: filepath.Base(path), external: true, doc: doc}, nil
}

func (a *workspace) dropLyrics(rows []*editor.Draft, paths []string) {
	var sources, music []string
	for _, path := range paths {
		if lyricFormat(path) == "" {
			music = append(music, path)
		} else {
			sources = append(sources, path)
		}
	}
	if len(music) != 0 {
		a.enqueue(music)
	}
	switch {
	case len(sources) == 0:
		return
	case len(sources) > 1 || len(music) > 0:
		a.status.Set("请单独拖入一个歌词或字幕文件")
	case len(rows) == 0:
		a.status.Set("请先选择曲目，或用「转换与导出」单独转换字幕")
	default:
		a.importLyrics(rows, sources[0])
	}
}

func (a *workspace) importLyrics(rows []*editor.Draft, path string) {
	if a.busy() || len(rows) == 0 {
		return
	}
	a.lyricRequest++
	request, revision := a.lyricRequest, a.revision.Peek()
	go func() {
		source, err := a.readLyrics(path)
		var content string
		if err == nil {
			if source == nil {
				return
			}
			content, err = source.doc.Render("lrc")
		}
		a.ctx.Post(func() {
			switch {
			case request != a.lyricRequest:
				return
			case err != nil:
				a.status.Set("导入失败 · " + err.Error())
			case a.busy() || revision != a.revision.Peek() || !a.sameSelection(rows):
				a.status.Set("曲目或草稿已变化，请重新导入歌词")
			default:
				a.applyLyrics(rows, content)
			}
		})
	}()
}

func (a *workspace) applyLyrics(rows []*editor.Draft, content string) {
	changed := 0
	for _, d := range rows {
		if d.Value("LYRICS") != content {
			d.Set("LYRICS", content)
			changed++
		}
	}
	if changed == 0 {
		a.status.Set("导入内容与现有歌词相同")
		return
	}
	a.changed(rows, true)
	a.status.Set(fmt.Sprintf("已将歌词加入 %d 首曲目的草稿，请核对后保存", changed))
}

func saveLyricsFile(path, text string) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if errors.Is(err, os.ErrExist) {
		return errors.New("同名文件已存在，请选择其他文件名")
	}
	if err != nil {
		return err
	}
	_, err = file.WriteString(text)
	if err = errors.Join(err, file.Close()); err != nil {
		os.Remove(path)
	}
	return err
}
