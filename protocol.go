package main

// Wire protocol shared between the server and the client. Kept as a single
// file so the client package can copy it verbatim — avoids a separate module
// just for 40 lines.

type MsgType string

const (
	MsgWelcome  MsgType = "welcome"
	MsgRequest  MsgType = "request"
	MsgResponse MsgType = "response"
	MsgError    MsgType = "error"
)

// Welcome is sent by the server once a client connects and a tunnel id is
// assigned.
type Welcome struct {
	Type MsgType `json:"type"` // "welcome"
	ID   string  `json:"id"`
	URL  string  `json:"url"`  // https://tunnel.gfonseca.site/t/<id>/
	TTL  int     `json:"ttl"`  // seconds the tunnel stays open while idle
}

// Request is forwarded to the client when a public HTTP hits /t/<id>/*
type Request struct {
	Type    MsgType             `json:"type"` // "request"
	ReqID   string              `json:"req_id"`
	Method  string              `json:"method"`
	Path    string              `json:"path"`    // relative to /t/<id>, always starts with "/"
	Query   string              `json:"query"`   // raw query string, without leading "?"
	Headers map[string][]string `json:"headers"` // includes X-Forwarded-For
	Body    []byte              `json:"body"`    // encoded as base64 by encoding/json
}

// Response is sent back by the client with the local server's answer.
type Response struct {
	Type    MsgType             `json:"type"` // "response"
	ReqID   string              `json:"req_id"`
	Status  int                 `json:"status"`
	Headers map[string][]string `json:"headers"`
	Body    []byte              `json:"body"`
}

// Error is sent either way to signal a non-protocol failure for a specific
// request (client timeout, local connection refused, etc.).
type Error struct {
	Type    MsgType `json:"type"` // "error"
	ReqID   string  `json:"req_id"`
	Message string  `json:"message"`
}
