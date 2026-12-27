//go:build amd64 || arm64

// Package audio captures whatever the system is playing.
package audio

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

// Windows converts to this rate, so it holds even if the output device changes.
const sampleRate = 48000

const (
	silenceAfter = 100 * time.Millisecond
	reopenAfter  = time.Second
)

var (
	current    *loopback // nil while there is no output device
	lastPacket time.Time
	lastRead   time.Time // when the samples returned so far end
	lastOpen   time.Time
)

// Start begins capturing system audio and returns its sample rate. The capture
// ends with the process.
func Start() (rate float64, err error) {
	// Lets every thread use COM, because Go may move us between threads.
	var cookie uintptr
	if hr, _, _ := coIncrementMTAUsage.Call(uintptr(unsafe.Pointer(&cookie))); failed(hr) {
		return 0, stageError("start COM", hr)
	}
	if current, err = openLoopback(); err != nil {
		return 0, err
	}
	now := time.Now()
	lastPacket, lastRead, lastOpen = now, now, now
	return sampleRate, nil
}

// Read fills buf with mono samples captured since the last call and returns
// how many there were. It never waits for audio.
func Read(buf []float32) int {
	n := 0
	if current != nil {
		n = current.read(buf)
	}
	now := time.Now()
	if n > 0 {
		lastPacket, lastRead = now, now
		return n
	}

	// Windows sends nothing at all while nothing plays. That also happens when
	// the output device is unplugged or is no longer the default, so look again.
	if now.Sub(lastPacket) > reopenAfter && now.Sub(lastOpen) > reopenAfter {
		if current != nil {
			current.close()
		}
		current, _ = openLoopback() // on failure, the next attempt is soon
		lastOpen = now
	}
	if now.Sub(lastPacket) < silenceAfter {
		return 0 // the next packet is just not ready yet
	}
	n = min(int(now.Sub(lastRead).Seconds()*sampleRate), len(buf))
	clear(buf[:n])
	lastRead = now
	return n
}

// loopback records what the default output device plays, using WASAPI.
type loopback struct {
	client  *comObject // IAudioClient
	capture *comObject // IAudioCaptureClient
}

func openLoopback() (*loopback, error) {
	var enumerator, device, client, capture *comObject
	hr, _, _ := coCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)), 0, clsctxAll,
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)), uintptr(unsafe.Pointer(&enumerator)))
	if failed(hr) {
		return nil, stageError("list audio devices", hr)
	}
	defer enumerator.call(release)

	hr = enumerator.call(getDefaultAudioEndpoint, eRender, eConsole, uintptr(unsafe.Pointer(&device)))
	if failed(hr) {
		return nil, stageError("find output device", hr)
	}
	defer device.call(release)

	hr = device.call(activate, uintptr(unsafe.Pointer(&iidIAudioClient)), clsctxAll, 0, uintptr(unsafe.Pointer(&client)))
	if failed(hr) {
		return nil, stageError("open output device", hr)
	}

	format := waveFormat{
		tag:            waveFormatIEEEFloat,
		channels:       1,
		samplesPerSec:  sampleRate,
		bytesPerSec:    sampleRate * 4,
		blockAlign:     4,
		bitsPerSample:  32,
		extraSizeBytes: 0,
	}
	const bufferDuration = 2 * time.Second / 100 // in units of 100 ns; -fps 1 reads once per second
	hr = client.call(initialize, shareModeShared, streamLoopback|streamAutoConvertPCM|streamDefaultQuality,
		uintptr(bufferDuration), 0, uintptr(unsafe.Pointer(&format)), 0)
	if failed(hr) {
		client.call(release)
		return nil, stageError("set up capture", hr)
	}
	hr = client.call(getService, uintptr(unsafe.Pointer(&iidIAudioCaptureClient)), uintptr(unsafe.Pointer(&capture)))
	if failed(hr) {
		client.call(release)
		return nil, stageError("get capture client", hr)
	}
	l := &loopback{client: client, capture: capture}
	if hr = client.call(startStream); failed(hr) {
		l.close()
		return nil, stageError("start capture", hr)
	}
	return l, nil
}

