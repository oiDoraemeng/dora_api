package apicompat

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMediaDataURI(t *testing.T) {
	for _, tc := range []struct{ name, data, want string }{
		{"raw", "aGVsbG8=", "data:image/png;base64,aGVsbG8="},
		{"existing", "data:image/jpeg;base64,aGVsbG8=", "data:image/jpeg;base64,aGVsbG8="},
		{"duplicate", "data:image/png;base64,data:image/png;base64,aGVsbG8=", "data:image/png;base64,aGVsbG8="},
		{"pdf", "data:application/pdf;base64,JVBERi0xLjQK", "data:application/pdf;base64,JVBERi0xLjQK"},
		{"invalid nested", "data:image/png;base64,data:broken", "data:image/png;base64,data:broken"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, Base64DataURI(tc.data, "image/png"))
			require.Equal(t, tc.want, anthropicImageToDataURI(&AnthropicImageSource{Data: tc.data, MediaType: "image/png"}))
			require.Equal(t, tc.want, NormalizeMediaDataURI(tc.want))
		})
	}
	require.Empty(t, anthropicImageToDataURI(nil))
	require.Equal(t, "https://example.com/image.png", NormalizeMediaDataURI("https://example.com/image.png"))
}

func TestMediaDataURIResponsesToAnthropicPDF(t *testing.T) {
	for _, data := range []string{"JVBERi0xLjQK", "data:application/pdf;base64,JVBERi0xLjQK", "data:application/pdf;base64,data:application/pdf;base64,JVBERi0xLjQK"} {
		content, err := json.Marshal([]ResponsesContentPart{{Type: "input_file", Filename: "a.pdf", FileData: data}, {Type: "input_text", Text: "Read this PDF"}})
		require.NoError(t, err)
		input, err := json.Marshal([]ResponsesInputItem{{Type: "message", Role: "user", Content: content}})
		require.NoError(t, err)
		converted, err := ResponsesToAnthropicRequest(&ResponsesRequest{Model: "claude-sonnet-4-6", Input: input})
		require.NoError(t, err)
		require.Len(t, converted.Messages, 1)
		var blocks []AnthropicContentBlock
		require.NoError(t, json.Unmarshal(converted.Messages[0].Content, &blocks))
		require.Len(t, blocks, 2, "PDF must survive conversion alongside the prompt")
		require.Equal(t, "document", blocks[0].Type)
		require.Equal(t, "application/pdf", blocks[0].Source.MediaType)
		require.Equal(t, "JVBERi0xLjQK", blocks[0].Source.Data)
		require.Equal(t, "Read this PDF", blocks[1].Text)
	}
}
