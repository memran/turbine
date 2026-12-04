package database

import (
	"context"
	"database/sql"
	"sync"
)

type ConnPool struct {
	db       *sql.DB
	pool     chan *sql.Conn
	poolSize int
	mu       sync.Mutex
	owned    map[*sql.Conn]bool
	closed   bool
}

func NewConnPool(db *sql.DB, size int) *ConnPool {
	if size <= 0 {
		return nil
	}
	return &ConnPool{
		db:       db,
		pool:     make(chan *sql.Conn, size),
		poolSize: size,
		owned:    make(map[*sql.Conn]bool),
	}
}

func (p *ConnPool) Init() error {
	for i := 0; i < p.poolSize; i++ {
		conn, err := p.db.Conn(context.Background())
		if err != nil {
			// Return the connections acquired so far instead of leaking them.
			p.Close()
			return err
		}
		p.mu.Lock()
		p.owned[conn] = true
		p.mu.Unlock()
		p.pool <- conn
	}
	return nil
}

func (p *ConnPool) Get() *sql.Conn {
	select {
	case conn := <-p.pool:
		if conn == nil {
			return nil
		}
		p.mu.Lock()
		p.owned[conn] = false
		p.mu.Unlock()
		return conn
	default:
		return nil
	}
}

func (p *ConnPool) Put(conn *sql.Conn) {
	if conn == nil {
		return
	}

	// Hold the lock across the non-blocking send so Close cannot drain the
	// pool between the closed check and the enqueue.
	p.mu.Lock()
	defer p.mu.Unlock()

	_, owned := p.owned[conn]
	if !owned || p.closed {
		conn.Close()
		return
	}

	select {
	case p.pool <- conn:
	default:
		conn.Close()
	}
}

// Close marks the pool closed and releases idle connections. The channel is
// intentionally not closed: in-flight requests may still call Put, and sending
// on a closed channel panics.
func (p *ConnPool) Close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	p.owned = nil
	p.mu.Unlock()

	for {
		select {
		case conn := <-p.pool:
			if conn != nil {
				conn.Close()
			}
		default:
			return
		}
	}
}

func (p *ConnPool) Size() int {
	return p.poolSize
}

func (p *ConnPool) Available() int {
	return len(p.pool)
}
