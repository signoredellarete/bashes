package plugin

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LocalOffers reads the staging manifests for the last successful Podman build.
// Registry.Install checks the actual archive against the offer before installation.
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
		m, err := LoadManifest(filepath.Join(dir, slug+"-stage", id))
		if err != nil {
			return nil, err
		}
		if m.ID != id || !m.CompatibleWith(HostAPIVersion) {
			return nil, fmt.Errorf("incompatible local plugin %s", slug)
		}
		_, name := assetNames(slug)
		archive := filepath.Join(dir, name)
		if info, err := os.Stat(archive); err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("rebuild missing local package %s", name)
		}
		offers = append(offers, Offer{ID: id, Name: m.Name, Version: m.Version, localArchive: archive})
	}
	return offers, nil
}
