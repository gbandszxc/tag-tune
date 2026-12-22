package editor

import (
	"bytes"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"tagtune/internal/audio"
)

type Draft struct {
	Original audio.Track
	edit
	undo   []edit
	typing string
}

type edit struct {
	Changes  map[string][]string
	Cover    *[]byte
	Filename string
}

type Change struct {
	Field  string
	Before string
	After  string
}

func New(track audio.Track) *Draft {
	return &Draft{Original: track}
}

func tagKey(key string) string {
	return strings.ToUpper(strings.TrimSpace(key))
}

func Split(key, value string) []string {
	if value == "" {
		return nil
	}
	switch tagKey(key) {
	case "LYRICS", "UNSYNCEDLYRICS", "COMMENT", "DESCRIPTION":
		return []string{value}
	}
	var values []string
	for item := range strings.SplitSeq(strings.ReplaceAll(value, "；", ";"), ";") {
		if item = strings.TrimSpace(item); item != "" {
			values = append(values, item)
		}
	}
	return values
}

func (d *Draft) Values(key string) []string {
	key = tagKey(key)
	if values, ok := d.Changes[key]; ok {
		return values
	}
	return d.Original.Tags[key]
}

func (d *Draft) Value(key string) string {
	return strings.Join(d.Values(key), "; ")
}

func (d *Draft) Set(key, value string) {
	if d.Value(key) != value {
		d.Apply(map[string][]string{key: Split(key, value)}, nil, "")
	}
}

func (d *Draft) Name() string {
	if d.Filename != "" {
		return d.Filename
	}
	return filepath.Base(d.Original.Path)
}

func (d *Draft) HasCover() bool {
	if d.Cover != nil {
		return len(*d.Cover) > 0
	}
	return d.Original.HasCover
}

func (d *Draft) Apply(changes map[string][]string, cover *[]byte, filename string) {
	d.apply(changes, cover, filename, "")
}

func (d *Draft) Input(key string, values []string) {
	key = tagKey(key)
	d.apply(map[string][]string{key: values}, nil, "", key)
}

func (d *Draft) EndInput() {
	if d.typing != "" && len(d.undo) > 0 {
		last := len(d.undo) - 1
		if maps.EqualFunc(d.Changes, d.undo[last].Changes, slices.Equal[[]string]) {
			d.undo = slices.Delete(d.undo, last, len(d.undo))
		}
	}
	d.typing = ""
}

func (d *Draft) apply(changes map[string][]string, cover *[]byte, filename, typing string) {
	next := d.edit
	changed := false
	for key, values := range changes {
		key = tagKey(key)
		if key == "" || slices.Equal(values, d.Values(key)) {
			continue
		}
		if !changed {
			next.Changes = maps.Clone(d.Changes)
			if next.Changes == nil {
				next.Changes = make(map[string][]string)
			}
			changed = true
		}
		if slices.Equal(values, d.Original.Tags[key]) {
			delete(next.Changes, key)
		} else {
			next.Changes[key] = slices.Clone(values)
		}
	}
	if cover != nil {
		if len(*cover) == 0 && !d.Original.HasCover {
			next.Cover = nil
		} else if d.Cover == nil || !bytes.Equal(*cover, *d.Cover) {
			data := *cover
			next.Cover = &data
		}
	}
	if filename != "" {
		next.Filename = filename
		if filename == filepath.Base(d.Original.Path) {
			next.Filename = ""
		}
	}
	if !changed && d.Cover == next.Cover && d.Filename == next.Filename {
		return
	}
	if typing != "" && d.typing == typing {
		d.edit = next
		return
	}
	d.record(next)
	d.typing = typing
}

func (d *Draft) RevertCover() {
	if d.Cover == nil {
		return
	}
	next := d.edit
	next.Cover = nil
	d.record(next)
}

func (d *Draft) record(next edit) {
	d.EndInput()
	const maxHistory = 50
	if len(d.undo) == maxHistory {
		d.undo = slices.Delete(d.undo, 0, 1)
	}
	d.undo = append(d.undo, d.edit)
	d.edit = next
}

func (d *Draft) Undo() bool {
	d.EndInput()
	if len(d.undo) == 0 {
		return false
	}
	last := len(d.undo) - 1
	d.edit = d.undo[last]
	d.undo = slices.Delete(d.undo, last, len(d.undo))
	return true
}

func (d *Draft) Reset() {
	d.EndInput()
	d.edit = edit{}
	d.undo = nil
}

func (d *Draft) Dirty() bool {
	return len(d.Changes) != 0 || d.Cover != nil || d.Filename != ""
}

func (d *Draft) Diff() []Change {
	var changes []Change
	for _, key := range slices.Sorted(maps.Keys(d.Changes)) {
		changes = append(changes, Change{key, strings.Join(d.Original.Tags[key], "; "), d.Value(key)})
	}
	if d.Cover != nil {
		var before, after string
		if d.Original.HasCover {
			before = "原封面"
		}
		if d.HasCover() {
			after = "新封面"
		}
		changes = append(changes, Change{"COVER", before, after})
	}
	if d.Filename != "" {
		changes = append(changes, Change{"FILENAME", filepath.Base(d.Original.Path), d.Filename})
	}
	return changes
}
