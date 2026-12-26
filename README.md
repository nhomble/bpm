# bpm

Print the tempo of whatever your Mac is playing.

## Install

```sh
brew install nhomble/tap/bpm
```

Or with Go and Apple's command line tools:

```sh
go install github.com/nhomble/bpm/cmd/bpm@latest
```

Listening needs macOS 14.2 or later. Reading files works anywhere.

## Usage

```sh
bpm                                         # listen, print the tempo, exit
bpm -f                                      # keep listening, print changes
bpm song.wav                                # read a file
ffmpeg -loglevel error -i song.mp3 -f wav - | bpm -
```

`bpm -f -json` streams levels and hits for a visualizer, one object per line:

```json
{"bpm":128,"beat":true,"bass":{"level":1,"hit":true},"mid":{"level":0.41,"hit":false},"treble":{"level":0.67,"hit":true},"bands":[0.95,1,0.86]}
```

On first use, macOS asks to let your terminal record system audio. Nothing is
saved or sent anywhere.
