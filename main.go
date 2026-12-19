// EE Generation Helper: runs FET on a school computer for enduringeducation.org.
//
// The website never contacts this computer. This program asks the website for work every 30 seconds, downloads a
// timetable (.fet), runs FET's command-line program (fet-cl, shipped beside it) with a time limit, and sends the
// finished timetable back. It never runs anything the website sends: only fet-cl, with fixed options.
//
// How it is started:
//
//	ee-gen-helper            (double-click, Start menu, or the Mac app) connect this computer, or show its status
//	ee-gen-helper setup      (the Windows installer, after installing) the same, then start working in the background
//	ee-gen-helper run        (at login: Windows Run key, Mac LaunchAgent) the background loop
//	ee-gen-helper uninstall  (the Windows uninstaller) disconnect quietly
//	ee-gen-helper pair --console --site URL   (testing) connect, printing instead of showing windows
//	ee-gen-helper run --console --once        (testing) do at most one job, printing progress
//
// No outside libraries: everything is Go's standard library and the operating system's own tools.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"
)

var version = "dev" // set at build time: -ldflags "-X main.version=1.0.0"

const appName = "EE Generation Helper"
const defaultSite = "https://enduringeducation.org"

type opts struct {
	site, fet, name, data, proxy string
	console, once                bool
}

var O opts

func main() {
	mode := ""
	args := os.Args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		mode, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet(appName, flag.ContinueOnError)
	fs.StringVar(&O.site, "site", "", "website address (only used when connecting)")
	fs.StringVar(&O.fet, "fet", "", "path to fet-cl (default: the one shipped with the helper)")
	fs.StringVar(&O.name, "name", "", "name for this computer (default: its own name)")
	fs.StringVar(&O.data, "data", "", "folder for settings and the log (testing)")
	fs.StringVar(&O.proxy, "proxy", "", "web proxy, for example http://proxy.school:8080 (saved)")
	fs.BoolVar(&O.console, "console", runtime.GOOS != "windows" && runtime.GOOS != "darwin", "print instead of showing windows")
	fs.BoolVar(&O.once, "once", false, "do at most one job, then stop (testing)")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	openLog()
	logf("start %s %s mode=%q os=%s/%s", appName, version, mode, runtime.GOOS, runtime.GOARCH)
	var err error
	switch mode {
	case "", "setup":
		err = interactive(mode == "setup")
	case "pair":
		err = pairFlow()
	case "run":
		err = runLoop()
	case "uninstall":
		err = disconnect(false)
	case "status":
		c := loadConf()
		fmt.Println(statusText(c))
	case "version":
		fmt.Println(appName, version)
	default:
		err = fmt.Errorf("unknown command %q", mode)
	}
	if err != nil {
		logf("error: %v", err)
		if O.console || mode == "run" || mode == "uninstall" {
			fmt.Fprintln(os.Stderr, "Error:", err)
		}
		os.Exit(1)
	}
}

func statusText(c conf) string {
	if !c.Paired {
		return "This computer is not connected to a school."
	}
	return fmt.Sprintf("Connected to %s as “%s” (%s).", c.School, c.Computer, c.Site)
}

// interactive: what happens when someone opens the helper. Not connected: connect it. Connected: show the status
// and offer to disconnect. Either way, make sure it starts at login and is working in the background.
func interactive(fromInstaller bool) error {
	if msg := placeProblem(); msg != "" { // Mac: the app must be in Applications first
		alert(appName, msg)
		return nil
	}
	c := loadConf()
	if !c.Paired {
		if fromInstaller || confirm(appName, "Connect this computer to your school on Enduring Education?\n\nIt will then make timetables with FET whenever someone at your school presses Generate on the website, while this computer is switched on.") {
			if err := pairFlow(); err != nil {
				alert(appName, "This computer was not connected.\n\n"+friendly(err))
				return err
			}
			c = loadConf()
		} else {
			return nil
		}
	} else if !fromInstaller {
		if !c.Paired {
			return nil
		}
		ans := choose(appName, statusText(c)+"\n\nTimetables are made in the background whenever this computer is on. You do not need to keep this window open.", "Disconnect", "OK")
		if ans == "Disconnect" {
			if confirm(appName, "Disconnect this computer? It stops making timetables for "+c.School+" at once. To connect it again, open the helper again.") {
				if err := disconnect(true); err != nil {
					alert(appName, friendly(err))
				} else {
					alert(appName, "This computer is disconnected.")
				}
			}
			return nil
		}
	}
	if err := startAtLogin(); err != nil {
		logf("start at login: %v", err)
	}
	if err := startBackground(); err != nil {
		logf("start background: %v", err)
	}
	return nil
}

