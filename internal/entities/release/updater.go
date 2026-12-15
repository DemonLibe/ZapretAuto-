package release

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"zapretauto/internal/shared/logging"
	"zapretauto/internal/shared/paths"
)

var ErrInvalidArchive = errors.New("неподходящий архив zapret")

var httpClient = &http.Client{Timeout: 60 * time.Second}

func httpGet(url string) (*http.Response, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ZapretAuto")
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return resp, nil
}

var versionRe = regexp.MustCompile(`^[0-9][0-9A-Za-z.\-]*$`)

// latestVersion узнаёт номер последней версии zapret. Источники по очереди, потому что
// у части провайдеров raw.githubusercontent.com недоступен:
//  1. .service/version.txt — тот же файл, что проверяет service.bat;
//  2. редирект github.com/.../releases/latest на тег последнего релиза;
//  3. тот же version.txt через зеркало jsDelivr.
func LatestVersion(repo string) (string, error) {
	sources := []func() (string, error){
		func() (string, error) {
			return fetchVersionFile("https://raw.githubusercontent.com/" + repo + "/main/.service/version.txt")
		},
		func() (string, error) { return LatestReleaseTag(repo) },
		func() (string, error) {
			return fetchVersionFile("https://cdn.jsdelivr.net/gh/" + repo + "@main/.service/version.txt")
		},
	}
	var errs []string
	for _, src := range sources {
		v, err := src()
		if err == nil {
			return v, nil
		}
		errs = append(errs, err.Error())
	}
	return "", errors.New(strings.Join(errs, "; "))
}

// Номер версии — крошечный ответ: долго не ждём, чтобы без интернета проверка не висела минутами.
var versionClient = &http.Client{Timeout: 15 * time.Second}

func fetchVersionFile(url string) (string, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "ZapretAuto")
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := versionClient.Do(req)
	if err == nil && resp.StatusCode != 200 {
		resp.Body.Close()
		err = fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64))
	if err != nil {
		return "", err
	}
	v := strings.TrimSpace(string(b))
	if !versionRe.MatchString(v) {
		return "", fmt.Errorf("%s: странный ответ %q", url, v)
	}
	return v, nil
}

// latestReleaseTag — тег последнего релиза по редиректу /releases/latest (без GitHub API и его лимитов).
func LatestReleaseTag(repo string) (string, error) {
	c := &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if strings.Contains(r.URL.Path, "/releases/tag/") || len(via) > 5 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	url := "https://github.com/" + repo + "/releases/latest"
	resp, err := c.Get(url)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	i := strings.LastIndex(loc, "/tag/")
	if i < 0 {
		return "", fmt.Errorf("%s: нет тега (HTTP %d)", url, resp.StatusCode)
	}
	v := strings.TrimPrefix(loc[i+len("/tag/"):], "v")
	if !versionRe.MatchString(v) {
		return "", fmt.Errorf("%s: странный тег %q", url, v)
	}
	return v, nil
}

