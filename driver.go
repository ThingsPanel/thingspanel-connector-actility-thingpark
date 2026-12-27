package main

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var euiRE = regexp.MustCompile(`^[0-9A-F]{16}$`)
var routeRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
var fldRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,48}$`)

func Schema() map[string]any {
	return map[string]any{"type": "object", "required": []string{"source_id", "webhook_id", "webhook_token", "device_euis"}, "properties": map[string]any{
		"webhook_id":    map[string]any{"type": "string", "title": "Unique public webhook route ID (non-secret)"},
		"webhook_token": map[string]any{"type": "string", "format": "password", "title": "High-entropy bearer token, min 32 chars"},
		"device_euis":   map[string]any{"type": "string", "title": "Comma-separated authorized LoRaWAN DevEUIs"},
	}}
}

type parkConfig struct {
	id, token string
	devices   []string
}

func parkConfigOf(cfg map[string]any) (parkConfig, error) {
	var c parkConfig
	c.id = value(cfg, "webhook_id")
	c.token = value(cfg, "webhook_token")
	if !routeRE.MatchString(c.id) || len(c.token) < 32 || len(c.token) > 256 || strings.ContainsAny(c.token, " \r\n\t") {
		return c, errors.New("invalid webhook ID or token")
	}
	seen := map[string]bool{}
	for _, id := range strings.Split(value(cfg, "device_euis"), ",") {
		id = strings.ToUpper(strings.TrimSpace(id))
		if !euiRE.MatchString(id) || seen[id] {
			return c, errors.New("invalid/duplicate device EUI")
		}
		seen[id] = true
		c.devices = append(c.devices, id)
	}
	if len(c.devices) > 32 {
		return c, errors.New("at most 32 devices per source")
	}
	return c, nil
}
func (c parkConfig) has(id string) bool {
	for _, eui := range c.devices {
		if id == eui {
			return true
		}
	}
	return false
}
func Discover(_ context.Context, cfg map[string]any) ([]Device, error) {
	c, e := parkConfigOf(cfg)
	if e != nil {
		return nil, e
	}
	ds := make([]Device, 0, len(c.devices))
	for _, id := range c.devices {
		ds = append(ds, Device{ID: id, Name: id, Description: "Configured ThingPark LoRaWAN EUI; not registry discovery"})
	}
	return ds, nil
}
func parseUplink(b []byte) (string, map[string]any, error) {
	var root map[string]json.RawMessage
	if e := json.Unmarshal(b, &root); e != nil || root == nil {
		return "", nil, errors.New("invalid JSON uplink envelope")
	}
	raw, ok := root["DevEUI_uplink"]
	if !ok {
		return "", nil, nil
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return "", nil, errors.New("invalid DevEUI_uplink body")
	}
	str := func(k string) string { var s string; _ = json.Unmarshal(fields[k], &s); return s }
	id := strings.ToUpper(str("DevEUI"))
	ts, e := time.Parse(time.RFC3339Nano, str("Time"))
	if !euiRE.MatchString(id) || e != nil {
		return "", nil, errors.New("invalid EUI/time")
	}
	d := map[string]any{"source_received_at": ts.UTC().Format(time.RFC3339Nano), "device_eui": id}
	if s := str("payload_hex"); s != "" {
		if _, e := hex.DecodeString(s); e != nil {
			return "", nil, errors.New("invalid payload hex")
		}
		d["payload_hex"] = strings.ToUpper(s)
	}
	for _, k := range []string{"FPort", "FCntUp", "LrrRSSI", "LrrSNR", "Frequency"} {
		raw, ok := fields[k]
		if !ok {
			continue
		}
		var n json.Number
		if e := json.Unmarshal(raw, &n); e != nil {
			return "", nil, errors.New("invalid numeric field")
		}
		if _, e := strconv.ParseFloat(string(n), 64); e != nil {
			return "", nil, errors.New("invalid numeric field")
		}
		d[k] = n
	}
	// Decoded driver payload may occur inside DevEUI_uplink or as sibling.
	decoded := fields["payload"]
	if len(decoded) == 0 {
		decoded = root["payload"]
	}
	var dm map[string]any
	dec := json.NewDecoder(strings.NewReader(string(decoded)))
	dec.UseNumber()
	if dec.Decode(&dm) == nil {
		for k, v := range dm {
			if fldRE.MatchString(k) {
				switch v.(type) {
				case string, bool, json.Number:
					d["decoded_"+k] = v
				}
			}
		}
	}
	return id, d, nil
}
func sameToken(s, v string) bool { return subtle.ConstantTimeCompare([]byte(s), []byte(v)) == 1 }

type deliverFunc func(string, map[string]any, string, map[string]any) bool

func webhook(h *handler, deliver deliverFunc) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /thingpark/{route}", func(w http.ResponseWriter, r *http.Request) {
		// Each route must identify exactly one managed access point. No fallback to another tenant.
		route := r.PathValue("route")
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") {
			w.WriteHeader(401)
			return
		}
		token := strings.TrimPrefix(auth, "Bearer ")
		configs, tokens := h.snapshot()
		var matchedScope string
		var matched bool
		for id, cfg := range configs {
			if value(cfg, "webhook_id") != route {
				continue
			}
			scope := value(cfg, "_tp_scope")
			if scope == "" {
				w.WriteHeader(503)
				return
			}
			if matched && scope != matchedScope {
				w.WriteHeader(409)
				return
			}
			matched = true
			matchedScope = scope
			_ = id
		}
		if !matched {
			w.WriteHeader(401)
			return
		}
		type dest struct {
			id, token string
			cfg       map[string]any
		}
		var targets []dest
		authenticated := false
		for device, cfg := range configs {
			if value(cfg, "_tp_scope") != matchedScope || value(cfg, "webhook_id") != route {
				continue
			}
			c, e := parkConfigOf(cfg)
			if e != nil || !sameToken(token, c.token) {
				continue
			}
			authenticated = true
			targets = append(targets, dest{device, tokens[device], cfg})
		}
		if !authenticated {
			w.WriteHeader(401)
			return
		}
		body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if e != nil {
			w.WriteHeader(413)
			return
		}
		id, d, e := parseUplink(body)
		if e != nil {
			w.WriteHeader(400)
			return
		}
		if id == "" {
			w.WriteHeader(204)
			return
		}
		found, failed := false, false
		for _, x := range targets {
			c, _ := parkConfigOf(x.cfg)
			if !c.has(id) || value(x.cfg, "remote_id") != id {
				continue
			}
			found = true
			if !deliver(x.id, x.cfg, x.token, d) {
				failed = true
			}
		}
		if !found {
			w.WriteHeader(204)
			return
		}
		if failed {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(204)
	})
	return mux
}
func runWebhook(ctx context.Context, h *handler) {
	addr := os.Getenv("THINGPARK_WEBHOOK_LISTEN_ADDR")
	if addr == "" {
		addr = ":9002"
	}
	srv := &http.Server{Addr: addr, Handler: webhook(h, h.publishWebhook), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 30 * time.Second}
	go func() {
		<-ctx.Done()
		stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(stop)
	}()
	if e := srv.ListenAndServe(); e != nil && e != http.ErrServerClosed {
		panic("ThingPark webhook listener failed")
	}
}
func (h *handler) publishWebhook(id string, cfg map[string]any, token string, d map[string]any) bool {
	payload, e := json.Marshal(d)
	if e != nil || h.info.MQTTBroker == "" {
		return false
	}
	client := h.mqttClient(id, token)
	if client == nil {
		return false
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	if !sameConfig(h.bound[id], cfg) || h.tokens[id] != token || h.clients[id] != client {
		return false
	}
	t := client.Publish("devices/telemetry", 1, false, payload)
	return t.WaitTimeout(5*time.Second) && t.Error() == nil
}
