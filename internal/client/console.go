package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"

	"github.com/coder/websocket"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
)

// consoleProtocol is what api/openapi.yaml says of the consoles.
const consoleProtocol = "virtualfleet.console.v1"

const maxConsoleMessage = 1 << 20

// Console opens a console on an instance. The caller must close it. How it ends
// is in the close code: see api/openapi.yaml.
func (c *Client) Console(ctx context.Context, name string, params apiv1.OpenConsoleParams) (*websocket.Conn, error) {
	req, err := apiv1.NewOpenConsoleRequest(c.base, name, &params)
	if err != nil {
		return nil, err
	}
	header := http.Header{"User-Agent": {userAgent}}
	maps.Copy(header, c.header)
	link, resp, err := websocket.Dial(ctx, req.URL.String(), &websocket.DialOptions{ //nolint:bodyclose // Dial has closed it
		HTTPClient: c.http, HTTPHeader: header, Subprotocols: []string{consoleProtocol},
	})
	if err != nil {
		if resp == nil || resp.StatusCode < http.StatusBadRequest {
			return nil, Check(err, nil, nil)
		}
		var body apiv1.Error
		if data, err := io.ReadAll(resp.Body); err == nil { // Dial keeps its start
			_ = json.Unmarshal(data, &body)
		}
		return nil, Check(nil, resp, &body)
	}
	if link.Subprotocol() != consoleProtocol {
		_ = link.CloseNow()
		return nil, fmt.Errorf("the server does not speak %s", consoleProtocol)
	}
	link.SetReadLimit(maxConsoleMessage)
	return link, nil
}
