package rtmp

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

// Build continuation bytes independently of the encoder so matching reader
// and writer bugs cannot hide a framing error.
func TestInterleavedContinuationTimestamp(t *testing.T) {
	for _, stamp := range []uint32{0xfffffe, 0xffffff, 0x1000000} {
		for _, format := range []byte{0, 1, 2} {
			t.Run(fmt.Sprintf("fmt%d/%x", format, stamp), func(t *testing.T) {
				var wire bytes.Buffer
				header := func(id int, format byte, stamp uint32, length uint32) {
					require.NoError(t, encodeChunkBasicHeader(&wire, &chunkBasicHeader{fmt: format, chunkStreamID: id}))
					require.NoError(t, encodeChunkMessageHeader(&wire, format, &chunkMessageHeader{timestamp: stamp, timestampDelta: stamp, messageLength: length, messageTypeID: 9, messageStreamID: 1}))
				}
				// Establish stream 4's length and type for the compressed headers.
				header(4, 0, 0, 3)
				wire.Write([]byte{'a', 'b', 0xc4, 'c'})
				header(4, format, stamp, 3)
				wire.WriteString("de")
				header(5, 0, 1, 3)
				wire.Write([]byte{'x', 'y', 0xc5, 'z'})
				wire.WriteByte(0xc4)
				if stamp >= 0xffffff {
					require.NoError(t, binary.Write(&wire, binary.BigEndian, stamp))
				}
				wire.WriteByte('f')
				header(4, 0, 2, 3)
				wire.Write([]byte{'g', 'h', 0xc4, 'i'})

				cs := NewChunkStreamer(&wire, new(bytes.Buffer), (&StreamControlStateConfig{DefaultChunkSize: 2}).normalize())
				defer cs.Close()
				for _, want := range []struct {
					id      int
					stamp   uint32
					payload string
				}{{4, 0, "abc"}, {5, 1, "xyz"}, {4, stamp, "def"}, {4, 2, "ghi"}} {
					r, err := cs.NewChunkReader()
					require.NoError(t, err)
					require.Equal(t, want.id, r.basicHeader.chunkStreamID)
					require.Equal(t, want.stamp, r.timestamp)
					require.Equal(t, want.payload, r.buf.String())
				}
				require.Zero(t, wire.Len())
			})
		}
	}
}

func TestWriteContinuationTimestamp(t *testing.T) {
	for _, tc := range []struct {
		stamp        uint32
		continuation []byte
	}{
		{0xfffffe, []byte{0xc4, 'c'}},
		{0xffffff, []byte{0xc4, 0, 0xff, 0xff, 0xff, 'c'}},
		{0x1000000, []byte{0xc4, 1, 0, 0, 0, 'c'}},
	} {
		t.Run(fmt.Sprintf("%x", tc.stamp), func(t *testing.T) {
			var wire bytes.Buffer
			cs := NewChunkStreamer(new(bytes.Buffer), &wire, (&StreamControlStateConfig{DefaultChunkSize: 2}).normalize())
			defer cs.Close()
			writer, err := cs.prepareChunkWriter(4)
			require.NoError(t, err)
			writer.messageStreamID = 1
			writer.messageTypeID = 9
			writer.messageLength = 3
			writer.timestamp = tc.stamp
			writer.buf.WriteString("abc")
			done, err := cs.writeChunk(writer)
			require.NoError(t, err)
			require.False(t, done)
			wire.Reset()
			done, err = cs.writeChunk(writer)
			require.NoError(t, err)
			require.True(t, done)
			require.Equal(t, tc.continuation, wire.Bytes())
		})
	}
}
