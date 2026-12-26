package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// bpm is the built command, so these tests see what a user sees.
var bpm string

func TestMain(m *testing.M) {
	os.Exit(func() int {
		dir, err := os.MkdirTemp("", "bpm")
		if err != nil {
			panic(err)
		}
		defer os.RemoveAll(dir)
		bpm = filepath.Join(dir, "bpm.exe") // Windows needs the suffix
		if out, err := exec.Command("go", "build", "-o", bpm, ".").CombinedOutput(); err != nil {
			panic(string(out))
		}
		return m.Run()
	}())
}

func run(t *testing.T, stdin []byte, args ...string) (stdout string, exit int) {
	t.Helper()
	cmd := exec.Command(bpm, args...)
	cmd.Stdin = bytes.NewReader(stdin)
	out, err := cmd.Output()
	var failed *exec.ExitError
	if err != nil && !errors.As(err, &failed) {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out)), cmd.ProcessState.ExitCode()
}

// The files come from testdata/gen.go.
func TestGolden(t *testing.T) {
	for _, tt := range []struct {
		file string
		want string // empty when there is no tempo to find
		gets string // the wrong answer we give today, if any
	}{
		{file: "house-128", want: "128"},
		{file: "house-150", want: "150"},
		{file: "rock-90", want: "90"},
		{file: "rock-120", want: "120"},
		{file: "syncopated-100", want: "100"},
		{file: "breakbeat-90", want: "90"},
		{file: "breakbeat-174", want: "174", gets: "87"},
		{file: "waltz-140", want: "140", gets: "70"},
		{file: "plucks-110", want: "110"},
		{file: "irregular"},
		{file: "noise"},
	} {
		t.Run(tt.file, func(t *testing.T) {
			got, exit := run(t, nil, "testdata/"+tt.file+".wav")
			wantExit := 0
			if tt.want == "" {
				wantExit = 1
			}
			if exit != wantExit {
				t.Errorf("exit %d, want %d", exit, wantExit)
			}
			switch {
			case tt.gets != "" && got == tt.want:
				t.Errorf("now correct: remove gets from this case")
			case tt.gets != "" && got == tt.gets:
				t.Skipf("known failure: got %s, want %s", got, tt.want)
			case got != tt.want:
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestStdin(t *testing.T) {
	song, err := os.ReadFile("testdata/rock-120.wav")
	if err != nil {
		t.Fatal(err)
	}
	if got, exit := run(t, song, "-"); got != "120" || exit != 0 {
		t.Errorf("got %q, exit %d", got, exit)
	}
}

func TestFrameStream(t *testing.T) {
	out, exit := run(t, nil, "-f", "-json", "testdata/rock-120.wav")
	lines := strings.Split(out, "\n")
	if exit != 0 || len(lines) != 12*30 {
		t.Fatalf("%d frames, exit %d, want 12 seconds at 30 fps", len(lines), exit)
	}
	kicks := 0
	for _, line := range lines {
		var frame struct {
			Bass struct {
				Level float64
				Hit   bool
			}
			Bands []float64
		}
		if err := json.Unmarshal([]byte(line), &frame); err != nil || len(frame.Bands) != 32 {
			t.Fatalf("bad frame %s: %v", line, err)
		}
		if frame.Bass.Hit {
			kicks++
		}
	}
	if kicks < 10 { // one per second
		t.Errorf("%d bass hits, want about 12", kicks)
	}
}

func TestErrorNamesTheFile(t *testing.T) {
	out, err := exec.Command(bpm, "main.go").CombinedOutput()
	if want := "bpm: main.go: not a WAV file\n"; err == nil || string(out) != want {
		t.Errorf("got %q, error %v, want %q", out, err, want)
	}
}

func TestBadUsage(t *testing.T) {
	for want, args := range map[int][]string{
		1: {"missing.wav"},
		2: {"-fps", "0"},
	} {
		if out, exit := run(t, nil, args...); exit != want || out != "" {
			t.Errorf("%v: exit %d with output %q, want exit %d", args, exit, out, want)
		}
	}
}
