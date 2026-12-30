package integrationtest

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/toman92/beart/internal/ipc"
	"github.com/toman92/beart/internal/proto"
	"github.com/toman92/beart/internal/server"
)

var mcpBin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "beart-mcp-bin-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "temp dir: %v\n", err)
		os.Exit(1)
	}
	mcpBin = filepath.Join(dir, "beart-mcp")
	cmd := exec.Command("go", "build", "-o", mcpBin, "github.com/toman92/beart/cmd/beart-mcp")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "build beart-mcp: %v\n", err)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func mcpTestEnv(extra map[string]string) []string {
	defaults := map[string]string{
		"BEART_MCP_REQUEST_TIMEOUT":    "2s",
		"BEART_MCP_PING_TIMEOUT":       "200ms",
		"BEART_MCP_CONNECT_TIMEOUT":    "500ms",
		"BEART_MCP_CONNECT_BUDGET":     "1s",
		"BEART_MCP_CONNECT_BACKOFF":    "20ms",
		"BEART_MCP_KEEPALIVE_INTERVAL": "30s",
		"BEART_REMOTE":                 "",
		"BEART_SOCKET_PATH":            "",
		"BEART_AGENT_TOKEN":            "",
	}
	for k, v := range extra {
		defaults[k] = v
	}
	skip := map[string]bool{}
	for k := range defaults {
		skip[k] = true
	}
	var env []string
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if skip[key] {
			continue
		}
		env = append(env, kv)
	}
	for k, v := range defaults {
		if v == "" {
			continue
		}
		env = append(env, k+"="+v)
	}
	return env
}

type mcpProc struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    *bufio.Reader
	stderr    io.ReadCloser
	stderrBuf *lockedBuffer
	nextID    int
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

func startMCP(t *testing.T, env []string) *mcpProc {
	t.Helper()
	cmd := exec.Command(mcpBin)
	cmd.Env = env
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("stdin: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout: %v", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatalf("stderr: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start beart-mcp: %v", err)
	}
	buf := &lockedBuffer{}
	p := &mcpProc{
		cmd:       cmd,
		stdin:     stdin,
		stdout:    bufio.NewReader(stdout),
		stderr:    stderr,
		stderrBuf: buf,
	}
	t.Cleanup(func() {
		_ = stdin.Close()
		if cmd.Process != nil && cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	})
	go io.Copy(buf, stderr)
	p.handshake(t)
	return p
}

func (p *mcpProc) waitExit(t *testing.T, timeout time.Duration) int {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- p.cmd.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			return 0
		}
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		t.Fatalf("wait: %v", err)
		return -1
	case <-time.After(timeout):
		t.Fatalf("beart-mcp did not exit within %s; stderr=%s", timeout, p.stderrBuf.String())
		return -1
	}
}

func (p *mcpProc) assertNoPanic(t *testing.T) {
	t.Helper()
	if strings.Contains(p.stderrBuf.String(), "panic") {
		t.Fatalf("beart-mcp panicked:\n%s", p.stderrBuf.String())
	}
}

func (p *mcpProc) handshake(t *testing.T) {
	t.Helper()
	resp := p.call(t, "initialize", map[string]any{"protocolVersion": "2024-11-05"}, 3*time.Second)
	if resp["error"] != nil {
		t.Fatalf("initialize: %v", resp["error"])
	}
	if err := p.notify("notifications/initialized", nil); err != nil {
		t.Fatalf("initialized: %v", err)
	}
}

func (p *mcpProc) notify(method string, params any) error {
	msg := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		msg["params"] = params
	}
	raw, _ := json.Marshal(msg)
	_, err := p.stdin.Write(append(raw, '\n'))
	return err
}

