package library

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"math/big"
	"net/http"
	"testing"
	"time"
)

func TestBundledLibraryCertificates(t *testing.T) {
	root, err := parseCA(libraryRootPEM)
	if err != nil {
		t.Fatal(err)
	}
	intermediate, err := parseCA(libraryIntermediatePEM)
	if err != nil {
		t.Fatal(err)
	}
	const rootFingerprint = "06c08d7dafd876971eb1124fe67f847ec0c7a158d3ea53cbe940e2ea9791f4c3"
	const intermediateFingerprint = "d0b626c8ad93962296b3920106ed7fb3818fcb98e0b73e799141b42521335b0f"
	if fmt.Sprintf("%x", sha256.Sum256(root.Raw)) != rootFingerprint ||
		fmt.Sprintf("%x", sha256.Sum256(intermediate.Raw)) != intermediateFingerprint {
		t.Fatal("bundled certificates do not match the published TrustAsia fingerprints")
	}
	if err := intermediate.CheckSignatureFrom(root); err != nil {
		t.Fatalf("TrustAsia root does not sign the intermediate: %v", err)
	}

	base := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: x509.NewCertPool()}}
	transport, err := NewTransport(base)
	if err != nil {
		t.Fatal(err)
	}
	libraryHTTP := transport.(libraryTransport).withIntermediate.(*http.Transport)
	if libraryHTTP.TLSClientConfig.InsecureSkipVerify ||
		len(base.TLSClientConfig.RootCAs.Subjects()) != 0 ||
		len(libraryHTTP.TLSClientConfig.RootCAs.Subjects()) != 2 {
		t.Fatal("library transport must add the certificates only to its own validating TLS configuration")
	}
}

func TestLibraryRootPoolRepairsChainWithoutAddingTrust(t *testing.T) {
	now := time.Now()
	makeCert := func(serial int64, name string, ca bool, dns string, parent *x509.Certificate, parentKey ed25519.PrivateKey) (*x509.Certificate, ed25519.PrivateKey) {
		key, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		template := &x509.Certificate{
			SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: name},
			NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
			BasicConstraintsValid: true, IsCA: ca,
		}
		if ca {
			template.KeyUsage = x509.KeyUsageCertSign
		} else {
			template.DNSNames = []string{dns}
		}
		if parent == nil {
			parent, parentKey = template, private
		}
		der, err := x509.CreateCertificate(rand.Reader, template, parent, key, parentKey)
		if err != nil {
			t.Fatal(err)
		}
		certificate, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		return certificate, private
	}
	root, rootKey := makeCert(1, "Test Root", true, "", nil, nil)
	intermediate, intermediateKey := makeCert(2, "Test Intermediate", true, "", root, rootKey)
	leaf, _ := makeCert(3, "Test Library", false, Host, intermediate, intermediateKey)
	otherHost, _ := makeCert(4, "Test IAM", false, "iam.tongji.edu.cn", intermediate, intermediateKey)
	systemRoots := x509.NewCertPool()
	systemRoots.AddCert(root)
	repairedPool := libraryRootPool(systemRoots, intermediate)

	if _, err := leaf.Verify(x509.VerifyOptions{Roots: systemRoots, DNSName: Host}); err == nil {
		t.Fatal("the fixture must need the missing intermediate")
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: repairedPool, DNSName: Host}); err != nil {
		t.Fatalf("verified library chain should succeed with the intermediate: %v", err)
	}
	untrustedPool := libraryRootPool(x509.NewCertPool(), intermediate)
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: untrustedPool, DNSName: Host}); err == nil {
		t.Fatal("an untrusted root must still be rejected")
	}
	if _, err := otherHost.Verify(x509.VerifyOptions{Roots: repairedPool, DNSName: "iam.tongji.edu.cn"}); err == nil {
		t.Fatal("the supplemental intermediate must only apply to the library")
	}
}

func TestLibraryTransportOnlyUsesIntermediateForLibraryHTTPS(t *testing.T) {
	transport := libraryTransport{
		standard: testTransport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK}, nil
		}),
		withIntermediate: testTransport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusCreated}, nil
		}),
	}
	for _, test := range []struct {
		url  string
		want int
	}{
		{"https://" + Host + "/", http.StatusCreated},
		{"https://iam.tongji.edu.cn/", http.StatusOK},
		{"http://" + Host + "/", http.StatusOK},
	} {
		req, err := http.NewRequest(http.MethodGet, test.url, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := transport.RoundTrip(req)
		if err != nil || response.StatusCode != test.want {
			t.Errorf("unexpected transport for %s: %v, %v", test.url, response, err)
		}
	}
}
