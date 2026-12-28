//go:build linux

package main

// Builder mode: download the latest osrs-go-server source snapshot from
// GitHub, build the server with the Go toolchain packed into the
// builder image (/usr/local/go), sync its definitions into /osrs,
// and run the freshly built binary. Any failure falls back to the
// prebuilt /bin/server baked into the image, so a builder image
// with no network still boots a working (older) server.
//
// There is no git in the image: "pull latest" is a branch tarball
// from codeload.github.com (see Config.sourceTarballURL).

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The toolchain ships as /usr/local/go.tar.gz (u-root -files packs
// single files, not directory trees) and is extracted on first
// boot into the builder work root, where a persist disk keeps it
// across reboots.
const goTarball = "/usr/local/go.tar.gz"

// ensureToolchain returns the go binary path, extracting the packed
// toolchain tarball into workRoot/goroot if needed.
func ensureToolchain(workRoot string) (string, error) {
	extracted := filepath.Join(workRoot, "goroot", "bin", "go")
	if _, err := os.Stat(extracted); err == nil {
		return extracted, nil
	}
	if _, err := os.Stat("/usr/local/go/bin/go"); err == nil {
		return "/usr/local/go/bin/go", nil
	}
	f, err := os.Open(goTarball)
	if err != nil {
		return "", fmt.Errorf("no Go toolchain (%s missing; runner image?): %w", goTarball, err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", fmt.Errorf("toolchain gzip: %w", err)
	}
	dest := filepath.Join(workRoot, "goroot")
	if err := os.RemoveAll(dest); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", err
	}
	log.Printf("builder: extracting Go toolchain to %s", dest)
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("toolchain tar: %w", err)
		}
		_, rel, ok := strings.Cut(hdr.Name, "/") // strip "go/"
		if !ok || rel == "" {
			continue
		}
		target := filepath.Join(dest, rel)
		if !strings.HasPrefix(target, dest+string(os.PathSeparator)) {
			return "", fmt.Errorf("toolchain tar: unsafe path %q", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return "", err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return "", err
			}
			mode := os.FileMode(hdr.Mode).Perm()
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return "", err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return "", err
			}
			if err := out.Close(); err != nil {
				return "", err
			}
		case tar.TypeSymlink:
			_ = os.MkdirAll(filepath.Dir(target), 0o755)
			_ = os.Remove(target)
			_ = os.Symlink(hdr.Linkname, target)
		}
	}
	if _, err := os.Stat(extracted); err != nil {
		return "", fmt.Errorf("toolchain extracted but %s missing: %w", extracted, err)
	}
	return extracted, nil
}

// buildLatest returns the path of a freshly built server binary.
// workRoot is where source, caches, and the built binary live
// (/persist when available, so the Go build cache and module cache
// survive reboots and rebuilds are incremental).
func buildLatest(cfg Config, workRoot string) (string, error) {
	goBin, err := ensureToolchain(workRoot)
	if err != nil {
		return "", err
	}
	version := exec.Command(goBin, "version")
	version.Stdout, version.Stderr = os.Stdout, os.Stderr
	_ = version.Run()

	srcDir := filepath.Join(workRoot, "src")
	if err := downloadSource(cfg, srcDir); err != nil {
		return "", err
	}
	if err := syncDefinitions(srcDir); err != nil {
		return "", fmt.Errorf("syncing definitions: %w", err)
	}

	out := filepath.Join(workRoot, "server-built")
	log.Printf("builder: compiling %s (this takes a while on first boot)", cfg.Repo)
	build := exec.Command(goBin, "build", "-trimpath", "-ldflags=-s -w",
		"-o", out, "./cmd/server")
	build.Dir = srcDir
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	build.Env = []string{
		"PATH=" + filepath.Dir(goBin) + ":/bbin:/bin",
		"HOME=" + workRoot,
		"GOROOT=" + filepath.Dir(filepath.Dir(goBin)),
		"GOCACHE=" + filepath.Join(workRoot, "gocache"),
		"GOPATH=" + filepath.Join(workRoot, "gopath"),
		"GOTMPDIR=" + filepath.Join(workRoot, "gotmp"),
		"CGO_ENABLED=0",
		"GOFLAGS=-buildvcs=false",
		"SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt",
	}
	for _, dir := range []string{"gocache", "gopath", "gotmp"} {
		_ = os.MkdirAll(filepath.Join(workRoot, dir), 0o755)
	}
	start := time.Now()
	if err := build.Run(); err != nil {
		return "", fmt.Errorf("go build: %w", err)
	}
	log.Printf("builder: built %s in %s", out, time.Since(start).Round(time.Second))
	return out, nil
}

// downloadSource fetches the branch tarball and extracts it into
// srcDir (replacing any previous tree), stripping the tarball's
// single top-level directory.
func downloadSource(cfg Config, srcDir string) error {
	url := cfg.sourceTarballURL()
	log.Printf("builder: downloading %s", url)
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("downloading source: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("downloading source: %s", resp.Status)
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		return fmt.Errorf("source gzip: %w", err)
	}
	if err := os.RemoveAll(srcDir); err != nil {
		return err
	}
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	files := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("source tar: %w", err)
		}
		// Strip the top-level "<repo>-<branch>/" component.
		_, rel, ok := strings.Cut(hdr.Name, "/")
		if !ok || rel == "" {
			continue
		}
		target := filepath.Join(srcDir, rel)
		if !strings.HasPrefix(target, srcDir+string(os.PathSeparator)) {
			return fmt.Errorf("source tar: unsafe path %q", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
			files++
		}
		// Symlinks/hardlinks in the repo tarball are skipped: the
		// server build does not need them.
	}
	if files == 0 {
		return fmt.Errorf("source tarball contained no files")
	}
	log.Printf("builder: extracted %d files to %s", files, srcDir)
	return nil
}

// syncDefinitions copies target.txt and data/definitions from the
// downloaded source into the server root, so the freshly built
// binary runs against matching definitions. The operator's token
// and local overrides are never touched.
func syncDefinitions(srcDir string) error {
	if body, err := os.ReadFile(filepath.Join(srcDir, "target.txt")); err == nil {
		if err := os.WriteFile(filepath.Join(serverRoot, "target.txt"), body, 0o644); err != nil {
			return err
		}
	}
	srcDefs := filepath.Join(srcDir, "data", "definitions")
	dstDefs := filepath.Join(serverRoot, "data", "definitions")
	entries, err := os.ReadDir(srcDefs)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dstDefs, 0o755); err != nil {
		return err
	}
	keep := map[string]bool{"world-admin.token": true, "world.local.json": true}
	fresh := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || keep[e.Name()] {
			continue
		}
		body, err := os.ReadFile(filepath.Join(srcDefs, e.Name()))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dstDefs, e.Name()), body, 0o644); err != nil {
			return err
		}
		fresh[e.Name()] = true
	}
	// Drop definitions the new source no longer ships.
	if old, err := os.ReadDir(dstDefs); err == nil {
		for _, e := range old {
			if !e.IsDir() && !fresh[e.Name()] && !keep[e.Name()] {
				_ = os.Remove(filepath.Join(dstDefs, e.Name()))
			}
		}
	}
	return nil
}
