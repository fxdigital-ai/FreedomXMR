package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Local, unrestricted RPC. Bound to 127.0.0.1 only; used for status and a
// graceful stop.
const localRPC = "http://127.0.0.1:18081"

var rpcClient = &http.Client{Timeout: 4 * time.Second}

type NodeInfo struct {
	Height             uint64 `json:"height"`
	TargetHeight       uint64 `json:"target_height"`
	Synchronized       bool   `json:"synchronized"`
	IncomingConnection uint64 `json:"incoming_connections_count"`
	OutgoingConnection uint64 `json:"outgoing_connections_count"`
	DatabaseSize       uint64 `json:"database_size"`
	Version            string `json:"version"`
	Nettype            string `json:"nettype"`
	Status             string `json:"status"`
}

func getInfo(ctx context.Context) (*NodeInfo, error) {
	body := []byte(`{"jsonrpc":"2.0","id":"0","method":"get_info"}`)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, localRPC+"/json_rpc", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := rpcClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out struct {
		Result NodeInfo `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Result.Status != "OK" {
		return nil, fmt.Errorf("monerod status %q", out.Result.Status)
	}
	return &out.Result, nil
}

// stopDaemon asks monerod to flush and exit cleanly.
func stopDaemon(ctx context.Context) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, localRPC+"/stop_daemon", bytes.NewReader([]byte("{}")))
	req.Header.Set("Content-Type", "application/json")
	resp, err := rpcClient.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}
