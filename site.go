package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"
)

// client talks to the website's helper API (api/genw.php). The key goes in the X-EE-Key header.
type client struct {
	api, key string
	hc       *http.Client
}

type siteError struct {
	status        int
	code, message string
}

func (e *siteError) Error() string {
	if e.message != "" {
		return e.message
	}
	return fmt.Sprintf("the website answered %d", e.status)
}

// errBlocked: the website (or something between) answered with a web page instead of data. The host's bot check
// ("One moment, please...") does this to programs that are not browsers.
var errBlocked = errors.New("the website answered with a web page instead of data: its bot protection may be blocking this helper. Tell the site administrator (stage 97 notes)")

func newClient(site, key, proxy string) *client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if proxy != "" {
		if u, err := url.Parse(proxy); err == nil {
			tr.Proxy = http.ProxyURL(u)
		}
	}
	return &client{api: strings.TrimRight(site, "/") + "/api/genw.php", key: key, hc: &http.Client{Timeout: 5 * time.Minute, Transport: tr}}
}

func (c *client) do(req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", fmt.Sprintf("EE-Generation-Helper/%s (%s %s)", version, runtime.GOOS, runtime.GOARCH))
	req.Header.Set("Accept", "application/json, application/octet-stream")
	if c.key != "" {
		req.Header.Set("X-EE-Key", c.key)
	}
	res, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	ct := res.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "text/html") {
		res.Body.Close()
		return nil, errBlocked
	}
	if res.StatusCode >= 300 {
		defer res.Body.Close()
		var j struct{ Code, Message string }
		_ = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&j)
		return nil, &siteError{status: res.StatusCode, code: j.Code, message: j.Message}
	}
	return res, nil
}

func (c *client) call(action string, data map[string]any, out any) error {
	if data == nil {
		data = map[string]any{}
	}
	data["action"] = action
	b, _ := json.Marshal(data)
	req, _ := http.NewRequest("POST", c.api, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	res, err := c.do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if out == nil {
		out = &map[string]any{}
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out); err != nil {
		return fmt.Errorf("the website's answer could not be read: %v", err)
	}
	return nil
}

type pairAnswer struct {
	DeviceCode, UserCode, ApproveURL string
	ExpiresIn, Interval              int
}
type pollAnswer struct {
	State, Key, School string
	Computer           struct {
		ID   int
		Name string
	}
}
type job struct {
	ID               int
	Name             string
	TimeLimitSeconds int
	FileBytes        int64
}

func (c *client) pairStart(name, osn, ver string) (pairAnswer, error) {
	var r pairAnswer
	err := c.call("pair.start", map[string]any{"name": name, "os": osn, "helperVersion": ver}, &r)
	if err == nil && (r.DeviceCode == "" || r.UserCode == "") {
		err = errors.New("the website did not give a code")
	}
	return r, err
}
func (c *client) pairPoll(dev string) (pollAnswer, error) {
	var r pollAnswer
	err := c.call("pair.poll", map[string]any{"deviceCode": dev}, &r)
	return r, err
}
func (c *client) hello(fetVer string) (int, error) {
	var r struct{ PollSeconds int }
	err := c.call("hello", map[string]any{"helperVersion": version, "fetVersion": fetVer, "os": osName()}, &r)
	return r.PollSeconds, err
}
func (c *client) next() (*job, int, error) {
	var r struct {
		Job         *job
		PollSeconds int
	}
	err := c.call("job.next", nil, &r)
	return r.Job, r.PollSeconds, err
}
func (c *client) beat(id int, progress string, placed int) (bool, error) {
	var r struct{ Cancel bool }
	d := map[string]any{"jobId": id, "progress": progress}
	if placed >= 0 {
		d["placed"] = placed
	}
	err := c.call("job.beat", d, &r)
	return r.Cancel, err
}
func (c *client) fail(id int, kind, message, log string) error {
	return c.call("job.fail", map[string]any{"jobId": id, "kind": kind, "message": message, "log": log}, nil)
}
func (c *client) leave() error { return c.call("leave", nil, nil) }

func (c *client) download(id int, path string) error {
	b, _ := json.Marshal(map[string]any{"action": "job.file", "jobId": id})
	req, _ := http.NewRequest("POST", c.api, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	res, err := c.do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, io.LimitReader(res.Body, 200<<20))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

func (c *client) upload(id int, path, log string, seconds int) (string, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("jobId", fmt.Sprint(id))
	_ = w.WriteField("seconds", fmt.Sprint(seconds))
	_ = w.WriteField("log", log)
	fw, _ := w.CreateFormFile("file", "result.fet")
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(fw, f)
	f.Close()
	if err != nil {
		return "", err
	}
	w.Close()
	req, _ := http.NewRequest("POST", c.api+"?a=result", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	res, err := c.do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var r struct{ Summary string }
	_ = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&r)
	return r.Summary, nil
}