func (p *mcpProc) call(t *testing.T, method string, params any, timeout time.Duration) map[string]any {
	t.Helper()
	p.nextID++
	id := p.nextID
	msg := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		msg["params"] = params
	}
	raw, _ := json.Marshal(msg)
	if _, err := p.stdin.Write(append(raw, '\n')); err != nil {
		t.Fatalf("write %s: %v", method, err)
	}

	type readResult struct {
		resp map[string]any
		err  error
	}
	ch := make(chan readResult, 1)
	go func() {
		for {
			line, err := p.stdout.ReadBytes('\n')
			if err != nil {
				ch <- readResult{err: err}
				return
			}
			var resp map[string]any
			if err := json.Unmarshal(line, &resp); err != nil {
				ch <- readResult{err: fmt.Errorf("decode %s: %w (%s)", method, err, line)}
				return
			}
			if respID, ok := resp["id"].(float64); ok && int(respID) == id {
				ch <- readResult{resp: resp}
				return
			}
		}
	}()

	select {
	case got := <-ch:
		if got.err != nil {
			t.Fatalf("read %s: %v", method, got.err)
		}
		return got.resp
	case <-time.After(timeout):
		t.Fatalf("timeout waiting for %s", method)
		return nil
	}
}

func (p *mcpProc) listProjects(t *testing.T, timeout time.Duration) (ok bool, elapsed time.Duration, resp map[string]any) {
	t.Helper()
	start := time.Now()
	resp = p.call(t, "tools/call", map[string]any{
		"name":      "list_projects",
		"arguments": map[string]any{},
	}, timeout)
	elapsed = time.Since(start)
	if resp["error"] != nil {
		return false, elapsed, resp
	}
	result, _ := resp["result"].(map[string]any)
	if result == nil {
		return false, elapsed, resp
	}
	if isErr, _ := result["isError"].(bool); isErr {
		return false, elapsed, resp
	}
	return true, elapsed, resp
}

func (td *testDaemon) restartIPC(t *testing.T) {
	t.Helper()
	td.mu.Lock()
	defer td.mu.Unlock()
	if td.closed {
		t.Fatal("daemon already closed")
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	_ = td.server.Shutdown(shutdownCtx)
	cancel()

	tv := func(ctx context.Context, tokenHash string) (proto.Actor, error) {
		actor, err := td.store.GetActorByToken(td.db.Readers[0], tokenHash)
		if err != nil {
			return proto.Actor{}, fmt.Errorf("actor not found: %w", err)
		}
		if !actor.Enabled {
			return proto.Actor{}, fmt.Errorf("actor disabled")
		}
		return *actor, nil
	}
	limits := ipc.Limits{
		MaxConnections: 64,
		MaxFrameSize:   4 * 1024 * 1024,
		RequestTimeout: 30 * time.Second,
		IdleTimeout:    5 * time.Minute,
		MaxSubQueue:    256,
	}
	srv, err := ipc.NewServer(td.socketPath, td.handler, tv, limits)
	if err != nil {
		t.Fatalf("restart NewServer: %v", err)
	}
	td.writer.SetNotifier(srv)
	td.server = srv
	go srv.Serve()
}

type ctrlProxy struct {
	ln      net.Listener
	backend string
	unix    bool

	mu     sync.Mutex
	mode   string // forward, pause, isolate
	pairs  []*proxyPair
	closed atomic.Bool
}

type proxyPair struct {
	client  net.Conn
	backend net.Conn
	hold    atomic.Bool
}

func startUnixProxy(t *testing.T, listen, backend string) *ctrlProxy {
	t.Helper()
	_ = os.Remove(listen)
	ln, err := net.Listen("unix", listen)
	if err != nil {
		t.Fatalf("proxy listen: %v", err)
	}
	p := &ctrlProxy{ln: ln, backend: backend, unix: true, mode: "forward"}
	go p.serve()
	t.Cleanup(p.close)
	return p
}

func startTCPProxy(t *testing.T, backend string) (*ctrlProxy, string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("tcp proxy listen: %v", err)
	}
	p := &ctrlProxy{ln: ln, backend: backend, unix: false, mode: "forward"}
	go p.serve()
	t.Cleanup(p.close)
	return p, ln.Addr().String()
}

func (p *ctrlProxy) serve() {
	for {
		client, err := p.ln.Accept()
		if err != nil {
			return
		}
		backend, err := p.dialBackend()
		if err != nil {
			_ = client.Close()
			continue
		}
		pair := &proxyPair{client: client, backend: backend}
		p.mu.Lock()
		if p.mode == "pause" {
			pair.hold.Store(true)
		}
		p.pairs = append(p.pairs, pair)
		p.mu.Unlock()
		go p.pump(pair, true)
		go p.pump(pair, false)
	}
}

