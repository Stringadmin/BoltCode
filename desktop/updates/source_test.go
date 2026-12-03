package updates

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (fn transportFunc) RoundTrip(request *http.Request) (*http.Response, error) { return fn(request) }

func testResponse(data []byte) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(data)), ContentLength: int64(len(data))}
}

func fixtureRelease(tag string, data []byte) release {
	name := packageName(tag)
	digest := sha256.Sum256(data)
	return release{Tag: tag, Assets: []asset{{Name: name, URL: releasePage + "/download/" + tag + "/" + name,
		Digest: "sha256:" + hex.EncodeToString(digest[:]), Size: int64(len(data)), State: "uploaded"}}}
}

func TestReleaseChannelAndOfficialDigest(t *testing.T) {
	stable := fixtureRelease("v1.1.0", []byte("stable"))
	preview := fixtureRelease("v1.2.0-rc.10", []byte("preview"))
	preview.Prerelease = true
	feed := []release{fixtureRelease("v1.2.0-rc.9", []byte("older")), stable, preview,
		{Tag: "v9.0.0", Assets: []asset{{Name: "BoltCode-Android.apk"}}}}
	source := source{feed: releaseFeed, client: &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != releaseFeed {
			t.Fatalf("metadata was not requested from GitHub: %s", req.URL)
		}
		json, err := json.Marshal(feed)
		return testResponse(json), err
	})}}
	for _, tc := range []struct {
		current string
		preview bool
		want    string
	}{{"1.0.0", false, "1.1.0"}, {"1.2.0-rc.9", true, "1.2.0-rc.10"}, {"1.3.0", true, ""}} {
		found, err := source.check(context.Background(), tc.current, tc.preview)
		got := ""
		if found != nil {
			got = found.version
		}
		if got != tc.want || err != nil {
			t.Fatalf("version %q: got %q, %v; want %q", tc.current, got, err, tc.want)
		}
	}
	feed[2].Assets[0].Digest = ""
	if next, err := source.check(context.Background(), "1.0.0", true); next != nil || err == nil {
		t.Fatalf("package without a checksum was accepted: %+v, %v", next, err)
	}
}

func TestMirrorFallsBackToVerifiedOfficialPackage(t *testing.T) {
	original := []byte("authentic")
	tampered := []byte("modified!")
	match := fixtureRelease("v1.1.0", original)
	file := match.Assets[0]
	target := candidate{asset: file, digest: sha256.Sum256(original)}
	var requests []string
	src := source{mirror: mirrorBase, client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.URL.String())
		if r.URL.Hostname() == "ghfast.top" {
			return testResponse(tampered), nil
		}
		return testResponse(original), nil
	})}}
	dir := t.TempDir()
	var finalRoute string
	progress := func(route string, _, _ int64) { finalRoute = route }
	path, err := src.download(context.Background(), dir, target, true, progress)
	if err != nil || finalRoute != "github" || !slices.Equal(requests, []string{mirrorBase + file.URL, file.URL}) {
		t.Fatalf("mirror fallback failed: %v, %s, %v", requests, finalRoute, err)
	}
	stored, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(stored, original) {
		t.Fatalf("stored bytes are not the verified release: %q, %v", stored, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || filepath.Base(path) != entries[0].Name() {
		t.Fatalf("temporary mirror download leaked: %v, %v", entries, err)
	}
	if _, err := src.download(context.Background(), dir, target, false, progress); err != nil || finalRoute != "cache" || len(requests) != 2 {
		t.Fatalf("verified cache was not reused: %s, %v, %v", finalRoute, requests, err)
	}
}

func TestGitHubRateLimitUsesOfficialAtomAndChecksum(t *testing.T) {
	data := []byte("authentic")
	digest := sha256.Sum256(data)
	const tag = "v1.2.0-rc.10"
	name := packageName(tag)
	var requests []string
	src := source{feed: releaseFeed, mirror: mirrorBase, client: &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		url := req.URL.String()
		requests = append(requests, url)
		switch url {
		case releaseFeed:
			unavailable := testResponse(nil)
			unavailable.StatusCode = http.StatusForbidden
			return unavailable, nil
		case releasePage + ".atom":
			return testResponse([]byte(`<feed><entry><link href="` + releasePage + "/tag/" + tag + `"/></entry></feed>`)), nil
		case releasePage + "/download/" + tag + "/SHA256SUMS.txt":
			return testResponse([]byte(hex.EncodeToString(digest[:]) + "  " + name + "\n")), nil
		default:
			return testResponse(data), nil
		}
	})}}
	next, err := src.check(context.Background(), "1.2.0-rc.9", true)
	if err != nil || next == nil || next.digest != digest || next.asset.Size != 0 {
		t.Fatalf("official metadata fallback: %+v, %v", next, err)
	}
	if _, err := src.download(context.Background(), t.TempDir(), *next, true, func(string, int64, int64) {}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(requests, []string{releaseFeed, releasePage + ".atom",
		releasePage + "/download/" + tag + "/SHA256SUMS.txt", mirrorBase + releasePage + "/download/" + tag + "/" + name}) {
		t.Fatalf("unexpected fallback sources: %v", requests)
	}
}
