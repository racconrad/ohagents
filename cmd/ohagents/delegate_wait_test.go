package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func waitHub(t *testing.T, status int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tasks/wait" || r.URL.Query().Get("id") != "task-1" {
			t.Errorf("unexpected request %s", r.URL)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestWaitResultPrintsOutput(t *testing.T) {
	addr := waitHub(t, http.StatusOK, `{"id":"task-1","to":"forge","status":"completed","duration":"2s","output":"patched the parser"}`)
	var out, errOut bytes.Buffer
	if code := waitResult(addr, "task-1", time.Second, &out, &errOut); code != 0 || !strings.Contains(out.String(), "patched the parser") {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

func TestWaitResultReportsFailureAndTimeout(t *testing.T) {
	var out, errOut bytes.Buffer
	addr := waitHub(t, http.StatusOK, `{"id":"task-1","to":"forge","status":"failed","error":"exit status 1","output":"partial"}`)
	if code := waitResult(addr, "task-1", time.Second, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "exit status 1") || !strings.Contains(errOut.String(), "partial") {
		t.Fatalf("code=%d err=%q", code, errOut.String())
	}
	errOut.Reset()
	addr = waitHub(t, http.StatusAccepted, `{"id":"task-1","to":"forge","status":"running"}`)
	if code := waitResult(addr, "task-1", time.Second, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "still running") {
		t.Fatalf("code=%d err=%q", code, errOut.String())
	}
}
