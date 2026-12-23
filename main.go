package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"embed"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var files embed.FS

const port = "47826"
const appVersion = "1.7.0"
const clientName = "Qingdu-" + appVersion + ".exe"

type Item struct {
	UploadID string `json:",omitempty"`
	ID       string
	Name     string
	Text     string `json:",omitempty"`
	Size     int64
	Time     int64
	From     string
	Star     bool
}
type Config struct {
	Peer, Address, Name, Folder string
	Items                       []Item
}
type Request struct {
	Name, Address, Code string
	Pin                 string `json:"-"`
	Attempt             string `json:"-"`
}
type App struct {
	localStorage
	prefs Preferences
	shotState
	uiReady     chan struct{}
	uiOnce      sync.Once
	videoLive   *liveVideo
	reverse     *reverseSession
	granting    bool
	grantEpoch  uint64
	desktop     *desktopLink
	showID      string
	viewerUntil time.Time
	sync.Mutex
	dir, origin, secret, role, pin, revision string
	mouseTimer                               *time.Timer
	lastInput                                time.Time
	cert                                     tls.Certificate
	config                                   Config
	client                                   *http.Transport
	pending                                  *Request
	peerVersion                              string
	discovery                                *net.UDPConn
	pairing, seen, until                     time.Time
	mode                                     string
	tempURL                                  string
	boot                                     *http.Server
	bootEnd                                  time.Time
	remote                                   *http.Server
	lanErr                                   string
	test                                     bool
}

