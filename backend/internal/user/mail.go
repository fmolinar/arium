package user

import (
	"fmt"
	"html"

	"github.com/fmolinar/arium/backend/internal/email"
)

func verifyMessage(u *User, link string) email.Message {
	return email.Message{
		To:      u.Email,
		Subject: "Confirm your arium email",
		Text: fmt.Sprintf(`Hi %s,

Confirm this is your email address to finish setting up your arium account:

%s

The link works once and expires in 24 hours. If you didn't sign up, ignore this email and the account stays unconfirmed.
`, u.Name, link),
		HTML: htmlMessage(u.Name,
			"Confirm this is your email address to finish setting up your arium account.",
			link, "Confirm email",
			"The link works once and expires in 24 hours. If you didn't sign up, ignore this email."),
	}
}

func resetMessage(u *User, link string) email.Message {
	return email.Message{
		To:      u.Email,
		Subject: "Reset your arium password",
		Text: fmt.Sprintf(`Hi %s,

Someone asked to reset the password for your arium account. To choose a new one, open:

%s

The link works once and expires in 1 hour. If it wasn't you, ignore this email; your password hasn't changed.
`, u.Name, link),
		HTML: htmlMessage(u.Name,
			"Someone asked to reset the password for your arium account.",
			link, "Choose a new password",
			"The link works once and expires in 1 hour. If it wasn't you, ignore this email; your password hasn't changed."),
	}
}

func htmlMessage(name, intro, link, action, footer string) string {
	return fmt.Sprintf(`<!doctype html>
<html><body style="font-family:system-ui,sans-serif;line-height:1.5;color:#1f2328">
<p>Hi %s,</p>
<p>%s</p>
<p><a href="%s" style="display:inline-block;padding:10px 16px;border-radius:6px;background:#0f766e;color:#fff;text-decoration:none">%s</a></p>
<p style="font-size:13px;color:#57606a">Or paste this link into your browser:<br>%s</p>
<p style="font-size:13px;color:#57606a">%s</p>
</body></html>`,
		html.EscapeString(name), html.EscapeString(intro), html.EscapeString(link),
		html.EscapeString(action), html.EscapeString(link), html.EscapeString(footer))
}
