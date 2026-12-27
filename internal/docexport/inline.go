package docexport

import (
	"context"
	"encoding/base64"
	"fmt"
	"html"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

var imageMIME = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".avif": "image/avif",
	".svg":  "image/svg+xml",
}

var imgSrcRe = regexp.MustCompile(`(<img\b[^>]*?\ssrc=")([^"]*)(")`)

// styleHeader writes css into a <style> block pandoc can include under
// --sandbox, which refuses to read --css files.
func styleHeader(tmpDir, cssPath string) (string, error) {
	css, err := os.ReadFile(cssPath)
	if err != nil {
		return "", fmt.Errorf("read theme css: %w", err)
	}
	header := filepath.Join(tmpDir, "theme-header.html")
	body := "<style>\n" + strings.ReplaceAll(string(css), "</", "<\\/") + "\n</style>\n"
	if err := os.WriteFile(header, []byte(body), 0o644); err != nil {
		return "", fmt.Errorf("write theme header: %w", err)
	}
	return header, nil
}

// inlineImages replaces relative <img> sources with data URIs read through
// the provider, so only knowledge-base files with an image extension end up
// embedded. Anything else (absolute paths, other schemes, missing files) is
// left as a plain reference.
func inlineImages(ctx context.Context, provider FileProvider, inputPath string, doc []byte) []byte {
	baseDir := ""
	if inputPath != "" && path.Ext(inputPath) != "" {
		baseDir = path.Dir(inputPath)
	} else {
		baseDir = inputPath
	}
	return imgSrcRe.ReplaceAllFunc(doc, func(m []byte) []byte {
		parts := imgSrcRe.FindSubmatch(m)
		src := html.UnescapeString(string(parts[2]))
		if src == "" || strings.HasPrefix(src, "/") || strings.Contains(src, ":") {
			return m
		}
		if u, err := url.PathUnescape(src); err == nil {
			src = u
		}
		mime, ok := imageMIME[strings.ToLower(path.Ext(src))]
		if !ok {
			return m
		}
		for _, candidate := range []string{path.Join(baseDir, src), path.Clean(src)} {
			data, err := provider.ReadFile(ctx, candidate)
			if err != nil {
				continue
			}
			uri := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
			return append(append(append([]byte{}, parts[1]...), uri...), parts[3]...)
		}
		return m
	})
}
