package service

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Normalize only protocol media fields, never user text, schema examples,
// tool arguments/results or encrypted history. No binary media processing.
func normalizeGatewayMediaCompatibility(body []byte, responses bool) ([]byte, error) {
	if !bytes.Contains(body, []byte("data:")) && !bytes.Contains(body, []byte("JVBERi0")) {
		return body, nil
	}
	path := "messages"
	if responses {
		path = "input"
	}
	input := gjson.GetBytes(body, path)
	if !input.IsArray() {
		return body, nil
	}
	out := body
	var updateErr error
	input.ForEach(func(index, item gjson.Result) bool {
		if kind := item.Get("type").String(); kind != "" && kind != "message" {
			return true
		}
		content := item.Get("content")
		if !content.IsArray() {
			return true
		}
		content.ForEach(func(partIndex, part gjson.Result) bool {
			field := ""
			isFile := false
			switch part.Get("type").String() {
			case "input_image":
				field = "image_url"
			case "image_url":
				field = "image_url.url"
			case "input_file":
				field, isFile = "file_data", true
			case "file":
				field, isFile = "file.file_data", true
			default:
				return true
			}
			raw := part.Get(field)
			if raw.Type != gjson.String {
				return true
			}
			data := raw.String()
			normalized := apicompat.NormalizeMediaDataURI(data)
			// A PDF header identifies the media without decoding a large file.
			// Some compatible providers reject bare base64 accepted by OpenAI.
			if isFile && strings.HasPrefix(normalized, "JVBERi0") {
				normalized = apicompat.Base64DataURI(normalized, "application/pdf")
			}
			if normalized != data {
				fieldPath := path + "." + strconv.FormatInt(index.Int(), 10) + ".content." + strconv.FormatInt(partIndex.Int(), 10) + "." + field
				out, updateErr = sjson.SetBytes(out, fieldPath, normalized)
			}
			return updateErr == nil
		})
		return updateErr == nil
	})
	return out, updateErr
}
