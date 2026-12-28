package main

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"math/rand"

	"gen/hpack"
)

func main() {
	// 1. A gRPC answer: headers then trailers, on one connection's table.
	var buf bytes.Buffer
	e := hpack.NewEncoder(&buf)
	e.WriteField(hpack.HeaderField{Name: ":status", Value: "200"})
	e.WriteField(hpack.HeaderField{Name: "content-type", Value: "application/grpc"})
	e.WriteField(hpack.HeaderField{Name: "grpc-encoding", Value: "gzip"})
	fmt.Println("answer " + hex.EncodeToString(buf.Bytes()))
	buf.Reset()
	e.WriteField(hpack.HeaderField{Name: "grpc-status", Value: "14"})
	e.WriteField(hpack.HeaderField{Name: "grpc-message", Value: "the collector is busy, Montr%C3%A9al"})
	e.WriteField(hpack.HeaderField{Name: "content-type", Value: "application/grpc"})
	fmt.Println("trailers " + hex.EncodeToString(buf.Bytes()))

	// 2. A small table: entries are evicted, with a size update first.
	buf.Reset()
	s := hpack.NewEncoder(&buf)
	s.SetMaxDynamicTableSize(100)
	for i := 0; i < 6; i++ {
		s.WriteField(hpack.HeaderField{Name: fmt.Sprintf("x-city-%d", i%3), Value: "Montreal Quebec Laval"})
	}
	fmt.Println("small " + hex.EncodeToString(buf.Bytes()))

	// 3. Random headers for a round trip.
	r := rand.New(rand.NewSource(7))
	buf.Reset()
	f := hpack.NewEncoder(&buf)
	var want []string
	for i := 0; i < 300; i++ {
		n := make([]byte, 1+r.Intn(12))
		for j := range n {
			n[j] = byte('a' + r.Intn(26))
		}
		v := make([]byte, r.Intn(40))
		for j := range v {
			v[j] = byte(32 + r.Intn(95))
		}
		if i%7 == 0 {
			n = []byte("x-repeat")
			v = []byte("same value")
		}
		f.WriteField(hpack.HeaderField{Name: string(n), Value: string(v), Sensitive: i%11 == 0})
		want = append(want, string(n), string(v))
	}
	fmt.Println("random " + hex.EncodeToString(buf.Bytes()))
	var joined bytes.Buffer
	for _, w := range want {
		joined.WriteString(w)
		joined.WriteByte('\n')
	}
	fmt.Println("random-want " + hex.EncodeToString(joined.Bytes()))

	// 4. Every byte value, Huffman-coded.
	var all []byte
	for b := 0; b < 256; b++ {
		all = append(all, byte(b))
	}
	fmt.Println("allbytes " + hex.EncodeToString(hpack.AppendHuffmanString(nil, string(all))))
}
