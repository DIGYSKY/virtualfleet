package docker

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"iter"
	"strconv"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	maxLine    = 16 << 10 // the rest of a longer line is dropped
	frameStart = 8        // bytes before each message, without a terminal
	maxFrame   = 1 << 20
	stderrID   = 2
	failureID  = 3 // the engine itself failed while sending
)

// Logs implements driver.Driver.
func (d *Driver) Logs(ctx context.Context, engineID string, opts instance.LogOptions) (iter.Seq2[instance.LogLine, error], error) {
	full, err := d.api.ContainerInspect(ctx, engineID, client.ContainerInspectOptions{})
	if errdefs.IsNotFound(err) {
		return nil, instance.Errorf(instance.CodeNotFound, "container %s no longer exists", engineID)
	}
	if err != nil {
		return nil, translate(err)
	}
	options := client.ContainerLogsOptions{
		ShowStdout: true, ShowStderr: true, Timestamps: true, Follow: opts.Follow, Tail: strconv.Itoa(opts.Tail),
	}
	if opts.Tail == instance.AllLines {
		options.Tail = "all"
	}
	if !opts.After.IsZero() {
		options.Since, options.Tail = fmt.Sprintf("%d.%09d", opts.After.Unix(), opts.After.Nanosecond()), "all"
	}
	body, err := d.streams.ContainerLogs(ctx, engineID, options)
	if errdefs.IsNotImplemented(err) || err != nil && strings.Contains(err.Error(), "does not support reading") {
		return nil, instance.Errorf(instance.CodeInvalid, "docker does not keep the logs of this container: %s", err)
	}
	if err != nil {
		return nil, translate(err)
	}
	next := messages(body)
	if full.Container.Config != nil && full.Container.Config.Tty {
		next = lines(body)
	}
	return func(yield func(instance.LogLine, error) bool) {
		defer func() { _ = body.Close() }()
		for {
			line, err := next()
			if err != nil {
				if !errors.Is(err, io.EOF) && ctx.Err() == nil {
					yield(instance.LogLine{}, fmt.Errorf("docker logs: %w", err))
				}
				return
			}
			// "since" includes the line that was already sent.
			if !opts.After.IsZero() && !line.Time.After(opts.After) {
				continue
			}
			if !yield(line, nil) {
				return
			}
		}
	}, nil
}

// messages reads the logs of a container without a terminal: each message has a
// header with its origin and its size. Docker cuts the long lines in several.
func messages(r io.Reader) func() (instance.LogLine, error) {
	in := bufio.NewReader(r)
	unfinished := map[instance.LogSource]*instance.LogLine{}
	return func() (instance.LogLine, error) {
		for {
			var head [frameStart]byte
			if _, err := io.ReadFull(in, head[:]); err != nil {
				for source, line := range unfinished { // a last line without an end
					delete(unfinished, source)
					return *line, nil
				}
				return instance.LogLine{}, err
			}
			size := binary.BigEndian.Uint32(head[4:])
			if size > maxFrame {
				return instance.LogLine{}, fmt.Errorf("message of %d bytes", size)
			}
			payload := make([]byte, size)
			if _, err := io.ReadFull(in, payload); err != nil {
				return instance.LogLine{}, err
			}
			if head[0] == failureID {
				return instance.LogLine{}, errors.New(strings.TrimSpace(string(payload)))
			}
			source := instance.Stdout
			if head[0] == stderrID {
				source = instance.Stderr
			}
			text, ended := strings.CutSuffix(string(payload), "\n")
			part := stamped(text, source)
			if line := unfinished[source]; line != nil {
				line.Text = cut(line.Text + part.Text)
				part = *line
			}
			if ended {
				delete(unfinished, source)
				return part, nil
			}
			unfinished[source] = &part
		}
	}
}

// lines reads the logs of a container with a terminal: plain text.
func lines(r io.Reader) func() (instance.LogLine, error) {
	in := bufio.NewReaderSize(r, maxLine)
	return func() (instance.LogLine, error) {
		data, partial, err := in.ReadLine()
		if err != nil {
			return instance.LogLine{}, err
		}
		line := stamped(string(data), instance.Stdout)
		for partial && err == nil { // the next call tells the error
			_, partial, err = in.ReadLine()
		}
		return line, nil //nolint:nilerr // this line is whole
	}
}

func stamped(text string, source instance.LogSource) instance.LogLine {
	stamp, rest, _ := strings.Cut(text, " ")
	at, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		rest = text
	}
	return instance.LogLine{Time: at, Source: source, Text: cut(rest)}
}

func cut(text string) string {
	if len(text) > maxLine {
		return text[:maxLine]
	}
	return text
}
