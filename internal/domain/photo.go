package domain

import "bytes"

const (
	ContentTypeJPEG = "image/jpeg"
	ContentTypePNG  = "image/png"
)

var (
	jpegMagic = []byte{0xFF, 0xD8, 0xFF}
	pngMagic  = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}
)

func DetectImageType(data []byte) string {
	switch {
	case bytes.HasPrefix(data, jpegMagic):
		return ContentTypeJPEG
	case bytes.HasPrefix(data, pngMagic):
		return ContentTypePNG
	}
	return ""
}
