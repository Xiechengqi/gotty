package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"log"

	"github.com/gorilla/websocket"
)

type clientResizeRequest struct {
	Columns        int     `json:"columns"`
	Rows           int     `json:"rows"`
	DeviceClass    string  `json:"deviceClass"`
	InputClass     string  `json:"inputClass,omitempty"`
	Presence       bool    `json:"presence,omitempty"`
	PixelRatio     float64 `json:"pixelRatio"`
	ViewportWidth  int     `json:"viewportWidth"`
	ViewportHeight int     `json:"viewportHeight"`
	Visible        *bool   `json:"visible,omitempty"`
	PageVisible    *bool   `json:"pageVisible,omitempty"`
	PaneVisible    *bool   `json:"paneVisible,omitempty"`
	TakeControl    bool    `json:"takeControl,omitempty"`
}

func (server *Server) sendInitMessages(conn *websocket.Conn, client *Client) error {
	titleVars := server.titleVariables(
		[]string{"server", "slave"},
		map[string]map[string]interface{}{
			"server": server.options.TitleVariables,
			"slave":  server.sessionManager.slave.WindowTitleVariables(),
		},
	)

	titleBuf := new(bytes.Buffer)
	if err := server.titleTemplate.Execute(titleBuf, titleVars); err != nil {
		return err
	}

	// Send window title
	titleMsg := append([]byte{'3'}, titleBuf.Bytes()...)
	conn.WriteMessage(websocket.TextMessage, titleMsg)

	// Send preferences
	prefs := map[string]interface{}{}
	if server.sessionManager.pasteSupported() {
		prefs["paste-protocol"] = 1
	}
	if server.options.EnableReconnect {
		prefs["reconnect"] = server.options.ReconnectTime
	}
	if client != nil {
		prefs["client-id"] = client.id
		if server.canBrowse(client) {
			prefs["file-browser"] = "direct"
		}
	}
	prefsData, _ := json.Marshal(prefs)
	prefsMsg := append([]byte{'4'}, prefsData...)
	conn.WriteMessage(websocket.TextMessage, prefsMsg)

	// Send buffer size
	bufSize := 16384
	bufSizeData, _ := json.Marshal(bufSize)
	bufSizeMsg := append([]byte{'6'}, bufSizeData...)
	conn.WriteMessage(websocket.TextMessage, bufSizeMsg)

	return nil
}

func (server *Server) handleClientInput(client *Client, message []byte) {
	if len(message) == 0 {
		return
	}
	if message[0] == '5' {
		server.handlePaste(client, message[1:])
		return
	}

	if client != nil && client.readOnly {
		switch message[0] {
		case '2': // Ping
			enqueueClientMessage(client, []byte{'2'})
		case '4': // Set encoding: kept harmless for protocol compatibility.
		default:
			log.Printf("ignored read-only share client message type %c", message[0])
		}
		return
	}

	switch message[0] {
	case '1': // Input data
		if !server.options.PermitWrite {
			return
		}
		if len(message) > 1 {
			decoded := make([]byte, base64.StdEncoding.DecodedLen(len(message)-1))
			n, err := base64.StdEncoding.Decode(decoded, message[1:])
			if err == nil && n > 0 {
				if server.sessionManager.handleTerminalResponse(client, decoded[:n]) {
					return
				}
				sm := server.sessionManager
				sm.mu.Lock()
				if sm.paste != nil {
					sm.pasteReplyLocked(client, pasteResult{Status: "error", Error: "Terminal is busy"})
					sm.mu.Unlock()
					return
				}
				slave := sm.slave
				sm.userWrites++
				sm.mu.Unlock()
				defer func() { sm.mu.Lock(); sm.userWrites--; sm.mu.Unlock() }()
				sm.NoteClientActivity(client)
				if server.terminalStatus != nil {
					// Atomically check state and update activity; write runs outside lock
					server.terminalStatus.WriteUserInput(func() {
						slave.Write(decoded[:n])
					})
				} else {
					slave.Write(decoded[:n])
				}
			}
		}
	case '2': // Ping
		enqueueClientMessage(client, []byte{'2'})
	case '3': // Resize
		if len(message) <= 1 {
			return
		}
		var resizeReq clientResizeRequest
		if err := json.Unmarshal(message[1:], &resizeReq); err != nil {
			return
		}
		server.sessionManager.HandleClientResize(client, resizeReq)
	case '6': // Media playback control
		if !server.options.PermitWrite {
			return
		}
		if len(message) > 1 {
			server.handleClientMedia(client, message[1:])
		}
	case '7': // Upload file
		if !server.options.PermitWrite {
			return
		}
		if len(message) > 1 {
			server.sessionManager.handleClientFileUpload(client, message[1:])
		}
	case '9': // Restart terminal process
		if err := server.restartTerminal(); err != nil {
			log.Printf("failed to restart terminal: %v", err)
		}
	}
}

func enqueueClientMessage(client *Client, message []byte) {
	if client == nil || client.send == nil {
		return
	}
	defer func() {
		_ = recover()
	}()
	select {
	case client.send <- message:
	default:
	}
}
