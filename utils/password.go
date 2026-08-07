package utils

import "golang.org/x/crypto/bcrypt"

// bcrypt cost 12 balances security vs CPU cost — fine for API auth,
// don't go below 10 or above 14 unless you've profiled login latency.
const bcryptCost = 12

func HashPassword(plain string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(plain), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(hashed), nil
}

func CheckPassword(plain, hashed string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hashed), []byte(plain))
	return err == nil
}
