package service

import (
	"context"
	"errors"
	"net/mail"
	"net/netip"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/idna"
	"vertexia-frontend/backend/config"
	"vertexia-frontend/backend/repository"
)

type RegistrationInputError struct {
	Field string
	Err   error
}

func (e *RegistrationInputError) Error() string {
	return e.Err.Error()
}

func registrationInputError(field, message string) error {
	return &RegistrationInputError{Field: field, Err: errors.New(message)}
}

var registrationDomain = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var registrationLink = regexp.MustCompile(`(?i)(?:[a-z][a-z0-9+.-]*://|www\.|[\pL\pN._%+\-]+@[\pL\pN.\-]+\.[\pL]{2,}|discord\.gg/|t\.me/|bit\.ly/)`)

var disposableRegistrationDomains = map[string]bool{
	"10minutemail.com":  true,
	"dispostable.com":   true,
	"getnada.com":       true,
	"guerrillamail.com": true,
	"guerrillamail.net": true,
	"maildrop.cc":       true,
	"mailinator.com":    true,
	"sharklasers.com":   true,
	"temp-mail.org":     true,
	"tempmail.com":      true,
	"throwawaymail.com": true,
	"yopmail.com":       true,
	"yopmail.fr":        true,
	"yopmail.net":       true,
}

func registrationEmail(raw string) (email, gmail string, err error) {
	raw = strings.TrimSpace(raw)
	local, domain, ok := strings.Cut(raw, "@")
	invalid := registrationInputError("email", "Enter a valid email address.")
	if !ok || len(local) == 0 || len(local) > 64 || len(domain) > 253 ||
		strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") || strings.Contains(local, "..") {
		return "", "", invalid
	}

	domain, err = idna.Lookup.ToASCII(domain)
	domain = strings.ToLower(domain)
	email = local + "@" + domain
	if err != nil || len(email) > 254 || !registrationDomain.MatchString(domain) {
		return "", "", invalid
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Name != "" || address.Address != email {
		return "", "", invalid
	}

	for suffix := domain; ; {
		if disposableRegistrationDomains[suffix] {
			return "", "", registrationInputError("email", "Use an email address you can keep accessing.")
		}
		_, parent, found := strings.Cut(suffix, ".")
		if !found {
			break
		}
		suffix = parent
	}

	if domain == "gmail.com" || domain == "googlemail.com" {
		base, _, _ := strings.Cut(local, "+")
		gmail = strings.ReplaceAll(strings.ToLower(base), ".", "")
		if gmail == "" {
			return "", "", invalid
		}
	}
	return email, gmail, nil
}

func validateRegistrationDisplayName(displayName string) error {
	if !utf8.ValidString(displayName) || utf8.RuneCountInString(displayName) > 30 {
		return registrationInputError("form", "Display name must be 30 characters or fewer.")
	}
	for _, char := range displayName {
		if unicode.IsControl(char) || unicode.Is(unicode.Bidi_Control, char) {
			return registrationInputError("form", "Display name contains unsupported characters.")
		}
	}
	visible := strings.Map(func(char rune) rune {
		if unicode.Is(unicode.Cf, char) {
			return -1
		}
		return char
	}, displayName)
	if registrationLink.MatchString(visible) {
		return registrationInputError("form", "Links and email addresses are not allowed in display names.")
	}
	return nil
}

func registrationIdentity(ip, gmail string) (repository.RegistrationIdentity, error) {
	cfg := config.Global
	if cfg == nil || cfg.RegistrationIPSalt == "" || strings.TrimSpace(cfg.AltchaHMACKey) == "" {
		return repository.RegistrationIdentity{}, repository.ErrRegistrationUnavailable
	}

	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return repository.RegistrationIdentity{}, repository.ErrRegistrationUnavailable
	}
	addr = addr.Unmap().WithZone("")
	ipHash := hashRegistrationIP(addr.String(), cfg.RegistrationIPSalt)
	identity := repository.RegistrationIdentity{IPHash: ipHash, NetworkHash: ipHash, Gmail: gmail}
	if addr.Is6() {
		identity.NetworkHash = hashRegistrationIP(netip.PrefixFrom(addr, 64).Masked().String(), cfg.RegistrationIPSalt)
	}
	if gmail != "" {
		identity.MailboxHash = hashRegistrationIP("gmail:"+gmail, cfg.RegistrationIPSalt)
	}
	return identity, nil
}

func (s *AuthService) RecordRegistrationAttempt(ctx context.Context, ip string) error {
	identity, err := registrationIdentity(ip, "")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return s.userRepo.RecordRegistrationAttempt(ctx, identity.NetworkHash)
}

func (s *AuthService) VerifyRegistrationAltcha(ctx context.Context, payload string) error {
	return s.verifyAltcha(payload, func(signature string, expiresAt time.Time) error {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		used, err := s.userRepo.ConsumeRegistrationProof(ctx, signature, expiresAt.Unix())
		if err != nil {
			return err
		}
		if !used {
			return registrationInputError("captcha", "This CAPTCHA challenge has already been used. Please try a new one.")
		}
		return nil
	})
}
