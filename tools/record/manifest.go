// File manifest.go keeps internal/testprog/MANIFEST.json, the list of the recorded files with the sha256 of each and the exact Go version
// that recorded it (BE-F4-007, ADR-0012 §4). Every write of the recorder goes through putRecorded, so the manifest is current after each
// file, even when a run stops early; check verifies the files against it (make record-check).

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"
)

// manifestPath is the manifest, relative to the module root, where the recorder runs.
const manifestPath = "internal/testprog/MANIFEST.json"

// manifestFile is one entry: the file (or, for an unavailable profile, the path it would have had), the program and the kind it came
// from, the exact Go version that recorded it, its sha256 and the date. Unavailable gives the reason when the Go build did not offer
// the profile (goroutineleak without the experiment, ADR-0008 §5); such an entry has no file to hash.
type manifestFile struct {
	File        string `json:"file"`
	Prog        string `json:"prog"`
	Kind        string `json:"kind"`
	Go          string `json:"go"`
	SHA256      string `json:"sha256"`
	Date        string `json:"date"`
	Unavailable string `json:"unavailable,omitempty"`
}

// manifestDoc is the content of MANIFEST.json.
type manifestDoc struct {
	Files []manifestFile `json:"files"`
}

// loadManifest returns the entries of the manifest, or none when the file does not exist yet.
func loadManifest() ([]manifestFile, error) {
	data, err := os.ReadFile(manifestPath)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var doc manifestDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", manifestPath, err)
	}
	return doc.Files, nil
}

// saveManifest writes the entries sorted by file, so that a run that records one sample changes only that sample's lines.
func saveManifest(files []manifestFile) error {
	sort.Slice(files, func(i, j int) bool { return files[i].File < files[j].File })
	data, err := json.MarshalIndent(manifestDoc{Files: files}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(manifestPath, append(data, '\n'), 0o644)
}

// upsert replaces the entry with the same file, or appends e when there is none.
func upsert(files []manifestFile, e manifestFile) []manifestFile {
	for i := range files {
		if files[i].File == e.File {
			files[i] = e
			return files
		}
	}
	return append(files, e)
}

// putRecorded writes data to path, and records it in the manifest as the file of prog and kind, recorded by the running Go build. The
// version is runtime.Version in full: a binary built with another toolchain than the one asked for records under its own version, and
// check and the tests refuse it when it is not a supported line.
func putRecorded(path string, data []byte, prog, kind string) error {
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	files, err := loadManifest()
	if err != nil {
		return err
	}
	files = upsert(files, manifestFile{
		File:   filepath.ToSlash(path),
		Prog:   prog,
		Kind:   kind,
		Go:     runtime.Version(),
		SHA256: hex.EncodeToString(sum[:]),
		Date:   time.Now().UTC().Format("2006-01-02"),
	})
	return saveManifest(files)
}

// putUnavailable records that the running Go build did not offer the profile kind of prog, with the reason, at the path it would have had.
func putUnavailable(path, prog, kind, reason string) error {
	files, err := loadManifest()
	if err != nil {
		return err
	}
	files = upsert(files, manifestFile{
		File:        filepath.ToSlash(path),
		Prog:        prog,
		Kind:        kind,
		Go:          runtime.Version(),
		Date:        time.Now().UTC().Format("2006-01-02"),
		Unavailable: reason,
	})
	return saveManifest(files)
}

// check reads the manifest and reports to w every file whose sha256 differs from the one recorded, or that is missing, and every
// entry whose exact version is not a go1.X.Y form. It returns an error when there is any problem (make record-check).
func check(w io.Writer) error {
	files, err := loadManifest()
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("%s: sem entradas; rode make record", manifestPath)
	}
	bad := 0
	for _, e := range files {
		if e.Unavailable != "" {
			continue
		}
		data, err := os.ReadFile(filepath.FromSlash(e.File))
		if err != nil {
			_, _ = fmt.Fprintf(w, "%s: %v\n", e.File, err)
			bad++
			continue
		}
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); got != e.SHA256 {
			_, _ = fmt.Fprintf(w, "%s: sha256 %s; o MANIFEST diz %s\n", e.File, got, e.SHA256)
			bad++
		}
	}
	if bad > 0 {
		return fmt.Errorf("%d arquivo(s) gravado(s) não conferem com %s", bad, manifestPath)
	}
	_, _ = fmt.Fprintf(w, "record-check: %d entradas conferidas\n", len(files))
	return nil
}