func (p *ctrlProxy) dialBackend() (net.Conn, error) {
	if p.unix {
		return net.DialTimeout("unix", p.backend, time.Second)
	}
	return net.DialTimeout("tcp", p.backend, time.Second)
}

func (p *ctrlProxy) pump(pair *proxyPair, fromClient bool) {
	src, dst := pair.client, pair.backend
	if !fromClient {
		src, dst = pair.backend, pair.client
	}
	buf := make([]byte, 32*1024)
	for {
		if p.closed.Load() {
			return
		}
		if pair.hold.Load() {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		_ = src.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
		n, err := src.Read(buf)
		if n > 0 {
			if pair.hold.Load() {
				continue
			}
			_ = dst.SetWriteDeadline(time.Now().Add(time.Second))
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			return
		}
	}
}

func (p *ctrlProxy) setMode(mode string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mode = mode
	switch mode {
	case "pause":
		for _, pair := range p.pairs {
			pair.hold.Store(true)
		}
	case "isolate":
		for _, pair := range p.pairs {
			pair.hold.Store(true)
		}
	case "forward":
		for _, pair := range p.pairs {
			pair.hold.Store(false)
		}
	}
}

func (p *ctrlProxy) close() {
	p.closed.Store(true)
	_ = p.ln.Close()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, pair := range p.pairs {
		_ = pair.client.Close()
		_ = pair.backend.Close()
	}
}

func waitUntil(t *testing.T, timeout time.Duration, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}

func TestMCPDaemonRestartMidSession(t *testing.T) {
	td := setupTestDaemon(t)
	mustCreateProject(t, td.newClient(t), "RST", "Restart")

	env := mcpTestEnv(map[string]string{
		"BEART_AGENT_TOKEN": td.userToken,
		"BEART_SOCKET_PATH": td.socketPath,
	})
	mcp := startMCP(t, env)
	ok, _, resp := mcp.listProjects(t, 2*time.Second)
	if !ok {
		t.Fatalf("baseline list_projects: %v", resp)
	}

	td.restartIPC(t)
	waitUntil(t, time.Second, func() bool {
		_, err := os.Stat(td.socketPath)
		return err == nil
	})

	ok, elapsed, resp := mcp.listProjects(t, 2*time.Second)
	if !ok {
		t.Fatalf("list_projects after daemon restart: %v", resp)
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("restart recovery took too long: %s", elapsed)
	}
}

func TestMCPDeployStyleStopReplaceStart(t *testing.T) {
	td := setupTestDaemon(t)
	mustCreateProject(t, td.newClient(t), "DEP", "Deploy")

	env := mcpTestEnv(map[string]string{
		"BEART_AGENT_TOKEN": td.userToken,
		"BEART_SOCKET_PATH": td.socketPath,
	})
	mcp := startMCP(t, env)
	ok, _, resp := mcp.listProjects(t, 2*time.Second)
	if !ok {
		t.Fatalf("baseline list_projects: %v", resp)
	}

	td.mu.Lock()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	_ = td.server.Shutdown(shutdownCtx)
	cancel()
	td.mu.Unlock()

	td.restartIPC(t)

	ok, elapsed, resp := mcp.listProjects(t, 2*time.Second)
	if !ok {
		t.Fatalf("list_projects after deploy-style restart: %v", resp)
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("deploy recovery took too long: %s", elapsed)
	}
}

func TestMCPProxyBlackholeAndIsolate(t *testing.T) {
	td := setupTestDaemon(t)
	mustCreateProject(t, td.newClient(t), "ISO", "Isolate")

	proxySock := filepath.Join(t.TempDir(), "proxy.sock")
	proxy := startUnixProxy(t, proxySock, td.socketPath)

	env := mcpTestEnv(map[string]string{
		"BEART_AGENT_TOKEN": td.userToken,
		"BEART_SOCKET_PATH": proxySock,
	})
	mcp := startMCP(t, env)
	ok, _, resp := mcp.listProjects(t, 2*time.Second)
	if !ok {
		t.Fatalf("baseline list_projects: %v", resp)
	}

	proxy.setMode("pause")
	ok, elapsed, resp := mcp.listProjects(t, 2*time.Second)
	if ok {
		t.Fatal("expected list_projects to fail during blackhole")
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("blackhole call hung: %s resp=%v", elapsed, resp)
	}

	proxy.setMode("isolate")
	ok, elapsed, resp = mcp.listProjects(t, 2*time.Second)
	if !ok {
		t.Fatalf("isolate should recover via a new connection: %v", resp)
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("isolate recovery took too long: %s", elapsed)
	}
}

func TestMCPRemoteProxyBlackholeAndIsolate(t *testing.T) {
	dir := t.TempDir()
	certFile, keyFile := writeIntegrationCert(t, dir)
	cfg := server.Config{
		ListenAddr:  "127.0.0.1:0",
		DataDir:     filepath.Join(dir, "data"),
		TenantID:    "default",
		TLSCertFile: certFile,
		TLSKeyFile:  keyFile,
	}
	srv, tokens, err := server.NewForTest(cfg)
	if err != nil {
		t.Fatalf("NewForTest: %v", err)
	}
	go func() { _ = srv.Serve() }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})

	proxy, proxyAddr := startTCPProxy(t, srv.Addr())
	env := mcpTestEnv(map[string]string{
		"BEART_AGENT_TOKEN": tokens.AgentToken,
		"BEART_REMOTE":      "tls://" + proxyAddr,
		"SSL_CERT_FILE":     certFile,
	})
	mcp := startMCP(t, env)
	ok, _, resp := mcp.listProjects(t, 3*time.Second)
	if !ok {
		t.Fatalf("baseline remote list_projects: %v", resp)
	}

	proxy.setMode("pause")
	ok, elapsed, resp := mcp.listProjects(t, 2*time.Second)
	if ok {
		t.Fatal("expected remote list_projects to fail during blackhole")
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("remote blackhole hung: %s resp=%v", elapsed, resp)
	}

	proxy.setMode("isolate")
	ok, elapsed, resp = mcp.listProjects(t, 3*time.Second)
	if !ok {
		t.Fatalf("remote isolate should recover via a new connection: %v", resp)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("remote isolate recovery took too long: %s", elapsed)
	}
}

