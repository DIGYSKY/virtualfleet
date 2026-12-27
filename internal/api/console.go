package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// ConsoleProtocol is the WebSocket subprotocol of the consoles.
const ConsoleProtocol = "virtualfleet.console.v1"

// Why a console ended, as the close code of its WebSocket. Another normal end
// is websocket.StatusNormalClosure: the shell or the instance ended.
const (
	ConsoleFailed    websocket.StatusCode = 4000
	ConsoleLoggedOut websocket.StatusCode = 4001
	ConsoleIdle      websocket.StatusCode = 4002
	ConsoleTaken     websocket.StatusCode = 4003
)

const (
	maxConsoleSize = 1000 // characters
	maxTyped       = 1 << 20
	consoleBuffer  = 32 << 10
	pongTimeout    = 20 * time.Second
	maxCloseReason = 123 // bytes, from RFC 6455
)

// ConsoleMessage is a text message of a console.
type ConsoleMessage struct {
	Type    string `json:"type"`              // resize or active from the client, idle from the server
	Columns int    `json:"columns,omitempty"` // resize
	Rows    int    `json:"rows,omitempty"`    // resize
	Seconds int    `json:"seconds,omitempty"` // idle: the time left
}

func (h *handler) OpenConsole(w http.ResponseWriter, r *http.Request, name string, p apiv1.OpenConsoleParams) {
	req := core.ConsoleRequest{Name: name, Kind: instance.Kind(p.Type), ConsoleOptions: instance.ConsoleOptions{
		Mode: instance.ConsoleMode(p.Mode), Shell: p.Shell, User: p.User, Columns: p.Columns, Rows: p.Rows,
	}}
	if err := checkConsole(p); err != nil {
		h.fail(w, err)
		return
	}
	// Protect has checked the origin, but not for the local socket: Accept does
	// it again.
	link, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{ConsoleProtocol}})
	if err != nil {
		return // it has answered
	}
	link.SetReadLimit(maxTyped)
	// This request lasts: the audit log has an entry for each of its ends.
	seen := note(w)
	seen.skip = true
	log := func(action string, details map[string]string) {
		entry := seen.entry
		entry.Action, entry.Details = action, details
		h.record(r.Context(), &observed{entry: entry})
	}
	// From here on, the only answer that a browser shows is the close code.
	console, err := h.service.Console(r.Context(), req)
	if err != nil {
		seen.failed(err)
		log("openConsole", map[string]string{"mode": string(p.Mode)})
		code, reason := h.explainConsole(err)
		_ = link.Close(code, reason)
		return
	}
	mode := string(console.Mode)
	log("openConsole", map[string]string{"mode": mode})
	opened := time.Now()
	work, cancel := context.WithCancel(context.WithoutCancel(r.Context()))
	code, reason := h.runConsole(work, link, console)
	_ = link.Close(code, reason) // it may be gone already
	cancel()                     // not before: it cuts the WebSocket, which would not say why
	if err := console.Close(); err != nil {
		h.log.Warn("the console may still run", "instance", name, "error", err)
	}
	log("closeConsole", map[string]string{"mode": mode, "reason": reason, "lasted": time.Since(opened).Round(time.Second).String()})
}

func checkConsole(p apiv1.OpenConsoleParams) error {
	if err := checkType(p.Type); err != nil {
		return err
	}
	if p.Mode != "" && !p.Mode.Valid() {
		return instance.Errorf(instance.CodeInvalid, "unknown console %q: use screen, serial or shell", p.Mode)
	}
	if p.Columns != 0 && !validSize(p.Columns) || p.Rows != 0 && !validSize(p.Rows) {
		return instance.Errorf(instance.CodeInvalid, "columns and rows must be between 0 and %d", maxConsoleSize)
	}
	return nil
}

func validSize(n int) bool { return n >= 1 && n <= maxConsoleSize }