func (l *loopback) close() {
	l.client.call(stopStream)
	l.capture.call(release)
	l.client.call(release)
}

// read copies every waiting packet that fits in buf. It returns 0 if the device
// has gone away.
func (l *loopback) read(buf []float32) int {
	n := 0
	for {
		var size uint32
		if hr := l.capture.call(getNextPacketSize, uintptr(unsafe.Pointer(&size))); failed(hr) || size == 0 {
			return n
		}
		if n+int(size) > len(buf) {
			return n // a packet cannot be read in parts
		}
		var data *float32
		var flags uint32
		hr := l.capture.call(getBuffer, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&size)),
			uintptr(unsafe.Pointer(&flags)), 0, 0)
		if failed(hr) || size == 0 {
			return n
		}
		packet := buf[n : n+int(size)]
		if flags&bufferSilent != 0 {
			clear(packet) // data holds garbage
		} else {
			copy(packet, unsafe.Slice(data, size))
		}
		l.capture.call(releaseBuffer, uintptr(size))
		n += int(size)
	}
}

func stageError(stage string, hr uintptr) error {
	return fmt.Errorf("%s: HRESULT 0x%08X", stage, uint32(hr))
}

func failed(hr uintptr) bool { return int32(hr) < 0 }

var (
	ole32               = syscall.NewLazyDLL("ole32.dll")
	coIncrementMTAUsage = ole32.NewProc("CoIncrementMTAUsage")
	coCreateInstance    = ole32.NewProc("CoCreateInstance")

	clsidMMDeviceEnumerator = syscall.GUID{Data1: 0xBCDE0395, Data2: 0xE52F, Data3: 0x467C, Data4: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidIMMDeviceEnumerator  = syscall.GUID{Data1: 0xA95664D2, Data2: 0x9614, Data3: 0x4F35, Data4: [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidIAudioClient         = syscall.GUID{Data1: 0x1CB9AD4C, Data2: 0xDBFA, Data3: 0x4C32, Data4: [8]byte{0xB1, 0x78, 0xC2, 0xF5, 0x68, 0xA7, 0x03, 0xB2}}
	iidIAudioCaptureClient  = syscall.GUID{Data1: 0xC8ADBD64, Data2: 0xE71E, Data3: 0x48A0, Data4: [8]byte{0xA4, 0xDE, 0x18, 0x5C, 0x39, 0x5C, 0xD3, 0x17}}
)

const (
	clsctxAll = 0x17
	eRender   = 0
	eConsole  = 0

	waveFormatIEEEFloat = 3
	shareModeShared     = 0

	streamLoopback       = 0x00020000
	streamDefaultQuality = 0x08000000
	streamAutoConvertPCM = 0x80000000

	bufferSilent = 2
)

// Positions of the methods we call in each interface's table.
const (
	release = 2 // on every interface

	getDefaultAudioEndpoint = 4 // IMMDeviceEnumerator

	activate = 3 // IMMDevice

	initialize  = 3 // IAudioClient
	startStream = 10
	stopStream  = 11
	getService  = 14

	getBuffer         = 3 // IAudioCaptureClient
	releaseBuffer     = 4
	getNextPacketSize = 5
)

// waveFormat is WAVEFORMATEX.
type waveFormat struct {
	tag            uint16
	channels       uint16
	samplesPerSec  uint32
	bytesPerSec    uint32
	blockAlign     uint16
	bitsPerSample  uint16
	extraSizeBytes uint16
}

type comObject struct {
	methods *[15]uintptr // as many as the longest interface we use, IAudioClient
}

// call returns the method's HRESULT. The directive keeps variables whose
// addresses are in args from moving during the call.
//
//go:uintptrescapes
func (o *comObject) call(method int, args ...uintptr) uintptr {
	hr, _, _ := syscall.SyscallN(o.methods[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return hr
}
