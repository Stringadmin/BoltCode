// Package mobile exposes a paired, project-scoped desktop connection on the LAN.
package mobile

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Stringadmin/BoltCode/desktop/workbench"
	"github.com/skip2/go-qrcode"
)

type Link struct {
	Code string `json:"code"`
	Host string `json:"host"`
	QR   string `json:"qr"`
}

type Status struct {
	Host   string `json:"host"`
	Seen   bool   `json:"seen"`
	Online bool   `json:"online"`
}

type Request struct {
	ID     string `json:"id"`
	Op     string `json:"op"`
	ChatID string `json:"chatId"`
	Text   string `json:"text"`
}

type pending struct {
	request Request
	done    chan string
	taken   bool
}

type Service struct {
	mu           sync.Mutex
	work         *workbench.Service
	notify       func(Request)
	linkChanged  func()
	server       *http.Server
	timer        *time.Timer
	link         Link
	lastSeen     time.Time
	pending      map[string]*pending
	activeID     string
	phase        string
	stream       string
	queueProject string
	queues       map[string][]string
}

func New(work *workbench.Service, notify func(Request), linkChanged func()) *Service {
	return &Service{work: work, notify: notify, linkChanged: linkChanged, pending: make(map[string]*pending)}
}

func (s *Service) Addresses() []string {
	addresses := []string{}
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			prefix, err := netip.ParsePrefix(addr.String())
			if err == nil && prefix.Addr().Is4() && prefix.Addr().IsPrivate() {
				addresses = append(addresses, prefix.Addr().String())
			}
		}
	}
	slices.Sort(addresses)
	return slices.Compact(addresses)
}

func (s *Service) Link() Link {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.link
}

func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := !s.lastSeen.IsZero()
	return Status{Host: s.link.Host, Seen: seen, Online: seen && time.Since(s.lastSeen) < 12*time.Second}
}

func (s *Service) announceLink() {
	if s.linkChanged != nil {
		s.linkChanged()
	}
}

func (s *Service) UpdateQueues(project string, queues map[string][]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queueProject, s.queues = project, queues
}

func (s *Service) Start(host string) (Link, error) {
	return s.start(host, false)
}

