package run

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestChunkCut(t *testing.T) {
	tests := []struct {
		name  string
		chunk Chunk
		opts  GetChunkOptions
		want  Chunk
	}{
		{
			name: "cut nothing",
			chunk: Chunk{
				Data: []byte("\x02hello world\x03"),
			},
			want: Chunk{
				Data: []byte("\x02hello world\x03"),
			},
		},
		{
			name: "cut middle",
			chunk: Chunk{
				Data: []byte("\x02hello world\x03"),
			},
			opts: GetChunkOptions{Offset: 3, Limit: 4},
			want: Chunk{
				Data:   []byte("llo "),
				Offset: 3,
			},
		},
		{
			name: "sanitize excessive limit",
			chunk: Chunk{
				Data: []byte("\x02hello world\x03"),
			},
			opts: GetChunkOptions{Offset: 3, Limit: 99},
			want: Chunk{
				Data:   []byte("llo world\x03"),
				Offset: 3,
			},
		},
		{
			name: "handle excessive offset",
			chunk: Chunk{
				Data: []byte("\x02hello world\x03"),
			},
			opts: GetChunkOptions{Offset: 99},
			want: Chunk{
				Offset: 13,
			},
		},
		{
			name: "cut chunk with non-zero offset",
			chunk: Chunk{
				Data:   []byte(" world\x03"),
				Offset: 6,
			},
			opts: GetChunkOptions{Offset: 8, Limit: 12},
			want: Chunk{
				Data:   []byte("orld\x03"),
				Offset: 8,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.chunk.Cut(tt.opts)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestChunk_ToHTML_Untrusted ensures the output of a run, which is untrusted,
// cannot be used to execute scripts.
func TestChunk_ToHTML_Untrusted(t *testing.T) {
	for _, data := range []string{
		"<script>alert(1)</script>",
		"\x1b]8;;javascript:alert(1)\x07click me\x1b]8;;\x07",
		"\x1b]1339;url=javascript:alert(1);content=click me\x07",
	} {
		got := Chunk{Data: []byte(data)}.ToHTML()
		assert.NotContains(t, got, "<script>")
		assert.NotContains(t, got, "javascript:")
	}
}
