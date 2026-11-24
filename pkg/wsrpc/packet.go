package wsrpc

// Packet defines the bidirectional message format between wshub (server) and wsnode (client).
type Packet struct {
	RequestID string `json:"request_id,omitempty"`
	Type      string `json:"type"` // "cmd" | "resp" | "online" | "event" | "ping" | "pong"
	Action    string `json:"action,omitempty"`
	Payload   string `json:"payload,omitempty"`
	Error     string `json:"error,omitempty"`
}
