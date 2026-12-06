package cmd

import (
	"crypto/sha512"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Red test for https://github.com/direnv/direnv/issues/1688
// fetchurl accepts sha512-/sha384- integrity strings but always hashes with SHA-256.
func TestCmdFetchURLHonorsSHA512Integrity(t *testing.T) {
	payload := []byte("testdata")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	t.Cleanup(srv.Close)

	sum := sha512.Sum512(payload)
	integrity := "sha512-" + base64.StdEncoding.EncodeToString(sum[:])

	err := cmdFetchURL(Env{}, []string{"fetchurl", srv.URL, integrity}, &Config{CacheDir: t.TempDir()})
	if err != nil {
		t.Fatalf("fetchurl rejected a valid SHA-512 integrity hash: %v", err)
	}
}
