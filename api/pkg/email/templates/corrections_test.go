package templates

import (
	"strings"
	"testing"
)

func TestMentorRegistrationEmailsExcludeDiscord(t *testing.T) {
	for _, name := range []string{"new-mentor", "new-mentor-approved"} {
		tpl, err := GetTemplate(name)
		if err != nil {
			t.Fatal(err)
		}
		for part, body := range map[string]string{"html": tpl.HTML, "text": tpl.Text} {
			if strings.Contains(strings.ToLower(body), "discord") {
				t.Errorf("%s %s contains Discord", name, part)
			}
		}
	}
}

func TestConfirmationHasOneActionAndPlainTextURL(t *testing.T) {
	got, err := Render("mentor-confirm-email", map[string]interface{}{"base_url": "https://client.example", "first_name": "Анна", "confirm_url": "https://client.example/confirm?token=abc"})
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(got.HTML, `href="https://client.example/confirm?token=abc"`); n != 1 {
		t.Errorf("HTML has %d confirmation links, want one button", n)
	}
	if strings.Contains(got.HTML, "Подтвердить почту и отправить профиль:") {
		t.Error("redundant link introduction remains")
	}
	if !strings.Contains(got.HTML, ">Подтвердить почту</a>") {
		t.Error("confirmation button missing")
	}
	if !strings.Contains(got.Text, "https://client.example/confirm?token=abc") {
		t.Error("plain text confirmation URL missing")
	}
}
