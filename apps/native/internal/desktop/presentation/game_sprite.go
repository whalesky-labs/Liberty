package presentation

import (
	"io/fs"
	"strings"
)

// The game can read only flat, embedded work-art images.
func GameSprite(name string) ([]byte, error) {
	if !fs.ValidPath(name) || strings.Contains(name, "/") || !(strings.HasSuffix(name, ".png") || strings.HasSuffix(name, ".webp")) {
		return nil, fs.ErrNotExist
	}
	return workArtFiles.ReadFile("work-art/" + name)
}
