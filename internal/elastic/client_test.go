package elastic

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gleet/internal/config"
)

func TestClientAuthHeaders(t *testing.T) {
	tests := []struct {
		name       string
		auth       config.AuthConfig
		secret     string
		wantHeader string
	}{
		{
			name:       "bearer token",
			auth:       config.AuthConfig{Type: config.AuthBearer},
			secret:     "tok-123",
			wantHeader: "Bearer tok-123",
		},
		{
			name:       "api key",
			auth:       config.AuthConfig{Type: config.AuthAPIKey},
			secret:     "base64key==",
			wantHeader: "ApiKey base64key==",
		},
		{
			name:       "basic auth",
			auth:       config.AuthConfig{Type: config.AuthBasic, Username: "elastic"},
			secret:     "changeme",
			wantHeader: "Basic ZWxhc3RpYzpjaGFuZ2VtZQ==",
		},
		{
			name:       "no auth",
			auth:       config.AuthConfig{Type: config.AuthNone},
			secret:     "",
			wantHeader: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotAuth string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotAuth = r.Header.Get("Authorization")
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"cluster_name":"test-cluster","version":{"number":"8.17.0"}}`))
			}))
			defer srv.Close()

			profile := config.Profile{
				Name:      "test",
				Host:      srv.URL,
				ESVersion: config.ESVersion8,
				TLS:       config.TLSConfig{Mode: config.TLSModeSystem},
				Auth:      tc.auth,
			}

			client, err := NewClient(profile, tc.secret)
			if err != nil {
				t.Fatalf("NewClient() failed: %v", err)
			}

			info, err := client.Ping(context.Background())
			if err != nil {
				t.Fatalf("Ping() failed: %v", err)
			}
			if info.ClusterName != "test-cluster" || info.Version.Number != "8.17.0" {
				t.Errorf("unexpected ClusterInfo: %+v", info)
			}
			if gotAuth != tc.wantHeader {
				t.Errorf("Authorization header = %q, want %q", gotAuth, tc.wantHeader)
			}
		})
	}
}

func TestClientSearchAndAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.fleet-agents/_search":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"hits": {
					"hits": [
						{"_id": "agent-1", "_source": {"agent_id": "agent-1", "policy_id": "p1"}},
						{"_id": "agent-2", "_source": {"agent_id": "agent-2", "policy_id": "p2"}}
					]
				}
			}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
		}
	}))
	defer srv.Close()

	profile := config.Profile{
		Name:      "search-test",
		Host:      srv.URL,
		ESVersion: config.ESVersion9,
		TLS:       config.TLSConfig{Mode: config.TLSModeSystem},
		Auth:      config.AuthConfig{Type: config.AuthNone},
	}

	client, err := NewClient(profile, "")
	if err != nil {
		t.Fatalf("NewClient() failed: %v", err)
	}

	docs, err := client.Search(context.Background(), client.Adapter().AgentsIndex(), nil)
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}
	if len(docs) != 2 {
		t.Fatalf("len(docs) = %d, want 2", len(docs))
	}
	if docs[0].ID != "agent-1" {
		t.Errorf("docs[0].ID = %q, want agent-1", docs[0].ID)
	}

	var parsed map[string]string
	if err := json.Unmarshal(docs[0].Source, &parsed); err != nil {
		t.Fatalf("unmarshal source: %v", err)
	}
	if parsed["policy_id"] != "p1" {
		t.Errorf("policy_id = %q, want p1", parsed["policy_id"])
	}

	_, err = client.Search(context.Background(), ".fleet-policies", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusUnauthorized {
		t.Errorf("StatusCode = %d, want 401", apiErr.StatusCode)
	}
}

func TestClientSearchAllWithScroll(t *testing.T) {
	scrollCleared := false
	page := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/.fleet-agents/_search":
			if r.URL.Query().Get("scroll") != "1m" {
				t.Errorf("expected scroll=1m, got %q", r.URL.Query().Get("scroll"))
			}
			_, _ = w.Write([]byte(`{
				"_scroll_id": "scroll-1",
				"hits": {"hits": [
					{"_id": "a1", "_source": {"id": "a1"}},
					{"_id": "a2", "_source": {"id": "a2"}}
				]}
			}`))
		case r.Method == http.MethodPost && r.URL.Path == "/_search/scroll":
			page++
			if page == 1 {
				_, _ = w.Write([]byte(`{
					"_scroll_id": "scroll-2",
					"hits": {"hits": [
						{"_id": "a3", "_source": {"id": "a3"}}
					]}
				}`))
				return
			}
			_, _ = w.Write([]byte(`{"_scroll_id": "scroll-2", "hits": {"hits": []}}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/_search/scroll":
			scrollCleared = true
			_, _ = w.Write([]byte(`{"succeeded":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client, err := NewClient(config.Profile{
		Name:      "scroll-test",
		Host:      srv.URL,
		ESVersion: config.ESVersion8,
		TLS:       config.TLSConfig{Mode: config.TLSModeSystem},
		Auth:      config.AuthConfig{Type: config.AuthNone},
	}, "")
	if err != nil {
		t.Fatalf("NewClient() failed: %v", err)
	}

	docs, err := client.SearchAll(context.Background(), ".fleet-agents", nil, 2)
	if err != nil {
		t.Fatalf("SearchAll() failed: %v", err)
	}
	if len(docs) != 3 {
		t.Fatalf("len(docs) = %d, want 3", len(docs))
	}
	if !scrollCleared {
		t.Error("expected DELETE /_search/scroll to be called")
	}
}

func TestClientTLSModes(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"cluster_name":"tls-cluster","version":{"number":"8.17.0"}}`))
	}))
	defer srv.Close()

	t.Run("system rejects untrusted cert", func(t *testing.T) {
		client, err := NewClient(config.Profile{
			Name:      "sys",
			Host:      srv.URL,
			ESVersion: config.ESVersion8,
			TLS:       config.TLSConfig{Mode: config.TLSModeSystem},
			Auth:      config.AuthConfig{Type: config.AuthNone},
		}, "")
		if err != nil {
			t.Fatalf("NewClient() failed: %v", err)
		}
		if _, err := client.Ping(context.Background()); err == nil {
			t.Fatal("expected TLS error for untrusted self-signed cert")
		}
	})

	t.Run("insecure skips verification", func(t *testing.T) {
		client, err := NewClient(config.Profile{
			Name:      "insecure",
			Host:      srv.URL,
			ESVersion: config.ESVersion8,
			TLS:       config.TLSConfig{Mode: config.TLSModeInsecure},
			Auth:      config.AuthConfig{Type: config.AuthNone},
		}, "")
		if err != nil {
			t.Fatalf("NewClient() failed: %v", err)
		}
		if _, err := client.Ping(context.Background()); err != nil {
			t.Fatalf("Ping() failed in insecure mode: %v", err)
		}
	})

	t.Run("custom_ca trusts server cert", func(t *testing.T) {
		caPath := filepath.Join(t.TempDir(), "ca.pem")
		certPEM := pem.EncodeToMemory(&pem.Block{
			Type:  "CERTIFICATE",
			Bytes: srv.Certificate().Raw,
		})
		if err := os.WriteFile(caPath, certPEM, 0o600); err != nil {
			t.Fatalf("write CA pem: %v", err)
		}

		client, err := NewClient(config.Profile{
			Name:      "custom-ca",
			Host:      srv.URL,
			ESVersion: config.ESVersion8,
			TLS:       config.TLSConfig{Mode: config.TLSModeCustomCA, CAPath: caPath},
			Auth:      config.AuthConfig{Type: config.AuthNone},
		}, "")
		if err != nil {
			t.Fatalf("NewClient() failed: %v", err)
		}
		if _, err := client.Ping(context.Background()); err != nil {
			t.Fatalf("Ping() failed with custom CA: %v", err)
		}
	})
}

