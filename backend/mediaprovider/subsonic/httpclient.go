package subsonic

import "net/http"

// MediaTransport returns the RoundTripper used for server requests so that
// out-of-process media consumers (such as DLNA casting) can reuse the same
// TLS configuration: SkipSSLVerify, a custom CA, or a client certificate.
// It returns nil when the default transport is in use.
func (s *subsonicMediaProvider) MediaTransport() http.RoundTripper {
	if s == nil || s.client == nil || s.client.Client == nil {
		return nil
	}
	return s.client.Client.Transport
}
