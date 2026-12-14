//go:build integration

package main

import (
	"net/http"
	"os"
	"testing"
	"time"
)

func TestElasticsearchClusterReachable(t *testing.T) {
	host := os.Getenv("GLEET_TEST_HOST")
	if host == "" {
		host = "http://localhost:9200"
	}
	user := os.Getenv("GLEET_TEST_USER")
	if user == "" {
		user = "elastic"
	}
	pass := os.Getenv("GLEET_TEST_PASS")
	if pass == "" {
		pass = "changeme"
	}

	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest(http.MethodGet, host+"/_cluster/health", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.SetBasicAuth(user, pass)

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET _cluster/health failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}
}
