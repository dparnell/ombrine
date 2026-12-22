package inflate

import (
	"bytes"
	"compress/flate"
	"io"
	"testing"
)

// Security review: cost of a stream made of empty dynamic blocks (the
// worst input-to-work ratio for DEFLATE: three Huffman tables are built
// per 11.5 bytes and nothing is output). The cost is linear in the input;
// compress/flate is the yardstick.
//
//	go test -bench EmptyDynamicBlocks ./imagecodec/internal/inflate

func BenchmarkEmptyDynamicBlocks(b *testing.B) {
	dyn := emptyDynamicBlocks(100000)
	b.SetBytes(int64(len(dyn)))
	for i := 0; i < b.N; i++ {
		if _, _, err := Inflate(dyn, 1<<20); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEmptyDynamicBlocksStdlib(b *testing.B) {
	dyn := emptyDynamicBlocks(100000)
	b.SetBytes(int64(len(dyn)))
	for i := 0; i < b.N; i++ {
		if _, err := io.Copy(io.Discard, flate.NewReader(bytes.NewReader(dyn))); err != nil {
			b.Fatal(err)
		}
	}
}
