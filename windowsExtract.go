//go:build !embed_chromium

package main

import "fmt"

func extractEmbeddedChromiumWin64() (string, error) {
	return "", fmt.Errorf("未启用内置 Chromium：如需内置请在 Windows 构建时使用 -tags embed_chromium，并提供 chromium/chrome-win64.zip")
}