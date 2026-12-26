package wav

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// file builds a WAV with an odd-sized chunk before the data, as some programs write.
func file(f format, dataSize uint32, data any) []byte {
	var b bytes.Buffer
	write := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF\x00\x00\x00\x00WAVEfmt ")
	if f.Tag == formatExtensible {
		write(uint32(40))
		write(f)
		b.Write(make([]byte, 8))
		write(uint16(formatPCM))
		b.Write(make([]byte, 14))
	} else {
		write(uint32(16))
		write(f)
	}
	b.WriteString("LIST\x03\x00\x00\x00abc\x00data")
	write(dataSize)
	write(data)
	return b.Bytes()
}

func TestDecode(t *testing.T) {
	const pipe = math.MaxUint32
	for _, tt := range []struct {
		name string
		file []byte
		want []float32
	}{
		{"16 bit", file(format{Tag: 1, Channels: 1, Rate: 44100, Bits: 16}, 4, []int16{16384, -32768}), []float32{0.5, -1}},
		{"24 bit", file(format{Tag: 1, Channels: 1, Rate: 44100, Bits: 24}, 6, []byte{0, 0, 0x40, 0, 0, 0x80}), []float32{0.5, -1}},
		{"32 bit", file(format{Tag: 1, Channels: 1, Rate: 44100, Bits: 32}, 4, []int32{1 << 30}), []float32{0.5}},
		{"float", file(format{Tag: 3, Channels: 1, Rate: 44100, Bits: 32}, 4, []float32{0.25}), []float32{0.25}},
		{"stereo", file(format{Tag: 1, Channels: 2, Rate: 44100, Bits: 16}, 4, []int16{16384, 0}), []float32{0.25}},
		{"extensible", file(format{Tag: formatExtensible, Channels: 1, Rate: 44100, Bits: 16}, 2, []int16{16384}), []float32{0.5}},
		{"unknown length", file(format{Tag: 1, Channels: 1, Rate: 44100, Bits: 16}, pipe, []int16{16384}), []float32{0.5}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, rate, err := Decode(bytes.NewReader(tt.file))
			if err != nil || rate != 44100 || len(got) != len(tt.want) {
				t.Fatalf("got %v at %v Hz, error %v, want %v", got, rate, err, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("got %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestDecodeRejects(t *testing.T) {
	for name, data := range map[string][]byte{
		"empty":       nil,
		"not a WAV":   []byte("ID3 this is an mp3 file"),
		"no data":     []byte("RIFF\x00\x00\x00\x00WAVE"),
		"8 bit":       file(format{Tag: 1, Channels: 1, Rate: 44100, Bits: 8}, 1, []byte{1}),
		"no channels": file(format{Tag: 1, Rate: 44100, Bits: 16}, 2, []int16{1}),
		"no rate":     file(format{Tag: 1, Channels: 1, Bits: 16}, 2, []int16{1}),
	} {
		if _, _, err := Decode(bytes.NewReader(data)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
