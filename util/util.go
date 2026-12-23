package util

import (
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

var WIB = time.FixedZone("WIB", 7*3600)

func NewRef(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + strings.ToUpper(hex.EncodeToString(b))
}

func Rupiah(v int64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	s := strconv.FormatInt(v, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	if neg {
		s = "-" + s
	}
	return "Rp " + s
}

func NormalizePhone(p string) string {
	p = strings.NewReplacer(" ", "", "-", "", "+", "").Replace(p)
	if strings.HasPrefix(p, "0") {
		return "62" + p[1:]
	}
	return p
}

func MaskPhone(p string) string {
	if len(p) < 7 {
		return p
	}
	return p[:4] + strings.Repeat("*", len(p)-7) + p[len(p)-3:]
}

func RoundUp(v, to int64) int64 {
	if v%to == 0 {
		return v
	}
	return (v/to + 1) * to
}
