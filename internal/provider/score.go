package provider

import (
	"math"
	"regexp"
	"strings"
	"time"
	"unicode"
)

func normalized(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '！' && r <= '～' {
			r -= '！' - '!'
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func similarity(a, b string) float64 {
	x, y := normalized(a), normalized(b)
	if x == "" || y == "" {
		return 0
	}
	if x == y {
		return 1
	}
	if base, _, found := strings.Cut(b, " ("); found && normalized(base) == x {
		return 0.95
	}
	left, right := []rune(x), []rune(y)
	if min(len(left), len(right)) < 2 {
		return 0
	}
	counts := make(map[[2]rune]int)
	for i := 1; i < len(left); i++ {
		counts[[2]rune{left[i-1], left[i]}]++
	}
	matches := 0
	for i := 1; i < len(right); i++ {
		pair := [2]rune{right[i-1], right[i]}
		if counts[pair] > 0 {
			counts[pair]--
			matches++
		}
	}
	return float64(2*matches) / float64(len(left)+len(right)-2)
}

var versions = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(instrumental|inst|off[ -]?vocal|karaoke)\b|伴奏|纯音乐|カラオケ`),
	regexp.MustCompile(`(?i)\b(tv[ -]?(size|ver|version|edit)|short( ver| version)?)\b|テレビサイズ|短版`),
	regexp.MustCompile(`(?i)\blive\b|现场版|現場版|ライブ版`),
	regexp.MustCompile(`(?i)\bremix\b|混音版`),
	regexp.MustCompile(`(?i)\bacoustic\b|不插电`),
	regexp.MustCompile(`(?i)\bcover\b|翻唱|歌ってみた`),
	regexp.MustCompile(`(?i)\bremaster(ed)?\b|重制版`),
}

func score(q Query, c Candidate) int {
	if len(c.Title) > 1024 || len(c.Artist) > 1024 || len(c.Album) > 1024 {
		return 0
	}
	title := similarity(q.Title, c.Title)
	points, possible := 60*title, 60.0
	ceiling := 100
	if q.Artist != "" {
		artist := similarity(q.Artist, c.Artist)
		points += 25 * artist
		possible += 25
		if artist < 0.75 {
			ceiling = 79
		}
	} else if q.Duration > 0 && c.Duration > 0 && (q.Duration-c.Duration).Abs() <= 2*time.Second {
		ceiling = 87
	} else {
		ceiling = 75
	}
	if q.Album != "" {
		points += 10 * similarity(q.Album, c.Album)
		possible += 10
	}
	if q.Duration > 0 {
		possible += 15
		if c.Duration > 0 {
			delta := (q.Duration - c.Duration).Abs()
			switch {
			case delta <= 2*time.Second:
				points += 15
			case delta <= 5*time.Second:
				points += 9
			case delta > 10*time.Second:
				ceiling = min(ceiling, 66)
			}
		}
	}
	if title < 0.85 {
		ceiling = min(ceiling, 78)
	}
	if title < 1 {
		for _, version := range versions {
			if version.MatchString(q.Title) != version.MatchString(c.Title) {
				ceiling = min(ceiling, 49)
				break
			}
		}
	}
	return min(ceiling, int(math.Round(points*100/possible)))
}