func (s *Service) start(host string, loopback bool) (Link, error) {
	project := s.work.MobileProject()
	if project == "" {
		return Link{}, errors.New("请先打开要连接的项目")
	}
	ip := net.ParseIP(host)
	if ip == nil || !(slices.Contains(s.Addresses(), ip.String()) || loopback && ip.IsLoopback()) {
		return Link{}, errors.New("请选择本机局域网地址")
	}
	certificate, err := newCertificate(ip)
	if err != nil {
		return Link{}, err
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort(ip.String(), "0"))
	if err != nil {
		return Link{}, err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	token := base64.RawURLEncoding.EncodeToString(randomBytes(32))
	pin := sha256.Sum256(certificate.Certificate[0])
	code := fmt.Sprintf("boltcode:v1:%s:%d:%s:%s", ip, port, base64.RawURLEncoding.EncodeToString(pin[:]), token)
	png, err := qrcode.Encode(code, qrcode.Medium, 284)
	if err != nil {
		_ = listener.Close()
		return Link{}, err
	}
	link := Link{Code: code, Host: net.JoinHostPort(host, strconv.Itoa(port)), QR: "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)}
	server := &http.Server{
		ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 14 * time.Second,
		IdleTimeout: 12 * time.Second, MaxHeaderBytes: 8192,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12},
	}
	server.Handler = s.handler(server, project, token)
	s.mu.Lock()
	s.stopLocked()
	s.server, s.link = server, link
	s.timer = time.AfterFunc(8*time.Hour, func() {
		s.mu.Lock()
		expired := s.server == server
		if expired {
			s.stopLocked()
		}
		s.mu.Unlock()
		if expired {
			s.announceLink()
		}
	})
	s.mu.Unlock()
	go func() {
		_ = server.ServeTLS(listener, "", "")
		s.mu.Lock()
		current := s.server == server
		if current {
			s.stopLocked()
		}
		s.mu.Unlock()
		if current {
			s.announceLink()
		}
	}()
	s.announceLink()
	return link, nil
}

func newCertificate(ip net.IP) (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	now := time.Now()
	template := x509.Certificate{
		SerialNumber: new(big.Int).SetBytes(randomBytes(16)), NotBefore: now.Add(-time.Minute), NotAfter: now.Add(9 * time.Hour),
		IPAddresses: []net.IP{ip}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, err
}

func randomBytes(size int) []byte {
	data := make([]byte, size)
	rand.Read(data)
	return data
}

func (s *Service) Stop() {
	s.mu.Lock()
	wasOpen := s.server != nil
	s.stopLocked()
	s.mu.Unlock()
	if wasOpen {
		s.announceLink()
	}
}

func (s *Service) stopLocked() {
	if s.timer != nil {
		s.timer.Stop()
	}
	if s.server != nil {
		_ = s.server.Close()
	}
	s.server, s.link = nil, Link{}
	s.lastSeen = time.Time{}
	for id, request := range s.pending {
		request.done <- "连接已关闭"
		delete(s.pending, id)
	}
}

func (s *Service) Complete(id, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if request := s.pending[id]; request != nil && request.taken {
		request.done <- message
		delete(s.pending, id)
	}
}

func (s *Service) Claim(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if request := s.pending[id]; request != nil && !request.taken {
		request.taken = true
		return true
	}
	return false
}

func (s *Service) Observe(event workbench.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch event.Kind {
	case "started":
		s.activeID, s.phase, s.stream = event.ChatID, "", ""
	case "phase", "tool_started":
		if event.ChatID == s.activeID {
			s.phase = event.Text
			if event.Detail != "" {
				s.phase = event.Detail
			}
		}
	case "text_delta":
		if event.ChatID == s.activeID && len(s.stream) < 16384 {
			s.stream += event.Text
		}
	case "text_reset", "text":
		s.stream = ""
	case "finished":
		if event.ChatID == s.activeID {
			s.activeID, s.phase, s.stream = "", "", ""
		}
	}
}

func (s *Service) handler(server *http.Server, project, token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/state", func(w http.ResponseWriter, r *http.Request) {
		view, err := s.work.MobileView(project, r.URL.Query().Get("chat"))
		if err != nil {
			replyError(w, http.StatusConflict, err)
			return
		}
		s.mu.Lock()
		if s.server != server {
			s.mu.Unlock()
			replyError(w, http.StatusUnauthorized, errors.New("连接已关闭"))
			return
		}
		s.lastSeen = time.Now()
		result := struct {
			workbench.MobileState
			Phase  string   `json:"phase,omitempty"`
			Stream string   `json:"stream,omitempty"`
			Queued []string `json:"queued,omitempty"`
		}{MobileState: view}
		if project == s.queueProject {
			result.Queued = s.queues[view.ChatID]
		}
		if view.ChatID == s.activeID && view.Running == s.activeID {
			result.Phase, result.Stream = s.phase, s.stream
		}
		s.mu.Unlock()
		reply(w, result)
	})
	mux.HandleFunc("POST /v1/task", func(w http.ResponseWriter, r *http.Request) {
		var input Request
		if !decode(w, r, &input) {
			return
		}
		view, err := s.work.MobileView(project, input.ChatID)
		if err != nil || input.ChatID == "" || input.ChatID != view.ChatID {
			replyError(w, http.StatusConflict, errors.New("对话已不可用"))
			return
		}
		input.Text = strings.TrimSpace(input.Text)
		if !slices.Contains([]string{"send", "stop", "resume"}, input.Op) || input.Op == "send" && (input.Text == "" || len(input.Text) > 16000) {
			replyError(w, http.StatusBadRequest, errors.New("消息为空或超出长度限制"))
			return
		}
		// Keep a client-supplied ID stable across retries. The desktop queue and
		// workbench already deduplicate accepted messages by that ID.
		decoded, decodeErr := base64.RawURLEncoding.DecodeString(input.ID)
		if len(decoded) != 16 || decodeErr != nil || base64.RawURLEncoding.EncodeToString(decoded) != input.ID {
			replyError(w, http.StatusBadRequest, errors.New("消息编号无效"))
			return
		}
		if err := s.dispatch(r.Context(), server, input); err != nil {
			replyError(w, http.StatusConflict, err)
			return
		}
		reply(w, struct{}{})
	})
	mux.HandleFunc("POST /v1/approval", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			ID      string `json:"id"`
			Allowed *bool  `json:"allowed"`
		}
		if !decode(w, r, &input) {
			return
		}
		if input.Allowed == nil {
			replyError(w, http.StatusBadRequest, errors.New("请选择是否允许"))
			return
		}
		s.mu.Lock()
		if s.server != server {
			s.mu.Unlock()
			replyError(w, http.StatusUnauthorized, errors.New("连接已关闭"))
			return
		}
		err := s.work.MobileAnswer(project, input.ID, *input.Allowed)
		s.mu.Unlock()
		if err != nil {
			replyError(w, http.StatusConflict, err)
			return
		}
		reply(w, struct{}{})
	})
	mux.HandleFunc("GET /v1/changes", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		chatID := query.Get("chat")
		view, err := s.work.MobileView(project, chatID)
		if err != nil || chatID == "" || chatID != view.ChatID {
			replyError(w, http.StatusConflict, errors.New("对话已不可用"))
			return
		}
		if path := query.Get("file"); path != "" {
			diff, err := s.work.Diff(chatID, query.Get("token"), path)
			if err != nil {
				replyError(w, http.StatusConflict, err)
				return
			}
			if len(diff) > 128000 {
				end := 128000
				for end > 0 && diff[end-1] != '\n' {
					end--
				}
				diff = diff[:end] + "\n…"
			}
			reply(w, map[string]string{"diff": diff})
			return
		}
		review, err := s.work.Review(chatID)
		if err != nil {
			replyError(w, http.StatusConflict, err)
			return
		}
		reply(w, review)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			replyError(w, http.StatusUnauthorized, errors.New("请重新配对"))
			return
		}
		s.mu.Lock()
		current := s.server == server
		s.mu.Unlock()
		if !current {
			replyError(w, http.StatusUnauthorized, errors.New("连接已关闭"))
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Service) dispatch(ctx context.Context, server *http.Server, input Request) error {
	s.mu.Lock()
	if s.server != server || len(s.pending) >= 8 || s.pending[input.ID] != nil {
		s.mu.Unlock()
		return errors.New("桌面正在处理请求，请稍后重试")
	}
	job := &pending{request: input, done: make(chan string, 1)}
	s.pending[input.ID] = job
	s.mu.Unlock()
	s.notify(job.request)
	timer := time.NewTimer(8 * time.Second)
	defer timer.Stop()
	select {
	case message := <-job.done:
		if message != "" {
			return errors.New(message)
		}
		return nil
	case <-ctx.Done():
	case <-timer.C:
	}
	s.mu.Lock()
	if s.pending[input.ID] == job {
		delete(s.pending, input.ID)
	}
	s.mu.Unlock()
	return errors.New("桌面未响应，请重试")
}

func decode(w http.ResponseWriter, r *http.Request, value any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 20000))
	decoder.DisallowUnknownFields()
	if decoder.Decode(value) != nil || decoder.Decode(new(any)) != io.EOF {
		replyError(w, http.StatusBadRequest, errors.New("请求无效"))
		return false
	}
	return true
}

func replyError(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func reply(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
