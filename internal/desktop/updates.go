package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const releaseRepository = "Abdullah-Hamad-Almousa/MAImg"
const releasesURL = "https://github.com/" + releaseRepository + "/releases"
const latestReleaseAPI = "https://api.github.com/repos/" + releaseRepository + "/releases/latest"
const maxReleaseResponse = 2 << 20

var releaseVersion = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
var releaseFilename = regexp.MustCompile(`^maii?mg[._-][a-z0-9._-]+$`)
var filenameParts = regexp.MustCompile(`[._-]+`)

type ReleaseLink struct {
	Tag   string `json:"tag"`
	Asset string `json:"asset,omitempty"`
}

type Update struct {
	Status    string   `json:"status"`
	Tag       string   `json:"tag,omitempty"`
	Downloads []string `json:"downloads"`
}

type githubRelease struct {
	Tag        string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name  string `json:"name"`
		State string `json:"state"`
		Size  int64  `json:"size"`
	} `json:"assets"`
}

func (s *Service) CheckForUpdates(ctx context.Context) (Update, error) {
	client := &http.Client{
		Timeout: 8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return checkForUpdates(ctx, client, s.version, runtime.GOOS, runtime.GOARCH)
}

func checkForUpdates(ctx context.Context, client *http.Client, currentVersion, goos, goarch string) (Update, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, latestReleaseAPI, nil)
	if err != nil {
		return Update{}, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "MAImg")
	response, err := client.Do(request)
	if err != nil {
		return Update{}, errors.New("Could not reach GitHub. Check your connection and try again.")
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusNotFound:
		return Update{Status: "no-release"}, nil
	case http.StatusForbidden, http.StatusTooManyRequests:
		return Update{}, errors.New("GitHub could not accept the update request. Try again later.")
	case http.StatusOK:
	default:
		return Update{}, errors.New("GitHub could not provide update information. Try again later.")
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxReleaseResponse+1))
	if err != nil || len(body) > maxReleaseResponse {
		return Update{}, errors.New("Could not read update information from GitHub.")
	}
	var release githubRelease
	if err := json.Unmarshal(body, &release); err != nil {
		return Update{}, errors.New("Could not read update information from GitHub.")
	}
	if release.Draft || release.Prerelease {
		return Update{Status: "no-release"}, nil
	}
	current, currentOK := versionNumbers("v" + currentVersion)
	latest, latestOK := versionNumbers(release.Tag)
	if !currentOK || !latestOK {
		return Update{}, errors.New("Could not compare MAImg release versions.")
	}
	if slices.Compare(latest[:], current[:]) <= 0 {
		return Update{Status: "current", Tag: release.Tag}, nil
	}
	update := Update{Status: "available", Tag: release.Tag, Downloads: []string{}}
	for _, asset := range release.Assets {
		if asset.State == "uploaded" && asset.Size > 0 && compatibleAsset(asset.Name, goos, goarch) {
			update.Downloads = append(update.Downloads, asset.Name)
		}
	}
	slices.Sort(update.Downloads)
	return update, nil
}

func versionNumbers(tag string) ([3]uint64, bool) {
	var version [3]uint64
	parts := releaseVersion.FindStringSubmatch(tag)
	if parts == nil {
		return version, false
	}
	for i, part := range parts[1:] {
		number, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return version, false
		}
		version[i] = number
	}
	return version, true
}

func compatibleAsset(filename, goos, goarch string) bool {
	name := strings.ToLower(filename)
	if !releaseFilename.MatchString(name) {
		return false
	}
	parts := filenameParts.Split(strings.ReplaceAll(name, "x86_64", "amd64"), -1)
	matchingArch := goarch == "amd64" && slices.Contains(parts, "amd64") ||
		goarch == "arm64" && (slices.Contains(parts, "arm64") || slices.Contains(parts, "aarch64"))
	if goos == "darwin" && slices.Contains(parts, "universal") && strings.HasSuffix(name, ".dmg") {
		return goarch == "amd64" || goarch == "arm64"
	}
	if !matchingArch {
		return false
	}
	switch goos {
	case "windows":
		return slices.Contains(parts, "windows") && (strings.HasSuffix(name, ".exe") || strings.HasSuffix(name, ".zip"))
	case "darwin":
		return slices.Contains(parts, "macos") && (strings.HasSuffix(name, ".dmg") || strings.HasSuffix(name, ".zip"))
	case "linux":
		if strings.HasSuffix(name, ".tar.gz") {
			return slices.Contains(parts, "linux") || slices.Contains(parts, "arch")
		}
		return strings.HasSuffix(name, ".appimage") || strings.HasSuffix(name, ".deb") || strings.HasSuffix(name, ".rpm") ||
			strings.HasSuffix(name, ".pkg.tar.zst") || strings.HasSuffix(name, ".flatpak")
	case "freebsd":
		return slices.Contains(parts, "freebsd") && (strings.HasSuffix(name, ".pkg") || strings.HasSuffix(name, ".tar.gz"))
	default:
		return false
	}
}

func (s *Service) OpenRelease(link ReleaseLink) error {
	if link.Tag == "" && link.Asset == "" {
		return s.host.OpenURL(releasesURL)
	}
	if _, ok := versionNumbers(link.Tag); !ok {
		return errors.New("Invalid release version.")
	}
	if link.Asset == "" {
		return s.host.OpenURL(releasesURL + "/tag/" + link.Tag)
	}
	if !compatibleAsset(link.Asset, runtime.GOOS, runtime.GOARCH) {
		return errors.New("Invalid download for this platform.")
	}
	return s.host.OpenURL(releasesURL + "/download/" + link.Tag + "/" + link.Asset)
}