func TestMCPSIGTERMDuringStuckCall(t *testing.T) {
	td := setupTestDaemon(t)
	mustCreateProject(t, td.newClient(t), "SIG", "Signal")

	proxySock := filepath.Join(t.TempDir(), "proxy.sock")
	proxy := startUnixProxy(t, proxySock, td.socketPath)

	env := mcpTestEnv(map[string]string{
		"BEART_AGENT_TOKEN":         td.userToken,
		"BEART_SOCKET_PATH":         proxySock,
		"BEART_MCP_REQUEST_TIMEOUT": "10s",
		"BEART_MCP_PING_TIMEOUT":    "5s",
	})
	mcp := startMCP(t, env)
	ok, _, resp := mcp.listProjects(t, 2*time.Second)
	if !ok {
		t.Fatalf("baseline list_projects: %v", resp)
	}

	proxy.setMode("pause")
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = mcp.stdin.Write([]byte(`{"jsonrpc":"2.0","id":99,"method":"tools/call","params":{"name":"list_projects","arguments":{}}}` + "\n"))
	}()
	<-done
	time.Sleep(50 * time.Millisecond)

	start := time.Now()
	if err := mcp.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("SIGTERM: %v", err)
	}
	if code := mcp.waitExit(t, 2*time.Second); code != 0 {
		t.Fatalf("SIGTERM during stuck call exit code %d; stderr=%s", code, mcp.stderrBuf.String())
	}
	mcp.assertNoPanic(t)
	if time.Since(start) > 2*time.Second {
		t.Fatalf("SIGTERM exit took %s", time.Since(start))
	}
}

func TestMCPSIGTERMWhileIdleOnStdin(t *testing.T) {
	td := setupTestDaemon(t)
	env := mcpTestEnv(map[string]string{
		"BEART_AGENT_TOKEN": td.userToken,
		"BEART_SOCKET_PATH": td.socketPath,
	})
	mcp := startMCP(t, env)

	start := time.Now()
	if err := mcp.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("SIGTERM: %v", err)
	}
	if code := mcp.waitExit(t, 2*time.Second); code != 0 {
		t.Fatalf("idle SIGTERM exit code %d; stderr=%s", code, mcp.stderrBuf.String())
	}
	mcp.assertNoPanic(t)
	if time.Since(start) > 2*time.Second {
		t.Fatalf("idle SIGTERM exit took %s", time.Since(start))
	}
}

