package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/auth/totp"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
)

// testAdminKey is 32 zero bytes in base64: a fake key for tests.
const testAdminKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

// verifiedFactor is a second factor that says every admin session is verified, for the tests that are not about it.
type verifiedFactor struct{}

func (verifiedFactor) State(context.Context, uuid.UUID, string) (auth.FactorStatus, error) {
	return auth.FactorStatus{State: auth.FactorVerified}, nil
}

func (verifiedFactor) StartEnrolment(context.Context, auth.Identity, string) (string, string, error) {
	return "", "", errors.New("not used")
}

func (verifiedFactor) Confirm(context.Context, auth.Identity, string) error {
	return errors.New("not used")
}
func (verifiedFactor) Verify(context.Context, auth.Identity, string) error {
	return errors.New("not used")
}

// Admin tier (FULL): the guard asks the server's own second factor, so a server built without one serves no admin
// route at all (503), and one built with it lets a verified admin through.
func TestApiHandler_NoSecondFactorMeansNoAdminRoutes(t *testing.T) {
	admin := auth.Identity{Subject: "a", Method: auth.MethodSession, Admin: true, Status: auth.StatusActive}

	if got := serveOnce(
		apiHandler(nil, identityMiddleware(&admin), nil, httpapi.NoLimits),
		http.MethodGet,
		adminPath,
	).Code; got !=
		http.StatusServiceUnavailable {
		t.Errorf("an admin route on a server with no second factor = %d, want 503", got)
	}

	h := apiHandler(nil, identityMiddleware(&admin), nil, httpapi.NoLimits, httpapi.WithSecondFactor(verifiedFactor{}))
	if got := serveOnce(h, http.MethodGet, adminPath).Code; got != http.StatusNotImplemented {
		t.Errorf("a verified admin on an admin route = %d, want it served (501: no service here)", got)
	}
}

func TestSecondFactorOption_KeySources(t *testing.T) {
	ctx := context.Background()
	param := "arn:aws:ssm:us-east-2:000000000000:parameter/t/admin_totp_key"

	cases := []struct {
		name    string
		cfg     config.Config
		read    parameterReader
		wantErr string
	}{
		{"local key", config.Config{AdminTOTPKey: testAdminKey}, nil, ""},
		{"parameter", config.Config{AdminTOTPKeyParameter: param}, fakeParameter(param, testAdminKey, nil), ""},
		{"parameter value with a newline", config.Config{AdminTOTPKeyParameter: param},
			fakeParameter(param, testAdminKey+"\n", nil), ""},
		{"neither", config.Config{}, nil, "not configured"},
		{"parameter unreadable", config.Config{AdminTOTPKeyParameter: param},
			fakeParameter(param, "", errors.New("access denied SECRETVALUE")), "could not be read"},
		{"parameter holds a short key", config.Config{AdminTOTPKeyParameter: param},
			fakeParameter(param, "SHORTKEYVALUE", nil), "base64 of 32 bytes"},
		{"local key of the wrong length", config.Config{AdminTOTPKey: "SHORTKEYVALUE"}, nil, "base64 of 32 bytes"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opt, err := secondFactorOption(ctx, &tc.cfg, nil, tc.read)
			if tc.wantErr == "" {
				if err != nil || opt == nil {
					t.Fatalf("secondFactorOption = %v, %v", opt, err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want one containing %q", err, tc.wantErr)
			}

			for _, secret := range []string{"SECRETVALUE", "SHORTKEYVALUE", testAdminKey} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("the error carries %q: %v", secret, err)
				}
			}
		})
	}
}

// Admin tier (FULL): the API does not start without a key (a deployed environment must not run admin without a
// factor), and says which setting to give.
func TestRun_RefusesToStartWithoutTheAdminSecondFactorKey(t *testing.T) {
	setEnv(t, map[string]string{
		"DATABASE_URL": closedAddress(t, ""), "LOG_LEVEL": "info", "API_PORT": "18999", "ADMIN_TOTP_KEY": "",
	})

	err := runBounded(t, &syncBuffer{}, nil)
	if err == nil || !strings.Contains(err.Error(), "ADMIN_TOTP_KEY") {
		t.Fatalf("run() = %v, want an error naming ADMIN_TOTP_KEY", err)
	}
}

// verifyDevAdmin enrols the dev admin on a running API and confirms with the current code, so the admin's dev session
// is verified for the admin routes that follow. The code is made from the secret the API returned, as an app would.
func verifyDevAdmin(t *testing.T, port int) {
	t.Helper()

	status, body := send(t, port, http.MethodPost, "/v1/admin/second-factor/enrol", "dev-admin", "")
	if status != http.StatusOK {
		t.Fatalf("enrol the dev admin: %d %s", status, body)
	}

	var enrolment struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal([]byte(body), &enrolment); err != nil {
		t.Fatalf("enrol body: %v", err)
	}

	secret, err := totp.Decode(enrolment.Secret)
	if err != nil {
		t.Fatal(err)
	}

	code := totp.At(secret, totp.Step(time.Now()))
	if status, body = send(t, port, http.MethodPost, "/v1/admin/second-factor/confirm", "dev-admin",
		`{"code":"`+code+`"}`); status != http.StatusNoContent {
		t.Fatalf("confirm the dev admin: %d %s", status, body)
	}
}
