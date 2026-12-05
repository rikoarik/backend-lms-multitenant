package verificationconfig

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"strings"
)

func SameDatabaseTarget(a, b string) bool {
	x, err := pgxpool.ParseConfig(a)
	if err != nil {
		return false
	}
	y, err := pgxpool.ParseConfig(b)
	if err != nil {
		return false
	}
	if x.ConnConfig.Host != y.ConnConfig.Host || x.ConnConfig.Port != y.ConnConfig.Port || x.ConnConfig.Database != y.ConnConfig.Database || len(x.ConnConfig.Fallbacks) != len(y.ConnConfig.Fallbacks) {
		return false
	}
	for i := range x.ConnConfig.Fallbacks {
		if x.ConnConfig.Fallbacks[i].Host != y.ConnConfig.Fallbacks[i].Host || x.ConnConfig.Fallbacks[i].Port != y.ConnConfig.Fallbacks[i].Port {
			return false
		}
	}
	return true
}

func ParseKeyring(raw string) (map[string][]byte, error) {
	failure := func() (map[string][]byte, error) { return nil, errors.New("invalid email queue keyring") }
	decoder := json.NewDecoder(strings.NewReader(raw))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return failure()
	}
	keys := map[string][]byte{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return failure()
		}
		id, ok := token.(string)
		if !ok {
			return failure()
		}
		if _, exists := keys[id]; exists {
			return failure()
		}
		var encoded string
		if err := decoder.Decode(&encoded); err != nil {
			return failure()
		}
		key, err := base64.StdEncoding.Strict().DecodeString(encoded)
		if err != nil || len(key) != 32 {
			return failure()
		}
		keys[id] = key
	}
	end, err := decoder.Token()
	if err != nil || end != json.Delim('}') {
		return failure()
	}
	if _, err := decoder.Token(); err != io.EOF {
		return failure()
	}
	return keys, nil
}
