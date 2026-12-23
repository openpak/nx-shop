package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// loopPacer slows down consoles stuck in a tight retry loop on no-op dragons
// endpoints (e.g. FW 23.5/23.6 /v2/elicenses/revoke loops) without delaying
// normal single-shot requests.
type loopPacer struct {
	burst      int
	window     time.Duration
	delay      time.Duration
	maxWaiting int

	once      sync.Once
	sem       chan struct{}
	mu        sync.Mutex
	devices   map[string]*deviceWindow
	lastPrune time.Time
}

type deviceWindow struct {
	start time.Time
	count int
}

func (p *loopPacer) init() {
	p.once.Do(func() {
		if p.burst <= 0 {
			p.burst = 4
		}
		if p.window <= 0 {
			p.window = 10 * time.Second
		}
		if p.delay <= 0 {
			p.delay = 500 * time.Millisecond
		}
		if p.maxWaiting <= 0 {
			p.maxWaiting = 128
		}
		p.sem = make(chan struct{}, p.maxWaiting)
		p.devices = make(map[string]*deviceWindow)
		p.lastPrune = time.Now()
	})
}

func (p *loopPacer) pace(r *http.Request, device string) bool {
	p.init()
	key := device
	if key == "" {
		key = pacerDeviceKey(r)
	}
	now := time.Now()

	p.mu.Lock()
	dw := p.devices[key]
	if dw == nil || now.Sub(dw.start) >= p.window {
		dw = &deviceWindow{start: now, count: 1}
		p.devices[key] = dw
	} else {
		dw.count++
	}
	overBurst := dw.count > p.burst
	if len(p.devices) > 256 && now.Sub(p.lastPrune) >= 30*time.Second {
		for k, v := range p.devices {
			if now.Sub(v.start) >= 2*p.window {
				delete(p.devices, k)
			}
		}
		p.lastPrune = now
	}
	p.mu.Unlock()

	if !overBurst {
		return true
	}
	select {
	case p.sem <- struct{}{}:
		defer func() { <-p.sem }()
	default:
		return false
	}
	t := time.NewTimer(p.delay)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-r.Context().Done():
		return false
	}
}

func pacerDeviceKey(r *http.Request) string {
	if r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
		sum := sha256.Sum256(r.TLS.PeerCertificates[0].Raw)
		return "cert:" + hex.EncodeToString(sum[:8])
	}
	if ua := r.UserAgent(); ua != "" {
		if i := strings.Index(ua, "did:"); i >= 0 {
			rest := ua[i+4:]
			if j := strings.IndexAny(rest, "; )"); j > 0 {
				rest = rest[:j]
			}
			if rest != "" {
				return "did:" + rest
			}
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil && host != "" {
		return "ip:" + host
	}
	return "ip:" + r.RemoteAddr
}
