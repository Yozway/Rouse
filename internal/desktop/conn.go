package desktop

import (
	"encoding/binary"
	"errors"
	"io"
	"sync"
)

// Conn is a message connection: a WebSocket, or a channel on the helper pipe.
type Conn interface {
	ReadMessage() (binary bool, data []byte, err error)
	WriteMessage(binary bool, data []byte) error
	Close() error
}

// ---- Framed pipe multiplexing (agent ⇄ session helper) ----

// Frame types on the helper pipe.
const (
	FText   = 1
	FBinary = 2
	FOpen   = 3 // payload: JSON open request
	FClose  = 4
)

// Mux multiplexes channels over one byte stream. Channel 0 is control.
type Mux struct {
	rw     io.ReadWriteCloser
	wmu    sync.Mutex
	mu     sync.Mutex
	chans  map[uint32]*MuxConn
	OnOpen func(id uint32, payload []byte, c *MuxConn)
	closed chan struct{}
	once   sync.Once
}

func NewMux(rw io.ReadWriteCloser) *Mux {
	return &Mux{rw: rw, chans: map[uint32]*MuxConn{}, closed: make(chan struct{})}
}

// MuxConn is one channel.
type MuxConn struct {
	m      *Mux
	id     uint32
	in     chan muxMsg
	once   sync.Once
	closed chan struct{}
}

type muxMsg struct {
	bin  bool
	data []byte
}

func (m *Mux) write(id uint32, typ byte, data []byte) error {
	m.wmu.Lock()
	defer m.wmu.Unlock()
	var h [9]byte
	binary.BigEndian.PutUint32(h[0:], id)
	h[4] = typ
	binary.BigEndian.PutUint32(h[5:], uint32(len(data)))
	if _, err := m.rw.Write(h[:]); err != nil {
		return err
	}
	_, err := m.rw.Write(data)
	return err
}

// Chan returns (creating) channel id.
func (m *Mux) Chan(id uint32) *MuxConn {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.chans[id]; ok {
		return c
	}
	c := &MuxConn{m: m, id: id, in: make(chan muxMsg, 64), closed: make(chan struct{})}
	m.chans[id] = c
	return c
}

// Open asks the far side to open channel id with payload.
func (m *Mux) Open(id uint32, payload []byte) (*MuxConn, error) {
	c := m.Chan(id)
	return c, m.write(id, FOpen, payload)
}

// Run reads frames until the stream ends.
func (m *Mux) Run() error {
	defer m.shutdown()
	var h [9]byte
	for {
		if _, err := io.ReadFull(m.rw, h[:]); err != nil {
			return err
		}
		id := binary.BigEndian.Uint32(h[0:])
		typ := h[4]
		n := binary.BigEndian.Uint32(h[5:])
		if n > 64<<20 {
			return errors.New("frame too large")
		}
		buf := make([]byte, n)
		if _, err := io.ReadFull(m.rw, buf); err != nil {
			return err
		}
		switch typ {
		case FOpen:
			c := m.Chan(id)
			if m.OnOpen != nil {
				go m.OnOpen(id, buf, c)
			}
		case FClose:
			m.mu.Lock()
			c := m.chans[id]
			delete(m.chans, id)
			m.mu.Unlock()
			if c != nil {
				c.closeLocal()
			}
		case FText, FBinary:
			c := m.Chan(id)
			select {
			case c.in <- muxMsg{typ == FBinary, buf}:
			case <-c.closed:
			case <-m.closed:
				return nil
			}
		}
	}
}

func (m *Mux) shutdown() {
	m.once.Do(func() {
		close(m.closed)
		m.mu.Lock()
		for id, c := range m.chans {
			c.closeLocal()
			delete(m.chans, id)
		}
		m.mu.Unlock()
		m.rw.Close()
	})
}

// Close shuts the whole mux.
func (m *Mux) Close() { m.shutdown() }

// Done is closed when the mux ends.
func (m *Mux) Done() <-chan struct{} { return m.closed }

func (c *MuxConn) closeLocal() { c.once.Do(func() { close(c.closed) }) }

func (c *MuxConn) ReadMessage() (bool, []byte, error) {
	select {
	case msg := <-c.in:
		return msg.bin, msg.data, nil
	case <-c.closed:
		return false, nil, io.EOF
	case <-c.m.closed:
		return false, nil, io.EOF
	}
}

func (c *MuxConn) WriteMessage(bin bool, data []byte) error {
	select {
	case <-c.closed:
		return io.EOF
	default:
	}
	t := byte(FText)
	if bin {
		t = FBinary
	}
	return c.m.write(c.id, t, data)
}

func (c *MuxConn) Close() error {
	c.m.mu.Lock()
	delete(c.m.chans, c.id)
	c.m.mu.Unlock()
	c.closeLocal()
	return c.m.write(c.id, FClose, nil)
}

// ID returns the channel id.
func (c *MuxConn) ID() uint32 { return c.id }
