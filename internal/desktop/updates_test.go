package desktop

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

type updateTransport func(*http.Request) (*http.Response, error)

func (transport updateTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestCheckForUpdates(t *testing.T) {
	const published = `{"tag_name":"v0.10.0","assets":[{"name":"MAImg-linux-x86_64.AppImage","state":"uploaded","size":123},{"name":"MAImg-windows-amd64-setup.exe","state":"uploaded","size":456},{"name":"MAImg-linux-amd64.tar.gz","state":"new","size":0}]}`
	for _, tc := range []struct {
		name, current, payload string
		code                   int
		want                   Update
		wantError              bool
	}{
		{"newer", "0.9.0", published, 200, Update{Status: "available", Tag: "v0.10.0", Downloads: []string{"MAImg-linux-x86_64.AppImage"}}, false},
		{"older", "0.11.0", published, 200, Update{Status: "current", Tag: "v0.10.0"}, false},
		{"current", "0.10.0", published, 200, Update{Status: "current", Tag: "v0.10.0"}, false},
		{"no compatible assets", "0.9.0", `{"tag_name":"v0.10.0"}`, 200, Update{Status: "available", Tag: "v0.10.0", Downloads: []string{}}, false},
		{"not published", "0.9.0", "", 404, Update{Status: "no-release"}, false},
		{"prerelease", "0.9.0", `{"tag_name":"v0.10.0-rc.1","prerelease":true}`, 200, Update{Status: "no-release"}, false},
		{"rate limited", "0.9.0", "", 429, Update{}, true},
		{"invalid tag", "0.9.0", `{"tag_name":"v0.10"}`, 200, Update{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{Transport: updateTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != latestReleaseAPI || r.Method != http.MethodGet || r.Header.Get("Authorization") != "" {
					t.Error("expected an unauthenticated GET to MAImg's GitHub Releases endpoint")
				}
				return &http.Response{StatusCode: tc.code, Body: io.NopCloser(strings.NewReader(tc.payload))}, nil
			})}
			got, err := checkForUpdates(context.Background(), client, tc.current, "linux", "amd64")
			if (err != nil) != tc.wantError || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, %v; want %+v, error=%v", got, err, tc.want, tc.wantError)
			}
		})
	}
}

func TestCompatibleAsset(t *testing.T) {
	for _, tc := range []struct {
		name, goos, goarch string
		want               bool
	}{
		{"MAImg-windows-arm64-setup.exe", "windows", "arm64", true},
		{"MAImg-macos-universal.dmg", "darwin", "amd64", true},
		{"MAImg-macos-arm64.zip", "darwin", "amd64", false},
		{"maiimg_0.2.0_arm64.deb", "linux", "arm64", true},
		{"maiimg-0.2.0-1.x86_64.rpm", "linux", "amd64", true},
		{"MAImg-linux-aarch64.tar.gz", "linux", "arm64", true},
		{"maiimg-0.2.0-1-x86_64.pkg.tar.zst", "linux", "amd64", true},
		{"MAImg-linux-aarch64.flatpak", "linux", "arm64", true},
		{"MAImg-freebsd-amd64.pkg", "freebsd", "amd64", true},
		{"MAImg-freebsd-amd64.tar.gz", "linux", "amd64", false},
		{"MAImg-amd64/../../release.deb", "linux", "amd64", false},
		{"MAImg-amd64.deb?redirect=elsewhere", "linux", "amd64", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if compatibleAsset(tc.name, tc.goos, tc.goarch) != tc.want {
				t.Fatalf("expected compatibility to be %v for %s/%s", tc.want, tc.goos, tc.goarch)
			}
		})
	}
}
