package ws

// writer.go is the writing side: one goroutine owns the socket, so frames
// never interleave and a write timeout has one place to apply.

import "time"

// writeLoop writes queued frames, control frames first, until a Close frame is
// written or the connection is torn down.
func (c *Conn) writeLoop() {
	defer close(c.wdone)
	for {
		select {
		case f := <-c.ctrl:
			if c.write(f) {
				return
			}
			continue
		default:
		}
		select {
		case f := <-c.ctrl:
			if c.write(f) {
				return
			}
		case f := <-c.data:
			if c.write(f) {
				return
			}
		case <-c.quit:
			return
		}
	}
}

// write writes one frame within the write timeout, and reports whether the
// writer is done: after a Close frame, or a write that failed, which is a
// client disconnect.
func (c *Conn) write(f out) bool {
	if c.cfg.WriteTimeout > 0 {
		_ = c.nc.SetWriteDeadline(time.Now().Add(c.cfg.WriteTimeout))
	}
	if _, err := c.nc.Write(f.b); err != nil {
		c.fail()
		return true
	}
	return f.closeFrame
}

// pingLoop queues a Ping on every interval. A client that does not answer is
// found by the idle timeout, not here.
func (c *Conn) pingLoop() {
	ticker := time.NewTicker(c.cfg.PingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			select {
			case c.ctrl <- out{b: AppendFrame(nil, OpPing, nil)}:
			default:
			}
		case <-c.closingCh:
			return
		case <-c.quit:
			return
		}
	}
}
