package library

import (
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/pem"
	"errors"
	"net/http"
	"sync"
)

const Host = "space.tongji.edu.cn"

// The public issuing certificate published in TrustAsia's AIA repository.
//
//go:embed trustasia-ov-tls-rsa-ca-2024.pem
var libraryIntermediatePEM []byte

// TrustAsia's public RSA root for library clients with older system bundles.
//
//go:embed trustasia-tls-rsa-root-ca.pem
var libraryRootPEM []byte

var defaultLibraryTransport = sync.OnceValues(func() (http.RoundTripper, error) {
	return NewTransport(http.DefaultTransport.(*http.Transport))
})

type libraryTransport struct {
	standard, withIntermediate http.RoundTripper
}

func (t libraryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme == "https" && req.URL.Hostname() == Host {
		return t.withIntermediate.RoundTrip(req)
	}
	return t.standard.RoundTrip(req)
}

// NewTransport supplements certificate verification for the library host.
// Redirects to IAM and other hosts use the supplied transport as-is.
func NewTransport(base *http.Transport) (http.RoundTripper, error) {
	libraryHTTP := base.Clone()
	if libraryHTTP.TLSClientConfig == nil {
		libraryHTTP.TLSClientConfig = &tls.Config{}
	}
	config := libraryHTTP.TLSClientConfig
	systemRoots := config.RootCAs
	if systemRoots == nil {
		var err error
		systemRoots, err = x509.SystemCertPool()
		if err != nil {
			return nil, errors.New("无法读取系统根证书")
		}
	}
	root, err := parseCA(libraryRootPEM)
	if err != nil {
		return nil, err
	}
	intermediate, err := parseCA(libraryIntermediatePEM)
	if err != nil {
		return nil, err
	}
	trustedRoots := systemRoots.Clone()
	trustedRoots.AddCertWithConstraint(root, func(chain []*x509.Certificate) error {
		return chain[0].VerifyHostname(Host)
	})
	config.RootCAs = libraryRootPool(trustedRoots, intermediate)
	return libraryTransport{standard: base, withIntermediate: libraryHTTP}, nil
}

func parseCA(data []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("无法读取图书馆 CA 证书")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil || !cert.IsCA {
		return nil, errors.New("图书馆 CA 证书无效")
	}
	return cert, nil
}

func libraryRootPool(trustedRoots *x509.CertPool, intermediate *x509.Certificate) *x509.CertPool {
	roots := trustedRoots.Clone()
	// TLS has no separate client-side pool for missing intermediates. If
	// verification reaches this certificate, require the full path to an
	// independently trusted root, using this certificate as an intermediate.
	roots.AddCertWithConstraint(intermediate, func(chain []*x509.Certificate) error {
		intermediates := x509.NewCertPool()
		intermediates.AddCert(intermediate)
		for _, cert := range chain[1:] {
			intermediates.AddCert(cert)
		}
		_, err := chain[0].Verify(x509.VerifyOptions{
			DNSName: Host, Roots: trustedRoots, Intermediates: intermediates,
		})
		return err
	})
	return roots
}
