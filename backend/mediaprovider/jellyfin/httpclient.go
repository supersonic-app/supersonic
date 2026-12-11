package jellyfin

import "net/http"

// MediaTransport returns the RoundTripper used for server requests so that
// out-of-process media consumers (such as DLNA casting) can reuse the same
// TLS configuration: SkipSSLVerify, a custom CA, or a client certificate.
// It returns nil when the default transport is in use.
func (j *JellyfinMediaProvider) MediaTransport() http.RoundTripper {
	if j == nil || j.client == nil || j.client.HTTPClient == nil {
		return nil
	}
	return j.client.HTTPClient.Transport
}
