package worldadmin

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"osrs-go-server/internal/plugins"
)

// Plugin zip import/install/delete: port of PluginZip.WorldAdmin.js.
// A package is exactly plugin.json + <Name>.plugin.js. Go never
// executes imported JS (compile-time plugins; deviation named in
// PHASE76_PLAN.md): packages are stored under the imported directory
// and catalogued as awaitingLoad. Entry names must match exactly,
// which is also the zip-slip guard: no path separators, no "..",
// no directories, no symlinks (archive/zip entries are only ever
// read into memory and written under names derived from the
// validated manifest, never from entry names).

const maxPluginFileBytes = 1024 * 1024

var (
	packageIDPattern      = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	packageNamePattern    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,63}$`)
	packageVersionPattern = regexp.MustCompile(`^\d{1,6}\.\d{1,6}\.\d{1,6}$`)
)

const releasesBase = "https://github.com/RSPSApp/tsps-plugins/releases/download"

type pluginManifest struct {
	Format      int    `json:"format"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
}

type pluginRelease struct {
	Manifest pluginManifest
	File     string
	Source   string
}

func parseManifest(text string) (pluginManifest, error) {
	var manifest pluginManifest
	dec := json.NewDecoder(strings.NewReader(text))
	if err := dec.Decode(&manifest); err != nil {
		return manifest, fmt.Errorf("invalid plugin manifest")
	}
	if manifest.Format != 1 ||
		!packageIDPattern.MatchString(manifest.ID) ||
		!packageNamePattern.MatchString(manifest.Name) ||
		!packageVersionPattern.MatchString(manifest.Version) ||
		len(manifest.Description) > 500 {
		return manifest, fmt.Errorf("invalid plugin manifest")
	}
	return manifest, nil
}

// readZipEntry reads one entry with upstream's limits: regular
// file, stored/deflate, unencrypted, 1..1MiB, valid UTF-8. The zip
// reader verifies the CRC on read.
func readZipEntry(entry *zip.File) (string, error) {
	if entry.FileInfo().IsDir() || entry.Flags&0x1 != 0 ||
		(entry.Method != zip.Store && entry.Method != zip.Deflate) ||
		entry.UncompressedSize64 < 1 || entry.UncompressedSize64 > maxPluginFileBytes {
		return "", fmt.Errorf("unsupported ZIP entry")
	}
	rc, err := entry.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxPluginFileBytes+1))
	if err != nil {
		return "", err
	}
	if uint64(len(data)) != entry.UncompressedSize64 || !utf8.Valid(data) {
		return "", fmt.Errorf("damaged ZIP entry")
	}
	return string(data), nil
}

var errInvalidPluginZip = &httpError{status: 400, message: "Invalid plugin ZIP. Include plugin.json and its matching .plugin.js file."}

// readPluginZip validates an uploaded package body.
func readPluginZip(body []byte) (pluginRelease, error) {
	reader, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil || len(reader.File) != 2 {
		return pluginRelease{}, errInvalidPluginZip
	}
	var manifestEntry, sourceEntry *zip.File
	for _, entry := range reader.File {
		if entry.Name == "plugin.json" {
			manifestEntry = entry
		}
	}
	if manifestEntry == nil {
		return pluginRelease{}, errInvalidPluginZip
	}
	manifestText, err := readZipEntry(manifestEntry)
	if err != nil {
		return pluginRelease{}, errInvalidPluginZip
	}
	manifest, err := parseManifest(manifestText)
	if err != nil {
		return pluginRelease{}, errInvalidPluginZip
	}
	file := manifest.Name + ".plugin.js"
	for _, entry := range reader.File {
		if entry.Name == file {
			sourceEntry = entry
		}
	}
	if sourceEntry == nil {
		return pluginRelease{}, errInvalidPluginZip
	}
	source, err := readZipEntry(sourceEntry)
	if err != nil {
		return pluginRelease{}, errInvalidPluginZip
	}
	// Deviation: upstream syntax-checks the JS with vm.Script; Go
	// has no JS parser in the standard library and never executes
	// the source, so it is stored as written.
	return pluginRelease{Manifest: manifest, File: file, Source: source}, nil
}

// downloadPluginRelease fetches a release zip from GitHub with
// upstream's redirect discipline: manual redirect only to
// release-assets.githubusercontent.com, 15s timeout, ≤1MiB.
func downloadPluginRelease(packageID, version string) (pluginRelease, error) {
	if !packageIDPattern.MatchString(packageID) || !packageVersionPattern.MatchString(version) {
		return pluginRelease{}, &httpError{status: 400, message: "Invalid plugin package ID or version."}
	}
	releaseURL := fmt.Sprintf("%s/%s-v%s/%s-%s.zip", releasesBase, packageID, version, packageID, version)
	body, err := fetchReleaseZip(releaseURL)
	if err != nil {
		return pluginRelease{}, &httpError{status: 502, message: "Could not download the plugin ZIP from GitHub."}
	}
	release, err := readPluginZip(body)
	if err != nil {
		return pluginRelease{}, err
	}
	if release.Manifest.ID != packageID || release.Manifest.Version != version {
		return pluginRelease{}, &httpError{status: 502, message: "The downloaded plugin does not match the requested release."}
	}
	return release, nil
}

