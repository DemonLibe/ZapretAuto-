package release

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"zapretauto/internal/shared/paths"
)

func TestCompareVersionsNewer(t *testing.T) {
	if CompareVersions("1.10.5", "1.10.4") <= 0 || CompareVersions("1.11.0", "1.10.4") <= 0 || CompareVersions("2.0", "1.10.4") <= 0 {
		t.Error("новая версия не распознана как более новая")
	}
}

func TestDownloadReleaseTriesNextArchive(t *testing.T) {
	t.Setenv("ProgramData", t.TempDir())

	var archive bytes.Buffer
	zipWriter := zip.NewWriter(&archive)
	for _, name := range []string{"bin/winws.exe", "general.bat"} {
		file, err := zipWriter.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(bytes.Repeat([]byte("x"), 1024)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zipWriter.Close(); err != nil {
		t.Fatal(err)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/test/repo/releases/tags/1.2.3":
			base := "https://github.com"
			fmt.Fprintf(w, `{"assets":[{"name":"broken.zip","browser_download_url":%q},{"name":"valid.zip","browser_download_url":%q}]}`,
				base+"/broken.zip", base+"/valid.zip")
		case "/broken.zip":
			w.Write(bytes.Repeat([]byte("x"), 1024))
		case "/valid.zip":
			w.Write(archive.Bytes())
		default:
			http.NotFound(w, r)
		}
	})

	originalClient := httpClient
	httpClient = &http.Client{Transport: localReleaseTransport{handler: handler}}
	t.Cleanup(func() { httpClient = originalClient })

	if err := DownloadRelease("test/repo", "1.2.3"); err != nil {
		t.Fatal(err)
	}
	if !IsValidRelease(paths.ReleaseDir("1.2.3")) {
		t.Fatal("резервный архив не установлен")
	}
}

type localReleaseTransport struct {
	handler http.Handler
}

func (transport localReleaseTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	transport.handler.ServeHTTP(recorder, req)
	return recorder.Result(), nil
}

func TestAlphaOrdering(t *testing.T) {
	versions := []string{"2.0.8", "3.0.0-alpha.1", "3.0.0-alpha.10", "3.0.0", "3.0.1"}
	for i, a := range versions {
		for j, b := range versions {
			n := CompareVersions(a, b)
			if (n < 0) != (i < j) || (n > 0) != (i > j) {
				t.Errorf("%s vs %s: %d", a, b, n)
			}
		}
	}
}
