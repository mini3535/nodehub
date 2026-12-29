// Package probe collects local Linux resource counters. It opens no listener,
// accepts no remote commands, and never reads processes or network connections.
package probe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

const Interval = 30 * time.Second

type Sample struct {
	CPU         float64 `json:"cpu"`
	MemoryUsed  uint64  `json:"memoryUsed"`
	MemoryTotal uint64  `json:"memoryTotal"`
	DiskUsed    uint64  `json:"diskUsed"`
	DiskTotal   uint64  `json:"diskTotal"`
	Uptime      int64   `json:"uptime"`
}

func (m Sample) Valid() bool {
	return !math.IsNaN(m.CPU) && m.CPU >= 0 && m.CPU <= 100 && m.MemoryTotal > 0 && m.MemoryTotal <= 1<<60 && m.MemoryUsed <= m.MemoryTotal && m.DiskTotal > 0 && m.DiskTotal <= 1<<62 && m.DiskUsed <= m.DiskTotal && m.Uptime >= 0 && m.Uptime <= 1<<34
}

type Config struct {
	URL       string `json:"url"`
	Token     string `json:"token"`
	AllowHTTP bool   `json:"allowHttp,omitempty"`
}

func readConfig(filename string) (Config, error) {
	var cfg Config
	file, err := os.Open(filename)
	if err != nil {
		return cfg, err
	}
	defer file.Close()
	if stat, e := file.Stat(); e != nil || !stat.Mode().IsRegular() || stat.Size() > 4096 {
		return cfg, errors.New("请使用小于 4 KiB 的探针配置文件")
	}
	dec := json.NewDecoder(file)
	dec.DisallowUnknownFields()
	if dec.Decode(&cfg) != nil || dec.Decode(new(any)) != io.EOF || !regexp.MustCompile(`^[a-zA-Z0-9_-]{43}$`).MatchString(cfg.Token) {
		return cfg, errors.New("探针配置无效，请重新下载")
	}
	cfg.URL = strings.TrimRight(cfg.URL, "/")
	u, err := url.Parse(cfg.URL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.Path != "" || u.RawQuery != "" || strings.Contains(cfg.URL, "#") || (u.Scheme != "https" && !(u.Scheme == "http" && cfg.AllowHTTP)) {
		return cfg, errors.New("请填写面板的 HTTPS 根地址。仅在受信任网络内可显式允许 HTTP")
	}
	return cfg, nil
}
func send(ctx context.Context, client *http.Client, cfg Config, sample Sample) error {
	if !sample.Valid() {
		return errors.New("本机指标无效")
	}
	payload, err := json.Marshal(sample)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.URL+"/api/probes/report", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("X-NodeHub", "1")
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("面板返回 HTTP %d", res.StatusCode)
	}
	var ack struct {
		OK bool `json:"ok"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1024)).Decode(&ack) != nil || !ack.OK {
		return errors.New("未收到面板确认，请核对上报地址")
	}
	return nil
}
func Run(ctx context.Context, filename string) error {
	cfg, err := readConfig(filename)
	if err != nil {
		return err
	}
	collect, err := sampler()
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	log.Print("探针已启动，每 30 秒上报本机资源使用情况")
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	online := false
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
			timer.Reset(Interval)
			stats, e := collect()
			if e == nil {
				e = send(ctx, client, cfg, stats)
			}
			if e != nil && ctx.Err() == nil {
				log.Printf("上报失败，将自动重试。%v", e)
				online = false
			} else if e == nil && !online {
				log.Print("面板已收到心跳")
				online = true
			}
		}
	}
}
