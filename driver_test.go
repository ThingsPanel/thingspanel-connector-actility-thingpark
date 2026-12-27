package main

import (
	"context"
	"encoding/json"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOfficialWebhookAndTenantIsolation(t *testing.T) {
	h := newHandler(sdk.ConnectorInfo{})
	token := strings.Repeat("a", 40)
	cfg := map[string]any{"webhook_id": "route-a", "source_id": "a", "webhook_token": token, "device_euis": "0102030405060708", "remote_id": "0102030405060708", "_tp_scope": "tenant-a/service-a"}
	_ = h.OnDeviceAdd(context.Background(), sdk.DeviceAddRequest{DeviceID: "p-a", DeviceConfig: cfg, AccessToken: "synthetic"})
	var got string
	handler := webhook(h, func(id string, c map[string]any, tok string, d map[string]any) bool {
		got = id
		if d["payload_hex"] != "ABCD" || d["FPort"] != json.Number("2") || d["decoded_temperature"] != json.Number("25.5") {
			t.Fatal(d)
		}
		return true
	})
	sample := `{"DevEUI_uplink":{"Time":"2026-01-01T12:00:00+01:00","DevEUI":"0102030405060708","FPort":2,"FCntUp":12,"payload_hex":"abcd"},"payload":{"temperature":25.5}}`
	post := func(body, auth string) int {
		r := httptest.NewRequest(http.MethodPost, "/thingpark/route-a", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+auth)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Code
	}
	if code := post(sample, "wrong"); code != 401 || got != "" {
		t.Fatal("unauthorized accepted", code)
	}
	if code := post(sample, token); code != 204 || got != "p-a" {
		t.Fatal("valid uplink rejected", code, got)
	}
	got = ""
	if code := post(strings.Replace(sample, "0102030405060708", "0102030405060709", 1), token); code != 204 || got != "" {
		t.Fatal("foreign device routed", code)
	}
	cfg2 := clone(cfg)
	cfg2["_tp_scope"] = "tenant-b/service-b"
	_ = h.OnDeviceAdd(context.Background(), sdk.DeviceAddRequest{DeviceID: "p-b", DeviceConfig: cfg2, AccessToken: "synthetic2"})
	if code := post(sample, token); code != 409 || got != "" {
		t.Fatal("conflicting route accepted", code)
	}
}
