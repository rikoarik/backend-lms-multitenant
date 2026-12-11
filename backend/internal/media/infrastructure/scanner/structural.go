// Package scanner performs the provisional structural safety check for
// uploaded objects. It validates magic bytes against the declared MIME type and
// rejects executable payloads. A real malware engine is not bundled (ADR-005):
// the port is the seam where an antivirus adapter must be added before launch.
package scanner

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"

	mediaApp "github.com/dexotic/dexotic-lms/backend/internal/media/application"
)

// Structural checks file signatures. It never executes the object.
type Structural struct{}

func NewStructural() *Structural { return &Structural{} }

var dangerousMagic = [][]byte{
	{0x7f, 'E', 'L', 'F'},           // ELF
	{'M', 'Z'},                      // PE/DOS
	{0xca, 0xfe, 0xba, 0xbe},        // Mach-O fat
	{0xcf, 0xfa, 0xed, 0xfe},        // Mach-O 64 BE
	{0xce, 0xfa, 0xed, 0xfe},        // Mach-O 32
	{'#', '!', '/', 'b', 'i', 'n'},  // shell shebang
}

// Scan returns mediaApp.ErrQuarantined when the object is unsafe.
func (s *Structural) Scan(ctx context.Context, path, declaredMime string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	head := make([]byte, 512)
	n, readErr := io.ReadFull(f, head)
	if readErr != nil && readErr != io.ErrUnexpectedEOF && readErr != io.EOF {
		return readErr
	}
	head = head[:n]
	if len(head) == 0 {
		return mediaApp.ErrQuarantined
	}
	for _, magic := range dangerousMagic {
		if len(head) >= len(magic) && string(head[:len(magic)]) == string(magic) {
			return mediaApp.ErrQuarantined
		}
	}

	declared := strings.ToLower(strings.TrimSpace(declaredMime))
	sniffed := strings.ToLower(strings.TrimSpace(http.DetectContentType(head)))
	if declared == "application/pdf" {
		if !strings.HasPrefix(string(head), "%PDF-") {
			return mediaApp.ErrQuarantined
		}
		return nil
	}
	if !compatible(declared, sniffed) {
		return mediaApp.ErrQuarantined
	}
	return nil
}

// compatible tolerates the mp4 family where audio and video share a container
// signature, and webm audio/video which share EBML.
func compatible(declared, sniffed string) bool {
	if sniffed == declared {
		return true
	}
	if strings.HasPrefix(sniffed, declared+";") || strings.HasPrefix(declared, sniffed) {
		return true
	}
	mp4 := func(v string) bool { return v == "video/mp4" || v == "audio/mp4" }
	if mp4(declared) && mp4(sniffed) {
		return true
	}
	if (declared == "video/webm" || declared == "audio/webm") && strings.HasPrefix(sniffed, "video/webm") {
		return true
	}
	return false
}
