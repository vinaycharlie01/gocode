// Package uri is the serialized form of upstream's URI (UriComponents with
// the $mid marker), as it crosses the extension host protocol.
//
// Upstream: src/vs/base/common/uri.ts at 1.151.0 (URI.file, toJSON).
package uri

import "path/filepath"

// URI is a serialized URI. Empty optional parts are left out, as
// URI.toJSON leaves them out.
type URI struct {
	Mid       int    `json:"$mid"`
	Scheme    string `json:"scheme"`
	Authority string `json:"authority,omitempty"`
	Path      string `json:"path"`
	Query     string `json:"query,omitempty"`
	Fragment  string `json:"fragment,omitempty"`
}

// MarshalledURI is $mid's value for a URI (marshallingIds.ts MarshalledId.Uri).
const MarshalledURI = 1

// File is URI.file for an absolute OS path: separators become slashes and
// the path gets a leading slash (a Windows drive path C:/x becomes /C:/x).
// UNC paths (\\server\share) are not handled yet.
func File(path string) URI {
	p := filepath.ToSlash(path)
	if p == "" || p[0] != '/' {
		p = "/" + p
	}
	return URI{Mid: MarshalledURI, Scheme: "file", Path: p}
}
