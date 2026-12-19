package email

import (
	"go.uber.org/zap"

	"github.com/openmentor-io/openmentor/api/pkg/logger"
	"github.com/openmentor-io/openmentor/api/pkg/redact"
)

// ResolveRecipient applies the central DEV_EMAIL_OVERRIDE handling.
//
// For messages that allow rerouting, a non-empty override in non-production
// sends to a dev inbox instead of the real recipient. The override is ignored
// in production.
//
// This mirrors openmentor-func/lib/email/recipientOverride.ts.
func ResolveRecipient(recipient, override, appEnv string) string {
	if devEmailOverrideActive(override, appEnv) {
		// Masked even though this branch is non-production only: staging logs land
		// in the same Grafana tenant as production ones, and the real recipient
		// here is a real user (C11).
		logger.Info("DEV_EMAIL_OVERRIDE active: rerouting email",
			zap.String("original_recipient", redact.Email(recipient)),
			zap.String("override_recipient", redact.Email(override)),
		)
		return override
	}

	return recipient
}

func devEmailOverrideActive(override, appEnv string) bool {
	return override != "" && appEnv != "production"
}
