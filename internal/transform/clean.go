package transform

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Длины колонок varchar(n) в auth-service.
const (
	maxName    = 255
	maxTitle   = 255
	maxUserID  = 64
	maxPhone   = 64
	maxAddress = 512
	maxEmail   = 255
)

// issues — причины пропуска одной записи.
type issues []string

func (is *issues) add(format string, args ...any) {
	*is = append(*is, fmt.Sprintf(format, args...))
}

func (is issues) String() string { return strings.Join(is, "; ") }

// required обрезает пробелы; пустое значение — причина пропуска.
func required(is *issues, field string, v *string, max int) string {
	if v == nil {
		is.add("пустой %s", field)
		return ""
	}
	s := strings.TrimSpace(*v)
	if s == "" {
		is.add("пустой %s", field)
		return ""
	}
	checkLen(is, field, s, max)
	return s
}

// optional обрезает пробелы; пустая строка превращается в null.
func optional(is *issues, field string, v *string, max int) *string {
	if v == nil {
		return nil
	}
	s := strings.TrimSpace(*v)
	if s == "" {
		return nil
	}
	checkLen(is, field, s, max)
	return &s
}

// asIs переносит значение без изменений; null остаётся null.
func asIs(is *issues, field string, v *string, max int) *string {
	if v == nil {
		return nil
	}
	s := *v
	checkLen(is, field, s, max)
	return &s
}

// checkLen: длинные строки не обрезаются молча, а пропускаются.
// varchar(n) в PostgreSQL считает символы, а не байты.
func checkLen(is *issues, field, s string, max int) {
	if n := utf8.RuneCountInString(s); n > max {
		is.add("%s длиннее %d символов (%d)", field, max, n)
	}
}