func TestMCPKeepaliveReconnectThenStdinClose(t *testing.T) {
	td := setupTestDaemon(t)
	mustCreateProject(t, td.newClient(t), "KAL", "Keepalive")

	env := mcpTestEnv(map[string]string{
		"BEART_AGENT_TOKEN":            td.userToken,
		"BEART_SOCKET_PATH":            td.socketPath,
		"BEART_MCP_KEEPALIVE_INTERVAL": "150ms",
	})
	mcp := startMCP(t, env)
	ok, _, resp := mcp.listProjects(t, 2*time.Second)
	if !ok {
		t.Fatalf("baseline list_projects: %v", resp)
	}

	td.restartIPC(t)
	waitUntil(t, 3*time.Second, func() bool {
		return strings.Contains(mcp.stderrBuf.String(), "keepalive reconnect ok")
	})

	if err := mcp.stdin.Close(); err != nil {
		t.Fatalf("close stdin: %v", err)
	}
	if code := mcp.waitExit(t, 2*time.Second); code != 0 {
		t.Fatalf("stdin close after keepalive reconnect exit code %d; stderr=%s", code, mcp.stderrBuf.String())
	}
	mcp.assertNoPanic(t)
}

func TestMCPSIGTERMIdleLooped(t *testing.T) {
	td := setupTestDaemon(t)
	env := mcpTestEnv(map[string]string{
		"BEART_AGENT_TOKEN": td.userToken,
		"BEART_SOCKET_PATH": td.socketPath,
	})
	for i := 0; i < 20; i++ {
		mcp := startMCP(t, env)
		if err := mcp.cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatalf("iter %d SIGTERM: %v", i, err)
		}
		if code := mcp.waitExit(t, 2*time.Second); code != 0 {
			t.Fatalf("iter %d idle SIGTERM exit code %d; stderr=%s", i, code, mcp.stderrBuf.String())
		}
		mcp.assertNoPanic(t)
	}
}

func TestMCPSIGTERMAfterDaemonRestartLooped(t *testing.T) {
	td := setupTestDaemon(t)
	mustCreateProject(t, td.newClient(t), "RST", "RestartLoop")
	env := mcpTestEnv(map[string]string{
		"BEART_AGENT_TOKEN":            td.userToken,
		"BEART_SOCKET_PATH":            td.socketPath,
		"BEART_MCP_KEEPALIVE_INTERVAL": "150ms",
	})
	for i := 0; i < 20; i++ {
		mcp := startMCP(t, env)
		ok, _, resp := mcp.listProjects(t, 2*time.Second)
		if !ok {
			t.Fatalf("iter %d baseline: %v", i, resp)
		}
		td.restartIPC(t)
		waitUntil(t, 3*time.Second, func() bool {
			return strings.Contains(mcp.stderrBuf.String(), "keepalive reconnect ok")
		})
		if err := mcp.cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatalf("iter %d SIGTERM: %v", i, err)
		}
		if code := mcp.waitExit(t, 2*time.Second); code != 0 {
			t.Fatalf("iter %d SIGTERM after restart exit code %d; stderr=%s", i, code, mcp.stderrBuf.String())
		}
		mcp.assertNoPanic(t)
	}
}

func writeIntegrationCert(t *testing.T, dir string) (certFile, keyFile string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "localhost"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	certFile = filepath.Join(dir, "cert.pem")
	keyFile = filepath.Join(dir, "key.pem")
	certOut, err := os.Create(certFile)
	if err != nil {
		t.Fatalf("cert file: %v", err)
	}
	if err := pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
		t.Fatalf("encode cert: %v", err)
	}
	_ = certOut.Close()
	keyBytes, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	keyOut, err := os.OpenFile(keyFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		t.Fatalf("key file: %v", err)
	}
	if err := pem.Encode(keyOut, &pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes}); err != nil {
		t.Fatalf("encode key: %v", err)
	}
	_ = keyOut.Close()
	return certFile, keyFile
}
