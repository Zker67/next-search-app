// Command build-cli compiles the command line with the version of mygo.json.
//
//	go run ./scripts/build-cli            the one that ships with the client, in resources/
//	go run ./scripts/build-cli -release   also the downloads for every system, in build/cli/
//
// mygo build runs the first by itself (buildCommand in mygo.json).
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var targets = []string{"windows/amd64", "windows/arm64", "darwin/arm64", "darwin/amd64", "linux/amd64", "linux/arm64"}

func main() {
	log.SetFlags(0)
	release := flag.Bool("release", false, "also build the downloads for every system")
	flag.Parse()
	raw, err := os.ReadFile("mygo.json")
	check(err)
	var app struct{ Version string }
	check(json.Unmarshal(raw, &app))

	check(compile(app.Version, "windows/amd64", filepath.Join("resources", "windows-amd64", "bin", "next-search.exe")))
	check(compile(app.Version, "darwin/amd64", filepath.Join("resources", "darwin-amd64", "bin", "next-search")))
	if !*release {
		return
	}
	out := filepath.Join("build", "cli")
	check(os.RemoveAll(out))
	check(os.MkdirAll(out, 0o755))
	sums := make([]string, len(targets))
	slots := make(chan struct{}, 3) // go build itself uses every core
	var wg sync.WaitGroup
	for i, target := range targets {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			name, sum, err := pack(app.Version, target, out)
			check(err)
			sums[i] = fmt.Sprintf("%x  %s\n", sum, name)
			log.Println(name)
		})
	}
	wg.Wait()
	check(os.WriteFile(filepath.Join(out, "next-search-cli-SHA256SUMS"), []byte(strings.Join(sums, "")), 0o644))
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func compile(version, target, file string) error {
	system, arch, _ := strings.Cut(target, "/")
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w -X main.version="+version, "-o", file, "./cmd/next-search")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+system, "GOARCH="+arch)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// pack writes the archive of one system and returns its name and SHA-256.
func pack(version, target, out string) (string, [32]byte, error) {
	folder := "next-search-cli-" + version + "-" + strings.ReplaceAll(target, "/", "-")
	program := "next-search"
	if strings.HasPrefix(target, "windows/") {
		program += ".exe"
	}
	dir, err := os.MkdirTemp("", "next-search-cli-")
	if err != nil {
		return "", [32]byte{}, err
	}
	defer os.RemoveAll(dir)
	built := filepath.Join(dir, program)
	if err := compile(version, target, built); err != nil {
		return "", [32]byte{}, fmt.Errorf("%s: %w", target, err)
	}

	var archive bytes.Buffer
	var add func(name string, mode os.FileMode, data []byte) error
	var finish func() error
	name := folder + ".tar.gz"
	if strings.HasSuffix(program, ".exe") {
		name = folder + ".zip"
		z := zip.NewWriter(&archive)
		add = func(name string, _ os.FileMode, data []byte) error {
			w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()})
			if err == nil {
				_, err = w.Write(data)
			}
			return err
		}
		finish = z.Close
	} else {
		g := gzip.NewWriter(&archive)
		t := tar.NewWriter(g)
		add = func(name string, mode os.FileMode, data []byte) error {
			err := t.WriteHeader(&tar.Header{Name: name, Mode: int64(mode), Size: int64(len(data)), ModTime: time.Now()})
			if err == nil {
				_, err = t.Write(data)
			}
			return err
		}
		finish = func() error {
			if err := t.Close(); err != nil {
				return err
			}
			return g.Close()
		}
	}
	for _, f := range []struct {
		name, from string
		mode       os.FileMode
	}{{program, built, 0o755}, {"LICENSE", "LICENSE", 0o644}} {
		data, err := os.ReadFile(f.from)
		if err == nil {
			err = add(folder+"/"+f.name, f.mode, data)
		}
		if err != nil {
			return "", [32]byte{}, err
		}
	}
	if err := finish(); err != nil {
		return "", [32]byte{}, err
	}
	return name, sha256.Sum256(archive.Bytes()), os.WriteFile(filepath.Join(out, name), archive.Bytes(), 0o644)
}
