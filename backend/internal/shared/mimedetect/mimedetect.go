// Package mimedetect centralizes content sniffing. Keeping the net/http
// dependency here keeps the media application layer transport-free while giving
// upload validation and the structural scanner the same signature detection.
package mimedetect

import "net/http"

// Detect returns the MIME type implied by the leading bytes of an object.
func Detect(head []byte) string { return http.DetectContentType(head) }
