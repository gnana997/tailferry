package main

// A soak test: many lines, many rotations, many restarts, and at the end
// every line must have arrived exactly once, in order.
//
// The file name ends in _linux because -load mode measures CPU time with
// syscall.Getrusage, which doesn't exist on Windows.
//
// The flags below belong to this package's tests only, so give the package
// path and put them after it:
//
//	go test ./cmd/tailferry -run TestSoak -lines=1000000
//	go test ./cmd/tailferry -run TestSoak -lines=1000000 -seed=7
//	go test ./cmd/tailferry -run TestSoak -load -lines=1000000 -rate=50000 -v

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

var (
	flagLines = flag.Int("lines", 100_000, "TestSoak: how many log lines to write")
	flagSeed  = flag.Uint64("seed", 1, "TestSoak: seed for when to rotate and restart")
	flagLoad  = flag.Bool("load", false, "TestSoak: run in real time and report speed, CPU and memory")
	flagRate  = flag.Int("rate", 50_000, "TestSoak with -load: lines per second the app writes")
)

// soakTime is the time on every line. The test checks the numbers in the
// lines, so the time doesn't matter.
const soakTime = "2026-12-21T10:00:00.1Z"

// rotateSize is when -load mode rotates, like the kubelet's default
// containerLogMaxSize of 10Mi.
const rotateSize = 10 << 20

func TestSoak(t *testing.T) {
	if *flagLoad {
		t.Run("steady", soakSteady)
		t.Run("backlog", soakBacklog)
		return
	}
	// synctest makes every time.Sleep instant, so a million lines with
	// hundreds of rotations and restarts take seconds, not hours.
	synctest.Test(t, soakRandom)
}

// soakRandom writes in batches. After each batch it may rotate, restart
// tailferry, or wait. Without waiting, tailferry may still be behind when the
// next rotation comes, which is the case most likely to find bugs.
func soakRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(*flagSeed, *flagSeed))
	s := newSoak(t)
	s.start()
	// With nothing saved, tailferry starts at the 0.log it finds. Lines the
	// app wrote and the kubelet rotated away before that aren't promised, so
	// let the first run open the file before writing. Restarts don't wait:
	// then the saved position must find everything.
	time.Sleep(time.Second)

	for s.written < *flagLines {
		s.write(1+rng.IntN(500), rng.IntN(20) == 0)
		switch r := rng.IntN(100); {
		case r < 3:
			s.rotate()
		case r < 4:
			s.restart(rng)
		case r < 50:
			time.Sleep(time.Second) // tailferry catches up
		}
	}
	time.Sleep(time.Second)
	s.stop()

	t.Logf("seed %d: %d lines, %d rotations (%d while stopped), %d restarts, %d lines written in two parts",
		*flagSeed, s.written, s.rotations, s.rotationsWhileStopped, s.restarts, s.splitWrites)
	s.check()
}

// soakSteady is -load mode: the app writes -rate lines per second in real
// time, and the kubelet rotates every 10 MiB. It shows what tailferry costs at
// a normal rate.
func soakSteady(t *testing.T) {
	s := newSoak(t)
	perTick := max(1, *flagRate/100)
	before := measure()
	s.start()

	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	maxLag := int64(0)
	for s.written < *flagLines {
		<-ticker.C
		s.write(perTick, false)
		if s.sinceRotate >= rotateSize {
			s.rotate()
		}
		maxLag = max(maxLag, int64(s.written)-s.out.lines.Load())
	}
	wrote := time.Since(before.wall)
	s.waitForAll()
	caughtUp := time.Since(before.wall) - wrote
	after := measure()
	s.stop()

	t.Logf("wrote %d lines (%.1f MiB) in %v, %.0f lines/s, %d rotations",
		s.written, mib(s.bytes), wrote.Round(time.Millisecond), float64(s.written)/wrote.Seconds(), s.rotations)
	t.Logf("tailferry was at most %d lines behind, and caught up %v after the last write",
		maxLag, caughtUp.Round(time.Millisecond))
	report(t, before, after, s.written, "these numbers include the test writing the log")
	s.check()
}

// soakBacklog is -load mode: the whole log is written first, then tailferry
// reads it as fast as it can, like after a long stop. It shows tailferry's
// top speed, and the numbers are tailferry's alone.
func soakBacklog(t *testing.T) {
	s := newSoak(t)
	for s.written < *flagLines {
		s.write(min(1000, *flagLines-s.written), false)
	}

	before := measure()
	s.start()
	s.waitForAll()
	after := measure()
	s.stop()

	took := after.wall.Sub(before.wall)
	t.Logf("read %d lines (%.1f MiB) in %v: %.0f lines/s, %.1f MiB/s",
		s.written, mib(s.bytes), took.Round(time.Millisecond),
		float64(s.written)/took.Seconds(), mib(s.bytes)/took.Seconds())
	report(t, before, after, s.written, "")
	s.check()
}

