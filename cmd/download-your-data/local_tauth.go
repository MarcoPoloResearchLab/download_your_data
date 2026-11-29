package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/runtimeconfig"
	"github.com/golang-jwt/jwt/v5"
)

const (
	localTAuthProbeLifetime = 30 * time.Second
	localTAuthProbeTimeout  = 2 * time.Second
)

func verifyLocalTAuthSession(ctx context.Context, auth runtimeconfig.Authentication, now time.Time) error {
	target, err := url.Parse(auth.TAuthURL())
	if err != nil || auth.TAuthURL() != auth.PublicOrigin() {
		return errors.New("local TAuth verification requires the same origin as the application")
	}
	host := target.Hostname()
	if strings.EqualFold(host, "localhost") {
		host = "127.0.0.1"
	}
	address, err := netip.ParseAddr(host)
	if err != nil || !address.IsLoopback() {
		return errors.New("local TAuth verification requires a loopback origin")
	}
	port := target.Port()
	if port == "" {
		port = "80"
		if target.Scheme == "https" {
			port = "443"
		}
	}
	destination := net.JoinHostPort(host, port)
	dialer := net.Dialer{}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, destination)
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport,
		Timeout:   localTAuthProbeTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	target.Path = runtimeconfig.TAuthSessionPath
	signingKey := auth.SessionValidatorConfig().SigningKey
	proof, err := requestLocalTAuthSession(ctx, client, target.String(), auth, signingKey, now)
	if err != nil {
		return err
	}
	if !expiredCookie(proof, auth.SessionCookieName(), "/") ||
		!expiredCookie(proof, auth.RefreshCookieName(), "/auth") {
		return errors.New("TAuth did not validate the local session contract")
	}

	wrongKey := bytes.Clone(signingKey)
	wrongKey[0] ^= 1
	control, err := requestLocalTAuthSession(ctx, client, target.String(), auth, wrongKey, now)
	if err != nil {
		return err
	}
	if len(control.Header.Values("Set-Cookie")) != 0 {
		return errors.New("TAuth returned cookies for the invalid session control")
	}
	return nil
}

func requestLocalTAuthSession(ctx context.Context, client *http.Client, target string, auth runtimeconfig.Authentication, key []byte, now time.Time) (*http.Response, error) {
	token, err := localTAuthProof(auth.TenantID(), key, now)
	if err != nil {
		return nil, fmt.Errorf("sign local TAuth configuration proof: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("prepare local TAuth session request: %w", err)
	}
	request.Header.Set("Origin", auth.PublicOrigin())
	request.Header.Set("X-TAuth-Tenant", auth.TenantID())
	request.AddCookie(&http.Cookie{Name: auth.SessionCookieName(), Value: token})
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("request local TAuth session: %w", err)
	}
	if err := response.Body.Close(); err != nil {
		return nil, fmt.Errorf("close local TAuth session response: %w", err)
	}
	if response.StatusCode != http.StatusNoContent {
		return nil, fmt.Errorf("local TAuth session returned HTTP %d, expected 204", response.StatusCode)
	}
	return response, nil
}

func localTAuthProof(tenantID string, key []byte, now time.Time) (string, error) {
	// An empty user ID lets TAuth exercise its session validator and reject the
	// account. The application also rejects the proof as an invalid identity.
	claims := jwt.MapClaims{
		"iss":       runtimeconfig.TAuthJWTIssuer,
		"exp":       now.Add(localTAuthProbeLifetime).Unix(),
		"tenant_id": tenantID,
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(key)
}

func expiredCookie(response *http.Response, name, path string) bool {
	for _, cookie := range response.Cookies() {
		if cookie.Name == name && cookie.Path == path && cookie.Value == "" && cookie.MaxAge < 0 {
			return true
		}
	}
	return false
}