func TestClientMTLS(t *testing.T) {
	dir := t.TempDir()
	caCert, caKey := generateSelfSignedCA(t)
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caCert.Raw})
	caPath := filepath.Join(dir, "ca.crt")
	if err := os.WriteFile(caPath, caPEM, 0o600); err != nil {
		t.Fatalf("write ca.crt: %v", err)
	}

	serverCert := generateSignedCert(t, caCert, caKey, []net.IP{net.ParseIP("127.0.0.1")})
	clientCert, clientKeyPEM := generateSignedCertWithPEM(t, caCert, caKey, nil)

	clientCertPath := filepath.Join(dir, "client.crt")
	clientKeyPath := filepath.Join(dir, "client.key")
	if err := os.WriteFile(clientCertPath, clientCert, 0o600); err != nil {
		t.Fatalf("write client.crt: %v", err)
	}
	if err := os.WriteFile(clientKeyPath, clientKeyPEM, 0o600); err != nil {
		t.Fatalf("write client.key: %v", err)
	}

	pool := x509.NewCertPool()
	pool.AddCert(caCert)

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"cluster_name":"mtls-cluster","version":{"number":"9.0.0"}}`))
	}))
	srv.TLS = &tls.Config{
		Certificates: []tls.Certificate{serverCert},
		ClientCAs:    pool,
		ClientAuth:   tls.RequireAndVerifyClientCert,
	}
	srv.StartTLS()
	defer srv.Close()

	client, err := NewClient(config.Profile{
		Name:      "mtls",
		Host:      srv.URL,
		ESVersion: config.ESVersion9,
		TLS: config.TLSConfig{
			Mode:     config.TLSModeMTLS,
			CAPath:   caPath,
			CertPath: clientCertPath,
			KeyPath:  clientKeyPath,
		},
		Auth: config.AuthConfig{Type: config.AuthNone},
	}, "")
	if err != nil {
		t.Fatalf("NewClient() failed: %v", err)
	}

	info, err := client.Ping(context.Background())
	if err != nil {
		t.Fatalf("Ping() failed with mTLS: %v", err)
	}
	if info.ClusterName != "mtls-cluster" {
		t.Errorf("ClusterName = %q, want mtls-cluster", info.ClusterName)
	}
}

func generateSelfSignedCA(t *testing.T) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate CA key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "gleet-test-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create CA cert: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse CA cert: %v", err)
	}
	return cert, key
}

func generateSignedCert(t *testing.T, ca *x509.Certificate, caKey *ecdsa.PrivateKey, ips []net.IP) tls.Certificate {
	t.Helper()
	certPEM, keyPEM := generateSignedCertWithPEM(t, ca, caKey, ips)
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatalf("load signed keypair: %v", err)
	}
	return pair
}

func generateSignedCertWithPEM(t *testing.T, ca *x509.Certificate, caKey *ecdsa.PrivateKey, ips []net.IP) ([]byte, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "gleet-test-leaf"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		IPAddresses:  ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca, &key.PublicKey, caKey)
	if err != nil {
		t.Fatalf("create leaf cert: %v", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return certPEM, keyPEM
}