// compareVersions: -1 если a<b, 0 если равны, 1 если a>b ("1.10.4" vs "1.9.7").
func CompareVersions(a, b string) int {
	// The final app release supersedes its alpha builds with the same base version.
	baseA, alphaA, preA := strings.Cut(a, "-alpha.")
	baseB, alphaB, preB := strings.Cut(b, "-alpha.")
	if preA || preB {
		if n := CompareVersions(baseA, baseB); n != 0 {
			return n
		}
		if !preA {
			return 1
		}
		if !preB {
			return -1
		}
		return CompareVersions(alphaA, alphaB)
	}
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y string
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		nx, ex := strconv.Atoi(x)
		ny, ey := strconv.Atoi(y)
		switch {
		case ex == nil && ey == nil && nx != ny:
			if nx < ny {
				return -1
			}
			return 1
		case (ex != nil || ey != nil) && x != y:
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// releaseZipURLs — откуда можно скачать архив версии: сначала из API (точное имя файла),
// затем по стандартному имени файла релиза.
func releaseZipURLs(repo, ver string) []string {
	var urls []string
	if resp, err := httpGet("https://api.github.com/repos/" + repo + "/releases/tags/" + ver); err == nil {
		var rel struct {
			Assets []struct {
				Name string `json:"name"`
				URL  string `json:"browser_download_url"`
			} `json:"assets"`
		}
		if json.NewDecoder(resp.Body).Decode(&rel) == nil {
			for _, a := range rel.Assets {
				if strings.HasSuffix(strings.ToLower(a.Name), ".zip") {
					urls = append(urls, a.URL)
				}
			}
		}
		resp.Body.Close()
	}
	return append(urls, fmt.Sprintf("https://github.com/%s/releases/download/%s/zapret-discord-youtube-%s.zip", repo, ver, ver))
}

// downloadRelease скачивает и распаковывает версию ver в releases\<ver>.
func DownloadRelease(repo, ver string) error {
	dest := paths.ReleaseDir(ver)
	if IsValidRelease(dest) {
		return nil
	}
	if err := os.MkdirAll(paths.ReleasesDir(), 0o755); err != nil {
		return err
	}
	workDir, err := os.MkdirTemp(paths.ReleasesDir(), ".download-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(workDir)

	var lastErr error
	for _, url := range releaseZipURLs(repo, ver) {
		root, err := unpackReleaseAsset(url, workDir)
		if err != nil {
			lastErr = fmt.Errorf("%s: %w", url, err)
			logging.Printf("не удалось подготовить релиз: %v", lastErr)
			continue
		}
		if IsValidRelease(dest) {
			return nil
		}
		if err := os.RemoveAll(dest); err != nil {
			return err
		}
		return os.Rename(root, dest)
	}
	return lastErr
}

func unpackReleaseAsset(url, workDir string) (string, error) {
	archive := filepath.Join(workDir, "release.zip")
	if err := DownloadFile(url, archive); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(workDir, "unpack-")
	if err != nil {
		return "", err
	}
	if err := unzip(archive, dir); err != nil {
		os.RemoveAll(dir)
		return "", fmt.Errorf("%w: распаковка: %v", ErrInvalidArchive, err)
	}
	root, err := findReleaseRoot(dir)
	if err != nil {
		os.RemoveAll(dir)
		return "", fmt.Errorf("%w: %v", ErrInvalidArchive, err)
	}
	return root, nil
}

func DownloadFile(url, path string) error {
	resp, err := httpGet(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	// Ограничение размера на случай подмены ответа (релиз весит ~2 МБ).
	n, err := io.Copy(f, io.LimitReader(resp.Body, 200<<20))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n < 1024 {
		err = errors.New("слишком маленький файл")
	}
	return err
}

func unzip(src, dst string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()
	dstAbs, _ := filepath.Abs(dst)
	for _, f := range r.File {
		p := filepath.Join(dstAbs, filepath.FromSlash(f.Name))
		if p != dstAbs && !strings.HasPrefix(p, dstAbs+string(os.PathSeparator)) {
			return fmt.Errorf("недопустимый путь в архиве: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(p)
		if err == nil {
			_, err = io.Copy(out, rc)
			if cerr := out.Close(); err == nil {
				err = cerr
			}
		}
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// findReleaseRoot ищет распакованный релиз с движком и стратегиями.
func findReleaseRoot(dir string) (string, error) {
	var found string
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && IsValidRelease(path) {
			found = path
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if found == "" {
		return "", errors.New("в архиве нет bin\\winws2.exe, bin\\winws.exe или стратегий")
	}
	return found, nil
}

// WinwsPath возвращает путь к движку установленного релиза.
func WinwsPath(dir string) (string, error) {
	for _, name := range []string{"winws2.exe", "winws.exe"} {
		path := filepath.Join(dir, "bin", name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path, nil
		}
	}
	return "", fmt.Errorf("движок zapret не найден в %s", filepath.Join(dir, "bin"))
}

func IsValidRelease(dir string) bool {
	if _, err := WinwsPath(dir); err != nil {
		return false
	}
	names, err := ListStrategies(dir)
	return err == nil && len(names) > 0
}

// localVersion читает LOCAL_VERSION из service.bat распакованного релиза.
func localVersion(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, "service.bat"))
	if err != nil {
		return ""
	}
	m := regexp.MustCompile(`set "LOCAL_VERSION=([^"]+)"`).FindSubmatch(b)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(string(m[1]))
}

// importLocalRelease копирует уже распакованный zapret (например, папку, рядом
// с которой лежит exe) в releases\<ver> — чтобы работать даже без доступа к GitHub.
func ImportLocalRelease(src string) (string, error) {
	ver := localVersion(src)
	if ver == "" || !IsValidRelease(src) {
		return "", errors.New("рядом нет распакованного zapret")
	}
	dest := paths.ReleaseDir(ver)
	if IsValidRelease(dest) {
		return ver, nil
	}
	tmp := dest + ".part"
	_ = os.RemoveAll(tmp)
	if err := copyDir(src, tmp); err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	_ = os.RemoveAll(dest)
	return ver, os.Rename(tmp, dest)
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		t := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(t, 0o755)
		}
		if strings.EqualFold(filepath.Ext(p), ".exe") && !strings.EqualFold(d.Name(), "winws.exe") && !strings.EqualFold(d.Name(), "winws2.exe") {
			return nil // не тащим сам ZapretAuto.exe и прочие exe
		}
		return CopyFile(p, t)
	})
}

func CopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// migrateUserFiles переносит пользовательские списки и выбранные «фейки»
// из старой версии в новую, чтобы обновление ничего не сбрасывало.
func MigrateUserFiles(oldDir, newDir string) {
	if oldDir == "" || oldDir == newDir {
		return
	}
	for _, rel := range []string{
		filepath.Join("lists", "ipset-exclude-user.txt"),
		filepath.Join("lists", "list-general-user.txt"),
		filepath.Join("lists", "list-exclude-user.txt"),
	} {
		if _, err := os.Stat(filepath.Join(oldDir, rel)); err == nil {
			_ = CopyFile(filepath.Join(oldDir, rel), filepath.Join(newDir, rel))
		}
	}
}

// cleanupReleases удаляет всё, кроме текущей и предыдущей версий.
func CleanupReleases(keep ...string) {
	entries, err := os.ReadDir(paths.ReleasesDir())
	if err != nil {
		return
	}
	for _, e := range entries {
		k := false
		for _, v := range keep {
			if v != "" && e.Name() == v {
				k = true
			}
		}
		if !k {
			_ = os.RemoveAll(filepath.Join(paths.ReleasesDir(), e.Name()))
		}
	}
}
