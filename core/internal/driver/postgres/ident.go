package postgres

import (
	"strings"

	"github.com/zillalikestocode/queryflow-studio/core/internal/driver"
)

func quoteIdent(s string) (string, error) {
	if s == "" {
		return "", driver.Errf(driver.CodeInvalidIdentifier, "identifier is empty")
	}
	if strings.ContainsRune(s, 0) {
		return "", driver.Errf(driver.CodeInvalidIdentifier, "identifier contains a NUL byte")
	}
	if len(s) > 63 {
		return "", driver.Errf(driver.CodeInvalidIdentifier, "identifier exceeds 63 bytes: %.20q...", s)
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`, nil
}

func quoteRef(schema, name string) (string, error) {
	qs, err := quoteIdent(schema)
	if err != nil {
		return "", err
	}
	qn, err := quoteIdent(name)
	if err != nil {
		return "", err
	}
	return qs + "." + qn, nil
}
