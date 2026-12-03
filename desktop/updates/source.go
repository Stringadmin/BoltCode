package updates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

const (
	releasePage = "https://github.com/Stringadmin/BoltCode/releases"
	releaseFeed = "https://api.github.com/repos/Stringadmin/BoltCode/releases?per_page=30"
	mirrorBase  = "https://ghfast.top/"
	packageMax  = 128 << 20
)

type asset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
	State  string `json:"state"`
}

type release struct {
	Tag        string  `json:"tag_name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []asset `json:"assets"`
}

type candidate struct {
	version string
	url     string
	asset   asset
	digest  [sha256.Size]byte
}

type source struct {
	client *http.Client
	feed   string
	mirror string
}

func githubSource() source {
	return source{
		feed:   releaseFeed,
		mirror: mirrorBase,
		client: &http.Client{
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 6 || req.URL.Scheme != "https" {
					return errors.New("更新链接重定向无效")
				}
				first, next := via[0].URL.Hostname(), req.URL.Hostname()
				if first == "api.github.com" && next != "api.github.com" {
					return errors.New("版本信息须来自 GitHub API")
				}
				if first == "github.com" && !slices.Contains([]string{"github.com", "release-assets.githubusercontent.com",
					"objects.githubusercontent.com", "github-releases.githubusercontent.com"}, next) {
					return errors.New("官方发布链接已离开 GitHub")
				}
				return nil
			},
			Timeout: 3 * time.Minute,
		},
	}
}

func version(value string) string {
	return "v" + strings.TrimPrefix(strings.TrimSpace(value), "v")
}

func (s source) check(ctx context.Context, current string, includePreview bool) (*candidate, error) {
	request, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	response, err := s.get(request, s.feed, "application/vnd.github+json")
	if err != nil {
		next, fallbackErr := s.checkAtom(ctx, current, includePreview)
		if fallbackErr != nil {
			return nil, fmt.Errorf("无法检查 GitHub 版本：%w", errors.Join(err, fallbackErr))
		}
		return next, nil
	}
	defer response.Body.Close()
	var releases []release
	if err := json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&releases); err != nil {
		return nil, fmt.Errorf("无法读取 GitHub 发布信息：%w", err)
	}
	var newest *release
	for i := range releases {
		entry := &releases[i]
		tag := version(entry.Tag)
		if !semver.IsValid(tag) || strings.Contains(tag, "+") || entry.Draft ||
			(!includePreview && (entry.Prerelease || semver.Prerelease(tag) != "")) {
			continue
		}
		name := packageName(tag)
		if !slices.ContainsFunc(entry.Assets, func(item asset) bool { return item.Name == name }) {
			continue
		}
		if newest == nil || semver.Compare(tag, version(newest.Tag)) > 0 {
			newest = entry
		}
	}
	if newest == nil || semver.Compare(version(newest.Tag), version(current)) <= 0 {
		return nil, nil
	}
	tag := version(newest.Tag)
	name := packageName(tag)
	for _, item := range newest.Assets {
		if item.Name != name || item.State != "uploaded" || item.Size <= 0 || item.Size > packageMax {
			continue
		}
		// Only the official public release archive is eligible for replacement.
		official := releasePage + "/download/" + newest.Tag + "/" + name
		if item.URL != official || !strings.HasPrefix(item.Digest, "sha256:") {
			continue
		}
		digest, err := hex.DecodeString(strings.TrimPrefix(item.Digest, "sha256:"))
		if err != nil || len(digest) != sha256.Size {
			continue
		}
		return &candidate{version: strings.TrimPrefix(tag, "v"), url: releasePage + "/tag/" + newest.Tag,
			asset: item, digest: [sha256.Size]byte(digest)}, nil
	}
	return nil, errors.New("此版本缺少可验证的 Windows 更新包")
}

func (s source) checkAtom(ctx context.Context, current string, includePreview bool) (*candidate, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	response, err := s.get(ctx, releasePage+".atom", "application/atom+xml")
	if err != nil {
		return nil, err
	}
	var feed struct {
		Entries []struct {
			Link struct {
				Href string `xml:"href,attr"`
			} `xml:"link"`
		} `xml:"entry"`
	}
	err = xml.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&feed)
	_ = response.Body.Close()
	if err != nil {
		return nil, err
	}
	const tagPrefix = releasePage + "/tag/"
	tags := []string{}
	for _, entry := range feed.Entries {
		rawTag, ok := strings.CutPrefix(entry.Link.Href, tagPrefix)
		tag := version(rawTag)
		if ok && (tag == rawTag || tag == "v"+rawTag) && semver.IsValid(tag) && !strings.Contains(tag, "+") &&
			(includePreview || semver.Prerelease(tag) == "") && semver.Compare(tag, version(current)) > 0 {
			tags = append(tags, rawTag)
		}
	}
	slices.SortFunc(tags, func(a, b string) int { return semver.Compare(version(b), version(a)) })
	for _, rawTag := range slices.Compact(tags) {
		root := releasePage + "/download/" + rawTag + "/"
		name := packageName(version(rawTag))
		digest, ok, err := s.officialChecksum(ctx, root+"SHA256SUMS.txt", name)
		if err != nil {
			return nil, err
		}
		if ok {
			return &candidate{version: strings.TrimPrefix(version(rawTag), "v"), url: tagPrefix + rawTag,
				asset: asset{Name: name, URL: root + name}, digest: digest}, nil
		}
	}
	return nil, nil
}

func (s source) officialChecksum(ctx context.Context, url, name string) ([sha256.Size]byte, bool, error) {
	var digest [sha256.Size]byte
	response, err := s.get(ctx, url, "text/plain")
	if err != nil {
		var status httpStatus
		if errors.As(err, &status) && status == http.StatusNotFound {
			return digest, false, nil
		}
		return digest, false, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, (64<<10)+1))
	if err != nil || len(body) > 64<<10 {
		return digest, false, errors.New("无法读取 GitHub SHA-256 校验文件")
	}
	found := false
	for _, line := range strings.Split(string(body), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || strings.TrimPrefix(fields[1], "*") != name {
			continue
		}
		hash, err := hex.DecodeString(fields[0])
		if found || err != nil || len(hash) != sha256.Size {
			return digest, false, errors.New("GitHub SHA-256 校验文件无效")
		}
		digest, found = [sha256.Size]byte(hash), true
	}
	return digest, found, nil
}

type httpStatus int

func (s httpStatus) Error() string { return fmt.Sprintf("HTTP %d", int(s)) }

func packageName(tag string) string {
	return "BoltCode-" + strings.TrimPrefix(tag, "v") + "-win-x64.zip"
}

func (s source) get(ctx context.Context, url, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "BoltCode-Desktop-Updater")
	response, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()
		return nil, httpStatus(response.StatusCode)
	}
	return response, nil
}
