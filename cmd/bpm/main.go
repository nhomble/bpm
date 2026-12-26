// Command bpm prints the tempo of whatever the Mac is playing.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"time"

	"github.com/nhomble/bpm/internal/analysis"
	"github.com/nhomble/bpm/internal/audio"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("bpm: ")

	follow := flag.Bool("f", false, "follow: keep listening and print the tempo when it changes")
	asJSON := flag.Bool("json", false, "print JSON with levels and hits; with -f, print every frame")
	fps := flag.Int("fps", 30, "frames per second for -f -json")
	timeout := flag.Duration("t", 30*time.Second, "without -f, give up after this long")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(),
			"usage: bpm [-f] [-json] [-fps n] [-t duration]\n\n",
			"Prints the tempo of whatever the Mac is playing.\n\n",
			"  bpm           print the tempo once\n",
			"  bpm -f        print it again whenever it changes\n",
			"  bpm -f -json  stream levels and hits for a visualizer\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVersion {
		fmt.Println(version())
		return
	}
	if flag.NArg() > 0 {
		usageError("unexpected argument %q", flag.Arg(0))
	}
	if *fps < 1 || *fps > 120 {
		usageError("-fps must be between 1 and 120")
	}
	rate, err := audio.Start()
	if err != nil {
		log.Fatal(err)
	}
	analyzer := analysis.New(rate)
	samples := make([]float32, 1<<18)
	out := json.NewEncoder(os.Stdout)
	deadline := time.Now().Add(*timeout)
	last := 0.0
	for range time.Tick(time.Second / time.Duration(*fps)) {
		if !*follow && time.Now().After(deadline) {
			log.Fatalf("no tempo found in %v; is music playing, and may this terminal record system audio?", *timeout)
		}
		analyzer.Write(samples[:audio.Read(samples)])
		frame := analyzer.Frame()

		everyFrame := *follow && *asJSON
		if !everyFrame && !analyzer.Settled() {
			continue
		}
		if *asJSON {
			if err := out.Encode(frame); err != nil {
				log.Fatal(err)
			}
		} else if math.Abs(frame.BPM-last) > 0.75 { // so 100.5 does not flicker
			fmt.Println(math.Round(frame.BPM))
			last = frame.BPM
		}
		if !*follow {
			return
		}
	}
}

func usageError(format string, args ...any) {
	log.Printf(format, args...)
	flag.Usage()
	os.Exit(2)
}
