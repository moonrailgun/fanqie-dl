package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"fanqie-dl/internal/fanqie"
)

func TestCLIHelpAndInvalidArguments(t *testing.T) {
	for _, args := range [][]string{nil, {"--help"}, {"search", "-h"}, {"download", "-h"}, {"rank", "-h"}} {
		var out, errOut bytes.Buffer
		if err := run(context.Background(), args, &out, &errOut); err != nil || out.Len()+errOut.Len() == 0 {
			t.Fatalf("%v: %v", args, err)
		}
	}
	for _, args := range [][]string{{"missing"}, {"search"}, {"search", "--offset", "-1", "x"}, {"search", "--timeout", "0", "x"}, {"download", "abc"}, {"download", "--interval", "-1s", "123"}, {"download", "123", "-o", "out.txt"}, {"download", "--start", "0", "123"}, {"download", "--start", "5", "--end", "3", "123"}, {"download", "--end", "-1", "123"}} {
		var out, errOut bytes.Buffer
		if err := run(context.Background(), args, &out, &errOut); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}

func TestCLIRank(t *testing.T) {
	oldTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = oldTransport })
	http.DefaultTransport = rankCLITransport(func(r *http.Request) (*http.Response, error) {
		body := `{"code":0,"data":{"list":[{"id":"1141","name":"西方奇幻","group":["male"]}]}}`
		if r.URL.Path == "/api/rank/category/list" {
			body = `{"code":0,"data":{"book_list":[{"bookId":"123","bookName":"\ue4c2\ue3e9诡异，靠\ue479\ue551\ue4eb灾登顶\ue503\ue53e","author":"作者","currentPos":1,"read_count":"788879"}],"total_num":100}}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})
	for _, args := range [][]string{
		{"rank", "--list"}, {"rank", "--list", "--json"},
		{"rank", "--category", "西方奇幻", "--limit", "1"},
		{"rank", "--category", "1141", "--limit", "1", "--json"},
	} {
		var out, errOut bytes.Buffer
		if err := run(context.Background(), args, &out, &errOut); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if args[len(args)-1] == "--json" {
			if args[1] == "--list" {
				var categories []fanqie.RankCategory
				if err := json.Unmarshal(out.Bytes(), &categories); err != nil || len(categories) != 1 || categories[0].ID != "1141" {
					t.Fatalf("invalid category JSON: %s", out.String())
				}
			} else {
				var result fanqie.RankResult
				if err := json.Unmarshal(out.Bytes(), &result); err != nil || len(result.Books) != 1 || result.Books[0].ID != "123" || result.Category.ID != "1141" {
					t.Fatalf("invalid ranking JSON: %s", out.String())
				}
			}
		} else if !strings.Contains(out.String(), "西方奇幻") || (args[1] != "--list" && !strings.Contains(out.String(), "人在诡异，靠第四天灾登顶至高")) {
			t.Fatalf("unexpected table: %s", out.String())
		}
	}
}

type rankCLITransport func(*http.Request) (*http.Response, error)

func (f rankCLITransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCLIRankInvalidArguments(t *testing.T) {
	for _, args := range [][]string{
		{"rank"}, {"rank", "--category", "1141", "extra"},
		{"rank", "--category", "1141", "--limit", "0"}, {"rank", "--category", "1141", "--limit", "101"},
		{"rank", "--category", "1141", "--timeout", "0"},
		{"rank", "--category", "1141", "--gender", "unknown"},
		{"rank", "--category", "1141", "--type", "unknown"},
		{"rank", "--list", "--category", "1141"},
	} {
		var out, errOut bytes.Buffer
		if err := run(context.Background(), args, &out, &errOut); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}

func TestCLIVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := run(context.Background(), []string{"--version"}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if out.String() != "fanqie-dl dev\n" || errOut.Len() != 0 {
		t.Fatalf("stdout=%q stderr=%q", out.String(), errOut.String())
	}
	if err := run(context.Background(), []string{"--version", "extra"}, &out, &errOut); err == nil {
		t.Fatal("accepted extra argument")
	}
}