// soak plays the app and the kubelet around tailferry: it writes numbered
// lines to 0.log, rotates the file, and stops and starts tailferry.
type soak struct {
	t       *testing.T
	path    string   // the log, like /var/log/pods/<pod>/<container>/0.log
	posPath string   // the positions file, kept between runs
	app     *os.File // 0.log as the app writes to it

	out    *lineChecker // every run writes here, one after the other
	errOut bytes.Buffer // tailferry's own messages, from every run
	cancel func()       // stops the running tailferry; nil while stopped
	done   chan error   // run's result

	written     int   // lines written so far, which is also the next number
	bytes       int64 // bytes written so far
	sinceRotate int64 // bytes written to the current 0.log

	rotations, rotationsWhileStopped, restarts, splitWrites int
}

func newSoak(t *testing.T) *soak {
	dir := t.TempDir()
	s := &soak{
		t:       t,
		path:    filepath.Join(dir, "0.log"),
		posPath: filepath.Join(dir, "positions.json"),
		out:     &lineChecker{},
	}
	s.app = s.create()
	// s.app changes with every rotation. The function reads it when it runs,
	// so it closes the last one.
	t.Cleanup(func() { _ = s.app.Close() })
	return s
}

// create makes a new, empty 0.log, opened for appending as the runtime does.
func (s *soak) create() *os.File {
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_EXCL|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		s.t.Fatal(err)
	}
	return f
}

// start runs tailferry in the background, as a new process would.
func (s *soak) start() {
	ctx, cancel := context.WithCancel(s.t.Context())
	s.cancel = cancel
	s.done = make(chan error, 1)
	args := []string{"-file", s.path, "-follow", "-positions", s.posPath}
	go func() {
		s.done <- run(ctx, args, s.out, &s.errOut)
	}()
}

// stop does what Ctrl-C does and waits until run has ended.
func (s *soak) stop() {
	s.cancel()
	if err := <-s.done; err != nil {
		s.t.Fatalf("run returned an error: %v", err)
	}
	s.cancel = nil
}

// restart stops tailferry, lets the app write and the kubelet rotate for a
// while, and starts a new tailferry, as an upgrade or a crash loop would.
// The first restart always rotates, so catching up is always tested.
func (s *soak) restart(rng *rand.Rand) {
	s.stop()
	s.restarts++
	for i := range 1 + rng.IntN(5) {
		s.write(1+rng.IntN(500), false)
		if (s.restarts == 1 && i == 0) || rng.IntN(2) == 0 {
			s.rotate()
		}
	}
	s.start()
}

// write appends n numbered lines to 0.log, as one write. With split, the
// last line is written in two parts with a (fake) second between, so
// tailferry sees half a line at the end of the file.
func (s *soak) write(n int, split bool) {
	n = min(n, *flagLines-s.written)
	if n <= 0 {
		return
	}
	data := soakLines(s.written, n)
	s.written += n
	s.bytes += int64(len(data))
	s.sinceRotate += int64(len(data))

	if split {
		s.splitWrites++
		cut := len(data) - 3
		s.appendLog(data[:cut])
		time.Sleep(time.Second)
		data = data[cut:]
	}
	s.appendLog(data)
}

func (s *soak) appendLog(data []byte) {
	if _, err := s.app.Write(data); err != nil {
		s.t.Fatal(err)
	}
}

// rotate does what the kubelet does: rename 0.log to 0.log.<time> and start
// a new 0.log. It never compresses: losing a compressed file is by design and
// has its own test, but here nothing may be lost.
func (s *soak) rotate() {
	s.rotations++
	if s.cancel == nil {
		s.rotationsWhileStopped++
	}
	if err := s.app.Close(); err != nil {
		s.t.Fatal(err)
	}
	// A counter instead of a time: it sorts the same way, and never repeats.
	rotated := fmt.Sprintf("%s.20261221-%06d", s.path, s.rotations)
	if err := os.Rename(s.path, rotated); err != nil {
		s.t.Fatal(err)
	}
	s.app = s.create()
	s.sinceRotate = 0
}

// waitForAll waits, in real time, until tailferry has sent every line.
func (s *soak) waitForAll() {
	deadline := time.Now().Add(2 * time.Minute)
	for s.out.lines.Load() < int64(s.written) {
		if time.Now().After(deadline) {
			s.t.Fatalf("tailferry sent %d of %d lines in 2 minutes", s.out.lines.Load(), s.written)
		}
		time.Sleep(time.Millisecond)
	}
}

// check reports what arrived wrong, and any warning tailferry logged.
func (s *soak) check() {
	s.out.finish(s.t, s.written)
	if strings.Contains(s.errOut.String(), "level=WARN") {
		var warnings []string
		for line := range strings.Lines(s.errOut.String()) {
			if strings.Contains(line, "level=WARN") {
				warnings = append(warnings, line)
			}
		}
		s.t.Errorf("tailferry warned %d times; the first:\n%s", len(warnings), strings.Join(warnings[:min(5, len(warnings))], ""))
	}
}

