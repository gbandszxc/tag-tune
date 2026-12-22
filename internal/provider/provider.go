package provider

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

type Query struct {
	Title, Artist, Album string
	Duration             time.Duration
}

type Candidate struct {
	Source, ID           string
	Title, Artist, Album string
	Duration             time.Duration
	CoverURL             string
	Tags                 map[string][]string
	Score                int
}

const (
	netease = "网易云音乐"
	qq      = "QQ 音乐"
	itunes  = "iTunes"
	lrclib  = "LRCLIB"
)

var engines = map[string]func(context.Context, string) ([]Candidate, error){
	netease: searchNetEase,
	qq:      searchQQ,
	itunes:  searchITunes,
	lrclib:  searchLRCLIB,
}

func Sources() []string {
	return []string{netease, qq, itunes, lrclib}
}

func Search(ctx context.Context, q Query) ([]Candidate, error) {
	return SearchSources(ctx, q, Sources()...)
}

func SearchSources(ctx context.Context, q Query, sources ...string) ([]Candidate, error) {
	term := strings.TrimSpace(q.Title + " " + q.Artist)
	if term == "" {
		return nil, errors.New("请输入歌曲名或艺术家")
	}
	if len(term) > 1024 || len(q.Album) > 1024 {
		return nil, errors.New("搜索词过长")
	}
	if len(sources) == 0 {
		return nil, errors.New("请选择音乐源")
	}
	selected := make([]string, 0, len(engines))
	for _, source := range sources {
		if _, ok := engines[source]; !ok {
			return nil, fmt.Errorf("未知音乐源 %q", source)
		}
		if !slices.Contains(selected, source) {
			selected = append(selected, source)
		}
	}

	type response struct {
		songs []Candidate
		err   error
	}
	results := make([]response, len(selected))
	var wg sync.WaitGroup
	for i, source := range selected {
		wg.Go(func() {
			results[i].songs, results[i].err = engines[source](ctx, term)
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var songs []Candidate
	var errs []error
	for i, result := range results {
		if result.err != nil {
			errs = append(errs, fmt.Errorf("%s %w", selected[i], result.err))
			continue
		}
		seen := make(map[string]bool)
		for _, song := range result.songs {
			if song.ID == "" || song.ID == "0" || seen[song.ID] || song.Title == "" {
				continue
			}
			seen[song.ID] = true
			song.Source = selected[i]
			song.Score = score(q, song)
			songs = append(songs, song)
		}
	}
	if len(songs) == 0 {
		return nil, errors.Join(errs...)
	}
	slices.SortStableFunc(songs, func(a, b Candidate) int {
		return cmp.Compare(b.Score, a.Score)
	})
	return songs, nil
}

func newCandidate(id, title, album string, duration time.Duration, artists ...string) Candidate {
	c := Candidate{
		ID:       id,
		Title:    strings.TrimSpace(title),
		Album:    strings.TrimSpace(album),
		Duration: duration,
		Tags:     make(map[string][]string),
	}
	c.add("TITLE", c.Title)
	c.add("ALBUM", c.Album)
	for _, artist := range artists {
		c.add("ARTIST", artist)
	}
	c.Artist = strings.Join(c.Tags["ARTIST"], " / ")
	return c
}

func (c Candidate) add(field, value string) {
	if value = strings.TrimSpace(value); value != "" {
		c.Tags[field] = append(c.Tags[field], value)
	}
}
