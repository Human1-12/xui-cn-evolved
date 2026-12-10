package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// SpeedTestResult is the host's own bandwidth to Cloudflare's public speed test endpoint.
type SpeedTestResult struct {
	Server       string  `json:"server" example:"speed.cloudflare.com"`
	LatencyMs    float64 `json:"latencyMs" example:"12.4"`
	DownloadMbps float64 `json:"downloadMbps" example:"864.1"`
	UploadMbps   float64 `json:"uploadMbps" example:"412.7"`
}

const (
	speedTestBase      = "https://speed.cloudflare.com"
	speedTestPings     = 5
	speedTestDownBytes = 50_000_000
	speedTestUpBytes   = 20_000_000
	// Two 10s legs plus pings stay inside the panel's 30s HTTP write timeout.
	speedTestLegTime = 10 * time.Second
)

var (
	speedTestMu         sync.Mutex
	errSpeedTestRunning = errors.New("a speed test is already running")
)

// RunSpeedTest allows one run at a time: concurrent runs would split the link and both lie.
func (s *ServerService) RunSpeedTest(ctx context.Context) (*SpeedTestResult, error) {
	if !speedTestMu.TryLock() {
		return nil, errSpeedTestRunning
	}
	defer speedTestMu.Unlock()
	return runSpeedTest(ctx, &http.Client{}, speedTestBase, speedTestDownBytes, speedTestUpBytes, speedTestLegTime)
}

func runSpeedTest(ctx context.Context, client *http.Client, base string, downBytes, upBytes int64, leg time.Duration) (*SpeedTestResult, error) {
	res := &SpeedTestResult{Server: strings.TrimPrefix(base, "https://")}

	var rtts []float64
	for range speedTestPings {
		start := time.Now()
		if _, err := speedTestLeg(ctx, client, http.MethodGet, base+"/__down?bytes=0", nil, leg); err != nil {
			return nil, fmt.Errorf("latency: %w", err)
		}
		rtts = append(rtts, float64(time.Since(start).Microseconds())/1000)
	}
	slices.Sort(rtts)
	res.LatencyMs = rtts[len(rtts)/2]

	start := time.Now()
	n, err := speedTestLeg(ctx, client, http.MethodGet, base+"/__down?bytes="+strconv.FormatInt(downBytes, 10), nil, leg)
	if err != nil {
		return nil, fmt.Errorf("download: %w", err)
	}
	res.DownloadMbps = mbps(n, time.Since(start))

	body := &countingReader{r: io.LimitReader(zeroReader{}, upBytes)}
	start = time.Now()
	if _, err := speedTestLeg(ctx, client, http.MethodPost, base+"/__up", body, leg); err != nil {
		return nil, fmt.Errorf("upload: %w", err)
	}
	res.UploadMbps = mbps(body.n.Load(), time.Since(start))
	return res, nil
}

// speedTestLeg returns the response bytes read; hitting the leg's time box ends the leg
// with what was transferred so far instead of failing it.
func speedTestLeg(ctx context.Context, client *http.Client, method, url string, body io.Reader, leg time.Duration) (int64, error) {
	legCtx, cancel := context.WithTimeout(ctx, leg)
	defer cancel()
	req, err := http.NewRequestWithContext(legCtx, method, url, body)
	if err != nil {
		return 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		if legCtx.Err() != nil && ctx.Err() == nil {
			return 0, nil
		}
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	n, err := io.Copy(io.Discard, resp.Body)
	if err != nil && legCtx.Err() != nil && ctx.Err() == nil {
		err = nil
	}
	return n, err
}

type countingReader struct {
	r io.Reader
	n atomic.Int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	return n, err
}

func mbps(bytes int64, d time.Duration) float64 {
	secs := max(d.Seconds(), 1e-6)
	return float64(bytes) * 8 / secs / 1e6
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}
