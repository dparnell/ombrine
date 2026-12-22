package netload

import (
	"context"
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
	"net/http/httptest"
	"testing"
	"time"
)

// testCert returns a self-signed certificate valid for names and a pool
// trusting it.
func testCert(t testing.TB, names ...string) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: names[0]},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              names,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, pool
}

// dualLoader returns a loader whose plain-http connections (port 80 or
// the URL's port) go to an http test server and whose TLS connections go
// to an https test server presenting a certificate for names. h2
// controls whether the TLS server offers HTTP/2.
func dualLoader(t *testing.T, h http.Handler, h2 bool, names ...string) (*Loader, *httptest.Server, *httptest.Server) {
	t.Helper()
	plain := httptest.NewUnstartedServer(h)
	plain.Config.ErrorLog = log.New(io.Discard, "", 0)
	plain.Start()
	t.Cleanup(plain.Close)
	secure := httptest.NewUnstartedServer(h)
	secure.Config.ErrorLog = log.New(io.Discard, "", 0)
	cert, pool := testCert(t, names...)
	secure.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	secure.EnableHTTP2 = h2
	secure.StartTLS()
	t.Cleanup(secure.Close)
	tr := NewTransport()
	tr.Proxy = nil
	tr.TLSClientConfig.RootCAs = pool
	plainAddr, secureAddr := plain.Listener.Addr().String(), secure.Listener.Addr().String()
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		var d net.Dialer
		_, port, _ := net.SplitHostPort(addr)
		if port == "443" || port == "8443" {
			return d.DialContext(ctx, network, secureAddr)
		}
		return d.DialContext(ctx, network, plainAddr)
	}
	t.Cleanup(tr.CloseIdleConnections)
	l := NewLoader()
	l.Client = &http.Client{Transport: tr}
	l.Timeout = 10 * time.Second
	return l, plain, secure
}
