// Package jobtest stands for the program that runs scripts in a VM.
package jobtest

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"sync"
)

// Script is one that VirtualFleet asked to run.
type Script struct {
	ID        string            `json:"-"`
	File      string            `json:"file"`
	Script    string            `json:"script"`
	Directory string            `json:"directory"`
	Disk      string            `json:"disk"`
	Env       map[string]string `json:"env"`
	Files     []byte            `json:"-"` // the archive
}

// Guest answers for one VM. Like the real one, it runs each script once.
type Guest struct {
	// Run does the work of a script: it returns what it prints, and its code.
	Run func(Script) (string, int)

	mu   sync.Mutex
	done map[string]result
}

type result struct {
	out  string
	code int
}

type message struct {
	Session string  `json:"session"`
	Hello   string  `json:"hello"`
	N       int     `json:"n"`
	From    int     `json:"from"`
	Run     *Script `json:"run"`
	Data    []byte  `json:"data"`
	Start   bool    `json:"start"`
}

// Open gives the other end of the port.
func (g *Guest) Open() io.ReadWriteCloser {
	near, far := net.Pipe()
	go g.serve(far)
	return near
}

func (g *Guest) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	say := func(session string, answer map[string]any) {
		answer["session"] = session
		data, _ := json.Marshal(answer)
		_, _ = conn.Write(append(data, '\n'))
	}
	told, id := false, ""
	var script *Script
	tell := func(session string, from int) {
		g.mu.Lock()
		r, known := g.done[id]
		g.mu.Unlock()
		if !known || told {
			return
		}
		told = true
		if from < len(r.out) {
			say(session, map[string]any{"out": base64.StdEncoding.EncodeToString([]byte(r.out[from:]))})
		}
		say(session, map[string]any{"end": map[string]any{"code": r.code}})
	}
	for lines := bufio.NewReader(conn); ; {
		line, err := lines.ReadBytes('\n')
		if err != nil {
			return
		}
		var m message
		if json.Unmarshal(line, &m) != nil {
			continue
		}
		switch {
		case m.Hello != "":
			id = m.Hello
			g.mu.Lock()
			_, known := g.done[id]
			g.mu.Unlock()
			state := "unknown"
			if known {
				state = "known"
			} else if script != nil {
				state = "receiving"
			}
			say(m.Session, map[string]any{"state": state, "n": m.N})
			tell(m.Session, m.From)
		case m.Run != nil:
			script = m.Run
			script.ID = id
		case m.Start && script != nil:
			r := result{}
			if g.Run != nil {
				r.out, r.code = g.Run(*script)
			}
			g.mu.Lock()
			if g.done == nil {
				g.done = map[string]result{}
			}
			g.done[id] = r
			g.mu.Unlock()
			tell(m.Session, 0)
		case script != nil:
			script.Files = append(script.Files, m.Data...)
			say(m.Session, map[string]any{"got": len(script.Files)})
		}
	}
}
