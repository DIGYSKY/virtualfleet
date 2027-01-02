package roothelper

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"time"
)

const (
	// MaxOrder is the size of the longest order.
	MaxOrder = 1 << 10

	maxAnswer = 1 << 16
	patience  = 5 * time.Second // of each side, for the other to send its message
)

// Allowed says whether an account may give orders.
type Allowed func(conn *net.UnixConn) bool

// Answer reads one order, and sends what handle says. An order with a field that nobody
// knows is not an order.
func Answer[Order, Reply any](conn *net.UnixConn, handle func(Order) Reply) {
	AnswerLong(conn, MaxOrder, handle)
}

// AnswerLong is Answer for orders up to limit bytes.
func AnswerLong[Order, Reply any](conn *net.UnixConn, limit int64, handle func(Order) Reply) {
	_ = conn.SetDeadline(time.Now().Add(patience))
	var o Order
	d := json.NewDecoder(io.LimitReader(conn, limit))
	d.DisallowUnknownFields()
	if err := d.Decode(&o); err != nil {
		return
	}
	out := handle(o)
	_ = conn.SetDeadline(time.Now().Add(patience))
	_ = json.NewEncoder(conn).Encode(out)
}

// Ask gives an order to the helper that listens on a socket.
func Ask[Reply, Order any](ctx context.Context, socket string, o Order) (Reply, error) {
	return AskLong[Reply](ctx, socket, o, maxAnswer)
}

// AskLong is Ask for a helper that may have much to say, up to limit bytes.
func AskLong[Reply, Order any](ctx context.Context, socket string, o Order, limit int64) (Reply, error) {
	var out Reply
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return out, err
	}
	defer func() { _ = conn.Close() }()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	if err := json.NewEncoder(conn).Encode(o); err != nil {
		return out, err
	}
	err = json.NewDecoder(io.LimitReader(conn, limit)).Decode(&out)
	return out, err
}
