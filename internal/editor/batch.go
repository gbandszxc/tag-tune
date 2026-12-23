package editor

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

func Replace(drafts []*Draft, key, pattern, replacement string) error {
	key = tagKey(key)
	if key == "" || pattern == "" {
		return errors.New("请输入标签名和正则表达式")
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return fmt.Errorf("正则表达式无效：%w", err)
	}
	if key == "FILENAME" {
		return rename(drafts, func(d *Draft) (string, error) {
			return re.ReplaceAllString(stem(d.Name()), replacement), nil
		})
	}
	for _, d := range drafts {
		var values []string
		for _, value := range d.Values(key) {
			updated := re.ReplaceAllString(value, replacement)
			if value == "" || updated != "" {
				values = append(values, updated)
			}
		}
		d.Apply(map[string][]string{key: values}, nil, "")
	}
	return nil
}

func stem(name string) string {
	return strings.TrimSuffix(name, filepath.Ext(name))
}

type part struct {
	literal string
	key     string
}

func parseTemplate(template string) ([]part, error) {
	var parts []part
	fields := 0
	for template != "" {
		literal, rest, found := strings.Cut(template, "{")
		if strings.ContainsAny(literal, "}/:\x00") {
			return nil, errors.New("文件名模板包含无效字符")
		}
		if literal != "" {
			parts = append(parts, part{literal: literal})
		}
		if !found {
			break
		}
		key, rest, ok := strings.Cut(rest, "}")
		key = tagKey(key)
		if !ok || key == "" || strings.ContainsAny(key, "{/\x00") {
			return nil, errors.New("模板中的标签名无效，请使用 {ARTIST} - {TITLE} 格式")
		}
		parts = append(parts, part{key: key})
		fields++
		template = rest
	}
	if fields == 0 {
		return nil, errors.New("模板中至少需要一个标签，如 {TITLE}")
	}
	return parts, nil
}

func Extract(drafts []*Draft, template string) error {
	parts, err := parseTemplate(template)
	if err != nil {
		return err
	}
	var pattern strings.Builder
	pattern.WriteString("(?s)^")
	var keys []string
	for i, part := range parts {
		if part.key == "" {
			pattern.WriteString(regexp.QuoteMeta(part.literal))
			continue
		}
		if i > 0 && parts[i-1].key != "" {
			return errors.New("标签之间需要分隔符")
		}
		if part.key == "FILENAME" {
			return errors.New("FILENAME 仅用于重命名模板")
		}
		if slices.Contains(keys, part.key) {
			return fmt.Errorf("提取模板中重复使用了 %s", part.key)
		}
		keys = append(keys, part.key)
		pattern.WriteString("(.+?)")
	}
	pattern.WriteByte('$')
	re, err := regexp.Compile(pattern.String())
	if err != nil {
		return err
	}
	updates := make([]map[string][]string, len(drafts))
	for i, d := range drafts {
		matches := re.FindStringSubmatch(stem(d.Name()))
		if matches == nil {
			return fmt.Errorf("文件名 %s 与模板不匹配", d.Name())
		}
		tags := make(map[string][]string, len(keys))
		for j, key := range keys {
			values := Split(key, matches[j+1])
			if len(values) == 0 {
				return fmt.Errorf("文件名 %s 中的 %s 为空", d.Name(), key)
			}
			tags[key] = values
		}
		updates[i] = tags
	}
	for i, d := range drafts {
		d.Apply(updates[i], nil, "")
	}
	return nil
}

func Rename(drafts []*Draft, template string) error {
	parts, err := parseTemplate(template)
	if err != nil {
		return err
	}
	replacer := strings.NewReplacer("/", "／", ":", "：")
	return rename(drafts, func(d *Draft) (string, error) {
		var name strings.Builder
		for _, part := range parts {
			switch part.key {
			case "":
				name.WriteString(part.literal)
			case "FILENAME":
				name.WriteString(stem(d.Name()))
			default:
				value := d.Value(part.key)
				if strings.TrimSpace(value) == "" {
					return "", fmt.Errorf("%s 缺少 %s", d.Name(), part.key)
				}
				name.WriteString(replacer.Replace(value))
			}
		}
		return name.String(), nil
	})
}

func (d *Draft) NeedsExtensionFix() bool {
	track := d.Original
	track.Path = d.Name()
	return track.ExtensionMismatch()
}

func FixExtensions(drafts []*Draft) error {
	return renameFiles(drafts, func(d *Draft) (string, error) {
		if !d.NeedsExtensionFix() {
			return d.Name(), nil
		}
		return stem(d.Name()) + d.Original.SuggestedExtension(), nil
	})
}

func rename(drafts []*Draft, render func(*Draft) (string, error)) error {
	return renameFiles(drafts, func(d *Draft) (string, error) {
		name, err := render(d)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(name) + filepath.Ext(d.Name()), nil
	})
}

func renameFiles(drafts []*Draft, render func(*Draft) (string, error)) error {
	targets := make(map[string]bool, len(drafts))
	names := make([]string, len(drafts))
	for i, d := range drafts {
		name, err := render(d)
		if err != nil {
			return err
		}
		path := filepath.Join(filepath.Dir(d.Original.Path), name)
		target := strings.ToLower(path)
		if targets[target] {
			return fmt.Errorf("多个文件将改为同名：%s", path)
		}
		targets[target] = true
		if name == d.Name() {
			continue
		}
		if err := d.Original.ValidateRename(name); err != nil {
			return err
		}
		names[i] = name
	}
	for i, d := range drafts {
		if names[i] != "" {
			d.Apply(nil, nil, names[i])
		}
	}
	return nil
}

func Duplicates(drafts []*Draft) map[*Draft]bool {
	type song struct {
		title  string
		artist string
	}
	normalize := func(value string) string {
		return strings.ToLower(strings.Join(strings.Fields(value), " "))
	}
	groups := make(map[song][]*Draft)
	for _, d := range drafts {
		key := song{normalize(d.Value("TITLE")), normalize(d.Value("ARTIST"))}
		if key.title != "" && key.artist != "" && d.Original.Duration > 0 {
			groups[key] = append(groups[key], d)
		}
	}
	duplicates := make(map[*Draft]bool)
	for _, group := range groups {
		slices.SortFunc(group, func(a, b *Draft) int {
			return cmp.Compare(a.Original.Duration, b.Original.Duration)
		})
		for i := 1; i < len(group); i++ {
			prev, curr := group[i-1], group[i]
			if curr.Original.Duration-prev.Original.Duration <= 2*time.Second {
				duplicates[prev] = true
				duplicates[curr] = true
			}
		}
	}
	return duplicates
}
