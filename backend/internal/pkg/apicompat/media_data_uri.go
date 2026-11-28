package apicompat

import "strings"

// Base64DataURI preserves an existing data URI instead of encoding its header
// as base64 data. No media decoding, fetching or re-encoding is performed.
func Base64DataURI(data, mediaType string) string {
	if strings.HasPrefix(strings.ToLower(data), "data:") {
		return NormalizeMediaDataURI(data)
	}
	return "data:" + mediaType + ";base64," + data
}

// NormalizeMediaDataURI removes accidentally repeated base64 URI wrappers.
// Only syntactically complete base64 headers are recognized; URLs and payload
// bytes are preserved. Bound the work for malformed, repeatedly nested input.
func NormalizeMediaDataURI(data string) string {
	for range 4 {
		payload, ok := base64URIData(data)
		if !ok {
			break
		}
		if _, nested := base64URIData(payload); !nested {
			break
		}
		data = payload
	}
	return data
}

func base64URIData(data string) (string, bool) {
	if len(data) < 5 || !strings.EqualFold(data[:5], "data:") {
		return "", false
	}
	// Headers are small; never scan an entire embedded file for a comma.
	headerEnd := strings.IndexByte(data[:min(len(data), 256)], ',')
	if headerEnd < 0 {
		return "", false
	}
	header := strings.ToLower(data[5:headerEnd])
	if !strings.Contains(header, "/") || !strings.HasSuffix(header, ";base64") {
		return "", false
	}
	return data[headerEnd+1:], true
}
