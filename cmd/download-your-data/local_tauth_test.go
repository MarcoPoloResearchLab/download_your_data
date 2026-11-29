package main

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/httpapi"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/runtimeconfig"
	"github.com/tyemirov/tauth/pkg/sessionvalidator"
)

func TestLocalTAuthProofCannotAuthorizeTheApplication(testContext *testing.T) {
	config := localTAuthTestConfig(testContext, "http://127.0.0.1:8080")
	auth := config.Authentication()
	handler, err := httpapi.NewHandler(config, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		testContext.Fatal(err)
	}
	defer handler.Close()

	now := time.Now()
	token, err := localTAuthProof(auth.TenantID(), auth.SessionValidatorConfig().SigningKey, now)
	if err != nil {
		testContext.Fatal(err)
	}
	validator, err := sessionvalidator.New(auth.SessionValidatorConfig())
	if err != nil {
		testContext.Fatal(err)
	}
	claims, err := validator.ValidateToken(token)
	if err != nil || claims.GetUserID() != "" || claims.GetTenantID() != auth.TenantID() {
		testContext.Fatalf("invalid configuration proof claims: %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/capabilities", nil)
	request.AddCookie(&http.Cookie{Name: auth.SessionCookieName(), Value: token})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		testContext.Fatalf("configuration proof authorized the app: HTTP %d", response.Code)
	}
	expired, err := localTAuthProof(auth.TenantID(), auth.SessionValidatorConfig().SigningKey, now.Add(-2*localTAuthProbeLifetime))
	if err != nil {
		testContext.Fatal(err)
	}
	if _, err := validator.ValidateToken(expired); !errors.Is(err, sessionvalidator.ErrTokenExpired) {
		testContext.Fatalf("expired proof: %v", err)
	}
}

func TestLocalTAuthVerificationRejectsInvalidEndpointBehavior(testContext *testing.T) {
	testContext.Run("non-loopback", func(testContext *testing.T) {
		config := localTAuthTestConfig(testContext, "https://example.invalid")
		if err := verifyLocalTAuthSession(testContext.Context(), config.Authentication(), time.Now()); err == nil || !strings.Contains(err.Error(), "requires a loopback origin") {
			testContext.Fatalf("non-loopback verification: %v", err)
		}
	})
	testContext.Run("redirect", func(testContext *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.URL.Path != runtimeconfig.TAuthSessionPath {
				testContext.Error("verification followed a redirect")
			}
			http.Redirect(writer, request, "/other", http.StatusTemporaryRedirect)
		}))
		defer server.Close()
		config := localTAuthTestConfig(testContext, server.URL)
		if err := verifyLocalTAuthSession(testContext.Context(), config.Authentication(), time.Now()); err == nil || !strings.Contains(err.Error(), "HTTP 307") {
			testContext.Fatalf("redirecting verification: %v", err)
		}
	})
	testContext.Run("timeout", func(testContext *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
			<-request.Context().Done()
		}))
		defer server.Close()
		config := localTAuthTestConfig(testContext, server.URL)
		ctx, cancel := context.WithTimeout(testContext.Context(), 100*time.Millisecond)
		defer cancel()
		if err := verifyLocalTAuthSession(ctx, config.Authentication(), time.Now()); !errors.Is(err, context.DeadlineExceeded) {
			testContext.Fatalf("timed out verification: %v", err)
		}
	})
	testContext.Run("unconditional cookie clearing", func(testContext *testing.T) {
		environment := testRuntimeEnvironment("")
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			http.SetCookie(writer, &http.Cookie{Name: environment[runtimeconfig.TAuthSessionCookieEnvironment], Path: "/", MaxAge: -1})
			http.SetCookie(writer, &http.Cookie{Name: environment[runtimeconfig.TAuthRefreshCookieEnvironment], Path: "/auth", MaxAge: -1})
			writer.WriteHeader(http.StatusNoContent)
		}))
		defer server.Close()
		config := localTAuthTestConfig(testContext, server.URL)
		if err := verifyLocalTAuthSession(testContext.Context(), config.Authentication(), time.Now()); err == nil || !strings.Contains(err.Error(), "invalid session control") {
			testContext.Fatalf("unconditional cookie clearing: %v", err)
		}
	})
}

func localTAuthTestConfig(testContext *testing.T, origin string) runtimeconfig.Config {
	testContext.Helper()
	environment := testRuntimeEnvironment(filepath.Join(testContext.TempDir(), "application-data"))
	environment[runtimeconfig.PublicOriginEnvironment] = origin
	environment[runtimeconfig.APIOriginEnvironment] = origin
	environment[runtimeconfig.TAuthURLEnvironment] = origin
	config, err := runtimeconfig.Load(func(key string) string { return environment[key] }, rand.Reader)
	if err != nil {
		testContext.Fatal(err)
	}
	return config
}
