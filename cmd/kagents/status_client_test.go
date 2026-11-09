package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFetchSnapshotRejectsHTTPFailure(t *testing.T) {
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "http://127.0.0.1:9099/status" {
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader(`{"agents":[]}`)), Header: make(http.Header)}, nil
	})}
	if _, err := fetchSnapshot(context.Background(), client, ""); err == nil {
		t.Fatal("expected HTTP failure")
	}
}

func TestFetchSnapshotHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) { return nil, r.Context().Err() })}
	if _, err := fetchSnapshot(ctx, client, "127.0.0.1:9099/"); err == nil {
		t.Fatal("expected cancellation")
	}
}
