package updates

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPendingHistoryIncludesEverySkippedReleaseAcrossPages(t *testing.T) {
	m := New("v3.0.14", "amd64", "example/fork")
	m.state.LatestVersion, m.state.ReleaseNotes = "v4.0.2", "latest checked notes"
	calls := 0
	m.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Path != "/repos/example/fork/releases" || req.URL.Query().Get("per_page") != "100" {
			t.Fatal("wrong public history source", req.URL)
		}
		var releases []release
		switch req.URL.Query().Get("page") {
		case "1":
			releases = make([]release, 100)
			for i := range releases {
				releases[i] = release{Tag: "nightly", Prerelease: true}
			}
			releases[0] = release{Tag: "v4.0.2", Body: "Latest", PublishedAt: "2026-12-03T12:00:00Z"}
			releases[1] = release{Tag: "v3.0.14", Body: "Installed"}
			releases[2] = release{Tag: "v3.0.1", Body: "Backport"}
			releases[3] = release{Tag: "v5.0.0", Body: "Beyond checked target"}
			releases[4] = release{Tag: "v4.0.0", Body: "Draft", Draft: true}
		case "2":
			releases = []release{
				{Tag: "v4.0.1", Body: "Intermediate"},
				{Tag: "v4.0.0", Body: "Major"},
				{Tag: "4.0.1", Body: "Duplicate"},
				{Tag: "v4.0.3", Prerelease: true},
			}
		default:
			t.Fatal("unexpected page")
		}
		data, _ := json.Marshal(releases)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(data))), Header: make(http.Header)}, nil
	})
	entries, err := m.PendingHistory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 || entries[0].Version != "v4.0.2" || entries[1].Version != "v4.0.1" || entries[2].Version != "v4.0.0" {
		t.Fatal("missing or out-of-range releases", entries)
	}
	if entries[0].PublishedAt == "" || calls != 2 {
		t.Fatal("date or pagination missing")
	}
	entries[0].Notes = "mutated"
	cached, err := m.PendingHistory(t.Context())
	if err != nil || cached[0].Notes == "mutated" || calls != 2 {
		t.Fatal("cache missing or aliased", err)
	}
	if m.State().ReleaseNotes != "latest checked notes" || m.State().Busy != "" {
		t.Fatal("history reading changed the checked update")
	}
	m.mu.Lock()
	m.state.LatestVersion = "v4.0.3"
	m.mu.Unlock()
	entries, err = m.PendingHistory(t.Context())
	if err != nil || calls != 4 || entries[0].Version != "v4.0.3" {
		t.Fatal("new target did not invalidate cache or preserve checked latest", err)
	}
}

func TestPendingHistoryFailureDoesNotCachePartialResults(t *testing.T) {
	m := New("v3.0.14", "amd64", "example/fork")
	m.state.LatestVersion = "v4.0.0"
	fail := true
	calls := 0
	m.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		if fail {
			return nil, errors.New("synthetic network failure")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("[]")), Header: make(http.Header)}, nil
	})
	if entries, err := m.PendingHistory(t.Context()); err == nil || entries != nil {
		t.Fatal("partial history presented as complete")
	}
	fail = false
	entries, err := m.PendingHistory(t.Context())
	if err != nil || calls != 2 || len(entries) != 1 || entries[0].Version != "v4.0.0" {
		t.Fatal("retry or checked-target fallback failed", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := m.PendingHistory(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled history returned cached results", err)
	}
}

func TestPendingHistoryUnknownAndUpToDateVersions(t *testing.T) {
	for _, current := range []string{"dev", "v4.0.0", "v4.1.0"} {
		m := New(current, "amd64", "example/fork")
		m.state.LatestVersion = "v4.0.0"
		m.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
			t.Fatal("unnecessary history request")
			return nil, nil
		})
		entries, err := m.PendingHistory(t.Context())
		if err != nil || (current == "dev" && len(entries) != 1) || (current != "dev" && len(entries) != 0) {
			t.Fatal("incorrect unknown/current-version handling", err)
		}
	}
}
