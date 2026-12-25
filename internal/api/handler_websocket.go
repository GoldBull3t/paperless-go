package api

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"paperless-go/internal/database"
	"paperless-go/internal/models"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}
		u, err := url.Parse(origin)
		if err != nil {
			return false
		}
		if strings.EqualFold(u.Host, r.Host) {
			return true
		}
		host := strings.ToLower(u.Hostname())
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	},
}

type wsClientInfo struct {
	userID      int
	isSuperuser bool
}

type WebSocketHub struct {
	clients map[*websocket.Conn]wsClientInfo
	db      *database.DB
	mu      sync.Mutex
	quit    chan struct{}
}

func NewWebSocketHub() *WebSocketHub {
	hub := &WebSocketHub{
		clients: make(map[*websocket.Conn]wsClientInfo),
		quit:    make(chan struct{}),
	}
	go hub.heartbeatLoop()
	return hub
}

func (h *WebSocketHub) SetDB(db *database.DB) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.db = db
}

func (h *WebSocketHub) heartbeatLoop() {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	heartbeatMsg, _ := json.Marshal(map[string]interface{}{
		"type": "heartbeat",
		"data": nil,
	})

	for {
		select {
		case <-ticker.C:
			h.broadcastBytes(heartbeatMsg)
		case <-h.quit:
			return
		}
	}
}

func (h *WebSocketHub) Close() {
	close(h.quit)
}

func (h *WebSocketHub) HandleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	user := GetUserFromContext(r.Context())
	info := wsClientInfo{}
	if user != nil {
		info.userID = user.ID
		info.isSuperuser = user.IsSuperuser
	}

	h.mu.Lock()
	h.clients[conn] = info
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		delete(h.clients, conn)
		h.mu.Unlock()
	}()

	// Read loop to keep alive until client disconnects
	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			break
		}
	}
}

func (h *WebSocketHub) broadcastBytes(data []byte) {
	h.mu.Lock()
	conns := make([]*websocket.Conn, 0, len(h.clients))
	for conn := range h.clients {
		conns = append(conns, conn)
	}
	h.mu.Unlock()

	deadline := time.Now().Add(5 * time.Second)
	for _, conn := range conns {
		_ = conn.SetWriteDeadline(deadline)
		_ = conn.WriteMessage(websocket.TextMessage, data)
	}
}

func (h *WebSocketHub) broadcastBytesForOwner(data []byte, ownerID *int) {
	h.mu.Lock()
	var targets []*websocket.Conn
	for conn, info := range h.clients {
		if ownerID == nil || info.isSuperuser || info.userID == 0 || info.userID == *ownerID {
			targets = append(targets, conn)
		}
	}
	h.mu.Unlock()

	deadline := time.Now().Add(5 * time.Second)
	for _, conn := range targets {
		_ = conn.SetWriteDeadline(deadline)
		_ = conn.WriteMessage(websocket.TextMessage, data)
	}
}

func (h *WebSocketHub) BroadcastTaskUpdate(task models.Task) {
	// Status in Paperless-ngx enum: STARTED, WORKING, SUCCESS, FAILED
	status := "WORKING"
	switch task.Status {
	case "STARTED":
		status = "STARTED"
	case "SUCCESS":
		status = "SUCCESS"
	case "FAILURE":
		status = "FAILED"
	}

	var docID *int
	if len(task.RelatedDocumentIDs) > 0 {
		docID = &task.RelatedDocumentIDs[0]
	} else if task.RelatedDocument != nil {
		if id, err := strconv.Atoi(*task.RelatedDocument); err == nil {
			docID = &id
		}
	}

	msgText := ""
	if task.Result != nil {
		msgText = *task.Result
	}

	var ownerID *int
	if docID != nil {
		h.mu.Lock()
		db := h.db
		h.mu.Unlock()
		if db != nil {
			var oid sql.NullInt64
			if err := db.QueryRow("SELECT owner_id FROM documents WHERE id = ?", *docID).Scan(&oid); err == nil && oid.Valid {
				v := int(oid.Int64)
				ownerID = &v
			}
		}
	}

	// 1. Angular status_update envelope
	progressUpdate := map[string]interface{}{
		"type": "status_update",
		"data": map[string]interface{}{
			"task_id":          task.TaskID,
			"filename":         task.TaskFileName,
			"current_progress": 100,
			"max_progress":     100,
			"message":          msgText,
			"document_id":      docID,
			"status":           status,
			"owner_id":         ownerID,
		},
	}
	if data, err := json.Marshal(progressUpdate); err == nil {
		h.broadcastBytesForOwner(data, ownerID)
	}

	// 2. If completed, notify document updated
	if status == "SUCCESS" && docID != nil {
		docUpdate := map[string]interface{}{
			"type": "document_updated",
			"data": map[string]interface{}{
				"id": *docID,
			},
		}
		if data, err := json.Marshal(docUpdate); err == nil {
			h.broadcastBytesForOwner(data, ownerID)
		}
	}
}

func (h *WebSocketHub) BroadcastDocumentsDeleted() {
	delMsg := map[string]interface{}{
		"type": "documents_deleted",
		"data": nil,
	}
	if data, err := json.Marshal(delMsg); err == nil {
		h.broadcastBytes(data)
	}
}
