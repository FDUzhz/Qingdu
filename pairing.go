package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"
)

const pairingWindow = 3 * time.Minute
const findMessage = "Qingdu/1 find "
const hereMessage = "Qingdu/1 here "

var errIdentity = errors.New("设备身份不符")

// Discovery is a hint only. It never transfers the device name, certificate,
// pairing code or consent. The normal TLS join and visual check still apply.
func broadcastIPv4(network *net.IPNet) net.IP {
	ip := network.IP.To4()
	ones, bits := network.Mask.Size()
	if ip == nil || !ip.IsPrivate() || bits != 32 || ones == 0 || ones > 30 {
		return nil
	}
	out := make(net.IP, 4)
	for i := range out {
		out[i] = ip[i] | ^network.Mask[i]
	}
	if !out.IsPrivate() {
		return nil
	}
	return out
}

func (a *App) discoveryAddr() *net.UDPAddr {
	if a.test {
		return &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 47836}
	}
	return &net.UDPAddr{Port: 47826}
}
func (a *App) discoveryPeer(ip net.IP) bool {
	if a.test {
		return ip.IsLoopback()
	}
	return ip.IsPrivate()
}

// Caller holds the App lock. A blocked UDP port should never prevent manual pairing.
func (a *App) startPairing() {
	if time.Now().Before(a.pairing) {
		return
	}
	a.stopPairing()
	a.pairing = time.Now().Add(pairingWindow)
	conn, err := net.ListenUDP("udp4", a.discoveryAddr())
	if err != nil {
		return
	}
	a.discovery = conn
	conn.SetDeadline(a.pairing)
	go func() {
		defer func() {
			a.Lock()
			if a.discovery == conn {
				a.discovery = nil
			}
			a.Unlock()
			conn.Close()
		}()
		var buf [80]byte
		for {
			n, from, err := conn.ReadFromUDP(buf[:])
			if err != nil {
				return
			}
			if n != len(findMessage)+48 || !a.discoveryPeer(from.IP) || !strings.HasPrefix(string(buf[:n]), findMessage) {
				continue
			}
			conn.WriteToUDP([]byte(hereMessage+string(buf[len(findMessage):n])), from)
		}
	}()
}

func (a *App) stopPairing() {
	a.pending = nil
	a.pairing = time.Time{}
	if a.discovery != nil {
		a.discovery.Close()
		a.discovery = nil
	}
}

func (a *App) discover(ctx context.Context) []string {
	found := []string{}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: a.discoveryAddr().IP})
	if err != nil {
		return found
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	nonce := id()
	dst := a.discoveryAddr()
	conn.SetDeadline(time.Now().Add(1200 * time.Millisecond))
	if a.test {
		conn.WriteToUDP([]byte(findMessage+nonce), dst)
	} else {
		addrs, _ := net.InterfaceAddrs()
		sent := make(map[string]bool)
		for _, addr := range addrs {
			network, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			dst.IP = broadcastIPv4(network)
			if dst.IP == nil || sent[dst.IP.String()] {
				continue
			}
			sent[dst.IP.String()] = true
			conn.WriteToUDP([]byte(findMessage+nonce), dst)
		}
	}
	var buf [80]byte
	for len(found) < 12 {
		n, src, err := conn.ReadFromUDP(buf[:])
		if err != nil {
			break
		}
		if src.Port != dst.Port || !a.discoveryPeer(src.IP) || string(buf[:n]) != hereMessage+nonce {
			continue
		}
		host := src.IP.String()
		if a.test {
			host = src.String()
		}
		if !slices.Contains(found, host) {
			found = append(found, host)
		}
	}
	slices.Sort(found)
	return found
}

// A Mac may approve just before the timer reaches zero. Allow a final
// state poll on Windows. Only the Mac can grant the pairing.
func (a *App) pendingExpired() bool {
	deadline := a.pairing
	if a.role == "pc" {
		deadline = deadline.Add(10 * time.Second)
	}
	return !time.Now().Before(deadline)
}

func (a *App) matchesAttempt(pin, attempt string) bool {
	return attempt != "" && a.pending != nil && a.pending.Pin == pin && a.pending.Attempt == attempt && time.Now().Before(a.pairing)
}

func (a *App) cancelPairing(w http.ResponseWriter, r *http.Request) {
	a.Lock()
	pending := a.pending
	a.stopPairing()
	a.stopDownload()
	a.Unlock()
	// Withdraw only the exact request that was cancelled. Old peers may
	// lack this endpoint, so local cancellation does not depend on it.
	if a.role == "pc" && pending != nil && pending.Attempt != "" {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		tr := a.transport(pending.Pin)
		defer tr.CloseIdleConnections()
		req, err := http.NewRequestWithContext(ctx, "POST", "https://"+pending.Address+"/withdraw", nil)
		if err == nil {
			req.Header.Set("X-Qingdu-Attempt", pending.Attempt)
			if res, e := tr.RoundTrip(req); e == nil {
				res.Body.Close()
			}
		}
	}
	reply(w, true)
}
