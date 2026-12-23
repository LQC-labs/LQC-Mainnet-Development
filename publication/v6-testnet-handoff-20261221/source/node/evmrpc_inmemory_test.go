//go:build linux

package node

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// memoryListener transports net.Pipe connections to net/http without creating
// an OS socket. The process network fence remains active during this test.
type memoryListener struct {
	accepted chan net.Conn
	closed   chan struct{}
	once     sync.Once
}

func newMemoryListener() *memoryListener {
	return &memoryListener{accepted: make(chan net.Conn, 4), closed: make(chan struct{})}
}

func (l *memoryListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.accepted:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *memoryListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *memoryListener) Addr() net.Addr { return memoryAddr{} }

func (l *memoryListener) dial(ctx context.Context) (net.Conn, error) {
	server, client := net.Pipe()
	select {
	case l.accepted <- server:
		return client, nil
	case <-l.closed:
		_ = server.Close()
		_ = client.Close()
		return nil, net.ErrClosed
	case <-ctx.Done():
		_ = server.Close()
		_ = client.Close()
		return nil, ctx.Err()
	}
}

type memoryAddr struct{}

func (memoryAddr) Network() string { return "memory" }
func (memoryAddr) String() string  { return "127.0.0.1:8545" }

func TestRPCTransportLimitsAndCancellationWithoutSocket(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	listener := newMemoryListener()
	rpc, err := newEVMRPCHandler(&evmReadAPI{})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	server := serveEVMRPC(ctx, listener, rpc, nil)
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return listener.dial(ctx)
	}}
	client := &http.Client{Transport: transport, Timeout: 4 * time.Second}
	defer func() {
		client.CloseIdleConnections()
		transport.CloseIdleConnections()
	}()
	post := func(body string) *http.Response {
		t.Helper()
		response, err := client.Post("http://"+server.address+"/", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	call := `{"jsonrpc":"2.0","id":1,"method":"eth_notExposed","params":[]}`
	oversized := post(strings.Repeat(" ", 1024*1024) + call)
	_, _ = io.Copy(io.Discard, oversized.Body)
	_ = oversized.Body.Close()
	if oversized.StatusCode < 400 {
		t.Fatalf("HTTP body cap not enforced: status=%d", oversized.StatusCode)
	}
	batch := post("[" + strings.Repeat(call+",", 16) + call + "]")
	data, err := io.ReadAll(batch.Body)
	_ = batch.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if batch.StatusCode < 400 && !strings.Contains(strings.ToLower(string(data)), "batch") {
		t.Fatalf("batch cap not enforced: status=%d data=%s", batch.StatusCode, data)
	}

	cancel()
	if err := server.Close(); err != nil {
		t.Fatalf("close after parent cancellation: %v", err)
	}
	select {
	case <-server.done:
	case <-time.After(time.Second):
		t.Fatal("HTTP serve loop did not stop after cancellation")
	}
}
