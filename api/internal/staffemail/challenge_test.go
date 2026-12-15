package staffemail

import (
	"testing"

	"github.com/openmentor-io/openmentor/api/pkg/redact"
	"github.com/stretchr/testify/require"
)

func TestConfirmationCodeIsRedactedOutsideKeyValueContext(t *testing.T) {
	code := NewCode()
	require.Equal(t, "mail failure: "+redact.Placeholder, redact.Text("mail failure: "+code))
}
