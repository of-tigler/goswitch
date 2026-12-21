package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	AppVersion       = "v1.4.0-beta.2"
	DefaultUpdateURL = "https://api.github.com/repos/of-tigler/goswitch/releases/latest"
)

type releaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type releaseResponse struct {
	TagName    string         `json:"tag_name"`
	Draft      bool           `json:"draft"`
	Prerelease bool           `json:"prerelease"`
	Assets     []releaseAsset `json:"assets"`
	Version    string         `json:"version"`
	URL        string         `json:"url"`
}

func cleanupOldBinary() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	_ = os.Remove(exe + ".old")
	_ = os.Remove(exe + ".new")
	if matches, err := filepath.Glob(exe + ".*.old"); err == nil {
		for _, m := range matches {
			_ = os.Remove(m)
		}
	}
}

func parseSemverFull(v string) (int, int, int, string) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	if idx := strings.IndexByte(v, '+'); idx != -1 {
		v = v[:idx]
	}
	var pre string
	if idx := strings.IndexByte(v, '-'); idx != -1 {
		pre = v[idx+1:]
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var nums [3]int
	for i := 0; i < len(parts) && i < 3; i++ {
		n, _ := strconv.Atoi(parts[i])
		nums[i] = n
	}
	return nums[0], nums[1], nums[2], pre
}

func isPrereleaseVersion(v string) bool {
	_, _, _, pre := parseSemverFull(v)
	return pre != ""
}

func comparePrerelease(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return 1 // stable > prerelease
	}
	if b == "" {
		return -1
	}
	ap := strings.Split(a, ".")
	bp := strings.Split(b, ".")
	for i := 0; i < len(ap) && i < len(bp); i++ {
		if ap[i] == bp[i] {
			continue
		}
		ai, aErr := strconv.Atoi(ap[i])
		bi, bErr := strconv.Atoi(bp[i])
		if aErr == nil && bErr == nil {
			if ai < bi {
				return -1
			}
			return 1
		}
		if ap[i] < bp[i] {
			return -1
		}
		return 1
	}
	if len(ap) < len(bp) {
		return -1
	}
	return 1
}

func compareVersions(a, b string) int {
	aMaj, aMin, aPat, aPre := parseSemverFull(a)
	bMaj, bMin, bPat, bPre := parseSemverFull(b)
	if aMaj != bMaj {
		if aMaj < bMaj {
			return -1
		}
		return 1
	}
	if aMin != bMin {
		if aMin < bMin {
			return -1
		}
		return 1
	}
	if aPat != bPat {
		if aPat < bPat {
			return -1
		}
		return 1
	}
	return comparePrerelease(aPre, bPre)
}

func isNewerVersion(remote, current string) bool {
	return compareVersions(remote, current) > 0
}

func resolveUpdateURL(updateURL string, betaChannel bool) string {
	u := strings.TrimSpace(updateURL)
	if betaChannel {
		trimmed := strings.TrimRight(u, "/")
		if strings.HasSuffix(trimmed, "/releases/latest") {
			return strings.TrimSuffix(trimmed, "/latest") + "?per_page=10"
		}
	}
	return u
}

func isLocalOrUNCPath(p string) bool {
	return strings.HasPrefix(p, `\\`) || (len(p) >= 2 && p[1] == ':') || strings.HasPrefix(strings.ToLower(p), "file://")
}

func fileSHA256(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

func checkLocalUpdate(updatePath string) (string, string, bool, error) {
	p := strings.TrimPrefix(updatePath, "file://")
	info, err := os.Stat(p)
	if err != nil {
		return "", "", false, err
	}
	if info.IsDir() {
		p = filepath.Join(p, "GoSwitch.exe")
	}
	exe, err := os.Executable()
	if err != nil {
		return "", "", false, err
	}
	curHash, err := fileSHA256(exe)
	if err != nil {
		return "", "", false, err
	}
	newHash, err := fileSHA256(p)
	if err != nil {
		return "", "", false, err
	}
	if bytes.Equal(curHash, newHash) {
		return AppVersion, p, false, nil
	}
	return "новая сборка", p, true, nil
}

func extractReleaseInfo(rel releaseResponse) (string, string) {
	remoteVer := rel.TagName
	if remoteVer == "" {
		remoteVer = rel.Version
	}
	downloadURL := rel.URL
	for _, a := range rel.Assets {
		if strings.EqualFold(a.Name, "GoSwitch.exe") || strings.HasSuffix(strings.ToLower(a.Name), ".exe") {
			downloadURL = a.BrowserDownloadURL
			if strings.EqualFold(a.Name, "GoSwitch.exe") {
				break
			}
		}
	}
	return remoteVer, downloadURL
}

func checkForUpdate(updateURL, token string, betaChannel bool) (string, string, bool, error) {
	if strings.TrimSpace(updateURL) == "" {
		return "", "", false, fmt.Errorf("update_url не задан")
	}
	if isLocalOrUNCPath(updateURL) {
		return checkLocalUpdate(updateURL)
	}

	effectiveURL := resolveUpdateURL(updateURL, betaChannel)
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest(http.MethodGet, effectiveURL, nil)
	if err != nil {
		return "", "", false, err
	}
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "token "+token)
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", "", false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", "", false, fmt.Errorf("сервер требует авторизацию (%d): укажите update_token в config.json", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", false, fmt.Errorf("сервер вернул статус %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", "", false, fmt.Errorf("ошибка чтения ответа: %w", err)
	}
	trimmed := bytes.TrimSpace(body)

	var bestRel releaseResponse
	found := false

	if len(trimmed) > 0 && trimmed[0] == '[' {
		var list []releaseResponse
		if err := json.Unmarshal(trimmed, &list); err != nil {
			return "", "", false, fmt.Errorf("ошибка разбора списка релизов: %w", err)
		}
		for _, r := range list {
			if r.Draft {
				continue
			}
			ver, dl := extractReleaseInfo(r)
			if ver == "" || dl == "" {
				continue
			}
			if !betaChannel && (r.Prerelease || isPrereleaseVersion(ver)) {
				continue
			}
			if !found {
				bestRel = r
				found = true
			} else {
				bestVer, _ := extractReleaseInfo(bestRel)
				if compareVersions(ver, bestVer) > 0 {
					bestRel = r
				}
			}
		}
		if !found {
			return AppVersion, "", false, nil
		}
	} else {
		if err := json.Unmarshal(trimmed, &bestRel); err != nil {
			return "", "", false, fmt.Errorf("ошибка разбора ответа: %w", err)
		}
		found = true
	}

	remoteVer, downloadURL := extractReleaseInfo(bestRel)
	if remoteVer == "" {
		return "", "", false, fmt.Errorf("не удалось определить версию в ответе сервера")
	}

	if !isNewerVersion(remoteVer, AppVersion) {
		return remoteVer, downloadURL, false, nil
	}
	if downloadURL == "" {
		return remoteVer, "", false, fmt.Errorf("найдена версия %s, но не найден файл GoSwitch.exe в релизе", remoteVer)
	}
	return remoteVer, downloadURL, true, nil
}

