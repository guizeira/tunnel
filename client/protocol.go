package main

// Protocol types, kept in sync with the server's protocol.go.

type MsgType string

const (
	MsgWelcome  MsgType = "welcome"
	MsgRequest  MsgType = "request"
	MsgResponse MsgType = "response"
	MsgError    MsgType = "error"
)

type Welcome struct {
	Type MsgType `json:"type"`
	ID   string  `json:"id"`
	URL  string  `json:"url"`
	TTL  int     `json:"ttl"`
}

type Request struct {
	Type    MsgType             `json:"type"`
	ReqID   string              `json:"req_id"`
	Method  string              `json:"method"`
	Path    string              `json:"path"`
	Query   string              `json:"query"`
	Headers map[string][]string `json:"headers"`
	Body    []byte              `json:"body"`
}

type Response struct {
	Type    MsgType             `json:"type"`
	ReqID   string              `json:"req_id"`
	Status  int                 `json:"status"`
	Headers map[string][]string `json:"headers"`
	Body    []byte              `json:"body"`
}

type Error struct {
	Type    MsgType `json:"type"`
	ReqID   string  `json:"req_id"`
	Message string  `json:"message"`
}
