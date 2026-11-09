// Package maptiles fetches only visible tiles, with persistent HTTP caching.
package maptiles

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TrabalhoClimaLP/RepoClima/internal/utils"
)

type entry struct {
	image   image.Image
	expires time.Time
}
type metadata struct {
	Expires  time.Time
	ETag     string
	Modified string
}
type job struct {
	z, x, y int
	key     string
	notify  func()
}

type Cache struct {
	mu            sync.Mutex
	entries       map[string]entry
	pending       map[string]bool
	dir, template string
	client        *http.Client
	jobs          chan job
	ctx           context.Context
	cancel        context.CancelFunc
	vector        *vectorSource
}

func New(dir, template string) *Cache {
	ctx, cancel := context.WithCancel(context.Background())
	namespace := fmt.Sprintf("%x", sha256.Sum256([]byte(template)))[:16]
	c := &Cache{dir: filepath.Join(dir, namespace), template: template, client: &http.Client{Timeout: 10 * time.Second}, entries: make(map[string]entry), pending: make(map[string]bool), jobs: make(chan job, 128), ctx: ctx, cancel: cancel}
	for range 3 {
		go c.worker()
	}
	return c
}

func (c *Cache) Close() { c.cancel() }

// Get never blocks the drawing thread. A bounded queue fetches visible tiles.
func (c *Cache) Get(z, x, y int, notify func()) image.Image {
	key := fmt.Sprintf("%d-%d-%d", z, x, y)
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[key]; ok && time.Now().Before(e.expires) {
		return e.image
	}
	if !c.pending[key] && c.ctx.Err() == nil {
		c.pending[key] = true
		select {
		case c.jobs <- job{z: z, x: x, y: y, key: key, notify: notify}:
		default:
			delete(c.pending, key)
		}
	}
	return nil
}

func (c *Cache) worker() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case task := <-c.jobs:
			img, expiry, err := c.fetch(c.ctx, task)
			if err != nil {
				expiry = time.Now().Add(30 * time.Second)
			}
			c.mu.Lock()
			if len(c.entries) >= 256 {
				clear(c.entries)
			}
			c.entries[task.key] = entry{image: img, expires: expiry}
			delete(c.pending, task.key)
			c.mu.Unlock()
			if task.notify != nil && c.ctx.Err() == nil {
				task.notify()
			}
		}
	}
}

func (c *Cache) fetch(ctx context.Context, task job) (image.Image, time.Time, error) {
	if c.vector != nil {
		return c.vector.fetch(ctx, c.client, c.dir, task)
	}
	address := strings.NewReplacer("{z}", strconv.Itoa(task.z), "{x}", strconv.Itoa(task.x), "{y}", strconv.Itoa(task.y)).Replace(c.template)
	data, expiry, err := fetchBytes(ctx, c.client, address, filepath.Join(c.dir, task.key+".png"), 1<<20)
	if err != nil {
		return nil, time.Time{}, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, time.Time{}, err
	}
	if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		return nil, time.Time{}, fmt.Errorf("dimensões inesperadas de tile")
	}
	return img, expiry, nil
}

func fetchBytes(ctx context.Context, client *http.Client, address, path string, limit int64) ([]byte, time.Time, error) {
	var meta metadata
	if data, err := os.ReadFile(path + ".json"); err == nil {
		_ = json.Unmarshal(data, &meta)
	}
	data, diskErr := os.ReadFile(path)
	if diskErr == nil && int64(len(data)) <= limit && time.Now().Before(meta.Expires) {
		return data, meta.Expires, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, time.Time{}, err
	}
	req.Header.Set("User-Agent", utils.UserAgent)
	if diskErr == nil {
		if meta.ETag != "" {
			req.Header.Set("If-None-Match", meta.ETag)
		}
		if meta.Modified != "" {
			req.Header.Set("If-Modified-Since", meta.Modified)
		}
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusNotModified {
		return nil, time.Time{}, fmt.Errorf("mapa: HTTP %d", response.StatusCode)
	}
	if response.StatusCode == http.StatusOK {
		data, err = io.ReadAll(io.LimitReader(response.Body, limit+1))
		if err != nil {
			return nil, time.Time{}, err
		}
	}
	if len(data) == 0 || int64(len(data)) > limit {
		return nil, time.Time{}, fmt.Errorf("resposta do mapa inválida ou muito grande")
	}
	ttl := 7 * 24 * time.Hour
	noStore, noCache, hasMaxAge := false, false, false
	for _, part := range strings.Split(response.Header.Get("Cache-Control"), ",") {
		part = strings.TrimSpace(part)
		if part == "no-store" {
			noStore = true
		}
		if part == "no-cache" {
			noCache = true
		}
		if value, ok := strings.CutPrefix(part, "max-age="); ok {
			if seconds, err := strconv.ParseInt(strings.Trim(value, "\""), 10, 32); err == nil && seconds >= 0 {
				ttl, hasMaxAge = time.Duration(seconds)*time.Second, true
			}
		}
	}
	if !hasMaxAge {
		if expires, err := http.ParseTime(response.Header.Get("Expires")); err == nil {
			ttl = max(0, time.Until(expires))
		}
	}
	if age, err := strconv.Atoi(response.Header.Get("Age")); err == nil && age > 0 {
		ttl = max(0, ttl-time.Duration(age)*time.Second)
	}
	if noCache {
		ttl = 0
	}
	meta.Expires = time.Now().Add(ttl)
	if value := response.Header.Get("ETag"); value != "" {
		meta.ETag = value
	}
	if value := response.Header.Get("Last-Modified"); value != "" {
		meta.Modified = value
	}
	if !noStore && os.MkdirAll(filepath.Dir(path), 0700) == nil {
		if os.WriteFile(path, data, 0600) == nil {
			if encoded, err := json.Marshal(meta); err == nil {
				_ = os.WriteFile(path+".json", encoded, 0600)
			}
		}
	}
	return data, time.Now().Add(max(ttl, 30*time.Second)), nil
}
