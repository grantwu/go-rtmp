package rtmp

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReceiveMessageSizeLimit(t *testing.T) {
	const limit = 8
	for _, chunkSize := range []int{4, 16} {
		for _, size := range []int{limit - 1, limit, limit + 1} {
			t.Run(fmt.Sprintf("chunk%d/message%d", chunkSize, size), func(t *testing.T) {
				var wire bytes.Buffer
				header := chunkMessageHeader{messageLength: uint32(size), messageTypeID: 9, messageStreamID: 1}
				require.NoError(t, encodeChunkBasicHeader(&wire, &chunkBasicHeader{chunkStreamID: 4}))
				require.NoError(t, encodeChunkMessageHeader(&wire, 0, &header))
				headerLen := wire.Len()
				payload := []byte("abcdefghi")[:size]
				for i, b := range payload {
					if i > 0 && i%chunkSize == 0 {
						require.NoError(t, encodeChunkBasicHeader(&wire, &chunkBasicHeader{fmt: 3, chunkStreamID: 4}))
					}
					wire.WriteByte(b)
				}
				wireLen := wire.Len()
				cs := NewChunkStreamer(&wire, new(bytes.Buffer), (&StreamControlStateConfig{DefaultChunkSize: uint32(chunkSize), MaxMessageSize: limit}).normalize())
				defer cs.Close()
				r, err := cs.NewChunkReader()
				if size > limit {
					require.Error(t, err)
					require.Equal(t, wireLen-headerLen, wire.Len(), "reject before consuming any payload")
					return
				}
				require.NoError(t, err)
				require.Equal(t, payload, r.buf.Bytes())
			})
		}
	}
}
