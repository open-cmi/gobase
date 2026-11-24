package wshub

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"net/http"
	"time"

	"github.com/open-cmi/gobase/essential/logger"
)

// ServerOptions configures a standalone wshub HTTP/WebSocket server.
type ServerOptions struct {
	ListenAddr string // e.g. "0.0.0.0:30002"
	Path       string // WebSocket route path, defaults to "/ws"
	EnableTLS  bool   // false: plain ws://; true: wss://
	CertFile   string // optional when EnableTLS is true; if empty, auto-generates a self-signed cert
	KeyFile    string // optional when EnableTLS is true
}

func generateSelfSignedCert() (tls.Certificate, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}

	serialNumberLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serialNumber, err := rand.Int(rand.Reader, serialNumberLimit)
	if err != nil {
		return tls.Certificate{}, err
	}

	tmpl := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			CommonName: "wsrpc-wshub",
		},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("0.0.0.0")},
		DNSNames:              []string{"localhost"},
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, err
	}

	return tls.Certificate{
		Certificate: [][]byte{derBytes},
		PrivateKey:  priv,
	}, nil
}

func buildTLSConfig(certFile, keyFile string) (*tls.Config, error) {
	var cert tls.Certificate
	var err error
	if certFile != "" && keyFile != "" {
		cert, err = tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, err
		}
		logger.Infof("[wsrpc/wshub] loaded TLS certificate from %s", certFile)
	} else {
		cert, err = generateSelfSignedCert()
		if err != nil {
			return nil, err
		}
		logger.Infof("[wsrpc/wshub] generated in-memory self-signed TLS certificate")
	}

	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}, nil
}

// ListenAndServe starts a standalone WebSocket server (ws:// or wss://) for the given Hub.
func ListenAndServe(hub *Hub, opts ServerOptions) error {
	if hub == nil {
		return errors.New("hub is required")
	}
	if opts.ListenAddr == "" {
		return errors.New("listen_addr is required")
	}
	path := opts.Path
	if path == "" {
		path = "/ws"
	}

	mux := http.NewServeMux()
	mux.HandleFunc(path, hub.HandleWS)

	srv := &http.Server{
		Addr:    opts.ListenAddr,
		Handler: mux,
	}

	if opts.EnableTLS {
		tlsCfg, err := buildTLSConfig(opts.CertFile, opts.KeyFile)
		if err != nil {
			return err
		}
		srv.TLSConfig = tlsCfg
		logger.Infof("[wsrpc/wshub] standalone WSS server listening on %s%s", opts.ListenAddr, path)
		return srv.ListenAndServeTLS("", "")
	}

	logger.Infof("[wsrpc/wshub] standalone WS server listening on %s%s", opts.ListenAddr, path)
	return srv.ListenAndServe()
}
