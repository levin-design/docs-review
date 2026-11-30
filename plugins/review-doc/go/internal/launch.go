package app

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Make sure the review server is running, and find its port.

const (
	waitDefault    = 3.0
	healthTimeout  = 500 * time.Millisecond
	serverInfoFile = "server.json"
	serverLogFile  = "server.log"
)

func serverInfoPath(home string) string { return filepath.Join(orHome(home), serverInfoFile) }
func serverLogPath(home string) string  { return filepath.Join(orHome(home), serverLogFile) }

var noProxyClient = &http.Client{
	Timeout: healthTimeout,
	Transport: &http.Transport{
		Proxy: nil,
	},
}

func readServerInfo(home string) map[string]any {
	data, err := os.ReadFile(serverInfoPath(home))
	if err != nil {
		return nil
	}
	var info map[string]any
	if json.Unmarshal(data, &info) != nil {
		return nil
	}
	port, ok := info["port"].(float64)
	if !ok || port <= 0 || port >= 65536 {
		return nil
	}
	return info
}

func health(port int) map[string]any {
	resp, err := noProxyClient.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/api/health")
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil
	}
	var got map[string]any
	if json.Unmarshal(body, &got) != nil {
		return nil
	}
	if ok, _ := got["ok"].(bool); !ok {
		return nil
	}
	if p, _ := got["port"].(float64); int(p) != port {
		return nil
	}
	return got
}

// StopServer asks the server on port to stop. True once it no longer answers.
func StopServer(port int, wait time.Duration) bool {
	data, _ := json.Marshal(map[string]any{})
	req, err := http.NewRequest("POST", "http://127.0.0.1:"+strconv.Itoa(port)+"/api/stop", strings.NewReader(string(data)))
	if err == nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://127.0.0.1:"+strconv.Itoa(port))
		if resp, e := noProxyClient.Do(req); e == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
	}
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		if health(port) == nil {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

func spawnServer(home string) error {
	home = orHome(home)
	if err := os.MkdirAll(home, 0o755); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "server")
	cmd.Dir = home
	cmd.Env = append(os.Environ(), "REVIEW_DOC_HOME="+home)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.SysProcAttr = detachedProcAttr()
	return cmd.Start()
}

type versionKeyT struct {
	nums    []int
	release int
}

func versionKey(v string) versionKeyT {
	main, pre, hasPre := strings.Cut(v, "-")
	var nums []int
	for _, part := range strings.Split(main, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return versionKeyT{nums: []int{-1}, release: 0}
		}
		nums = append(nums, n)
	}
	release := 1
	if hasPre && pre != "" {
		release = 0
	}
	return versionKeyT{nums: nums, release: release}
}

func (a versionKeyT) less(b versionKeyT) bool {
	n := len(a.nums)
	if len(b.nums) > n {
		n = len(b.nums)
	}
	for i := 0; i < n; i++ {
		av, bv := 0, 0
		if i < len(a.nums) {
			av = a.nums[i]
		}
		if i < len(b.nums) {
			bv = b.nums[i]
		}
		if av != bv {
			return av < bv
		}
	}
	return a.release < b.release
}

func ours(info map[string]any) map[string]any {
	port, _ := info["port"].(float64)
	got := health(int(port))
	if got == nil {
		return nil
	}
	gp, _ := got["pid"].(float64)
	ip, _ := info["pid"].(float64)
	if int(gp) != int(ip) {
		return nil
	}
	return got
}

// EnsureServer answers (port, "") when a server of this version answers for this
// home folder, and (0, reason) otherwise.
func EnsureServer(home string, wait time.Duration, needFrame bool) (int, string) {
	if os.Getenv("REVIEW_DOC_NO_SERVER") != "" {
		return 0, "server disabled by REVIEW_DOC_NO_SERVER"
	}
	home = orHome(home)
	if wait == 0 {
		wait = time.Duration(waitDefault * float64(time.Second))
	}
	mine := versionKey(Version())

	usable := func(got map[string]any) bool {
		if got == nil {
			return false
		}
		v, _ := got["version"].(string)
		if versionKey(v).less(mine) {
			return false
		}
		if needFrame {
			port, _ := got["port"].(float64)
			fp, _ := got["framePort"].(float64)
			return int(fp) == int(port)+100
		}
		return true
	}

	if info := readServerInfo(home); info != nil {
		got := ours(info)
		if usable(got) {
			port, _ := info["port"].(float64)
			return int(port), ""
		}
		if got != nil {
			port, _ := info["port"].(float64)
			StopServer(int(port), 2*time.Second)
		}
	}
	if err := spawnServer(home); err != nil {
		return 0, "could not start the review server: " + err.Error()
	}
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
		if info := readServerInfo(home); info != nil {
			if usable(ours(info)) {
				port, _ := info["port"].(float64)
				return int(port), ""
			}
		}
	}
	last := lastLogLine(home)
	why := "the review server did not answer in time"
	if last != "" {
		why += " (" + last + ")"
	}
	return 0, why + "; details in " + serverLogPath(home)
}

func lastLogLine(home string) string {
	data, err := os.ReadFile(serverLogPath(home))
	if err != nil {
		return ""
	}
	lines := strings.Split(string(data), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if s := strings.TrimSpace(lines[i]); s != "" {
			return s
		}
	}
	return ""
}
