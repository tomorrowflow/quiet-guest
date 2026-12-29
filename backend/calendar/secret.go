package calendar

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"strings"
)

func newCipher() (cipher.AEAD, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("CALENDAR_KEY")))
	if err != nil || len(key) != 32 {
		return nil, errors.New("CALENDAR_KEY must be 32 bytes in base64, create it with: openssl rand -base64 32")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Seal encrypts a login with CALENDAR_KEY for the database.
func Seal(secret string) (string, error) {
	gcm, err := newCipher()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(secret), nil)), nil
}

// Open decrypts what Seal returned.
func Open(sealed string) (string, error) {
	gcm, err := newCipher()
	if err != nil {
		return "", err
	}
	data, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil || len(data) < gcm.NonceSize() {
		return "", errors.New("the saved calendar login is damaged")
	}
	secret, err := gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], nil)
	if err != nil {
		return "", errors.New("the saved calendar login does not fit CALENDAR_KEY, connect the calendar again")
	}
	return string(secret), nil
}
