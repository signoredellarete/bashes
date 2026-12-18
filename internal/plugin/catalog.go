package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const OfficialEditor = "org.bashes.editor"
const repo = "signoredellarete/bashes"
const api = "https://api.github.com/repos/" + repo
const packageLimit = 96 << 20

type Offer struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Version            string `json:"version"`
	url, digest, asset string
	zipped             bool
	localArchive       string
}

var network = &http.Client{Timeout: 90 * time.Second}

// Provision this public key in core before enabling stable plugin releases.
// Preview offers are separately scoped to a trusted desktop build's run.
//go:embed publisher.pub
var releasePublicKey string

// Only preview builds set this at link time. Stable builds always use main.
var previewBranch string

func fetch(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	res, err := network.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("plugin download: %s", res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("plugin download exceeds size limit")
	}
	return data, err
}
func jsonPage(ctx context.Context, url string, v any) error {
	b, e := fetch(ctx, url, 8<<20)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}

func assetNames(slug string) (artifact, archive string) {
	p := runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "darwin" {
		return "plugin-" + slug + "-macos-universal", "plugin-" + slug + "-darwin-universal.tar.gz"
	}
	artifact = "plugin-" + slug + "-" + p
	archive = artifact
	if runtime.GOOS == "linux" {
		if runtime.GOARCH == "amd64" {
			if webkit41 {
				artifact += "-webkit41"
			} else {
				artifact += "-webkit40"
			}
		}
		if webkit41 {
			archive += "-webkit2_41"
		}
	}
	return artifact, archive + ".tar.gz"
}
func validDigest(s string) bool {
	b, e := hex.DecodeString(strings.TrimPrefix(s, "sha256:"))
	return strings.HasPrefix(s, "sha256:") && e == nil && len(b) == 32
}

// Stable releases have numeric major.minor.patch tags. Do not select drafts,
// prereleases or a newer release targeting a different plugin API.
func newer(a, b string) bool {
	var av, bv [3]uint64
	parse := func(s string, v *[3]uint64) bool {
		parts := strings.Split(s, ".")
		if len(parts) != 3 {
			return false
		}
		for i, p := range parts {
			n, e := strconv.ParseUint(p, 10, 64)
			if e != nil || strconv.FormatUint(n, 10) != p {
				return false
			}
			v[i] = n
		}
		return true
	}
	if !parse(a, &av) {
		return false
	}
	if !parse(b, &bv) {
		return true
	}
	for i := range av {
		if av[i] != bv[i] {
			return av[i] > bv[i]
		}
	}
	return false
}
func Online(ctx context.Context, previewRun string) ([]Offer, error) {
	return online(ctx, previewRun, "")
}

// UpdateFor only resolves packages for the invoking plugin, not its peers.
func UpdateFor(ctx context.Context, id, installed, previewRun string) (string, error) {
	if !managedID(id) {
		return "", errors.New("invalid plugin id")
	}
	offers, err := online(ctx, previewRun, id)
	if err != nil {
		return "", err
	}
	for _, offer := range offers {
		if newer(offer.Version, installed) {
			return offer.Version, nil
		}
	}
	return "", nil
}

func online(ctx context.Context, previewRun, onlyID string) ([]Offer, error) {
	// Local builds use the installed inventory only, never GitHub offers.
	if previewRun == "local" {
		return []Offer{}, nil
	}
	ref := "main"
	if previewRun != "" && previewBranch != "" {
		ref = previewBranch
	}
	var index struct {
		Schema  int
		Plugins []catalogEntry
	}
	if err := jsonPage(ctx, "https://raw.githubusercontent.com/"+repo+"/"+ref+"/plugins/catalog.json", &index); err != nil {
		return nil, err
	}
	if index.Schema != 1 || len(index.Plugins) > 64 {
		return nil, errors.New("unsupported plugin catalog")
	}
	out := []Offer{}
	seen := map[string]bool{}
	for _, entry := range index.Plugins {
		if !pluginIDPattern.MatchString(entry.Slug) || strings.Contains(entry.Slug, ".") || entry.Name == "" || seen[entry.Slug] {
			return nil, errors.New("invalid plugin catalog entry")
		}
		seen[entry.Slug] = true
		if onlyID != "" && onlyID != "org.bashes."+entry.Slug {
			continue
		}
		run := previewRun
		if run != "" && entry.PreviewRun != "" {
			run = entry.PreviewRun
		}
		if run != "" && entry.Workflow != "" {
			if !pluginIDPattern.MatchString(entry.Workflow) {
				return nil, errors.New("invalid plugin workflow")
			}
			var runs struct {
				Runs []struct {
					ID  int64
					SHA string `json:"head_sha"`
				} `json:"workflow_runs"`
			}
			runsURL := api + "/actions/workflows/" + entry.Workflow + ".yml/runs?branch=" + url.QueryEscape(ref) + "&event=push&status=success&per_page=1"
			if err := jsonPage(ctx, runsURL, &runs); err != nil {
				return nil, err
			}
			if len(runs.Runs) == 0 {
				continue
			}
			run = strconv.FormatInt(runs.Runs[0].ID, 10)
			// A catalog bump may precede its successful build. Report the
			// version actually packaged by this run, not the pending one.
			var built struct{ ID, Version string }
			manifestURL := "https://raw.githubusercontent.com/" + repo + "/" + runs.Runs[0].SHA + "/plugins/" + entry.Slug + "/manifest.json"
			if err := jsonPage(ctx, manifestURL, &built); err != nil {
				return nil, err
			}
			if built.ID != "org.bashes."+entry.Slug || !newer(built.Version, "") {
				return nil, errors.New("invalid preview manifest")
			}
			entry.Version = built.Version
		}
		offers, err := entry.offers(ctx, run)
		if err != nil {
			return nil, err
		}
		out = append(out, offers...)
	}
	return out, nil
}

