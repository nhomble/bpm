# bpm

Print the tempo of whatever your Mac is playing.

```sh
$ bpm        # listen for about 6 seconds, print the tempo, exit
128
$ bpm -f     # keep listening, print the tempo when it changes
128
174
```

It exits 1 if it finds no tempo within 30 seconds (`-t` to change), and 2 if the
arguments are wrong.

Tempo is a guess between about 70 and 180. It works best with clear drums, and
can report half or double what you would tap, most often with breakbeats and
syncopation.

## Files

`bpm song.wav` reads a WAV file instead of listening, and `bpm -` reads one from
stdin, which covers every other format:

```sh
ffmpeg -loglevel error -i song.mp3 -f wav - | bpm -
```

Files work on every platform. Listening needs a Mac.

## JSON

`bpm -json` prints one object. `bpm -f -json` prints one per frame, 30 per second
(`-fps` to change), which is enough to draw a visualizer. Wrapped here, but each
object is one line:

```json
{"bpm":128,"beat":true,
 "bass":{"level":1,"hit":true},
 "mid":{"level":0.41,"hit":false},
 "treble":{"level":0.67,"hit":true},
 "bands":[0.95,1,0.86, ...]}
```

- `bpm`: 0 until a tempo is found
- `bass` (below 200 Hz), `mid` (to 4 kHz), `treble` (above): `level` is how loud
  the group is, 0 to 1, and `hit` is true on the frame where it jumps
- `beat`: same as `bass.hit`
- `bands`: 32 levels from 40 Hz to 16 kHz, each 0 to 1. Gain is automatic, so
  quiet music still uses the full range

## How it listens

It captures system output directly: no virtual audio device, no microphone, and
nothing is recorded or sent anywhere.

## Install

Listening needs macOS 14.2 or later.

- **Homebrew:** `brew install nhomble/tap/bpm`
- **Binaries:** [releases](https://github.com/nhomble/bpm/releases). After a browser
  download, run `chmod +x` and `xattr -d com.apple.quarantine` on the file
- **From source:** `make install` (needs Go and Apple's command line tools)

## Permission

macOS asks to allow system audio recording on first use, and `bpm` waits
until you answer. The permission belongs to your terminal app, so it covers every
program you run there. To change it later: System Settings > Privacy & Security >
Screen & System Audio Recording.

## Tests

`go test ./...` needs no sound device. It runs the built command on the golden
files in `cmd/bpm/testdata`, which `go run cmd/bpm/testdata/gen.go` writes.
Listening is tested by hand: play something with a known tempo and run `bpm`.

## Limits

Changing the output device or its sample rate while it runs, such as plugging in
headphones, may need a restart.
