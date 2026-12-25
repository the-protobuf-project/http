// Copyright 2026 The Protobuf Project authors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"net"
	"sync/atomic"
	"syscall"
	"time"
)

// The local ports the load connects from: below those the system hands out.
const firstLocal, locals = 20000, 24000

// spare counts the connections that needed another port than their own.
var spare atomic.Int64

// connect opens connection i from a local port it chooses. Left to itself, macOS
// gives a process about 16,000 local ports, whatever the number of server ports;
// chosen, each of them serves once for every port of the server. The connection
// is reset when it is closed, so the next run finds its ports free.
func connect(c config, i int) (net.Conn, error) {
	server, slot := i%c.ports, i/c.ports
	var err error
	for try := range 5 { // Another program may hold the port.
		local := firstLocal + slot
		if try > 0 { // Beyond those of the first tries, so none is taken from them.
			local = firstLocal + locals + int(spare.Add(1))%4000
		}
		d := net.Dialer{Timeout: 10 * time.Second, Control: reuse, LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: local}}
		var conn net.Conn
		conn, err = d.DialContext(context.Background(), "tcp4", fmt.Sprintf("127.0.0.1:%d", c.port+server))
		if err == nil {
			return conn, conn.(*net.TCPConn).SetLinger(0)
		}
	}
	return nil, err
}

// reuse lets several connections share a local port.
func reuse(_, _ string, raw syscall.RawConn) error {
	var failed error
	err := raw.Control(func(fd uintptr) {
		failed = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
		if failed == nil {
			failed = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEPORT, 1)
		}
	})
	if err != nil {
		return err
	}
	return failed
}
