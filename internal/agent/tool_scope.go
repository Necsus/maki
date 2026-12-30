package agent

import "errors"

var errOutsideToolScope = errors.New("access denied: path outside the launch directory without approval")

func requireToolException(authorize ToolAuthorize, scope ToolScope, warning string, reason error) error {
	if authorize == nil {
		return reason
	}
	return authorize(ToolConsent{Scope: scope, Warning: warning})
}
