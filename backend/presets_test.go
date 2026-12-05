package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMariaDBPresetOriginalWire(t *testing.T) {
	db := testDB(t)
	id, token := testAccount(t, db, 1, 0)
	_, other := testAccount(t, db, 1, 0)
	mux := http.NewServeMux()
	gameRoutes(mux, db, newRunHub(db))
	call := func(method, path, session, body string, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, "/api/presets"+path, bytes.NewBufferString(body))
		req.Header.Set("x-session", session)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: %d want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		return w.Body.Bytes()
	}
	list := func(session, char string) []presetRow {
		t.Helper()
		b := call("GET", "?char="+char, session, "", 200)
		var v struct {
			Presets []presetRow `json:"presets"`
		}
		if err := json.Unmarshal(b, &v); err != nil || v.Presets == nil {
			t.Fatalf("not original preset array: %s %v", b, err)
		}
		return v.Presets
	}
	if len(list(token, "knight")) != 0 {
		t.Fatal("fresh character unexpectedly has presets")
	}
	testExec(t, db, "INSERT INTO character_presets(account_id,char_id,slot_id,data,label) VALUES(?,?,?,?,?)",
		id, "knight", "2", `{"v":1,"j":"swordsman","t":{}}`, "舊設定")
	call("POST", "/save", token, `{"char":"knight","slot":0,"data":{"v":1,"s":[5,2,1,1,1,1],"t":{},"p":"poring"}}`, 200)
	call("POST", "/rename", token, `{"char":"knight","slot":0,"name":"  遠征  "}`, 200)
	call("POST", "/save", token, `{"char":"knight","slot":0,"data":{"v":1,"p":"lunatic"}}`, 200)
	out := list(token, "knight")
	if len(out) != 2 || out[0].Slot != 0 || out[0].At <= 0 || out[0].Name == nil || *out[0].Name != "遠征" || !bytes.Contains(out[0].Data, []byte("lunatic")) ||
		out[1].Slot != 2 || out[1].At != 0 || out[1].Name == nil || *out[1].Name != "舊設定" || !bytes.Contains(out[1].Data, []byte("swordsman")) {
		t.Fatalf("roundtrip did not keep slot structure and rename: %+v", out)
	}
	if len(list(token, "hunter")) != 0 || len(list(other, "knight")) != 0 {
		t.Fatal("presets leaked beyond the account/character pair")
	}
	call("GET", "?char=knight", "", "", 401)
	call("POST", "/save", token, `{"char":"knight","slot":3,"data":{"v":1}}`, 400)
	call("POST", "/save", token, `{"char":"knight","data":{"v":1}}`, 400)
	call("POST", "/save", token, `{"char":"knight","slot":0,"data":null}`, 200)
	if rows := list(token, "knight"); len(rows) != 1 || rows[0].Slot != 2 {
		t.Fatal("clearing one preset changed another slot")
	}
	call("POST", "/forget", token, `{"char":"knight"}`, 200)
	if len(list(token, "knight")) != 0 {
		t.Fatal("forget did not remove the character's presets")
	}
}