func fetchReleaseZip(releaseURL string) ([]byte, error) {
	client := &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	response, err := client.Get(releaseURL)
	if err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusFound {
		location := response.Header.Get("Location")
		response.Body.Close()
		asset, err := parseReleaseAssetURL(location)
		if err != nil {
			return nil, err
		}
		response, err = client.Get(asset)
		if err != nil {
			return nil, err
		}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.ContentLength > maxBodyBytes {
		return nil, fmt.Errorf("invalid release response")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBodyBytes {
		return nil, fmt.Errorf("release exceeds the upload limit")
	}
	return body, nil
}

func parseReleaseAssetURL(location string) (string, error) {
	// Origin pin without importing net/url twice over: the URL must
	// be https on exactly the release-assets host, no userinfo.
	const prefix = "https://release-assets.githubusercontent.com/"
	if !strings.HasPrefix(location, prefix) || strings.Contains(location, "@") {
		return "", fmt.Errorf("unexpected release asset URL")
	}
	return location, nil
}

// savePluginZip stores a validated package under importedDir/<id>
// via a staging directory + rename. existingNames are the catalog
// plugin names/IDs a new package may not collide with.
func savePluginZip(importedDir string, release pluginRelease, existingNames []string) error {
	key := strings.ToLower(release.Manifest.Name)
	for _, name := range existingNames {
		if plugins.NormalizeName(name) == plugins.NormalizeName(key) {
			return &httpError{status: 409, message: "A plugin with that name is already installed."}
		}
	}
	if err := os.MkdirAll(importedDir, 0o755); err != nil {
		return err
	}
	if info, err := os.Lstat(importedDir); err != nil || !info.IsDir() {
		return fmt.Errorf("invalid imported plugin directory")
	}
	destination := filepath.Join(importedDir, release.Manifest.ID)
	if _, err := os.Lstat(destination); err == nil {
		return &httpError{status: 409, message: "That plugin package is already installed."}
	}
	staging, err := os.MkdirTemp(filepath.Dir(importedDir), ".plugin-upload-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	manifestJSON, err := json.Marshal(release.Manifest)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(staging, "plugin.json"), manifestJSON, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(staging, release.File), []byte(release.Source), 0o644); err != nil {
		return err
	}
	return os.Rename(staging, destination)
}

// deletePluginZip removes an installed package after validating its
// manifest id matches the requested package id.
func deletePluginZip(importedDir, packageID string) error {
	if !packageIDPattern.MatchString(packageID) {
		return &httpError{status: 400, message: "Invalid plugin package ID."}
	}
	missing := &httpError{status: 404, message: "Installed plugin package not found."}
	destination := filepath.Join(importedDir, packageID)
	manifestFile := filepath.Join(destination, "plugin.json")
	for _, path := range []string{importedDir, destination} {
		if info, err := os.Lstat(path); err != nil || !info.IsDir() {
			return missing
		}
	}
	if info, err := os.Lstat(manifestFile); err != nil || !info.Mode().IsRegular() {
		return missing
	}
	raw, err := os.ReadFile(manifestFile)
	if err != nil {
		return missing
	}
	manifest, err := parseManifest(string(raw))
	if err != nil || manifest.ID != packageID {
		return missing
	}
	return os.RemoveAll(destination)
}

// importedPlugins scans importedDir for installed packages, in
// directory order, skipping anything that does not validate as a
// package (upstream catalog likewise only surfaces valid imports).
func importedPlugins(importedDir string) []catalogEntry {
	entries, err := os.ReadDir(importedDir)
	if err != nil {
		return nil
	}
	var out []catalogEntry
	for _, entry := range entries {
		if !entry.IsDir() || !packageIDPattern.MatchString(entry.Name()) {
			continue
		}
		dir := filepath.Join(importedDir, entry.Name())
		raw, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
		if err != nil {
			continue
		}
		manifest, err := parseManifest(string(raw))
		if err != nil || manifest.ID != entry.Name() {
			continue
		}
		file := manifest.Name + ".plugin.js"
		if info, err := os.Lstat(filepath.Join(dir, file)); err != nil || !info.Mode().IsRegular() {
			continue
		}
		out = append(out, catalogEntry{
			Name:           manifest.Name,
			ID:             manifest.Name,
			Description:    manifest.Description,
			Area:           "imported",
			File:           "imported/" + manifest.ID + "/" + file,
			DefaultEnabled: true,
			Loaded:         false,
			AwaitingLoad:   true,
			PackageID:      manifest.ID,
		})
	}
	return out
}
