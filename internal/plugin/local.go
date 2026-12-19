package plugin

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The staging directory may already contain the next, unfinished build.
func archiveManifest(archive, id string) (Manifest, error) {
	f, err := os.Open(archive)
	if err != nil {
		return Manifest{}, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(io.LimitReader(f, packageLimit))
	if err != nil {
		return Manifest{}, err
	}
	defer gz.Close()
	tr := tar.NewReader(io.LimitReader(gz, 260<<20))
	for {
		h, err := tr.Next()
		if err != nil {
			return Manifest{}, fmt.Errorf("read manifest from %s: %w", archive, err)
		}
		if h.Typeflag == tar.TypeReg && h.Name == id+"/"+ManifestFilename {
			return readManifest(tr)
		}
	}
}

func LocalOffers(dir string) ([]Offer, error) {
	index, err := os.ReadFile(filepath.Join(dir, "built-plugins"))
	if os.IsNotExist(err) {
		return []Offer{}, nil
	}
	if err != nil {
		return nil, err
	}
	var offers []Offer
	for _, slug := range strings.Fields(string(index)) {
		if !pluginIDPattern.MatchString(slug) || strings.Contains(slug, ".") {
			return nil, fmt.Errorf("invalid local plugin slug %q", slug)
		}
		id := "org.bashes." + slug
		_, name := assetNames(slug)
		archive := filepath.Join(dir, name)
		m, err := archiveManifest(archive, id)
		if err != nil {
			return nil, err
		}
		if m.ID != id || !m.CompatibleWith(HostAPIVersion) {
			return nil, fmt.Errorf("incompatible local plugin %s", slug)
		}
		offers = append(offers, Offer{ID: id, Name: m.Name, Version: m.Version, localArchive: archive})
	}
	return offers, nil
}
