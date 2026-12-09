package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type releaseResponse func(*http.Request) (*http.Response, error)

func (response releaseResponse) RoundTrip(req *http.Request) (*http.Response, error) {
	return response(req)
}

func TestCheckRelease(t *testing.T) {
	for _, tc := range []struct {
		name, current, body, wantVersion string
		status                           int
		wantInstaller, wantError         bool
	}{
		{"new Windows installer", "0.8.02", `{"tag_name":"v0.8.1","assets":[{"name":"Then-0.8.1-windows-amd64-setup.exe","state":"uploaded","browser_download_url":"https://example.com/other.exe"}]}`, "0.8.1", 200, true, false},
		{"old interim tag", "0.8.1", `{"tag_name":"v0.8.02"}`, "", 200, false, false},
		{"equal", "0.8.1", `{"tag_name":"v0.8.1"}`, "", 200, false, false},
		{"notes only", "0.8.1", `{"tag_name":"v0.8.2","assets":[{"name":"Then-0.8.2-windows-amd64-setup.exe","state":"open"}]}`, "0.8.2", 200, false, false},
		{"prerelease", "0.8.1", `{"tag_name":"v0.9.0","prerelease":true}`, "", 200, false, true},
		{"invalid tag", "0.8.1", `{"tag_name":"v0.9.0/test"}`, "", 200, false, true},
		{"rate limited", "0.8.1", `{}`, "", 403, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{Transport: releaseResponse(func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodGet || req.URL.String() != latestReleaseAPI {
					t.Fatalf("unexpected release request: %s %s", req.Method, req.URL)
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			got, err := checkRelease(client, latestReleaseAPI, tc.current)
			if (err != nil) != tc.wantError || got.version != tc.wantVersion {
				t.Fatalf("checkRelease = %+v, %v", got, err)
			}
			wantURL := ""
			if tc.wantInstaller {
				wantURL = releasesURL + "/download/v0.8.1/Then-0.8.1-windows-amd64-setup.exe"
			}
			if got.installer != wantURL {
				t.Fatalf("installer = %q, want %q", got.installer, wantURL)
			}
		})
	}
}
