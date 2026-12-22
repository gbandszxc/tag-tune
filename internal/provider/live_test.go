package provider

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestLive(t *testing.T) {
	if os.Getenv("TAGTUNE_LIVE") != "1" {
		t.Skip("设置 TAGTUNE_LIVE=1 后测试音乐源")
	}
	for _, source := range Sources() {
		t.Run(source, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 24*time.Second)
			defer cancel()
			query := Query{Title: "アイドル", Artist: "YOASOBI", Duration: 213 * time.Second}
			songs, err := SearchSources(ctx, query, source)
			if err != nil || len(songs) == 0 {
				t.Fatalf("搜索失败 %v", err)
			}
			c := songs[0]
			t.Logf("%d 首候选，最高分 %d  %s - %s", len(songs), c.Score, c.Title, c.Artist)
			if source == netease || source == qq {
				data, err := Cover(ctx, c)
				if err != nil {
					t.Errorf("封面失败 %v", err)
				}
				t.Logf("封面 %d 字节", len(data))
			}
			lyrics, err := Lyrics(ctx, c)
			if err != nil {
				t.Errorf("歌词失败 %v", err)
			}
			t.Logf("歌词 %d 字节", len(lyrics))
		})
	}
}
