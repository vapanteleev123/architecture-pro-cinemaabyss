package main

import (
	"io"
	"log"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type config struct {
	port                   string
	monolithURL            string
	moviesServiceURL       string
	eventsServiceURL       string
	gradualMigration       bool
	moviesMigrationPercent int
}

func loadConfig() config {
	percent, err := strconv.Atoi(os.Getenv("MOVIES_MIGRATION_PERCENT"))
	if err != nil {
		percent = 0
	}
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}

	return config{
		port:                   getenv("PORT", "8000"),
		monolithURL:            strings.TrimRight(getenv("MONOLITH_URL", "http://localhost:8080"), "/"),
		moviesServiceURL:       strings.TrimRight(getenv("MOVIES_SERVICE_URL", "http://localhost:8081"), "/"),
		eventsServiceURL:       strings.TrimRight(getenv("EVENTS_SERVICE_URL", "http://localhost:8082"), "/"),
		gradualMigration:       strings.EqualFold(os.Getenv("GRADUAL_MIGRATION"), "true"),
		moviesMigrationPercent: percent,
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	rand.Seed(time.Now().UnixNano())
	cfg := loadConfig()
	client := &http.Client{Timeout: 30 * time.Second}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("Strangler Fig Proxy is healthy"))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		target := resolveTarget(cfg, r.URL.Path)
		proxyRequest(w, r, client, target)
	})

	log.Printf("Starting proxy service on port %s (gradual=%v, moviesPercent=%d)",
		cfg.port, cfg.gradualMigration, cfg.moviesMigrationPercent)
	log.Fatal(http.ListenAndServe(":"+cfg.port, mux))
}

func resolveTarget(cfg config, path string) string {
	switch {
	case strings.HasPrefix(path, "/api/events"):
		return cfg.eventsServiceURL
	case strings.HasPrefix(path, "/api/movies"):
		if !cfg.gradualMigration {
			return cfg.moviesServiceURL
		}
		if rand.Intn(100) < cfg.moviesMigrationPercent {
			log.Printf("routing %s -> movies-service", path)
			return cfg.moviesServiceURL
		}
		log.Printf("routing %s -> monolith", path)
		return cfg.monolithURL
	default:
		return cfg.monolithURL
	}
}

func proxyRequest(w http.ResponseWriter, r *http.Request, client *http.Client, targetBase string) {
	targetURL := targetBase + r.URL.RequestURI()

	req, err := http.NewRequestWithContext(r.Context(), r.Method, targetURL, r.Body)
	if err != nil {
		http.Error(w, "failed to create upstream request", http.StatusBadGateway)
		return
	}

	for name, values := range r.Header {
		if strings.EqualFold(name, "Host") {
			continue
		}
		for _, v := range values {
			req.Header.Add(name, v)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		log.Printf("upstream error %s: %v", targetURL, err)
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	for name, values := range resp.Header {
		for _, v := range values {
			w.Header().Add(name, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if _, err := io.Copy(w, resp.Body); err != nil {
		log.Printf("failed to copy response body: %v", err)
	}
}