// pairFlow: asks the website for a code, opens the approval page, and waits for an administrator to approve.
func pairFlow() error {
	c := loadConf()
	site := strings.TrimRight(firstNonEmpty(O.site, c.Site, defaultSite), "/")
	if O.proxy != "" {
		c.Proxy = O.proxy
	}
	cl := newClient(site, "", c.Proxy)
	name := firstNonEmpty(O.name, computerName())
	r, err := cl.pairStart(name, osName(), version)
	if err != nil {
		return err
	}
	logf("pairing code %s", r.UserCode)
	openURL(r.ApproveURL)
	deadline := time.Now().Add(time.Duration(r.ExpiresIn) * time.Second)
	every := time.Duration(max(r.Interval, 3)) * time.Second
	type result struct {
		p   pollAnswer
		err error
	}
	done := make(chan result, 1)
	go func() {
		for time.Now().Before(deadline) {
			time.Sleep(every)
			p, err := cl.pairPoll(r.DeviceCode)
			if err != nil {
				var se *siteError
				if errors.As(err, &se) && se.status >= 400 && se.status < 500 {
					done <- result{err: err}
					return
				}
				logf("poll: %v", err) // network trouble: keep trying
				continue
			}
			if p.State != "waiting" {
				done <- result{p: p}
				return
			}
		}
		done <- result{p: pollAnswer{State: "expired"}}
	}()
	msg := "On the web page that has just opened, sign in if asked, check that the code is\n\n        " + r.UserCode +
		"\n\nand press “Approve this computer”.\n\nIf no page opened, go to The timetable › Generate on the website and type the code."
	var res result
	if O.console {
		fmt.Printf("\nApprove this computer on the website. The code is:\n\n    %s\n\nOpen: %s\n\n", r.UserCode, r.ApproveURL)
		res = <-done
	} else {
		for got := false; !got; {
			select {
			case res = <-done:
				got = true
			default:
				if !okCancel(appName, msg+"\n\nPress OK once you have approved it.") {
					return errors.New("connecting was cancelled")
				}
				select {
				case res = <-done:
					got = true
				case <-time.After(8 * time.Second):
					msg = "Not approved yet. The code is\n\n        " + r.UserCode + "\n\nApprove it on the website (The timetable › Generate), then press OK."
				}
			}
		}
	}
	if res.err != nil {
		return res.err
	}
	switch res.p.State {
	case "approved":
		if err := keySave(site, res.p.Key); err != nil {
			return fmt.Errorf("the key could not be saved in this computer's key store: %v", err)
		}
		c.Site, c.Paired, c.School, c.Computer, c.ComputerID = site, true, res.p.School, res.p.Computer.Name, res.p.Computer.ID
		if err := saveConf(c); err != nil {
			return err
		}
		logf("connected to %s as %s", c.School, c.Computer)
		if O.console {
			fmt.Printf("Connected to %s as %s\n", c.School, c.Computer)
		} else {
			alert(appName, "Connected to "+c.School+".\n\nThis computer now makes timetables in the background whenever it is switched on. You can close this message.")
		}
		return nil
	case "refused":
		return errors.New("an administrator refused this computer on the website")
	default:
		return errors.New("the code ran out before it was approved. Open the helper again for a new code")
	}
}

// disconnect: tells the website (so the computer disappears from its list), deletes the key, stops the background work.
func disconnect(interactiveUI bool) error {
	c := loadConf()
	if c.Site != "" {
		if k, err := keyLoad(c.Site); err == nil && k != "" {
			if err := newClient(c.Site, k, c.Proxy).leave(); err != nil {
				logf("leave: %v", err) // still disconnect here: the administrator can remove it on the website
			}
		}
		_ = keyDelete(c.Site)
	}
	c.Paired, c.School, c.Computer, c.ComputerID = false, "", "", 0
	_ = saveConf(c)
	stopAtLogin()
	logf("disconnected")
	return nil
}

func friendly(err error) string {
	var se *siteError
	if errors.As(err, &se) && se.message != "" {
		return se.message
	}
	return err.Error()
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if strings.TrimSpace(x) != "" {
			return strings.TrimSpace(x)
		}
	}
	return ""
}

func computerName() string {
	if h, err := os.Hostname(); err == nil && h != "" {
		return strings.TrimSuffix(h, ".local")
	}
	return "Computer"
}
