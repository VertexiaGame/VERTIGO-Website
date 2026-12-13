package handlers

import (
	"errors"
	"log"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/session"
	"vertexia-frontend/backend/config"
	"vertexia-frontend/backend/repository"
	"vertexia-frontend/backend/service"
)

func loginErrorField(msg string) string {
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "captcha"):
		return "captcha"
	case strings.Contains(lower, "password") || strings.Contains(lower, "invalid") || strings.Contains(lower, "required"):
		return "credentials"
	default:
		return "identifier"
	}
}

func SetHashedCookie(c fiber.Ctx, userID int) {
	if service.Auth == nil {
		return
	}
	encodedToken, err := service.Auth.CreateRememberToken(userID, 30*24*time.Hour)
	if err != nil {
		return
	}

	cookie := &fiber.Cookie{
		Name:     "vertexia_remember",
		Value:    encodedToken,
		Expires:  time.Now().Add(30 * 24 * time.Hour),
		HTTPOnly: true,
		Secure:   config.Global.SessionSecure,
		SameSite: config.Global.SessionSameSite,
	}
	c.Cookie(cookie)
}

func AltchaGet(c fiber.Ctx) error {
	c.Set("Cache-Control", "no-cache, no-store, must-revalidate")
	c.Set("Pragma", "no-cache")
	c.Set("Expires", "0")

	challenge, err := service.Auth.GenerateAltchaChallenge()
	if err != nil {
		recordInternalError(c, err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	return c.JSON(challenge)
}

func LoginGet(c fiber.Ctx) error {
	if username := GetActiveUser(c); username != "" {
		if next := c.Query("next"); next != "" && isSafeNext(next) {
			return c.Redirect().To(next)
		}
		return c.Redirect().To("/")
	}
	return Render(c, "pages/login", fiber.Map{
		"Title": "Log In - VERTEXIA",
		"Next":  c.Query("next"),
	}, "layouts/main")
}

func isSafeNext(next string) bool {
	if next == "" || next[0] != '/' {
		return false
	}
	if strings.ContainsAny(next, "\\\r\n\t") {
		return false
	}
	if len(next) >= 2 && next[1] == '/' {
		return false
	}
	parsed, err := url.Parse(next)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" {
		return false
	}
	if next == "/login" || next == "/register" || next == "/logout" {
		return false
	}
	return true
}

func LoginPost(c fiber.Ctx) error {
	if username := GetActiveUser(c); username != "" {
		return c.Redirect().To("/")
	}

	altchaPayload := c.FormValue("altcha")
	if err := service.Auth.VerifyAltcha(altchaPayload); err != nil {
		return Render(c, "pages/login", fiber.Map{
			"Title":      "Log In - VERTEXIA",
			"Error":      err.Error(),
			"ErrorField": loginErrorField(err.Error()),
		}, "layouts/main")
	}

	identifier := c.FormValue("identifier")
	password := c.FormValue("password")
	next := c.FormValue("next")
	if next == "" {
		next = c.Query("next")
	}

	if identifier == "" || password == "" {
		return Render(c, "pages/login", fiber.Map{
			"Title":      "Log In - VERTEXIA",
			"Error":      "Username/Email and Password are required",
			"ErrorField": "credentials",
			"Next":       next,
		}, "layouts/main")
	}

	user, ban, err := service.Auth.AuthenticateUser(identifier, password)
	if err != nil {
		return Render(c, "pages/login", fiber.Map{
			"Title":      "Log In - VERTEXIA",
			"Error":      err.Error(),
			"ErrorField": loginErrorField(err.Error()),
			"Next":       next,
		}, "layouts/main")
	}

	sess := session.FromContext(c)
	if sess != nil {
		_ = sess.Regenerate()
		setAuthenticatedSession(sess, user.ID, user.Username)
	}

	SetHashedCookie(c, user.ID)

	if ban != nil {
		return redirectToBan(c)
	}
	if next != "" && isSafeNext(next) {
		return c.Redirect().To(next)
	}
	return c.Redirect().To("/")
}

func RegisterGet(c fiber.Ctx) error {
	if username := GetActiveUser(c); username != "" {
		if next := c.Query("next"); next != "" && isSafeNext(next) {
			return c.Redirect().To(next)
		}
		return c.Redirect().To("/")
	}
	userCount := 0
	if service.User != nil {
		userCount, _ = service.User.GetUserCount()
	}
	return Render(c, "pages/register", fiber.Map{
		"Title":     "Register - VERTEXIA",
		"UserCount": userCount,
		"Next":      c.Query("next"),
	}, "layouts/main")
}

func RegisterPost(c fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")
	if username := GetActiveUser(c); username != "" {
		if next := c.FormValue("next"); next != "" && isSafeNext(next) {
			return c.Redirect().To(next)
		}
		if next := c.Query("next"); next != "" && isSafeNext(next) {
			return c.Redirect().To(next)
		}
		return c.Redirect().To("/")
	}

	data := fiber.Map{
		"Title": "Register - VERTEXIA",
		"Next":  c.Query("next"),
	}
	renderError := func(status int, field, message string) error {
		c.Status(status)
		data["ErrorField"] = field
		data["Error"] = message
		return Render(c, "pages/register", data, "layouts/main")
	}
	handleError := func(err error) error {
		var limit *repository.RegistrationLimitError
		var input *service.RegistrationInputError
		switch {
		case errors.As(err, &limit):
			c.Set(fiber.HeaderRetryAfter, strconv.FormatInt(limit.RetryAfter, 10))
			minutes := (limit.RetryAfter + 59) / 60
			wait := "1 minute"
			if minutes > 1 {
				wait = strconv.FormatInt(minutes, 10) + " minutes"
			}
			if minutes >= 60 {
				hours := (minutes + 59) / 60
				wait = "1 hour"
				if hours > 1 {
					wait = strconv.FormatInt(hours, 10) + " hours"
				}
			}
			return renderError(fiber.StatusTooManyRequests, "form", "This network has reached its limit for new accounts. Try again in about "+wait+".")
		case errors.As(err, &input):
			return renderError(fiber.StatusUnprocessableEntity, input.Field, input.Error())
		case errors.Is(err, repository.ErrRegistrationEmailUsed):
			return renderError(fiber.StatusUnprocessableEntity, "email", err.Error())
		case errors.Is(err, repository.ErrRegistrationUsername):
			return renderError(fiber.StatusUnprocessableEntity, "username", err.Error())
		case errors.Is(err, service.ErrTextBlocked), errors.Is(err, service.ErrTextCheckUnavailable):
			return renderError(submissionErrorStatus(err, fiber.StatusServiceUnavailable), "form", err.Error())
		default:
			if !errors.Is(err, repository.ErrRegistrationUnavailable) {
				recordInternalError(c, err)
				return renderError(fiber.StatusInternalServerError, "form", repository.ErrRegistrationUnavailable.Error())
			}
			return renderError(fiber.StatusServiceUnavailable, "form", err.Error())
		}
	}

	formValue := func(key string) string {
		return string(c.Request().PostArgs().Peek(key))
	}
	if c.IsMultipart() {
		form, err := c.MultipartForm()
		if err != nil {
			return renderError(fiber.StatusBadRequest, "form", "Invalid registration form.")
		}
		defer c.Request().RemoveMultipartFormFiles()
		formValue = func(key string) string {
			if values := form.Value[key]; len(values) > 0 {
				return values[0]
			}
			return ""
		}
	}

	next := formValue("next")
	if next == "" {
		next = c.Query("next")
	}
	if !isSafeNext(next) {
		next = ""
	}
	data["Next"] = next
	username := formValue("username")
	email := formValue("email")
	if len(username) <= 25 {
		data["RegistrationUsername"] = username
	}
	if len(email) <= 254 {
		data["Email"] = email
	}
	ageConfirmed := formValue("age_confirmed") == "1"
	termsAccepted := formValue("terms_accepted") == "1"
	data["AgeConfirmed"] = ageConfirmed
	data["TermsAccepted"] = termsAccepted
	if !ageConfirmed {
		return renderError(fiber.StatusBadRequest, "age_confirmed", "You must confirm that you are at least 14 years old.")
	}
	if !termsAccepted {
		return renderError(fiber.StatusBadRequest, "terms_accepted", "You must accept the Terms of Service to create an account.")
	}
	if formValue("contact_website") != "" {
		return renderError(fiber.StatusUnprocessableEntity, "form", "Could not submit the registration form. Please try again.")
	}
	ip := registrationClientIP(c)
	if ip == "" {
		return renderError(fiber.StatusServiceUnavailable, "form", "We couldn't determine your network address. Please try again later.")
	}
	if err := service.Auth.VerifyRegistrationAltcha(c.Context(), formValue("altcha")); err != nil {
		return handleError(err)
	}

	user, err := service.Auth.RegisterUser(username, formValue("displayname"), email, formValue("password"), formValue("password_confirm"), ip)
	if err != nil {
		return handleError(err)
	}

	sess := session.FromContext(c)
	if sess != nil {
		_ = sess.Regenerate()
		setAuthenticatedSession(sess, user.ID, user.Username)
	}

	SetHashedCookie(c, user.ID)

	if next != "" && isSafeNext(next) {
		return c.Redirect().To(next)
	}
	return c.Redirect().To("/")
}

func Logout(c fiber.Ctx) error {
	sess := session.FromContext(c)
	if sess != nil {
		_ = sess.Destroy()
	}

	cookieVal := c.Cookies("vertexia_remember")
	if cookieVal != "" && service.Auth != nil {
		service.Auth.RevokeRememberToken(cookieVal)
	}

	cookie := &fiber.Cookie{
		Name:     "vertexia_remember",
		Value:    "",
		Expires:  time.Now().Add(-24 * time.Hour),
		HTTPOnly: true,
		Secure:   config.Global.SessionSecure,
		SameSite: config.Global.SessionSameSite,
	}
	c.Cookie(cookie)

	return c.Redirect().To("/")
}

func ValidateUkey(c fiber.Ctx) error {
	apiKey := c.Get("X-Gameserver-Key")
	ukey := c.Query("ukey")

	user, err := service.Auth.ValidateUkey(apiKey, ukey)
	if err != nil {
		if errors.Is(err, service.ErrAccountBanned) {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": err.Error()})
		}
		if err.Error() == "unauthorized" {
			log.Printf("GAMESERVER_AUTH: Key mismatch. Unauthorized request.")
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "Unauthorized gameserver request",
			})
		}
		if err.Error() == "missing ukey" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Missing ukey parameter",
			})
		}
		if err.Error() == "not found" {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		recordInternalError(c, err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	return c.JSON(fiber.Map{
		"uid":      user.ID,
		"username": user.Username,
	})
}