func id() string           { var b [24]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func compareCode(mac, pc string) string {
	s := strings.ToUpper(hash([]byte(mac + pc)))
	return s[:4] + " " + s[4:8] + " " + s[8:12]
}
func (a *App) path(s string) string { return filepath.Join(a.dir, s) }
func writeAtomic(path string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".write-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func (a *App) save() error {
	a.revision = id()
	b, e := json.Marshal(a.config)
	if e != nil {
		return e
	}
	return writeAtomic(a.path("settings.json"), b)
}
func identity(path string) (tls.Certificate, error) {
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		pub, key, e := ed25519.GenerateKey(rand.Reader)
		if e != nil {
			return tls.Certificate{}, e
		}
		tmpl := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "Qingdu"}, NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().AddDate(10, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth}}
		cert, e := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, key)
		if e != nil {
			return tls.Certificate{}, e
		}
		k, e := x509.MarshalPKCS8PrivateKey(key)
		if e != nil {
			return tls.Certificate{}, e
		}
		b = append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: k})...)
		if err := writeAtomic(path, b); err != nil {
			return tls.Certificate{}, err
		}
		return tls.X509KeyPair(b, b)
	}
	if e != nil {
		return tls.Certificate{}, e
	}
	return tls.X509KeyPair(b, b)
}
func initApp(dir, role string) (*App, error) {
	a := &App{uiReady: make(chan struct{}), dir: dir, secret: id(), revision: id(), role: role}
	if e := os.MkdirAll(a.path("files"), 0700); e != nil {
		return nil, e
	}
	a.loadPreferences()
	a.loadOptions()
	c, e := identity(a.path("device.pem"))
	if e != nil {
		return nil, e
	}
	a.cert = c
	a.pin = hash(c.Certificate[0])
	b, e := os.ReadFile(a.path("settings.json"))
	if e == nil {
		if e = json.Unmarshal(b, &a.config); e != nil {
			return nil, e
		}
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	if role == "pc" && a.config.Peer != "" {
		a.client = a.transport(a.config.Peer)
	}
	return a, nil
}
func reply(w http.ResponseWriter, x any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(x)
}

type M = map[string]any

func fail(w http.ResponseWriter, s string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(M{"error": s})
}
func decode(r *http.Request, v any) bool {
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v) == nil
}
func private(ip string) bool {
	p, e := netip.ParseAddr(ip)
	if e != nil || !p.Is4() {
		return false
	}
	return p.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(p)
}
func addresses() []string {
	var out []string
	addrs, _ := net.InterfaceAddrs()
	for _, v := range addrs {
		ip, _, _ := net.ParseCIDR(v.String())
		if private(ip.String()) {
			out = append(out, ip.String())
		}
	}
	slices.Sort(out)
	return out
}
func (a *App) transport(pin string) *http.Transport {
	// Devices use self-signed certificates. Only the pairing handshake may learn a new pin.
	return &http.Transport{DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 30 * time.Second, IdleConnTimeout: 60 * time.Second, MaxIdleConnsPerHost: 8, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{a.cert}, InsecureSkipVerify: true, VerifyConnection: func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 || pin != "" && hash(cs.PeerCertificates[0].Raw) != pin {
			return errIdentity
		}
		return nil
	}}}
}
func (a *App) serveRemote(l net.Listener) {
	a.remote = &http.Server{ReadHeaderTimeout: 8 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768, Handler: http.HandlerFunc(a.network), TLSConfig: &tls.Config{Certificates: []tls.Certificate{a.cert}, ClientAuth: tls.RequireAnyClientCert, MinVersion: tls.VersionTLS13}}
	if e := a.remote.ServeTLS(l, "", ""); e != http.ErrServerClosed {
		log.Print(e)
	}
}
func (a *App) network(w http.ResponseWriter, r *http.Request) {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if (!private(host) && !a.test) || r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		fail(w, "仅限局域网或虚拟专网", 403)
		return
	}
	pin := hash(r.TLS.PeerCertificates[0].Raw)
	a.Lock()
	if r.URL.Path == "/join" && r.Method == "POST" {
		defer a.Unlock()
		if time.Now().After(a.pairing) || a.config.Peer != "" {
			fail(w, "请先在 Mac 打开「连接设备」", 403)
			return
		}
		if a.pending != nil && a.pending.Pin != pin {
			fail(w, "Mac 正在核对另一台设备", 409)
			return
		}
		name := r.URL.Query().Get("name")
		if len(name) > 120 {
			name = "Windows"
		}
		attempt := r.Header.Get("X-Qingdu-Attempt")
		if len(attempt) > 64 {
			fail(w, "无效配对请求", 400)
			return
		}
		a.pending = &Request{Name: name, Pin: pin, Address: host, Code: compareCode(a.pin, pin), Attempt: attempt}
		w.Header().Set("X-Qingdu-Remaining", fmt.Sprint(time.Until(a.pairing).Milliseconds()))
		reply(w, M{"ok": true})
		return
	}
	attempt := r.Header.Get("X-Qingdu-Attempt")
	if r.URL.Path == "/withdraw" && r.Method == "POST" {
		if a.matchesAttempt(pin, attempt) {
			a.pending = nil
		}
		a.Unlock()
		reply(w, true)
		return
	}
	if pin != a.config.Peer {
		ended := r.URL.Path == "/api/state" && attempt != "" && !a.matchesAttempt(pin, attempt)
		a.Unlock()
		if ended {
			w.Header().Set("X-Qingdu-Pair", "ended")
			fail(w, "配对已取消或过期，请重新连接", 410)
			return
		}
		fail(w, "等待 Mac 确认配对，或配对已失效", 403)
		return
	}
	a.seen = time.Now()
	if r.URL.Path == "/api/state" {
		version := r.Header.Get("X-Qingdu-Version")
		if len(version) <= 24 {
			a.peerVersion = version
		}
	}
	a.Unlock()
	a.api(w, r, "pc", pin)
}
func (a *App) connect(w http.ResponseWriter, r *http.Request, addr string) {
	a.Lock()
	pin := a.config.Peer
	a.Unlock()
	if strings.Contains(addr, ":47827") {
		fail(w, "这是安装包下载链接。请只填写 Mac 显示的 IP 地址，去掉链接和端口。", 400)
		return
	}
	ip, p, e := net.SplitHostPort(addr)
	if e != nil {
		ip = addr
		p = port
	}
	if !(private(ip) && p == port) && !(a.test && ip == "127.0.0.1") {
		fail(w, "请填写 Mac 显示的局域网或 Tailscale IPv4 地址", 400)
		return
	}
	addr = net.JoinHostPort(ip, p)
	name, _ := os.Hostname()
	path := "/join?name=" + url.QueryEscape(name)
	method := "POST"
	if pin != "" {
		path = "/api/ping"
		method = "GET"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, method, "https://"+addr+path, nil)
	attempt := id()
	if pin == "" {
		req.Header.Set("X-Qingdu-Attempt", attempt)
	}
	tr := a.transport(pin)
	defer tr.CloseIdleConnections()
	res, e := tr.RoundTrip(req)
	if e != nil {
		switch {
		case errors.Is(e, errIdentity):
			fail(w, "此地址的设备与已配对的 Mac 不符。请核对原 Mac 上显示的地址。", 409)
		case os.IsTimeout(e):
			fail(w, "连接超时。请检查两端是否在同一局域网或虚拟专网，并检查 Mac 防火墙。", 504)
		default:
			fail(w, "连接失败。请确认 Mac 已唤醒、轻渡正在运行，且地址正确。", 502)
		}
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		w.WriteHeader(res.StatusCode)
		io.CopyN(w, res.Body, 4096)
		return
	}
	remotePin := hash(res.TLS.PeerCertificates[0].Raw)
	a.Lock()
	defer a.Unlock()
	if a.config.Peer != pin {
		fail(w, "连接已变更", 409)
		return
	}
	if pin == "" {
		a.pending = &Request{Pin: remotePin, Address: addr, Name: "Mac", Code: compareCode(remotePin, a.pin), Attempt: attempt}
		wait, err := time.ParseDuration(res.Header.Get("X-Qingdu-Remaining") + "ms")
		if err != nil || wait <= 0 || wait > pairingWindow {
			wait = pairingWindow
		}
		a.pairing = time.Now().Add(wait)
	} else {
		oldAddress := a.config.Address
		a.config.Address = addr
		if e := a.save(); e != nil {
			a.config.Address = oldAddress
			fail(w, "无法保存地址", 500)
			return
		}
	}
	reply(w, M{"ok": true})
}
func (a *App) proxy(w http.ResponseWriter, r *http.Request) {
	a.Lock()
	tr, addr := a.client, a.config.Address
	var candidate *Request
	if tr == nil && r.URL.Path == "/api/state" && a.pending != nil && !a.pendingExpired() {
		candidate = a.pending
		addr = candidate.Address
		tr = a.transport(candidate.Pin)
		defer tr.CloseIdleConnections()
	}
	a.Unlock()
	if tr == nil {
		fail(w, "尚未配对", 403)
		return
	}
	proxy := httputil.ReverseProxy{Transport: tr, Rewrite: func(pr *httputil.ProxyRequest) {
		pr.SetURL(&url.URL{Scheme: "https", Host: addr})
		pr.Out.Header.Del("Cookie")
		pr.Out.Header.Del("Origin")
		pr.Out.Header.Del("Referer")
		pr.Out.Header.Del("X-Qingdu-Attempt")
		if r.URL.Path == "/api/state" {
			pr.Out.Header.Set("X-Qingdu-Version", appVersion)
		}
		if candidate != nil {
			pr.Out.Header.Set("X-Qingdu-Attempt", candidate.Attempt)
		}
	}, ModifyResponse: func(res *http.Response) error {
		res.Header.Del("Set-Cookie")
		if res.Header.Get("Content-Security-Policy") != "" && strings.HasPrefix(res.Header.Get("Content-Type"), "application/pdf") {
			w.Header().Del("Content-Security-Policy")
		}
		if candidate != nil && res.StatusCode == 410 && res.Header.Get("X-Qingdu-Pair") == "ended" {
			a.Lock()
			if a.pending == candidate {
				a.stopPairing()
			}
			a.Unlock()
		}
		if candidate != nil && res.StatusCode == 200 {
			a.Lock()
			defer a.Unlock()
			if candidate != a.pending {
				return errors.New("配对已取消")
			}
			old := a.config
			a.config.Peer = candidate.Pin
			a.config.Address = addr
			if e := a.save(); e != nil {
				a.config = old
				return e
			}
			a.stopPairing()
			a.client = a.transport(candidate.Pin)
		}
		return nil
	}, ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
		if errors.Is(err, errIdentity) {
			fail(w, "此地址的设备身份已变化，已停止连接。请核对原 Mac 的地址", 409)
			return
		}
		fail(w, "未能连接 Mac，请确认它已唤醒且轻渡正在运行", 502)
	}}
	if r.URL.Path == "/api/video" {
		proxy.FlushInterval = -1
	}
	proxy.ServeHTTP(w, r)
}
func (a *App) local(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; media-src 'self' blob:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	if "http://"+r.Host != a.origin || r.Method != "GET" && (r.Method != "POST" || r.Header.Get("Origin") != a.origin) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		http.Error(w, "Forbidden", 403)
		return
	}
	path := r.URL.Path
	switch path {
	case "/", "/app.js", "/workspace.js", "/video.js", "/style.css", "/notices.txt", "/art.svg", "/logo.svg":
		if path == "/" {
			path = "/index.html"
		}
		http.ServeFileFS(w, r, files, "web"+path)
		return
	}
	cookieName := "qd" + strings.Split(r.Host, ":")[1]
	if path == "/start" && r.Method == "POST" && r.Header.Get("X-Qingdu") == a.secret {
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: a.secret, HttpOnly: true, SameSite: http.SameSiteStrictMode, Path: "/"})
		reply(w, true)
		return
	}
	c, e := r.Cookie(cookieName)
	if e != nil || c.Value != a.secret {
		fail(w, "请从轻渡应用重新打开此窗口", 401)
		return
	}
	if path == "/history" && r.Method == "POST" {
		a.history(w, r)
		return
	}
	if strings.HasPrefix(path, "/downloads/") {
		a.downloads(w, r)
		return
	}
	if path == "/preferences" && r.Method == "POST" {
		a.savePreferences(w, r)
		return
	}
	if path == "/ready" && r.Method == "POST" {
		a.uiOnce.Do(func() { close(a.uiReady) })
		reply(w, true)
		return
	}
	if strings.HasPrefix(path, "/shot/") {
		a.shotAPI(w, r)
		return
	}
	if strings.HasPrefix(path, "/reverse/") {
		a.localWindows(w, r)
		return
	}
	if strings.HasPrefix(path, "/api/reverse/") {
		http.NotFound(w, r)
		return
	}
	if strings.HasPrefix(path, "/api/") {
		if a.role == "mac" {
			a.api(w, r, "mac", "")
		} else {
			a.proxy(w, r)
		}
		return
	}
	if path == "/local" {
		a.Lock()
		defer a.Unlock()
		if a.pending != nil && a.pendingExpired() {
			a.stopPairing()
		}
		name, _ := os.Hostname()
		info := M{"role": a.role, "name": name, "paired": a.config.Peer != "", "peer": a.config.Name, "address": a.config.Address, "pending": a.pending, "pairing": time.Now().Before(a.pairing), "ips": addresses(), "err": a.lanErr, "dir": a.dir}
		info["localMode"], info["localUntil"] = a.mode, a.until.UnixMilli()
		info["options"] = a.options
		info["prefs"] = a.prefs
		info["version"] = appVersion
		if time.Now().Before(a.pairing) {
			info["pairUntil"] = a.pairing.UnixMilli()
			info["discoverable"] = a.discovery != nil
		}
		info["hotkey"] = a.shotHotkey.Load()
		if a.shot != nil {
			info["shot"] = a.shot
		}
		if time.Now().Before(a.bootEnd) {
			info["download"] = a.tempURL
			info["downloadUntil"] = a.bootEnd.UnixMilli()
		}
		reply(w, info)
		return
	}
	if r.Method != "POST" {
		http.NotFound(w, r)
		return
	}
	if path == "/discover" && a.role == "pc" {
		reply(w, a.discover(r.Context()))
		return
	}
	if path == "/cancel" {
		a.cancelPairing(w, r)
		return
	}
	var x struct {
		Address, Code, Mode string
		Hours               int
	}
	decode(r, &x)
	if path == "/connect" && a.role == "pc" {
		a.connect(w, r, strings.TrimSpace(x.Address))
		return
	}
	if path == "/folder" && a.role == "mac" {
		dir := chooseDir()
		if dir == "" {
			fail(w, "未选择文件夹", 400)
			return
		}
		a.Lock()
		defer a.Unlock()
		previous := a.config.Folder
		a.config.Folder = dir
		if a.save() != nil {
			a.config.Folder = previous
			fail(w, "无法保存设置", 500)
			return
		}
		reply(w, true)
		return
	}
	if path == "/send-client" && a.role == "mac" {
		a.Lock()
		pin := a.config.Peer
		a.Unlock()
		if pin == "" {
			fail(w, "请先配对", 403)
			return
		}
		f, err := os.Open(clientPath())
		if err != nil {
			fail(w, "找不到内置 Windows 客户端", 404)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			fail(w, "无法读取客户端", 500)
			return
		}
		if _, err := a.acceptFile("mac", pin, clientName, info.Size(), f); err != nil {
			fail(w, err.Error(), 500)
			return
		}
		reply(w, true)
		return
	}
	if path == "/screen" {
		a.grant(w, x.Mode, x.Hours)
		return
	}
	a.Lock()
	defer a.Unlock()
	old := a.config
	switch path {
	case "/pair":
		if a.role != "mac" || a.config.Peer != "" {
			fail(w, "已有配对", 409)
			return
		}
		a.startPairing()
		reply(w, true)
		return
	case "/approve":
		if a.role != "mac" || a.pending == nil || a.pending.Code != x.Code || time.Now().After(a.pairing) {
			fail(w, "配对已过期", 409)
			return
		}
		a.config.Peer = a.pending.Pin
		a.config.Name = a.pending.Name
	case "/forget":
		a.forget()
	case "/unshare":
		a.config.Folder = ""
	case "/installer":
		if a.role != "mac" || !slices.Contains(addresses(), x.Address) {
			fail(w, "请选择本机地址", 400)
			return
		}
		if e := a.download(x.Address); e != nil {
			fail(w, "无法启动限时下载，请使用发布目录中的 exe 文件", 500)
			return
		}
		reply(w, true)
		return
	default:
		http.NotFound(w, r)
		return
	}
	if a.save() != nil {
		a.config = old
		if a.role == "pc" && old.Peer != "" && a.client == nil {
			a.client = a.transport(old.Peer)
		}
		fail(w, "保存失败", 500)
		return
	}
	if path == "/approve" {
		a.stopPairing()
		a.stopDownload()
	}
	reply(w, true)
}
func (a *App) forget() {
	a.config.Peer = ""
	a.config.Address = ""
	a.config.Name = ""
	a.config.Folder = ""
	a.seen = time.Time{}
	a.peerVersion = ""
	a.showID = ""
	a.viewerUntil = time.Time{}
	a.stopPairing()
	if a.client != nil {
		a.client.CloseIdleConnections()
		a.client = nil
	}
	a.stopScreen()
	a.stopDownload()
}
func (a *App) stopDownload() {
	if a.boot != nil {
		go a.boot.Close()
		a.boot = nil
	}
	a.bootEnd = time.Time{}
}
func clientPath() string {
	exe, _ := os.Executable()
	return filepath.Join(filepath.Dir(exe), "../Resources/Qingdu.exe")
}
func (a *App) download(ip string) error {
	file := clientPath()
	if _, e := os.Stat(file); e != nil {
		return e
	}
	a.stopDownload()
	l, e := net.Listen("tcp4", ip+":47827")
	if e != nil {
		return e
	}
	token := "/" + id()[:8]
	a.tempURL = "http://" + l.Addr().String() + token
	a.bootEnd = time.Now().Add(5 * time.Minute)
	s := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, _, _ := net.SplitHostPort(r.RemoteAddr)
		if r.URL.Path != token || !private(h) || r.Method != "GET" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="`+clientName+`"`)
		http.ServeFile(w, r, file)
	})}
	a.boot = s
	go s.Serve(l)
	time.AfterFunc(5*time.Minute, func() { s.Close() })
	return nil
}

var current *App

// Cocoa must run on the process's original main thread.
func init() { runtime.LockOSThread() }

func main() {
	root, _ := os.UserConfigDir()
	def := "mac"
	if runtime.GOOS == "windows" {
		def = "pc"
	}
	role := flag.String("role", def, "mac / pc")
	dir := flag.String("data", filepath.Join(root, "Qingdu"), "data directory")
	headless := flag.Bool("headless", false, "run without menu")
	test := flag.Bool("loopback", false, "test both endpoints on loopback")
	flag.Parse()
	a, e := initApp(*dir, *role)
	if e != nil {
		if *headless {
			log.Fatal(e)
		}
		fatal(e.Error())
		return
	}
	current = a
	a.test = *test
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		if *headless {
			log.Fatal(e)
		}
		fatal(e.Error())
		return
	}
	a.origin = "http://" + l.Addr().String()
	if a.role == "mac" {
		addr := "0.0.0.0:" + port
		if *test {
			addr = "127.0.0.1:47836"
		}
		lan, e := net.Listen("tcp4", addr)
		if e != nil {
			if !*headless {
				fatal("无法监听端口 47826，请检查是否已打开轻渡")
				return
			}
			a.lanErr = "端口 47826 已占用，请检查是否已打开轻渡"
		} else {
			go a.serveRemote(lan)
		}
	}
	s := &http.Server{Handler: http.HandlerFunc(a.local), ReadHeaderTimeout: 10 * time.Second}
	launch := a.origin + "/#" + a.secret
	if *headless {
		fmt.Println(launch)
		log.Fatal(s.Serve(l))
		return
	}
	go s.Serve(l)
	nativeRun(launch)
}
