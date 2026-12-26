// Package wav reads uncompressed WAV audio.
package wav

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

const (
	formatPCM        = 1
	formatFloat      = 3
	formatExtensible = 0xFFFE // the real format is in the first bytes of a GUID
)

type format struct {
	Tag        uint16
	Channels   uint16
	Rate       uint32
	ByteRate   uint32
	BlockAlign uint16
	Bits       uint16
}

// Decode reads a whole WAV stream and mixes it down to mono.
func Decode(r io.Reader) (samples []float32, sampleRate float64, err error) {
	var riff struct {
		ID   [4]byte
		Size uint32
		Kind [4]byte
	}
	if err := binary.Read(r, binary.LittleEndian, &riff); err != nil || string(riff.ID[:]) != "RIFF" || string(riff.Kind[:]) != "WAVE" {
		return nil, 0, errors.New("not a WAV file")
	}
	var f format
	for {
		var chunk struct {
			ID   [4]byte
			Size uint32
		}
		if err := binary.Read(r, binary.LittleEndian, &chunk); err != nil {
			return nil, 0, errors.New("WAV file has no audio data")
		}
		body := io.LimitReader(r, int64(chunk.Size))
		switch string(chunk.ID[:]) {
		case "fmt ":
			if err := binary.Read(body, binary.LittleEndian, &f); err != nil {
				return nil, 0, fmt.Errorf("WAV format: %w", err)
			}
			if f.Tag == formatExtensible {
				var ext struct {
					_   [8]byte
					Tag uint16
				}
				if err := binary.Read(body, binary.LittleEndian, &ext); err != nil {
					return nil, 0, fmt.Errorf("WAV format: %w", err)
				}
				f.Tag = ext.Tag
			}
		case "data":
			// Programs that write to a pipe leave a huge size here, so a short
			// read is fine.
			data, err := io.ReadAll(body)
			if err != nil {
				return nil, 0, err
			}
			samples, err := f.mono(data)
			return samples, float64(f.Rate), err
		}
		// Skip what is left, plus the byte that pads chunks to an even size.
		if _, err := io.Copy(io.Discard, body); err != nil {
			return nil, 0, err
		}
		if chunk.Size%2 == 1 {
			io.CopyN(io.Discard, r, 1)
		}
	}
}

// mono converts raw audio data to one sample per frame, from -1 to 1.
func (f format) mono(data []byte) ([]float32, error) {
	var sample func(b []byte) float32
	le := binary.LittleEndian
	switch {
	case f.Tag == formatPCM && f.Bits == 16:
		sample = func(b []byte) float32 { return float32(int16(le.Uint16(b))) / (1 << 15) }
	case f.Tag == formatPCM && f.Bits == 24:
		sample = func(b []byte) float32 {
			return float32(int32(uint32(b[0])<<8|uint32(b[1])<<16|uint32(b[2])<<24)) / (1 << 31)
		}
	case f.Tag == formatPCM && f.Bits == 32:
		sample = func(b []byte) float32 { return float32(int32(le.Uint32(b))) / (1 << 31) }
	case f.Tag == formatFloat && f.Bits == 32:
		sample = func(b []byte) float32 { return math.Float32frombits(le.Uint32(b)) }
	default:
		return nil, fmt.Errorf("unsupported WAV format %d with %d bits", f.Tag, f.Bits)
	}
	if f.Channels == 0 || f.Rate < 8000 {
		return nil, fmt.Errorf("unsupported WAV with %d channels at %d Hz", f.Channels, f.Rate)
	}
	width, channels := int(f.Bits/8), int(f.Channels)
	samples := make([]float32, len(data)/(width*channels))
	for i := range samples {
		for range channels {
			samples[i] += sample(data) / float32(channels)
			data = data[width:]
		}
	}
	return samples, nil
}
