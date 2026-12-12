package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"vertexia-frontend/backend/config"
	"vertexia-frontend/backend/models"
	"vertexia-frontend/backend/repository"
)

type AuthService struct {
	userRepo    *repository.UserRepository
	replayCache *models.ReplayCache
}

var ErrAccountBanned = errors.New("Account banned")

func NewAuthService(userRepo *repository.UserRepository) *AuthService {
	return &AuthService{
		userRepo:    userRepo,
		replayCache: models.NewReplayCache(),
	}
}

func (s *AuthService) VerifyAltcha(payloadStr string) error {
	return s.verifyAltcha(payloadStr, nil)
}

func (s *AuthService) verifyAltcha(payloadStr string, consume func(string, time.Time) error) error {
	if payloadStr == "" || len(payloadStr) > 2048 {
		return registrationInputError("captcha", "A valid CAPTCHA is required.")
	}

	decoded, err := base64.StdEncoding.DecodeString(payloadStr)
	if err != nil {
		return registrationInputError("captcha", "Invalid CAPTCHA encoding.")
	}

	var payload struct {
		Algorithm string `json:"algorithm"`
		Challenge string `json:"challenge"`
		Number    int    `json:"number"`
		Salt      string `json:"salt"`
		Signature string `json:"signature"`
	}
	if err := json.Unmarshal(decoded, &payload); err != nil || payload.Algorithm != "SHA-256" || payload.Number < 1 || payload.Number > altchaMaxNumber {
		return registrationInputError("captcha", "Invalid CAPTCHA format.")
	}

	parts := strings.Split(payload.Salt, "?expires=")
	if len(parts) != 2 {
		return registrationInputError("captcha", "Invalid CAPTCHA salt format.")
	}

	expiresUnix, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return registrationInputError("captcha", "Invalid CAPTCHA expiration format.")
	}

	if time.Now().Unix() >= expiresUnix {
		return registrationInputError("captcha", "CAPTCHA challenge has expired.")
	}

	secret := config.Global.AltchaHMACKey
	if strings.TrimSpace(secret) == "" {
		return repository.ErrRegistrationUnavailable
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload.Challenge))
	expectedSignature := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(payload.Signature), []byte(expectedSignature)) {
		return registrationInputError("captcha", "CAPTCHA signature verification failed.")
	}

	h := sha256.New()
	h.Write([]byte(payload.Salt + strconv.Itoa(payload.Number)))
	expectchlng := hex.EncodeToString(h.Sum(nil))
	if payload.Challenge != expectchlng {
		return registrationInputError("captcha", "CAPTCHA challenge verification failed.")
	}

	expiresAt := time.Unix(expiresUnix, 0)
	if !s.replayCache.Add(payload.Signature, expiresAt) {
		return registrationInputError("captcha", "This CAPTCHA challenge has already been used. Please try a new one.")
	}
	if consume != nil {
		return consume(payload.Signature, expiresAt)
	}

	return nil
}

const altchaMaxNumber = 50000

func (s *AuthService) GenerateAltchaChallenge() (map[string]any, error) {
	secret := config.Global.AltchaHMACKey
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("CAPTCHA is unavailable")
	}
	expat := time.Now().Add(15 * time.Minute).Unix()

	saltBytes := make([]byte, 12)
	if _, err := rand.Read(saltBytes); err != nil {
		return nil, errors.New("failed to generate salt")
	}
	salt := hex.EncodeToString(saltBytes) + "?expires=" + strconv.FormatInt(expat, 10)

	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return nil, errors.New("failed to generate number")
	}
	number := int(binary.BigEndian.Uint64(b)%altchaMaxNumber) + 1

	h := sha256.New()
	h.Write([]byte(salt + strconv.Itoa(number)))
	challenge := hex.EncodeToString(h.Sum(nil))

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(challenge))
	signature := hex.EncodeToString(mac.Sum(nil))

	return map[string]any{
		"algorithm": "SHA-256",
		"challenge": challenge,
		"salt":      salt,
		"signature": signature,
		"maxnumber": altchaMaxNumber,
	}, nil
}

func (s *AuthService) AuthenticateUser(identifier, password string) (*models.User, *models.AccountBan, error) {
	var user *models.User
	var err error

	if strings.Contains(identifier, "@") {
		user, err = s.userRepo.GetByEmail(identifier)
	} else {
		user, err = s.userRepo.GetByUsername(identifier)
	}

	if err != nil {
		return nil, nil, err
	}

	if user == nil || VerifyPassword(user.Password, password) != nil {
		return nil, nil, errors.New("invalid username/email or password")
	}

	ban, err := CheckAccountAccess(user.ID)
	if err != nil {
		return nil, nil, errors.New("invalid username/email or password")
	}

	if ban == nil {
		_ = s.userRepo.UpdateLastOnline(user.ID)
	}

	return user, ban, nil
}

