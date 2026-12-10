package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fakeSpeedServer(t *testing.T, downStatus int) (*httptest.Server, *atomic.Int64, *atomic.Int64, *atomic.Int64) {
	t.Helper()
	var served, uploaded, pings atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/__down":
			n, _ := strconv.Atoi(r.URL.Query().Get("bytes"))
			if n == 0 {
				pings.Add(1)
				return
			}
			if downStatus != http.StatusOK {
				w.WriteHeader(downStatus)
				return
			}
			m, _ := io.Copy(w, io.LimitReader(zeroReader{}, int64(n)))
			served.Add(m)
		case "/__up":
			m, _ := io.Copy(io.Discard, r.Body)
			uploaded.Add(m)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &served, &uploaded, &pings
}

func TestSpeedTestMeasuresAllThreeLegs(t *testing.T) {
	srv, served, uploaded, pings := fakeSpeedServer(t, http.StatusOK)
	res, err := runSpeedTest(context.Background(), srv.Client(), srv.URL, 3_000_000, 1_000_000, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if served.Load() != 3_000_000 || uploaded.Load() != 1_000_000 || pings.Load() != speedTestPings {
		t.Fatalf("served %d, uploaded %d, pings %d; want 3000000, 1000000, %d", served.Load(), uploaded.Load(), pings.Load(), speedTestPings)
	}
	if res.DownloadMbps <= 0 || res.UploadMbps <= 0 || res.LatencyMs <= 0 {
		t.Fatalf("result has an unmeasured leg: %+v", res)
	}
}

func TestSpeedTestReportsServerError(t *testing.T) {
	srv, _, _, _ := fakeSpeedServer(t, http.StatusServiceUnavailable)
	_, err := runSpeedTest(context.Background(), srv.Client(), srv.URL, 1000, 1000, 10*time.Second)
	if err == nil || !strings.Contains(err.Error(), "download: HTTP 503") {
		t.Fatalf("err = %v, want download: HTTP 503", err)
	}
}

// The panel's 30s write timeout would cut a slow host's reply, so each leg stops at its time box.
func TestSpeedTestStopsALegAtItsTimeBox(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("bytes") == "0" || r.URL.Path == "/__up" {
			_, _ = io.Copy(io.Discard, r.Body)
			return
		}
		for i := 0; i < 1000 && r.Context().Err() == nil; i++ {
			_, _ = w.Write(make([]byte, 1000))
			w.(http.Flusher).Flush()
			time.Sleep(20 * time.Millisecond)
		}
	}))
	t.Cleanup(srv.Close)
	start := time.Now()
	res, err := runSpeedTest(context.Background(), srv.Client(), srv.URL, 1_000_000, 1000, 300*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("speed test took %v; the download leg ignored its time box", took)
	}
	if res.DownloadMbps <= 0 {
		t.Fatalf("download measured nothing from the bytes that did arrive: %+v", res)
	}
}
