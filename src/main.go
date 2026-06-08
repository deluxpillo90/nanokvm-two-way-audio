package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// ALSA device for the UAC1 gadget. Override with AUDIO_ALSA env var.
func alsaDev() string {
	if v := os.Getenv("AUDIO_ALSA"); v != "" {
		return v
	}
	return "hw:UAC1Gadget,0"
}

var upgrader = websocket.Upgrader{
	CheckOrigin:     func(r *http.Request) bool { return true },
	ReadBufferSize:  16384,
	WriteBufferSize: 16384,
}

func selfSignedCert() (tls.Certificate, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	tmpl := x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "nanokvm-audio"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP != nil {
				tmpl.IPAddresses = append(tmpl.IPAddresses, ipnet.IP)
			}
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv}, nil
}

func main() {
	addr := ":8080"
	if v := os.Getenv("AUDIO_ADDR"); v != "" {
		addr = v
	}
	http.HandleFunc("/", indexHandler)
	http.HandleFunc("/ws", wsHandler)

	cert, err := selfSignedCert()
	if err != nil {
		log.Fatal("cert:", err)
	}
	srv := &http.Server{
		Addr:      addr,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}},
	}
	log.Printf("nanokvm-audio listening (HTTPS) on %s (alsa=%s, mono)", addr, alsaDev())
	log.Fatal(srv.ListenAndServeTLS("", ""))
}

func indexHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(indexHTML))
}

// The UAC gadget runs stereo, but we only move MONO over the WebSocket to halve
// bandwidth + TLS work on this single-core RISC-V. arecord/aplay stay stereo;
// we down/up-mix at the edge.
func newArecord(dev string) *exec.Cmd {
	return exec.Command("/usr/bin/arecord", "-D", dev, "-f", "S16_LE", "-r", "48000", "-c", "2",
		"--buffer-time=80000", "--period-time=20000", "-t", "raw", "-")
}
func newAplay(dev string) *exec.Cmd {
	return exec.Command("/usr/bin/aplay", "-D", dev, "-f", "S16_LE", "-r", "48000", "-c", "2",
		"--buffer-time=80000", "--period-time=20000", "-t", "raw", "-")
}

func wsHandler(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("upgrade:", err)
		return
	}
	log.Println("client connected:", r.RemoteAddr)
	dev := alsaDev()

	done := make(chan struct{})
	var doneOnce sync.Once
	finish := func() { doneOnce.Do(func() { close(done) }) }
	defer func() { finish(); conn.Close(); log.Println("client gone:", r.RemoteAddr) }()

	// ---- playback: browser (mono) -> stereo -> target, self-healing ----
	var pmu sync.Mutex
	var pin io.WriteCloser
	var pcmd *exec.Cmd
	var pLast time.Time
	spawnPlay := func() {
		c := newAplay(dev)
		in, _ := c.StdinPipe()
		c.Stderr = os.Stderr
		if e := c.Start(); e != nil {
			log.Println("aplay start:", e)
			return
		}
		pcmd, pin, pLast = c, in, time.Now()
		go c.Wait()
	}
	killPlay := func() {
		if pcmd != nil && pcmd.Process != nil {
			pcmd.Process.Kill()
		}
		if pin != nil {
			pin.Close()
		}
		pcmd, pin = nil, nil
	}
	// data is MONO s16le from browser; upmix to stereo for aplay.
	writePlay := func(data []byte) {
		n := len(data) &^ 1 // even
		if n == 0 {
			return
		}
		st := make([]byte, n*2)
		for i, j := 0, 0; i < n; i, j = i+2, j+4 {
			st[j], st[j+1] = data[i], data[i+1]
			st[j+2], st[j+3] = data[i], data[i+1]
		}
		pmu.Lock()
		defer pmu.Unlock()
		if pin == nil {
			if time.Since(pLast) < time.Second {
				return
			}
			spawnPlay()
			if pin == nil {
				return
			}
		}
		if _, e := pin.Write(st); e != nil {
			killPlay()
		}
	}
	pmu.Lock()
	spawnPlay()
	pmu.Unlock()
	defer func() { pmu.Lock(); killPlay(); pmu.Unlock() }()

	micCh := make(chan []byte, 3)
	go func() {
		for {
			select {
			case <-done:
				return
			case data := <-micCh:
				writePlay(data)
			}
		}
	}()

	// ---- capture: target (stereo) -> mono -> browser, self-healing ----
	go func() {
		sbuf := make([]byte, 1920) // 480 stereo frames (~10ms)
		mbuf := make([]byte, 960)  // 480 mono samples
		for {
			select {
			case <-done:
				return
			default:
			}
			rec := newArecord(dev)
			out, _ := rec.StdoutPipe()
			rec.Stderr = os.Stderr
			if e := rec.Start(); e != nil {
				log.Println("arecord start:", e)
				time.Sleep(500 * time.Millisecond)
				continue
			}
			for {
				if _, e := io.ReadFull(out, sbuf); e != nil {
					break
				}
				// downmix stereo -> mono (average L,R)
				for i, j := 0, 0; i < len(sbuf); i, j = i+4, j+2 {
					l := int16(uint16(sbuf[i]) | uint16(sbuf[i+1])<<8)
					r := int16(uint16(sbuf[i+2]) | uint16(sbuf[i+3])<<8)
					m := int16((int32(l) + int32(r)) / 2)
					mbuf[j] = byte(m)
					mbuf[j+1] = byte(uint16(m) >> 8)
				}
				conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if we := conn.WriteMessage(websocket.BinaryMessage, mbuf); we != nil {
					rec.Process.Kill()
					finish()
					return
				}
			}
			if rec.Process != nil {
				rec.Process.Kill()
			}
			rec.Wait()
			select {
			case <-done:
				return
			default:
			}
			time.Sleep(300 * time.Millisecond)
		}
	}()

	// ---- ws read loop: browser mic (mono) -> bounded drop-queue ----
	for {
		mt, data, err := conn.ReadMessage()
		if err != nil {
			finish()
			return
		}
		if mt == websocket.BinaryMessage && len(data) > 0 {
			select {
			case micCh <- data:
			default:
				select {
				case <-micCh:
				default:
				}
				select {
				case micCh <- data:
				default:
				}
			}
		}
	}
}
