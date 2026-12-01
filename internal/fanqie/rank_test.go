package fanqie

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const rankCategoriesFixture = `{"code":0,"data":{"list":[{"id":"1141","name":"西方奇幻","group":["male"]},{"id":"79","name":"年代","group":["female"]},{"id":"8","name":"科幻末世","group":["male","female"]}]}}`

func TestRanking(t *testing.T) {
	for _, tc := range []struct{ gender, kind, category, genderID, mold string }{
		{"male", "read", "西方奇幻", "1", "2"},
		{"female", "new", "79", "0", "1"},
	} {
		t.Run(tc.gender, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/categories" {
					if r.URL.Query().Get("config_key") != "serial_rank_category_list_common" {
						t.Error("missing category config key")
					}
					fmt.Fprint(w, rankCategoriesFixture)
					return
				}
				wantCategory := "1141"
				if tc.gender == "female" {
					wantCategory = "79"
				}
				for key, want := range map[string]string{"app_id": "1967", "rank_list_type": "3", "gender": tc.genderID, "rankMold": tc.mold, "category_id": wantCategory, "limit": "100", "offset": "0"} {
					if got := r.URL.Query().Get(key); got != want {
						t.Errorf("%s = %q, want %q", key, got, want)
					}
				}
				books := make([]map[string]any, 100)
				for i := range books {
					books[i] = map[string]any{"bookId": fmt.Sprint(1000 + i), "bookName": "\ue4c2\ue3e9诡异，靠\ue479\ue551\ue4eb灾登顶\ue503\ue53e", "author": "作者", "currentPos": i + 1, "read_count": "788879", "readCount": "0"}
				}
				json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"book_list": books, "total_num": 100}})
			}))
			defer server.Close()
			c := NewClient(time.Second)
			c.rankCategoriesURL, c.rankURL = server.URL+"/categories", server.URL+"/rank"
			result, err := c.Rank(context.Background(), tc.gender, tc.kind, tc.category, 100)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Books) != 100 || result.Total != 100 || result.Gender != tc.gender || result.Type != tc.kind {
				t.Fatalf("unexpected ranking: %+v", result)
			}
			for i, book := range result.Books {
				if book.ID != fmt.Sprint(1000+i) || book.Position != i+1 || book.Title != "人在诡异，靠第四天灾登顶至高" || book.ReadCount != "788879" || book.Category != result.Category.Name {
					t.Fatalf("book %d: %+v", i, book)
				}
			}
		})
	}
}

func TestRankCategories(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, rankCategoriesFixture) }))
	defer server.Close()
	c := NewClient(time.Second)
	c.rankCategoriesURL = server.URL
	for _, gender := range []string{"male", "female"} {
		categories, err := c.RankCategories(context.Background(), gender)
		if err != nil || len(categories) != 2 || categories[1].ID != "8" {
			t.Fatalf("%s: %+v %v", gender, categories, err)
		}
	}
	if _, err := c.Rank(context.Background(), "male", "read", "年代", 100); err == nil {
		t.Fatal("accepted category from wrong gender")
	}
}

func TestRankRejectsInvalidInput(t *testing.T) {
	c := NewClient(time.Second)
	c.http.Transport = failingRankTransport{t}
	for _, tc := range []struct {
		gender, kind, category string
		limit                  int
	}{
		{"other", "read", "1141", 100}, {"male", "other", "1141", 100},
		{"male", "read", "", 100}, {"male", "read", "1141", 0}, {"male", "read", "1141", 101},
	} {
		if _, err := c.Rank(context.Background(), tc.gender, tc.kind, tc.category, tc.limit); err == nil {
			t.Fatalf("accepted %+v", tc)
		}
	}
}

func TestRankShortBoard(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/categories" {
			fmt.Fprint(w, rankCategoriesFixture)
		} else {
			fmt.Fprint(w, `{"code":0,"data":{"book_list":[{"bookId":"123","bookName":"书名","author":"作者","currentPos":1}],"total_num":1}}`)
		}
	}))
	defer server.Close()
	c := NewClient(time.Second)
	c.rankCategoriesURL, c.rankURL = server.URL+"/categories", server.URL
	result, err := c.Rank(context.Background(), "male", "read", "1141", 100)
	if err != nil || result.Total != 1 || len(result.Books) != 1 {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestRankRejectsBadCategories(t *testing.T) {
	for _, data := range []string{
		`null`, `{}`, `{"list":[]}`,
		`{"list":[{"id":"../1","name":"分类","group":["male"]}]}`,
		`{"list":[{"id":"1","name":"","group":["male"]}]}`,
		`{"list":[{"id":"1","name":"分类","group":["male"]},{"id":"1","name":"分类","group":["male"]}]}`,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprintf(w, `{"code":0,"data":%s}`, data) }))
		c := NewClient(time.Second)
		c.rankCategoriesURL = server.URL
		if _, err := c.RankCategories(context.Background(), "male"); err == nil {
			t.Errorf("accepted %s", data)
		}
		server.Close()
	}
}

type failingRankTransport struct{ t *testing.T }

func (f failingRankTransport) RoundTrip(*http.Request) (*http.Response, error) {
	f.t.Error("invalid input reached network")
	return nil, fmt.Errorf("unexpected request")
}

func TestRankRejectsBadResponses(t *testing.T) {
	book := `{"bookId":"123","bookName":"书名","author":"作者","currentPos":1}`
	for _, data := range []string{
		`null`, `{}`, `{"book_list":[],"total_num":0}`,
		`{"book_list":[` + book + `],"total_num":100}`,
		`{"book_list":[` + book + `,` + book + `],"total_num":2}`,
		`{"book_list":[` + strings.Replace(book, `"123"`, `"../123"`, 1) + `],"total_num":1}`,
		`{"book_list":[` + strings.Replace(book, `"书名"`, `""`, 1) + `],"total_num":1}`,
		`{"book_list":[` + strings.Replace(book, `"书名"`, `"\ue000"`, 1) + `],"total_num":1}`,
		`{"book_list":[` + strings.Replace(book, `"currentPos":1`, `"currentPos":2`, 1) + `],"total_num":1}`,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/categories" {
				fmt.Fprint(w, rankCategoriesFixture)
			} else {
				fmt.Fprintf(w, `{"code":0,"data":%s}`, data)
			}
		}))
		c := NewClient(time.Second)
		c.rankCategoriesURL, c.rankURL = server.URL+"/categories", server.URL
		if _, err := c.Rank(context.Background(), "male", "read", "1141", 100); err == nil {
			t.Errorf("accepted %s", data)
		}
		server.Close()
	}
}

func TestDecodeRankText(t *testing.T) {
	for input, want := range map[string]string{
		"剑\ue509魔\ue481：\ue478\ue521\ue4ff局\ue40a\ue430\ue545锅烧油": "剑与魔法：但我开局直接起锅烧油",
		"抱歉挚\ue52f，\ue4c2\ue3ec\ue500\ue41e魔王\ue4f3兵器喽":           "抱歉挚友，人家已是魔王的兵器喽",
		"<em>普通书名</em>": "普通书名",
	} {
		if got, err := decodeRankText(input); err != nil || got != want {
			t.Fatalf("got %q, %v; want %q", got, err, want)
		}
	}
	for _, input := range []string{"\ue000", "\ue3f6", "\U000f0000"} {
		if _, err := decodeRankText(input); err == nil {
			t.Errorf("accepted unknown glyph %q", input)
		}
	}
}
