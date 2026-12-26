// Command bpm prints the tempo of whatever the Mac is playing, or of a WAV file.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"time"

	"github.com/nhomble/bpm/internal/analysis"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("bpm: ")

	follow := flag.Bool("f", false, "follow: keep listening and print the tempo when it changes")
	asJSON := flag.Bool("json", false, "print JSON with levels and hits; with -f, print every frame")
	fps := flag.Int("fps", 30, "frames per second for -f -json")
	timeout := flag.Duration("t", 30*time.Second, "when listening without -f, give up after this long")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(),
			"usage: bpm [-f] [-json] [-fps n] [-t duration] [file.wav]\n\n",
			"Prints the tempo of whatever the Mac is playing, or of a WAV file (- for stdin).\n\n",
			"  bpm           print the tempo once\n",
			"  bpm song.wav  print the tempo of a file\n",
			"  bpm -f        print it again whenever it changes\n",
			"  bpm -f -json  stream levels and hits for a visualizer\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVersion {
		fmt.Println(version())
		return
	}
	if flag.NArg() > 1 {
		usageError("unexpected argument %q", flag.Arg(1))
	}
	if *fps < 1 || *fps > 120 {
		usageError("-fps must be between 1 and 120")
	}
	var next source
	var rate float64
	var err error
	if name := flag.Arg(0); name != "" {
		next, rate, err = open(name, *fps)
	} else if *follow {
		next, rate, err = listen(*fps, 0)
	} else {
		next, rate, err = listen(*fps, *timeout)
	}
	if err != nil {
		log.Fatal(err)
	}

	analyzer := analysis.New(rate)
	out := json.NewEncoder(os.Stdout)
	last := 0.0
	for {
		samples, err := next()
		if err == io.EOF && *follow {
			return
		} else if err == io.EOF {
			log.Fatalf("no tempo found in %s", flag.Arg(0))
		} else if err != nil {
			log.Fatal(err)
		}
		analyzer.Write(samples)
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