type catalogEntry struct{ Slug, Name, Version, PreviewRun, Workflow string }

func (entry catalogEntry) offers(ctx context.Context, previewRun string) ([]Offer, error) {
	artifact, archive := assetNames(entry.Slug)
	offer := Offer{ID: "org.bashes." + entry.Slug, Name: entry.Name, asset: archive}
	if previewRun != "" {
		if _, err := strconv.ParseUint(previewRun, 10, 64); err != nil {
			return nil, err
		}
		var page struct {
			Artifacts []struct {
				ID           int64
				Name, Digest string
				Expired      bool
			}
		}
		if err := jsonPage(ctx, api+"/actions/runs/"+previewRun+"/artifacts?per_page=100", &page); err != nil {
			return nil, err
		}
		for _, a := range page.Artifacts {
			if a.Name == artifact && !a.Expired && validDigest(a.Digest) {
				offer.Version = entry.Version
				offer.digest = a.Digest
				offer.zipped = true
				offer.url = fmt.Sprintf("https://nightly.link/%s/actions/artifacts/%d.zip", repo, a.ID)
				return []Offer{offer}, nil
			}
		}
		return nil, nil
	}
	for page := 1; ; page++ {
		var releases []struct {
			Tag               string `json:"tag_name"`
			Draft, Prerelease bool
			Assets            []struct{ Name, Digest string }
		}
		if err := jsonPage(ctx, fmt.Sprintf("%s/releases?per_page=100&page=%d", api, page), &releases); err != nil {
			return nil, err
		}
		for _, r := range releases {
			v, ok := strings.CutPrefix(r.Tag, entry.Slug+"-v")
			if !ok || r.Draft || r.Prerelease || !newer(v, offer.Version) {
				continue
			}
			name := fmt.Sprintf("plugin-api%d-%s", HostAPIVersion, strings.TrimPrefix(archive, "plugin-"))
			for _, a := range r.Assets {
				if a.Name == name && validDigest(a.Digest) {
					offer.Version = v
					offer.digest = a.Digest
					offer.url = "https://github.com/" + repo + "/releases/download/" + r.Tag + "/" + name
					break
				}
			}
		}
		if len(releases) < 100 {
			break
		}
	}
	if offer.Version == "" {
		return []Offer{}, nil
	}
	return []Offer{offer}, nil
}

func managedID(id string) bool {
	return strings.HasPrefix(id, "org.bashes.") && pluginIDPattern.MatchString(id)
}

func (o Offer) Download(ctx context.Context) ([]byte, error) {
	if o.localArchive != "" {
		f, err := os.Open(o.localArchive)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, packageLimit+1))
		if len(data) > packageLimit {
			return nil, errors.New("local plugin exceeds size limit")
		}
		return data, err
	}
	b, err := fetch(ctx, o.url, packageLimit)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("sha256:%x", sha256.Sum256(b)) != o.digest {
		return nil, errors.New("plugin package checksum mismatch")
	}
	if !o.zipped {
		key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(releasePublicKey))
		if err != nil || len(key) != ed25519.PublicKeySize {
			return nil, errors.New("no trusted plugin release key configured in this Bashes build")
		}
		sig, err := fetch(ctx, o.url+".sig", ed25519.SignatureSize)
		if err != nil {
			return nil, err
		}
		if !ed25519.Verify(key, b, sig) {
			return nil, errors.New("invalid plugin publisher signature")
		}
		return b, nil
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	if len(z.File) != 1 || z.File[0].Name != o.asset || z.File[0].UncompressedSize64 > packageLimit {
		return nil, errors.New("unexpected preview archive")
	}
	f, err := z.File[0].Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, packageLimit+1))
}
