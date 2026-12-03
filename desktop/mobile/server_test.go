package mobile

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Stringadmin/BoltCode/desktop/workbench"
)

func TestPairedConnectionScopeAndDispatch(t *testing.T) {
	project := t.TempDir()
	work, err := workbench.New(t.TempDir(), func() (string, error) { return project, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { workbench.Close(work) })
	if _, err := work.ChooseRepository(); err != nil {
		t.Fatal(err)
	}
	chat, err := work.NewChat()
	if err != nil {
		t.Fatal(err)
	}
	var phone *Service
	var changes atomic.Int32
	phone = New(work, func(request Request) {
		if request.ChatID != chat.ID || request.Text != "Follow-up" || request.Op != "send" || !phone.Claim(request.ID) {
			t.Errorf("unexpected request: %+v", request)
		}
		phone.Complete(request.ID, "")
	}, func() { changes.Add(1) })
	t.Cleanup(phone.Stop)
	link, err := phone.start("127.0.0.1", true)
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Split(link.Code, ":")
	pin, err := base64.RawURLEncoding.DecodeString(fields[4])
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{
		// The test trusts only the certificate from the displayed pairing code.
		InsecureSkipVerify: true,
		VerifyConnection: func(state tls.ConnectionState) error {
			actual := sha256.Sum256(state.PeerCertificates[0].Raw)
			if !bytes.Equal(pin, actual[:]) {
				return errors.New("wrong pairing certificate")
			}
			return nil
		},
	}}}
	t.Cleanup(client.CloseIdleConnections)
	call := func(method, path, token string, body io.Reader, want int) []byte {
		t.Helper()
		request, err := http.NewRequest(method, "https://"+link.Host+path, body)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+token)
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		data, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != want {
			t.Fatalf("%s %s = %d, %s, %v", method, path, response.StatusCode, data, err)
		}
		return data
	}
	call("GET", "/v1/state", "wrong", nil, 401)
	if status := phone.Status(); status.Host != link.Host || status.Seen || status.Online || changes.Load() != 1 {
		t.Fatalf("unauthenticated request affected pairing status: %+v", status)
	}
	phone.UpdateQueues(project, map[string][]string{chat.ID: {"Already queued"}})
	data := call("GET", "/v1/state?chat="+chat.ID, fields[5], nil, 200)
	if status := phone.Status(); !status.Seen || !status.Online {
		t.Fatalf("paired phone was not marked online: %+v", status)
	}
	phone.mu.Lock()
	phone.lastSeen = time.Now().Add(-13 * time.Second)
	phone.mu.Unlock()
	if status := phone.Status(); !status.Seen || status.Online {
		t.Fatalf("inactive phone was not marked away: %+v", status)
	}
	if !bytes.Contains(data, []byte("Already queued")) || bytes.Contains(data, []byte(`"modelChannels"`)) {
		t.Fatalf("unexpected phone snapshot: %s", data)
	}
	request := Request{ID: base64.RawURLEncoding.EncodeToString(randomBytes(16)), ChatID: chat.ID, Op: "send", Text: "Follow-up"}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	call("POST", "/v1/task", fields[5], bytes.NewReader(body), 200)
	if err := os.Mkdir(filepath.Join(project, "second"), 0700); err != nil {
		t.Fatal(err)
	}
	second, err := workbench.New(t.TempDir(), func() (string, error) { return filepath.Join(project, "second"), nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { workbench.Close(second) })
	if _, err := second.ChooseRepository(); err != nil {
		t.Fatal(err)
	}
	if _, err := second.MobileView(project, chat.ID); err == nil {
		t.Fatal("project scope was not enforced")
	}
	call("POST", "/v1/approval", fields[5], strings.NewReader(`{"id":"stale","allowed":true}`), 409)
	phone.Stop()
	if phone.Link().Code != "" || phone.Status() != (Status{}) || phone.Claim(request.ID) || changes.Load() != 2 {
		t.Fatal("stopped pairing is still active")
	}
}
