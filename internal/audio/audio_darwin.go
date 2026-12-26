// Package audio captures whatever the system is playing.
package audio

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework CoreAudio -framework Foundation
#include "tap_darwin.h"
*/
import "C"

import "fmt"

// Start begins capturing system audio and returns its sample rate. It blocks
// while macOS asks for permission. The capture ends with the process.
func Start() (sampleRate float64, err error) {
	var rate C.double
	var stage *C.char
	if status := C.tap_start(&rate, &stage); status != 0 {
		return 0, fmt.Errorf("%s: OSStatus %d", C.GoString(stage), int(status))
	}
	return float64(rate), nil
}

// Read fills buf with mono samples captured since the last call and returns
// how many there were. It never blocks.
func Read(buf []float32) int {
	return int(C.tap_read((*C.float)(&buf[0]), C.int32_t(len(buf))))
}
