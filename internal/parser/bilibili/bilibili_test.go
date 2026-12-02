package bilibili

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"
)

func TestParsePartList(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/x/web-interface/view":
			writeJSON(t, w, map[string]any{"code": 0, "data": map[string]any{
				"bvid": "BV1testpart1", "title": "合集", "desc": "说明", "pic": "https://i0.hdslb.com/cover.jpg",
				"duration": 300, "pubdate": 1700000000,
				"owner": map[string]any{"mid": 7, "name": "作者", "face": "https://i0.hdslb.com/face.jpg"},
				"pages": []map[string]any{
					{"cid": 30, "page": 2, "part": "下集", "duration": 80},
					{"cid": 10, "page": 1, "part": "上集", "duration": 120},
					{"cid": 20, "page": 3, "part": "  ", "duration": 40},
				},
			}})
		case "/x/player/playurl":
			cid := r.URL.Query().Get("cid")
			if cid == "20" {
				writeJSON(t, w, map[string]any{"code": 0, "data": map[string]any{"format": "flv", "durl": []any{}}})
				return
			}
			writeJSON(t, w, map[string]any{"code": 0, "data": map[string]any{
				"format": "mp4",
				"durl": []map[string]any{{
					"url": "http://upos.bilivideo.com/" + cid + ".mp4", "size": 100,
					"backup_url": []string{"https://upos.bilivideo.com/" + cid + "-backup.mp4"},
				}},
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	parser := testParser(server)

	share, _ := url.Parse("https://www.bilibili.com/video/BV1testpart1/?p=2")
	media, err := parser.Parse(context.Background(), share)
	if err != nil {
		t.Fatal(err)
	}
	if media.Video == nil || media.Video.URL != "https://upos.bilivideo.com/30-backup.mp4" {
		t.Fatalf("selected url = %#v", media.Video)
	}
	if media.Extra["part"] != 2 || media.Extra["part_count"] != 3 {
		t.Fatalf("extra = %#v", media.Extra)
	}
	if len(media.Videos) != 3 {
		t.Fatalf("videos = %d", len(media.Videos))
	}
	if media.Videos[0].ItemID != "10" || media.Videos[0].Title != "上集" || media.Videos[0].Video.URL != "https://upos.bilivideo.com/10-backup.mp4" {
		t.Fatalf("first part = %#v", media.Videos[0])
	}
	if media.Videos[1].Title != "下集" || media.Videos[1].Video.URL != media.Video.URL {
		t.Fatalf("second part = %#v", media.Videos[1])
	}
	if media.Videos[2].ItemID != "20" || media.Videos[2].Title != "P3" || media.Videos[2].Video != nil {
		t.Fatalf("third part = %#v", media.Videos[2])
	}
	if len(media.Warnings) != 1 || media.DurationSeconds == nil || *media.DurationSeconds != 80 {
		t.Fatalf("warnings=%v duration=%v", media.Warnings, media.DurationSeconds)
	}

	share, _ = url.Parse("https://www.bilibili.com/video/BV1testpart1/")
	media, err = parser.Parse(context.Background(), share)
	if err != nil {
		t.Fatal(err)
	}
	if media.Extra["part"] != 1 || media.Video.URL != "https://upos.bilivideo.com/10-backup.mp4" {
		t.Fatalf("default part = %v %s", media.Extra["part"], media.Video.URL)
	}

	share, _ = url.Parse("https://www.bilibili.com/video/BV1testpart1/?p=9")
	_, err = parser.Parse(context.Background(), share)
	if err == nil || err.Error() != "INVALID_INPUT" {
		t.Fatalf("invalid part error = %v", err)
	}
}

func TestParseSinglePartOmitsList(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/x/web-interface/view" {
			writeJSON(t, w, map[string]any{"code": 0, "data": map[string]any{
				"bvid": "BV1single01x", "title": "单集", "duration": 12,
				"pages": []map[string]any{{"cid": 1, "page": 1, "part": "正片", "duration": 12}},
			}})
			return
		}
		writeJSON(t, w, map[string]any{"code": 0, "data": map[string]any{
			"format": "mp4", "durl": []map[string]any{{"url": "https://upos.bilivideo.com/one.mp4"}},
		}})
	}))
	defer server.Close()
	share, _ := url.Parse("https://www.bilibili.com/video/BV1single01x")
	media, err := testParser(server).Parse(context.Background(), share)
	if err != nil {
		t.Fatal(err)
	}
	if len(media.Videos) != 0 || media.Video.URL != "https://upos.bilivideo.com/one.mp4" || len(media.Extra) != 0 {
		t.Fatalf("single part = %#v extra %#v", media.Video, media.Extra)
	}
}

func TestParsePartTimeoutKeepsReadyParts(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/x/web-interface/view" {
			writeJSON(t, w, map[string]any{"code": 0, "data": map[string]any{
				"bvid": "BV1timeout01", "title": "合集",
				"pages": []map[string]any{
					{"cid": 1, "page": 1, "part": "一", "duration": 5},
					{"cid": 2, "page": 2, "part": "二", "duration": 6},
				},
			}})
			return
		}
		if r.URL.Query().Get("cid") == "2" {
			timer := time.NewTimer(2 * time.Second)
			select {
			case <-r.Context().Done():
				timer.Stop()
			case <-timer.C:
			}
			return
		}
		writeJSON(t, w, map[string]any{"code": 0, "data": map[string]any{
			"format": "mp4", "durl": []map[string]any{{"url": "https://upos.bilivideo.com/ready.mp4"}},
		}})
	}))
	defer server.Close()
	share, _ := url.Parse("https://www.bilibili.com/video/BV1timeout01")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	media, err := testParser(server).Parse(ctx, share)
	if err != nil {
		t.Fatal(err)
	}
	if media.Videos[0].Video == nil || media.Videos[1].Video != nil || len(media.Warnings) != 1 {
		t.Fatalf("videos=%#v warnings=%v", media.Videos, media.Warnings)
	}
}

type rewriteHost struct {
	host string
	base http.RoundTripper
}

func (h rewriteHost) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = "https"
	clone.URL.Host = h.host
	clone.Host = h.host
	return h.base.RoundTrip(clone)
}

func testParser(server *httptest.Server) *Parser {
	client := server.Client()
	client.Transport = rewriteHost{host: server.Listener.Addr().String(), base: client.Transport}
	parser := New()
	parser.client = client
	return parser
}

func writeJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Errorf("encode response: %v", err)
	}
}

func TestPartIndexUsesPageNumber(t *testing.T) {
	pages := []pageInfo{{Page: 2}, {Page: 1}}
	index, err := partIndex(pages, strconv.Itoa(1))
	if err != nil || index != 1 {
		t.Fatalf("index=%d err=%v", index, err)
	}
}
