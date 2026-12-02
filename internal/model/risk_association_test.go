package model

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestRiskAssociationWire(t *testing.T) {
	const large = int64(9007199254740993)
	var request RiskAssociationRequest
	if err := json.Unmarshal([]byte(`{"id":"9007199254740993","peer_id":"2","operation_id":"op"}`), &request); err != nil || request.ID != large || request.PeerID != 2 {
		t.Fatalf("string IDs were not preserved: %+v, %v", request, err)
	}
	if err := json.Unmarshal([]byte(`{"id":9007199254740993,"peer_id":"2","operation_id":"op"}`), &request); err == nil {
		t.Fatal("accepted numeric ID")
	}
	data, err := json.Marshal(RiskAssociationPeer{ID: large, HumanKey: "RISK-1", Title: "synthetic"})
	if err != nil || string(data) != `{"id":"9007199254740993","human_key":"RISK-1","title":"synthetic"}` {
		t.Fatalf("unexpected peer projection: %s, %v", data, err)
	}
}

func TestRiskAssociationReceiptJSON(t *testing.T) {
	data, err := json.Marshal(RiskReceipt{OperationID: "test", Command: "associate", Status: "confirmed", RiskID: 10, PeerID: 9007199254740993, Replayed: true})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["risk_id"] != "10" || fields["peer_id"] != "9007199254740993" || fields["revision"] != nil || fields["replayed"] != true {
		t.Fatalf("unexpected association receipt: %s", data)
	}
	legacy, err := json.Marshal(RiskReceipt{Command: "assess", RiskID: 10, Revision: 1})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(legacy, []byte(`"peer_id"`)) {
		t.Fatalf("peer added to legacy receipt: %s", legacy)
	}
}
