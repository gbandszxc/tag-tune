package provider

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type artist struct {
	Name string
}

func artistNames(artists []artist) []string {
	names := make([]string, 0, len(artists))
	for _, a := range artists {
		names = append(names, html.UnescapeString(a.Name))
	}
	return names
}

func (c Candidate) addNumber(field string, n int) {
	if n > 0 {
		c.add(field, strconv.Itoa(n))
	}
}

func (c Candidate) addDate(t time.Time) {
	if t.After(time.Unix(0, 0)) {
		c.add("DATE", t.UTC().Add(8*time.Hour).Format(time.DateOnly))
	}
}

func searchNetEase(ctx context.Context, term string) ([]Candidate, error) {
	var response struct {
		Code   int
		Result struct {
			Songs []struct {
				ID          int64
				Name        string
				Ar          []artist
				Al          struct{ Name, PicURL string }
				DT          int64
				CD          string
				No          int
				PublishTime int64
			}
		}
	}
	params := url.Values{"s": {term}, "type": {"1"}, "offset": {"0"}, "limit": {"12"}}
	if err := getJSON(ctx, "https://music.163.com/api/cloudsearch/pc", params, &response); err != nil {
		return nil, err
	}
	if response.Code != 200 {
		return nil, fmt.Errorf("搜索失败（%d）", response.Code)
	}
	songs := make([]Candidate, 0, len(response.Result.Songs))
	for _, song := range response.Result.Songs {
		c := newCandidate(strconv.FormatInt(song.ID, 10), song.Name, song.Al.Name, time.Duration(song.DT)*time.Millisecond, artistNames(song.Ar)...)
		c.addNumber("TRACKNUMBER", song.No)
		if disc, err := strconv.Atoi(song.CD); err == nil {
			c.addNumber("DISCNUMBER", disc)
		}
		c.addDate(time.UnixMilli(song.PublishTime))
		cover := strings.Replace(song.Al.PicURL, "http://", "https://", 1)
		if validCover(netease, cover) {
			c.CoverURL = cover
		}
		songs = append(songs, c)
	}
	return songs, nil
}

func searchQQ(ctx context.Context, term string) ([]Candidate, error) {
	var response struct {
		Code int
		Data struct {
			Song struct {
				List []struct {
					SongMID, SongName, AlbumMID, AlbumName string
					Singer                                 []artist
					Interval                               int
					PubTime                                int64
				}
			}
		}
	}
	params := url.Values{"w": {term}, "format": {"json"}, "p": {"1"}, "n": {"12"}}
	if err := getJSON(ctx, "https://c.y.qq.com/soso/fcgi-bin/client_search_cp", params, &response); err != nil {
		return nil, err
	}
	if response.Code != 0 {
		return nil, fmt.Errorf("搜索失败（%d）", response.Code)
	}
	songs := make([]Candidate, 0, len(response.Data.Song.List))
	for _, song := range response.Data.Song.List {
		c := newCandidate(song.SongMID, html.UnescapeString(song.SongName), html.UnescapeString(song.AlbumName), time.Duration(song.Interval)*time.Second, artistNames(song.Singer)...)
		c.addDate(time.Unix(song.PubTime, 0))
		if song.AlbumMID != "" {
			c.CoverURL = "https://y.qq.com/music/photo_new/T002R800x800M000" + url.PathEscape(song.AlbumMID) + ".jpg"
		}
		songs = append(songs, c)
	}
	return songs, nil
}

func storeRegion(term string) string {
	region := "US"
	for _, r := range term {
		switch {
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			return "JP"
		case unicode.Is(unicode.Han, r):
			region = "CN"
		}
	}
	return region
}

func searchITunes(ctx context.Context, term string) ([]Candidate, error) {
	var response struct {
		Results []struct {
			TrackID, TrackTimeMillis                                    int64
			TrackName, ArtistName, CollectionName, CollectionArtistName string
			PrimaryGenreName, ReleaseDate                               string
			DiscNumber, TrackNumber                                     int
		}
	}
	params := url.Values{"term": {term}, "country": {storeRegion(term)}, "entity": {"song"}, "limit": {"12"}}
	if err := getJSON(ctx, "https://itunes.apple.com/search", params, &response); err != nil {
		return nil, err
	}
	songs := make([]Candidate, 0, len(response.Results))
	for _, song := range response.Results {
		c := newCandidate(strconv.FormatInt(song.TrackID, 10), song.TrackName, song.CollectionName, time.Duration(song.TrackTimeMillis)*time.Millisecond, song.ArtistName)
		c.add("ALBUMARTIST", song.CollectionArtistName)
		c.add("GENRE", song.PrimaryGenreName)
		c.addNumber("DISCNUMBER", song.DiscNumber)
		c.addNumber("TRACKNUMBER", song.TrackNumber)
		if date, err := time.Parse(time.RFC3339, song.ReleaseDate); err == nil {
			c.add("DATE", date.Format(time.DateOnly))
		}
		songs = append(songs, c)
	}
	return songs, nil
}

func searchLRCLIB(ctx context.Context, term string) ([]Candidate, error) {
	var response []struct {
		ID                               int64
		TrackName, ArtistName, AlbumName string
		Duration                         float64
		HasSyncedLyrics, HasPlainLyrics  bool
	}
	if err := getJSON(ctx, "https://lrclib.net/api/v2/search", url.Values{"q": {term}}, &response); err != nil {
		return nil, err
	}
	songs := make([]Candidate, 0, len(response))
	for _, song := range response {
		if !song.HasPlainLyrics && !song.HasSyncedLyrics {
			continue
		}
		songs = append(songs, newCandidate(strconv.FormatInt(song.ID, 10), song.TrackName, song.AlbumName, time.Duration(song.Duration*float64(time.Second)), song.ArtistName))
	}
	return songs, nil
}
