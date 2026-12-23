package audio

import (
	"path/filepath"
	"strings"
)

func (t Track) SuggestedExtension() string {
	switch t.Format {
	case "flac", "ape", "dsf", "wav", "aiff", "aac":
		return "." + t.Format
	case "mp4":
		return ".m4a"
	case "asf":
		return ".wma"
	case "wavpack":
		return ".wv"
	case "mpeg":
		switch t.Codec {
		case "mp2":
			return ".mp2"
		case "mp3":
			return ".mp3"
		}
	case "ogg":
		switch t.Codec {
		case "opus":
			return ".opus"
		case "flac":
			return ".oga"
		default:
			return ".ogg"
		}
	}
	return ""
}

func (t Track) ExtensionMismatch() bool {
	want := t.SuggestedExtension()
	ext := strings.ToLower(filepath.Ext(t.Path))
	if want == "" || want == ext {
		return false
	}
	switch t.Format {
	case "mp4":
		return ext != ".mp4" && ext != ".m4b" && ext != ".m4r"
	case "ogg":
		return ext != ".ogg" && ext != ".oga"
	case "wav":
		return ext != ".wave"
	case "aiff":
		return ext != ".aif" && ext != ".aifc"
	case "asf":
		return ext != ".asf"
	case "aac":
		return ext != ".adts"
	}
	return true
}
