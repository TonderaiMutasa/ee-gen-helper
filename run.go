package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// runLoop: the background work. Asks the website for a job every pollSeconds; does one at a time.
func runLoop() error {
	unlock, ok := singleInstance()
	if !ok {
		logf("already running")
		return nil
	}
	defer unlock()
	fet := fetPath()
	fetVer := fetVersion(fet)
	logf("fet-cl %q version %q", fet, fetVer)
	wait := 30 * time.Second
	helloed := false
	for {
		c := loadConf()
		if !c.Paired {
			logf("not connected: stopping")
			return nil // exit 0: the Mac LaunchAgent does not restart it
		}
		key, err := keyLoad(c.Site)
		if err != nil || key == "" {
			logf("no key in the key store: %v", err)
			return nil
		}
		cl := newClient(c.Site, key, c.Proxy)
		if !helloed {
			if s, err := cl.hello(fetVer); err != nil {
				if stopFor(err) {
					return markRemoved(c, err)
				}
				logf("hello: %v", err)
				time.Sleep(wait)
				continue
			} else if s > 0 {
				wait = time.Duration(s) * time.Second
			}
			helloed = true
		}
		j, s, err := cl.next()
		if err != nil {
			if stopFor(err) {
				return markRemoved(c, err)
			}
			logf("next: %v", err)
			if O.once {
				return err
			}
			time.Sleep(wait)
			continue
		}
		if s > 0 {
			wait = time.Duration(s) * time.Second
		}
		if j == nil {
			if O.once {
				say("No generation waiting.")
				return nil
			}
			time.Sleep(wait)
			continue
		}
		doJob(cl, j, fet)
		if O.once {
			return nil
		}
	}
}

// stopFor: errors that mean this computer is no longer connected (removed on the website).
func stopFor(err error) bool {
	var se *siteError
	return errors.As(err, &se) && se.status == 401
}

func markRemoved(c conf, err error) error {
	logf("the website no longer accepts this computer: %v", err)
	_ = keyDelete(c.Site)
	c.Paired = false
	_ = saveConf(c)
	return nil
}

func say(f string, a ...any) {
	logf(f, a...)
	if O.console {
		fmt.Printf(time.Now().Format("15:04:05")+" "+f+"\n", a...)
	}
}

func doJob(cl *client, j *job, fet string) {
	say("Generating %q (limit %d minutes)", j.Name, j.TimeLimitSeconds/60)
	work, err := os.MkdirTemp("", "ee-gen-")
	if err != nil {
		_ = cl.fail(j.ID, "error", "no work folder: "+err.Error(), "")
		return
	}
	defer os.RemoveAll(work)
	src := filepath.Join(work, "timetable.fet")
	if err := cl.download(j.ID, src); err != nil {
		say("Download failed: %v", err)
		_ = cl.fail(j.ID, "error", "download: "+trim(err.Error(), 200), "")
		return
	}
	start := time.Now()
	beat := func(placed int) bool {
		cancel, err := cl.beat(j.ID, fmt.Sprintf("FET running for %d minutes", int(time.Since(start).Minutes())), placed)
		if err != nil {
			logf("beat: %v", err)
			var se *siteError
			return errors.As(err, &se) && (se.status == 401 || se.status == 404)
		}
		return cancel
	}
	stopAwake := keepAwake()
	state, log, result := runFET(fet, src, filepath.Join(work, "out"), j.TimeLimitSeconds, beat)
	stopAwake()
	secs := int(time.Since(start).Seconds())
	switch state {
	case "done":
		sum, err := cl.upload(j.ID, result, log, secs)
		if err != nil {
			say("Sending the result failed: %v", err)
			return
		}
		say("Sent back: %s", sum)
	case "stopped":
		say("Stopped: the generation was cancelled on the website")
	default:
		if err := cl.fail(j.ID, state, "", log); err != nil {
			logf("fail: %v", err)
		}
		say("Could not finish: %s", state)
	}
}

// How often the helper tells the website how many lessons FET has placed (only when the number has changed), and
// how often it tells it anyway that it is still working.
const progressEvery = 5 * time.Second
const beatEvery = 30 * time.Second

// placedRe reads FET's running log (logs/max_placed_activities.txt), which gains a line each time FET reaches a new
// best: "At time 0 h 0 m 6 s, FET reached 657 activities placed".
var placedRe = regexp.MustCompile(`reached (\d+) activities placed`)

// placedSoFar returns the highest number of lessons FET has placed so far (-1 if not known yet).
func placedSoFar(outdir string) int {
	f, err := os.Open(filepath.Join(outdir, "logs", "max_placed_activities.txt"))
	if err != nil {
		return -1
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return -1
	}
	from := st.Size() - 4096
	if from < 0 {
		from = 0
	}
	buf := make([]byte, st.Size()-from)
	if _, err := f.ReadAt(buf, from); err != nil && len(buf) == 0 {
		return -1
	}
	m := placedRe.FindAllSubmatch(buf, -1)
	if len(m) == 0 {
		return -1
	}
	n := 0
	fmt.Sscan(string(m[len(m)-1][1]), &n)
	return n
}

