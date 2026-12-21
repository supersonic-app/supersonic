package subsonic

import (
	subsonicCli "github.com/supersonic-app/go-subsonic/subsonic"
	"github.com/supersonic-app/supersonic/backend/mediaprovider"
)

type SubsonicServer struct {
	subsonicCli.Client
}

func (s *SubsonicServer) Login(username, password string) mediaprovider.LoginResponse {
	s.User = username

	// Authenticate first so that every request sent to the server carries
	// valid credentials. An unauthenticated ping (empty salt/token) is counted
	// as a failed login by servers with brute-force protection (e.g. Navidrome 0.64.1+).
	if err := s.Client.Authenticate(password); err != nil {
		return mediaprovider.LoginResponse{
			Error:       err,
			IsAuthError: err == subsonicCli.ErrAuthenticationFailure,
		}
	}

	// Now that we are authenticated, ping again to detect the server type.
	if pr, err := s.Client.Ping(); err == nil && pr.Type == "funkwhale" {
		// Funkwhale doesn't use correct types for IDs in the JSON response
		// and shows no progress in fixing this, so use the XML API
		s.Client.UseJSON = false
	}
	return mediaprovider.LoginResponse{}
}

func (s *SubsonicServer) MediaProvider() mediaprovider.MediaProvider {
	return SubsonicMediaProvider(&s.Client)
}