func (s *AuthService) RegisterUser(username, displayname, email, password, passwordConfirm, ip string) (*models.User, error) {
	if err := models.ValidateUsername(username); err != nil {
		return nil, &RegistrationInputError{Field: "username", Err: err}
	}
	email, gmail, err := registrationEmail(email)
	if err != nil {
		return nil, err
	}

	if len(password) < 8 {
		return nil, registrationInputError("password", "Password must be at least 8 characters long.")
	}
	if len(password) > maxPasswordBytes {
		return nil, registrationInputError("password", "Password is too long.")
	}
	if password != passwordConfirm {
		return nil, registrationInputError("password_confirm", "Passwords do not match.")
	}

	if err := validateRegistrationDisplayName(displayname); err != nil {
		return nil, err
	}
	displayname = strings.TrimSpace(displayname)

	identity, err := registrationIdentity(ip, gmail)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	err = s.userRepo.CheckRegistration(ctx, email, identity)
	cancel()
	if err != nil {
		return nil, err
	}
	existingUser, err := s.userRepo.GetByUsername(username)
	if err != nil {
		return nil, err
	}
	if existingUser != nil {
		return nil, repository.ErrRegistrationUsername
	}

	isOld, err := s.userRepo.IsOldUsername(username)
	if err != nil {
		return nil, err
	}
	if isOld {
		return nil, repository.ErrRegistrationUsername
	}

	if err := moderateText(username, displayname); err != nil {
		return nil, err
	}

	hashedPassword, err := HashPassword(password)
	if err != nil {
		return nil, err
	}

	unikey, err := models.GenerateRandomString(25)
	if err != nil {
		return nil, err
	}

	if displayname == "" {
		displayname = username
	}

	user := &models.User{
		Username:     username,
		DisplayName:  displayname,
		Mail:         email,
		Password:     hashedPassword,
		Description:  "I am new to VERTEXIA!",
		Unikey:       unikey,
		Power:        0,
		PrimaryClan:  0,
		NameColor:    "7423CB",
		Vermail:      "false",
		Vermc:        "false",
		Casom:        "false",
		Bits:         250,
		Bucks:        100,
		LastOnline:   time.Now(),
		CreationDate: time.Now(),
		Views:        0,
		FeedCaptchas: 0,
	}

	torsoColors := []string{"c60000", "3292d3", "85ad00", "e58700"}
	legColors := []string{"650013", "1c4399", "1d6a19", "76603f"}

	idxBytes := make([]byte, 1)
	if _, err := rand.Read(idxBytes); err != nil {
		return nil, err
	}
	torsoIdx := int(idxBytes[0]) % 4

	if _, err := rand.Read(idxBytes); err != nil {
		return nil, err
	}
	legIdx := int(idxBytes[0]) % 4

	ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.userRepo.CreateUser(ctx, user, torsoColors[torsoIdx], legColors[legIdx], identity); err != nil {
		return nil, err
	}

	return user, nil
}

func hashRegistrationIP(ip, salt string) string {
	if addr, err := netip.ParseAddr(strings.TrimSpace(ip)); err == nil {
		ip = addr.Unmap().String()
	}

	mac := hmac.New(sha256.New, []byte(salt))
	mac.Write([]byte(ip))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *AuthService) CreateRememberToken(userID int, duration time.Duration) (string, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", err
	}
	rawToken := hex.EncodeToString(tokenBytes)

	hash := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(hash[:])
	expiresAt := time.Now().Add(duration)

	if err := s.userRepo.CreateRememberToken(userID, tokenHash, expiresAt); err != nil {
		return "", err
	}

	payload := fmt.Sprintf("%d:%s", userID, rawToken)
	return base64.StdEncoding.EncodeToString([]byte(payload)), nil
}

func (s *AuthService) ValidateRememberToken(encodedCookie string) (*models.User, *models.AccountBan, error) {
	if encodedCookie == "" {
		return nil, nil, nil
	}

	decodedBytes, err := base64.StdEncoding.DecodeString(encodedCookie)
	if err != nil {
		return nil, nil, nil
	}

	parts := strings.SplitN(string(decodedBytes), ":", 2)
	if len(parts) != 2 {
		return nil, nil, nil
	}

	userID, err := strconv.Atoi(parts[0])
	if err != nil || userID <= 0 {
		return nil, nil, nil
	}

	rawToken := parts[1]
	hash := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(hash[:])

	expiresAt, err := s.userRepo.GetRememberTokenExpiry(userID, tokenHash)
	if err != nil {
		return nil, nil, nil
	}

	if time.Now().After(expiresAt) {
		_ = s.userRepo.DeleteRememberToken(tokenHash)
		return nil, nil, nil
	}

	user, err := s.userRepo.GetByID(userID)
	if err != nil || user == nil {
		return nil, nil, nil
	}

	ban, err := CheckAccountAccess(user.ID)
	if err != nil {
		return nil, nil, nil
	}
	if ban == nil {
		_ = s.userRepo.UpdateLastOnline(user.ID)
	}
	return user, ban, nil
}

func (s *AuthService) RevokeRememberToken(encodedCookie string) {
	if encodedCookie == "" {
		return
	}

	decodedBytes, err := base64.StdEncoding.DecodeString(encodedCookie)
	if err != nil {
		return
	}

	parts := strings.SplitN(string(decodedBytes), ":", 2)
	if len(parts) != 2 {
		return
	}

	rawToken := parts[1]
	hash := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(hash[:])

	_ = s.userRepo.DeleteRememberToken(tokenHash)
}

func (s *AuthService) ValidateUkey(apiKey, ukey string) (*models.User, error) {
	apiKey = strings.TrimSpace(apiKey)
	apiKey = strings.Trim(apiKey, "\"")

	expectedKey := config.Global.GameserverKey()

	if apiKey == "" || expectedKey == "" || subtle.ConstantTimeCompare([]byte(apiKey), []byte(expectedKey)) != 1 {
		return nil, errors.New("unauthorized")
	}

	if ukey == "" {
		return nil, errors.New("missing ukey")
	}

	user, err := s.userRepo.GetByUnikey(ukey)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("not found")
	}
	ban, err := CheckAccountAccess(user.ID)
	if err != nil {
		return nil, errors.New("not found")
	}
	if ban != nil {
		return nil, ErrAccountBanned
	}

	return user, nil
}
