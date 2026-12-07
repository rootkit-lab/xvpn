package registrycatalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListRepositoriesAndTags(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/_catalog":
			_, _ = w.Write([]byte(`{"repositories":["wiz/lab","bad","xcorp/xvpn"]}`))
		case "/v2/wiz/lab/tags/list":
			_, _ = w.Write([]byte(`{"name":"wiz/lab","tags":["latest","ci-1"]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, HTTPClient: srv.Client()}
	repos, err := c.ListRepositories(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 2 || repos[0] != "wiz/lab" || repos[1] != "xcorp/xvpn" {
		t.Fatalf("repos = %v", repos)
	}
	tags, err := c.ListTags(context.Background(), "wiz/lab")
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 || tags[0] != "latest" {
		t.Fatalf("tags = %v", tags)
	}
}

func TestListTags_notFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTPClient: srv.Client()}
	_, err := c.ListTags(context.Background(), "wiz/missing")
	if err == nil {
		t.Fatal("expected error")
	}
}
