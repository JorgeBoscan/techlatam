package rank

import (
	"net/http"

	"github.com/JorgeBoscan/techlatam/internal/httpapi"
)

// messages are the human text of each refusal reason. They never echo anything from the request.
var messages = map[string]string{
	ReasonUsed:          "This month's AI run was already used.",
	ReasonPaused:        "AI features are paused until next month.",
	ReasonBudget:        "AI features are paused until next month.",
	ReasonNoConsent:     "Consent to the AI run is needed first.",
	ReasonUnavailable:   "AI is unavailable right now, try again later.",
	ReasonNoMatches:     "There are no matches to rank yet.",
	ReasonRunning:       "A ranking is already running.",
	ReasonNotEligible:   "This account cannot start an AI run yet.",
	ReasonNewAccountCap: "AI runs for new accounts are full today.",
	"unauthorized":      "Sign in to do this.",
	"not_found":         "There is no such ranking.",
	"bad_request":       "The request is not valid.",
	"vote_closed":       "The vote on a past month's ranking is closed.",
	"internal":          "Something went wrong.",
	"forbidden_method":  "Sign in on the website to do this.",
}

func errorBody(code string) httpapi.Error {
	var e httpapi.Error

	e.Error.Code = code
	e.Error.Message = messages[code]

	return e
}

// statusOf is the HTTP status of a refusal reason (api/openapi.yaml AIRunRefused): 403 for the person's own state, 409
// for a conflict, 503 for the service.
func statusOf(reason string) int {
	switch reason {
	case ReasonRunning, ReasonNoMatches:
		return http.StatusConflict
	case ReasonPaused, ReasonBudget, ReasonUnavailable:
		return http.StatusServiceUnavailable
	}

	return http.StatusForbidden
}

func serviceError(reason string) httpapi.AuthUnavailableOrPausedJSONResponse {
	return httpapi.AuthUnavailableOrPausedJSONResponse{Body: errorBody(reason)}
}

func refused(reason string) httpapi.AIRunRefusedJSONResponse {
	return httpapi.AIRunRefusedJSONResponse(errorBody(reason))
}

func unauthorizedBody() httpapi.UnauthorizedJSONResponse {
	return httpapi.UnauthorizedJSONResponse(errorBody("unauthorized"))
}

func startRefusal(reason string) httpapi.StartAIRunResponseObject {
	switch statusOf(reason) {
	case http.StatusConflict:
		return httpapi.StartAIRun409JSONResponse(errorBody(reason))
	case http.StatusServiceUnavailable:
		return httpapi.StartAIRun503JSONResponse{AuthUnavailableOrPausedJSONResponse: serviceError(reason)}
	}

	return httpapi.StartAIRun403JSONResponse{AIRunRefusedJSONResponse: refused(reason)}
}