// runFET runs fet-cl. Every few seconds it reports the lessons placed so far through beat (when the number changed,
// and at least every 30 seconds); beat returning true stops FET.
// Returns the outcome (done, stopped, timeout, impossible, error), FET's log, and the finished .fet.
func runFET(fet, src, outdir string, limit int, beat func(placed int) bool) (string, string, string) {
	if err := os.MkdirAll(outdir, 0o700); err != nil {
		return "error", err.Error(), ""
	}
	args := []string{"--inputfile=" + src, "--outputdir=" + outdir, fmt.Sprintf("--timelimitseconds=%d", limit), "--htmllevel=0", "--language=en_US",
		"--writetimetablesdayshorizontal=false", "--writetimetablesdaysvertical=false", "--writetimetablestimehorizontal=false",
		"--writetimetablestimevertical=false", "--writetimetablessubgroups=false", "--writetimetablesgroups=false", "--writetimetablesyears=false",
		"--writetimetablesteachers=false", "--writetimetablesteachersfreeperiods=false", "--writetimetablesrooms=false",
		"--writetimetablessubjects=false", "--writetimetablesactivitytags=false", "--writetimetablesactivities=false"}
	outFile := filepath.Join(outdir, "fet-cl-output.txt")
	of, err := os.Create(outFile)
	if err != nil {
		return "error", err.Error(), ""
	}
	cmd := exec.Command(fet, args...)
	cmd.Stdout, cmd.Stderr = of, of
	cmd.Dir = outdir
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		of.Close()
		return "error", "FET could not be started (" + fet + "): " + err.Error(), ""
	}
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	tick := time.NewTicker(progressEvery)
	defer tick.Stop()
	lastSent, lastBeat := -1, time.Now()
	hard := time.After(time.Duration(limit+180) * time.Second) // FET stops itself at the limit; this is a safety net
	stopped, overtime := false, false
loop:
	for {
		select {
		case <-waited:
			break loop
		case <-tick.C:
			n := placedSoFar(outdir)
			if n != lastSent || time.Since(lastBeat) >= beatEvery {
				lastSent, lastBeat = n, time.Now()
				if beat(n) {
					stopped = true
					_ = cmd.Process.Kill()
				}
			}
		case <-hard:
			overtime = true
			_ = cmd.Process.Kill()
		}
	}
	of.Close()
	outB, _ := os.ReadFile(outFile)
	out := string(outB)
	log := ""
	for _, n := range []string{"result.txt", "max_placed_activities.txt"} {
		if b, err := os.ReadFile(filepath.Join(outdir, "logs", n)); err == nil {
			log += "--- " + n + " ---\n" + tail(string(b), 20000) + "\n"
		}
	}
	var keep []string
	for _, l := range strings.Split(out, "\n") {
		if !strings.Contains(l, "Long_Name") {
			keep = append(keep, strings.TrimRight(l, "\r"))
		}
	}
	log += "--- fet-cl ---\n" + tail(strings.Join(keep, "\n"), 20000)
	if stopped {
		return "stopped", log, ""
	}
	if overtime {
		return "timeout", log, ""
	}
	found := ""
	_ = filepath.WalkDir(filepath.Join(outdir, "timetables"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, "_data_and_timetable.fet") && !strings.Contains(filepath.Base(p), "highest") {
			found = p
		}
		return nil
	})
	low := strings.ToLower(out + log)
	switch {
	case found != "" && strings.Contains(low, "simulation successful"):
		return "done", log, found
	case strings.Contains(low, "time exceeded") || strings.Contains(low, "interrupted") || strings.Contains(low, "time limit"):
		return "timeout", log, ""
	case strings.Contains(low, "impossible") || strings.Contains(low, "data is wrong") || strings.Contains(low, "cannot"):
		return "impossible", log, ""
	}
	return "error", log, ""
}

func tail(s string, n int) string {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}
func trim(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// fetPath: the fet-cl shipped with the helper (Windows: fet\fet-cl.exe beside it; Mac: beside it in the app),
// or --fet, or fet-cl on the PATH (testing on Linux).
func fetPath() string {
	if O.fet != "" {
		return O.fet
	}
	if c := loadConf(); c.Fet != "" {
		return c.Fet
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		for _, p := range []string{filepath.Join(dir, "fet", "fet-cl.exe"), filepath.Join(dir, "fet-cl.exe"), filepath.Join(dir, "fet-cl"), filepath.Join(dir, "fet", "fet-cl")} {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	if p, err := exec.LookPath("fet-cl"); err == nil {
		return p
	}
	return "fet-cl"
}

var verRe = regexp.MustCompile(`(\d+\.\d+\.\d+)`)

func fetVersion(fet string) string {
	cmd := exec.Command(fet, "--version")
	hideWindow(cmd)
	done := make(chan []byte, 1)
	go func() { b, _ := cmd.CombinedOutput(); done <- b }()
	select {
	case b := <-done:
		if m := verRe.FindString(string(b)); m != "" {
			return m
		}
	case <-time.After(20 * time.Second):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}
	return ""
}
