
//go:build windows && embed_chromium

package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	_ "embed"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed chromium/chrome-win64.zip
var embeddedChromiumWin64Zip []byte

func unzipBytesToDir(zipBytes []byte, destDir string) error {
	r, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}

	for _, f := range r.File {
		name := f.Name
		if name == "" {
			continue
		}

		target := filepath.Clean(filepath.Join(destDir, filepath.FromSlash(name)))
		if target != destDir && !strings.HasPrefix(target, destDir+string(os.PathSeparator)) {
			return fmt.Errorf("非法压缩包路径：%s", name)
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}

		rc, err := f.Open()
		if err != nil {
			return err
		}

		tmp := target + ".tmp"
		w, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = rc.Close()
			return err
		}

		_, copyErr := io.Copy(w, rc)
		closeErr := w.Close()
		_ = rc.Close()
		if copyErr != nil {
			_ = os.Remove(tmp)
			return copyErr
		}
		if closeErr != nil {
			_ = os.Remove(tmp)
			return closeErr
		}

		_ = os.Remove(target)
		if err := os.Rename(tmp, target); err != nil {
			_ = os.Remove(tmp)
			return err
		}
	}

	return nil
}

func extractEmbeddedChromiumWin64() (string, error) {
	if len(embeddedChromiumWin64Zip) == 0 {
		return "", fmt.Errorf("未内置 Chromium 压缩包：请提供 chromium/chrome-win64.zip（并使用 -tags embed_chromium 构建）")
	}

	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}

	sum := sha256.Sum256(embeddedChromiumWin64Zip)
	ver := hex.EncodeToString(sum[:8])
	destDir := filepath.Join(cacheDir, "scrape", "chromium", ver)

	preferred := filepath.Join(destDir, "chrome-win64", "chrome.exe")
	if _, err := os.Stat(preferred); err == nil {
		return preferred, nil
	}

	if err := unzipBytesToDir(embeddedChromiumWin64Zip, destDir); err != nil {
		return "", err
	}

	if _, err := os.Stat(preferred); err == nil {
		return preferred, nil
	}

	var found string
	walkErr := filepath.WalkDir(destDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.EqualFold(d.Name(), "chrome.exe") {
			found = path
			return fs.SkipAll
		}
		return nil
	})
	if walkErr != nil {
		return "", walkErr
	}
	if found != "" {
		return found, nil
	}

	return "", fmt.Errorf("解压内置 Chromium 后仍未找到 chrome.exe")
}