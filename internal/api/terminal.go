package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type termTicket struct {
	exp     time.Time
	session string
}

var termTickets = struct {
	sync.Mutex
	m map[string]termTicket
}{m: map[string]termTicket{}}

func newTermTicket(session string) string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	termTickets.Lock()
	termTickets.m[id] = termTicket{exp: time.Now().Add(30 * time.Second), session: session}
	termTickets.Unlock()
	return id
}

func takeTermTicket(id string) (termTicket, bool) {
	termTickets.Lock()
	defer termTickets.Unlock()
	t, ok := termTickets.m[id]
	delete(termTickets.m, id)
	if !ok || time.Now().After(t.exp) {
		return termTicket{}, false
	}
	return t, true
}

func (s *Server) terminalTicket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method")
		return
	}
	sess, ok := s.writeAllowed(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	c, err := r.Cookie("ufiweb_session")
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	_ = sess
	tid := newTermTicket(c.Value)
	writeJSON(w, http.StatusOK, map[string]any{"ticket": tid, "expires_in": 30})
}

func (s *Server) terminalWS(w http.ResponseWriter, r *http.Request) {
	tid := r.URL.Query().Get("ticket")
	t, ok := takeTermTicket(tid)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "bad ticket")
		return
	}
	c, err := r.Cookie("ufiweb_session")
	if err != nil || c.Value != t.session {
		writeErr(w, http.StatusUnauthorized, "session mismatch")
		return
	}

	up := websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
		CheckOrigin: func(r *http.Request) bool {
			o := r.Header.Get("Origin")
			return o == "" || sameHost(o, r.Host)
		},
	}
	conn, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	ptmx, cmd, err := startShell(120, 30)
	if err != nil {
		_ = conn.WriteJSON(map[string]any{"type": "exit", "error": err.Error()})
		return
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = ptmx.Close()
	}()

	_ = conn.WriteJSON(map[string]any{"type": "meta", "shell": "/bin/bash", "cols": 120, "rows": 30})

	var wmu sync.Mutex
	writeBin := func(b []byte) error {
		wmu.Lock()
		defer wmu.Unlock()
		return conn.WriteMessage(websocket.BinaryMessage, b)
	}
	writeJSONMsg := func(v any) error {
		wmu.Lock()
		defer wmu.Unlock()
		return conn.WriteJSON(v)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 8192)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				if werr := writeBin(buf[:n]); werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	for {
		mt, data, err := conn.ReadMessage()
		if err != nil {
			break
		}
		switch mt {
		case websocket.BinaryMessage:
			_, _ = ptmx.Write(data)
		case websocket.TextMessage:
			var msg struct {
				Type string `json:"type"`
				Cols uint16 `json:"cols"`
				Rows uint16 `json:"rows"`
			}
			if json.Unmarshal(data, &msg) == nil && msg.Type == "resize" && msg.Cols > 0 && msg.Rows > 0 {
				_ = resizeShell(ptmx, msg.Cols, msg.Rows)
			} else {
				// 兼容把按键当文本帧发送的客户端
				_, _ = ptmx.Write(data)
			}
		}
	}

	_ = cmd.Wait()
	_ = writeJSONMsg(map[string]any{"type": "exit"})
	<-done
}

func sameHost(origin, host string) bool {
	// origin 形如 http://127.0.0.1:8080
	for _, prefix := range []string{"http://", "https://"} {
		if len(origin) > len(prefix) && origin[:len(prefix)] == prefix {
			return origin[len(prefix):] == host
		}
	}
	return false
}