// runConsole links the WebSocket and the console until one of them ends, and
// says why. The caller must then cancel work.
func (h *handler) runConsole(work context.Context, link *websocket.Conn, console *core.Console) (websocket.StatusCode, string) {
	shown, typed := make(chan error, 1), make(chan error, 1)
	go func() { shown <- show(work, link, console) }()
	go func() { typed <- h.typeInto(work, link, console) }()
	ping := time.NewTicker(pingInterval)
	defer ping.Stop()
	gone := make(chan struct{}, 1)
	for {
		select {
		case err := <-shown:
			if console.Cause() != nil { // the server cut it
				return h.explainConsole(console.Cause())
			}
			if err != nil {
				return h.explainConsole(err)
			}
			return websocket.StatusNormalClosure, "the console ended"
		case err := <-typed: // the client left, or the console no longer takes anything
			if websocket.CloseStatus(err) == -1 && console.Cause() != nil {
				return h.explainConsole(console.Cause())
			}
			return websocket.StatusNormalClosure, "the client left"
		case <-console.Ended():
			return h.explainConsole(console.Cause())
		case left := <-console.Idle:
			_ = writeMessage(work, link, ConsoleMessage{Type: "idle", Seconds: int(left.Seconds())})
		case <-ping.C: // detects a client that has gone away
			go func() {
				ctx, cancel := context.WithTimeout(work, pongTimeout)
				defer cancel()
				if err := link.Ping(ctx); err != nil {
					select {
					case gone <- struct{}{}:
					default:
					}
				}
			}()
		case <-gone:
			return websocket.StatusPolicyViolation, "the client no longer answers"
		}
	}
}

// show sends what the console shows. It returns nil when the console ends.
func show(ctx context.Context, link *websocket.Conn, console io.Reader) error {
	buffer := make([]byte, consoleBuffer)
	for {
		n, err := console.Read(buffer)
		if n > 0 {
			if err := link.Write(ctx, websocket.MessageBinary, buffer[:n]); err != nil {
				return nil //nolint:nilerr // the client has left
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// typeInto gives the console what comes from the client, until one of them ends.
func (h *handler) typeInto(ctx context.Context, link *websocket.Conn, console *core.Console) error {
	write := console.Write
	if console.Mode == instance.Screen { // its protocol talks even when nobody touches anything
		write = console.Pass
	}
	for {
		kind, data, err := link.Read(ctx)
		if err != nil {
			return err
		}
		if kind == websocket.MessageBinary {
			if _, err := write(data); err != nil {
				return err
			}
			continue
		}
		var message ConsoleMessage
		if err := json.Unmarshal(data, &message); err != nil {
			continue // from a later version
		}
		switch {
		case message.Type == "active":
			console.Touch()
		case message.Type == "resize" && validSize(message.Columns) && validSize(message.Rows):
			if err := console.Resize(message.Columns, message.Rows); err != nil {
				h.log.Debug("resize a console", "error", err) // it may just have ended
			}
		}
	}
}

func writeMessage(ctx context.Context, link *websocket.Conn, message ConsoleMessage) error {
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	return link.Write(ctx, websocket.MessageText, data)
}

func (h *handler) explainConsole(err error) (websocket.StatusCode, string) {
	var known *instance.Error
	switch {
	case errors.Is(err, core.ErrIdle):
		return ConsoleIdle, core.ErrIdle.Error()
	case errors.Is(err, core.ErrTaken):
		return ConsoleTaken, core.ErrTaken.Error()
	case errors.Is(err, core.ErrStopping):
		return websocket.StatusGoingAway, core.ErrStopping.Error()
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded): // by session.Bind
		return ConsoleLoggedOut, "the session was closed, or no longer has the right"
	case errors.As(err, &known):
		return ConsoleFailed, closeReason(string(known.Code) + ": " + known.Message)
	default: // like fail: the cause goes to the logs only
		h.log.Error("console failed", "error", err)
		return ConsoleFailed, string(instance.CodeInternal) + ": see the server logs"
	}
}

func closeReason(text string) string {
	if len(text) <= maxCloseReason {
		return text
	}
	text = text[:maxCloseReason]
	for !utf8.ValidString(text) {
		text = text[:len(text)-1]
	}
	return text
}
