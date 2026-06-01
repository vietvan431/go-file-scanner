package main

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	chunkSize   = 128 * 1024       // 128KB
	maxFileSize = 50 * 1024 * 1024 // 50MB
)

type scanResult struct {
	path  string
	found bool
	err   error
}

func isHex(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	if err == nil {
		return true
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	return false
}

func scanDir(root string, jobs chan<- string) {
	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if !d.IsDir() {
			// check file size to skip large files
			info, err := d.Info()
			if err != nil {
				return err
			}
			if info.Size() == 0 || info.Size() > maxFileSize {
				return nil
			}
			absPath, err := filepath.Abs(path)
			if err != nil {
				return err
			}
			jobs <- absPath
		}
		return nil
	})
}

func scanFileStream(filePath string, pattern []byte) (bool, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return false, err
	}
	defer f.Close()

	overlap := max(0, len(pattern)-1)
	buffSize := max(chunkSize, len(pattern)) + overlap
	buf := make([]byte, buffSize)

	// Keep track of how many valid overlap bytes we have
	currentOverlap := 0

	for {
		n, err := f.Read(buf[currentOverlap:])
		if err != nil && err != io.EOF {
			return false, err
		}
		if n == 0 {
			break
		}

		totalBytes := currentOverlap + n
		if bytes.Contains(buf[:totalBytes], pattern) {
			return true, nil
		}

		// If we read enough bytes to have an overlap for the next chunk
		if totalBytes >= overlap {
			copy(buf[:overlap], buf[totalBytes-overlap:totalBytes])
			currentOverlap = overlap
		} else {
			currentOverlap = totalBytes
		}
	}
	return false, nil
}

func worker(pattern []byte, jobs <-chan string, results chan<- scanResult) {
	for filePath := range jobs {
		found, err := scanFileStream(filePath, pattern)
		results <- scanResult{path: filePath, found: found, err: err}
	}
}
