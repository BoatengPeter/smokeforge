package registry

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestStaleLatestIsRevalidatedByChecksum(t *testing.T) {
	t.Parallel()

	archive := buildArchive(t, []archiveEntry{{name: "registry/manifest.yaml", body: remoteManifest, typeflag: tar.TypeReg}})
	sum := sha256.Sum256(archive)

	var (
		downloads atomic.Int64
		checksum  atomic.Value
	)

	checksum.Store(hex.EncodeToString(sum[:]))

	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest/download/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/releases/download/v1.0.0/"+filepath.Base(r.URL.Path), http.StatusFound)
	})
	mux.HandleFunc("/releases/download/v1.0.0/registry.tar.gz", func(w http.ResponseWriter, _ *http.Request) {
		downloads.Add(1)

		_, _ = w.Write(archive)
	})
	mux.HandleFunc("/releases/download/v1.0.0/registry.sha256", func(w http.ResponseWriter, _ *http.Request) {
		value, _ := checksum.Load().(string)
		_, _ = io.WriteString(w, value+"  registry.tar.gz\n")
	})

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	opts := Options{Source: server.URL + "/releases", Tag: latestTag, CacheDir: t.TempDir()}
	load := func() (*Result, error) {
		result, err := Load(t.Context(), opts)
		if err == nil {
			expired := time.Now().Add(-time.Hour)
			if chtimesErr := os.Chtimes(filepath.Join(result.Dir, "manifest.yaml"), expired, expired); chtimesErr != nil {
				t.Fatal(chtimesErr)
			}
		}

		return result, err
	}

	if _, err := load(); err != nil {
		t.Fatalf("first load: %v", err)
	}

	second, err := load()
	if err != nil {
		t.Fatalf("second load: %v", err)
	}

	if got := downloads.Load(); got != 1 || !second.FromCache || second.Tag != "v1.0.0" {
		t.Fatalf("downloads = %d, result = %+v; an unchanged release must not be downloaded again", got, second)
	}

	checksum.Store(strings.Repeat("0", 64))

	if _, err := load(); err == nil {
		t.Fatal("a changed checksum must trigger a verified download")
	}

	server.Close()

	if _, err := load(); err == nil || !strings.Contains(err.Error(), "--offline") {
		t.Fatalf("error = %v, want a hint to use --offline", err)
	}
}
