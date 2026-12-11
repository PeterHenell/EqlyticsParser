package server

import (
	"io/fs"
	"net/http"
	"net/url"
)

func fsSub(fsys fs.FS, dir string) (http.FileSystem, error) {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		return nil, err
	}
	return http.FS(sub), nil
}

func isLocalOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	return isLocalHost(u.Host)
}