// soakLines returns lines first to first+n-1 in CRI format. Every 100th line
// is written in two pieces, P and F, as the runtime does with a long line, and
// tailferry must join them again. Either way the app's text is
// "line 0001234".
func soakLines(first, n int) []byte {
	var b []byte
	for i := first; i < first+n; i++ {
		if i%100 == 99 {
			b = fmt.Appendf(b, "%s stdout P line %02d\n%s stdout F %05d\n", soakTime, i/100_000, soakTime, i%100_000)
		} else {
			b = fmt.Appendf(b, "%s stdout F line %07d\n", soakTime, i)
		}
	}
	return b
}

// lineChecker is where tailferry writes its output. Instead of keeping a
// million lines, it checks each one as it arrives: the numbers must come
// 0, 1, 2, ... Every run writes to the same lineChecker, one after the other,
// so together they must make one unbroken count.
type lineChecker struct {
	rest  []byte       // the start of a line that a Write cut in two
	lines atomic.Int64 // lines received; atomic, because -load reads it while tailferry writes

	next                        int // the number expected next
	missing, duplicates, broken int
	examples                    []string
}

func (c *lineChecker) Write(p []byte) (int, error) {
	data := p
	if len(c.rest) > 0 {
		data = append(c.rest, p...)
	}
	for {
		line, after, found := bytes.Cut(data, []byte("\n"))
		if !found {
			c.rest = bytes.Clone(line)
			break
		}
		c.checkLine(line)
		data = after
	}
	return len(p), nil
}

func (c *lineChecker) checkLine(line []byte) {
	c.lines.Add(1)
	_, num, ok := bytes.Cut(line, []byte(" stdout line "))
	n, err := strconv.Atoi(string(num))
	switch {
	case !ok || len(num) != 7 || err != nil:
		c.broken++
		c.example("broken line %q", line)
	case n == c.next:
		c.next++
	case n > c.next:
		c.missing += n - c.next
		c.example("lines %d to %d missing", c.next, n-1)
		c.next = n + 1
	default:
		c.duplicates++
		c.example("line %d again, after %d", n, c.next-1)
	}
}

// example keeps the first few problems, so the report shows where it went
// wrong without printing thousands of lines.
func (c *lineChecker) example(format string, args ...any) {
	if len(c.examples) < 5 {
		c.examples = append(c.examples, fmt.Sprintf(format, args...))
	}
}

// finish checks that all want lines arrived, and reports what went wrong.
func (c *lineChecker) finish(t *testing.T, want int) {
	t.Helper()
	if c.next < want {
		c.missing += want - c.next
		c.example("lines %d to %d missing at the end", c.next, want-1)
	}
	if len(c.rest) > 0 {
		c.example("output ends with half a line: %q", c.rest)
	}
	if c.missing+c.duplicates+c.broken > 0 || len(c.rest) > 0 {
		t.Errorf("of %d lines: %d missing, %d twice, %d broken (seed %d). First problems:\n  %s",
			want, c.missing, c.duplicates, c.broken, *flagSeed, strings.Join(c.examples, "\n  "))
	}
}

// usage is a snapshot of what the whole test process has used so far.
type usage struct {
	wall time.Time
	cpu  time.Duration // user + system CPU time, of every thread
	mem  runtime.MemStats
	rss  int64 // the most memory the process ever held, in bytes
}

func measure() usage {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		panic(err)
	}
	u := usage{
		wall: time.Now(),
		cpu:  time.Duration(ru.Utime.Nano() + ru.Stime.Nano()),
		rss:  ru.Maxrss * 1024, // Linux reports KiB
	}
	runtime.ReadMemStats(&u.mem)
	return u
}

// report logs CPU and memory used between before and after.
func report(t *testing.T, before, after usage, lines int, note string) {
	t.Helper()
	wall := after.wall.Sub(before.wall)
	cpu := after.cpu - before.cpu
	allocs := after.mem.Mallocs - before.mem.Mallocs
	allocBytes := after.mem.TotalAlloc - before.mem.TotalAlloc
	t.Logf("CPU %v in %v: %.1f%% of one core, %.2fµs per line",
		cpu.Round(time.Millisecond), wall.Round(time.Millisecond),
		100*cpu.Seconds()/wall.Seconds(), float64(cpu.Microseconds())/float64(lines))
	t.Logf("memory: %d allocations (%.1f per line), %.1f MiB allocated (%.0f bytes per line), %d GCs, peak RSS %.1f MiB",
		allocs, float64(allocs)/float64(lines), mib(int64(allocBytes)), float64(allocBytes)/float64(lines),
		after.mem.NumGC-before.mem.NumGC, mib(after.rss))
	if note != "" {
		t.Log("note:", note)
	}
}

func mib(b int64) float64 { return float64(b) / (1 << 20) }
