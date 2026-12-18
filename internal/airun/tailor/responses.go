package tailor

import (
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
)

// Refusal reasons (api/openapi.yaml AIRunRefused), the ones the guards give and the two tailoring adds.
const (
	reasonUsed         = "used"
	reasonNoConsent    = "no_consent"
	reasonUnavailable  = "unavailable"
	reasonNoCVContent  = "no_cv_content"
	reasonUnauthorized = "unauthorized"
	reasonNotFound     = "not_found"
	reasonRunning      = "running"
)

// messages are the human text of each reason. They never echo anything from the request.
var messages = map[string]string{
	"used":             "This month's CV tailorings were already used.",
	"paused":           "AI features are paused until next month.",
	"budget":           "AI features are paused until next month.",
	"no_consent":       "Consent to CV tailoring is needed first.",
	"unavailable":      "CV tailoring is unavailable right now, try again later.",
	"no_cv_content":    "Read your CV first: there is no CV content to tailor yet.",
	"unauthorized":     "Sign in to do this.",
	"not_found":        "There is no such job.",
	"running":          "A tailoring of your CV is already in progress.",
	"forbidden_method": "Sign in on the website to do this.",
}

func errorBody(code string) httpapi.Error {
	var e httpapi.Error

	e.Error.Code = code
	e.Error.Message = messages[code]

	return e
}

// serviceError is the 503 answer of every operation; refused is the 403 one.
func serviceError(code string) httpapi.AuthUnavailableOrPausedJSONResponse {
	return httpapi.AuthUnavailableOrPausedJSONResponse{Body: errorBody(code)}
}

func refused(code string) httpapi.AIRunRefusedJSONResponse {
	return httpapi.AIRunRefusedJSONResponse(errorBody(code))
}

func unauthorized() httpapi.UnauthorizedJSONResponse {
	return httpapi.UnauthorizedJSONResponse(errorBody(reasonUnauthorized))
}

// isRefused is true for the reasons that are the person's own state (403); every other reason is the service's (503).
func isRefused(reason string) bool {
	switch reason {
	case reasonUsed, reasonNoConsent, reasonNoCVContent:
		return true
	}

	return false
}

// tailorRefusal is the typed answer of POST /v1/tailor/{job_id} for a reason.
func tailorRefusal(reason string) httpapi.TailorCVResponseObject {
	if isRefused(reason) {
		return httpapi.TailorCV403JSONResponse{AIRunRefusedJSONResponse: refused(reason)}
	}

	return httpapi.TailorCV503JSONResponse{AuthUnavailableOrPausedJSONResponse: serviceError(reason)}
}