func downloadAndApplyUpdate(downloadURL, token string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}

	newPath := exe + ".new"
	if isLocalOrUNCPath(downloadURL) {
		srcPath := strings.TrimPrefix(downloadURL, "file://")
		srcF, err := os.Open(srcPath)
		if err != nil {
			return err
		}
		dstF, err := os.OpenFile(newPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
		if err != nil {
			_ = srcF.Close()
			return err
		}
		n, copyErr := io.Copy(dstF, srcF)
		_ = srcF.Close()
		closeErr := dstF.Close()
		if copyErr != nil || closeErr != nil || n < 1024 {
			_ = os.Remove(newPath)
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			return fmt.Errorf("файл обновления слишком мал (%d байт)", n)
		}
	} else {
		client := &http.Client{Timeout: 60 * time.Second}
		req, err := http.NewRequest(http.MethodGet, downloadURL, nil)
		if err != nil {
			return err
		}
		if token != "" {
			req.Header.Set("Authorization", "token "+token)
		}

		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("ошибка скачивания (%d)", resp.StatusCode)
		}

		f, err := os.OpenFile(newPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
		if err != nil {
			return err
		}
		n, copyErr := io.Copy(f, resp.Body)
		closeErr := f.Close()
		if copyErr != nil {
			_ = os.Remove(newPath)
			return copyErr
		}
		if closeErr != nil {
			_ = os.Remove(newPath)
			return closeErr
		}
		if n < 1024 {
			_ = os.Remove(newPath)
			return fmt.Errorf("скачанный файл слишком мал (%d байт)", n)
		}
	}

	// Verify PE ("MZ") header so HTML/error responses never replace the binary
	checkF, err := os.Open(newPath)
	if err != nil {
		_ = os.Remove(newPath)
		return err
	}
	var hdr [2]byte
	_, err = io.ReadFull(checkF, hdr[:])
	_ = checkF.Close()
	if err != nil || hdr[0] != 'M' || hdr[1] != 'Z' {
		_ = os.Remove(newPath)
		return fmt.Errorf("скачанный файл не является исполняемым PE-файлом")
	}

	oldPath := fmt.Sprintf("%s.%d.old", exe, os.Getpid())
	_ = os.Remove(oldPath)
	if err := os.Rename(exe, oldPath); err != nil {
		_ = os.Remove(newPath)
		return fmt.Errorf("не удалось переименовать текущий файл: %w", err)
	}
	if err := os.Rename(newPath, exe); err != nil {
		_ = os.Rename(oldPath, exe)
		return fmt.Errorf("не удалось установить обновление: %w", err)
	}

	if err := exec.Command(exe).Start(); err != nil {
		return fmt.Errorf("обновление установлено, но не удалось перезапустить: %w", err)
	}
	return nil
}

func startAutoUpdateLoop() {
	go func() {
		time.Sleep(10 * time.Second)
		for {
			if globalSwitcher != nil {
				cfg := globalSwitcher.GetConfig()
				if cfg.AutoUpdate && cfg.UpdateURL != "" {
					_, dlURL, hasUpdate, err := checkForUpdate(cfg.UpdateURL, cfg.UpdateToken, cfg.BetaChannel)
					if err != nil {
						logErr("AutoUpdate check: %v", err)
					} else if hasUpdate && dlURL != "" {
						if err := downloadAndApplyUpdate(dlURL, cfg.UpdateToken); err != nil {
							logErr("AutoUpdate apply: %v", err)
						} else {
							procPostMessageW.Call(mainHWND, WM_CLOSE, 0, 0)
							return
						}
					}
				}
			}
			time.Sleep(6 * time.Hour)
		}
	}()
}
