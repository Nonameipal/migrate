// Package config читает настройки сервиса переноса из переменных окружения.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	defaultPageSize   = 1000
	defaultReportPath = "migration-report.txt"
)

type Config struct {
	ListenAddr     string // LISTEN_ADDR: если задан (например :8080), сервис работает как HTTP-сервер импорта
	SourceDir      string // SOURCE_DIR: если задан, данные читаются из файлов, а не из API
	SourceAPIURL   string // SOURCE_API_URL, обязателен, если SOURCE_DIR не задан
	SourceAPIToken string // SOURCE_API_TOKEN, необязательно
	PageSize       int    // SOURCE_PAGE_SIZE, по умолчанию 1000
	TargetDSN      string // TARGET_DB_DSN, обязательно
	DryRun         bool   // DRY_RUN, по умолчанию true
	ReportPath     string // REPORT_PATH, по умолчанию migration-report.txt
}

func Load() (Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return Config{}, err
	}

	cfg := Config{
		ListenAddr:     strings.TrimSpace(os.Getenv("LISTEN_ADDR")),
		SourceDir:      strings.TrimSpace(os.Getenv("SOURCE_DIR")),
		SourceAPIURL:   strings.TrimRight(strings.TrimSpace(os.Getenv("SOURCE_API_URL")), "/"),
		SourceAPIToken: strings.TrimSpace(os.Getenv("SOURCE_API_TOKEN")),
		PageSize:       defaultPageSize,
		TargetDSN:      strings.TrimSpace(os.Getenv("TARGET_DB_DSN")),
		DryRun:         true,
		ReportPath:     defaultReportPath,
	}

	var errs []error

	if cfg.SourceAPIURL == "" && cfg.SourceDir == "" && cfg.ListenAddr == "" {
		errs = append(errs, errors.New("не задан ни LISTEN_ADDR, ни SOURCE_API_URL, ни SOURCE_DIR"))
	}
	if cfg.TargetDSN == "" {
		errs = append(errs, errors.New("TARGET_DB_DSN не задан"))
	}

	if v := strings.TrimSpace(os.Getenv("SOURCE_PAGE_SIZE")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			errs = append(errs, fmt.Errorf("SOURCE_PAGE_SIZE должен быть положительным числом, получено %q", v))
		} else {
			cfg.PageSize = n
		}
	}

	if v := strings.TrimSpace(os.Getenv("DRY_RUN")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("DRY_RUN должен быть true или false, получено %q", v))
		} else {
			cfg.DryRun = b
		}
	}

	if v := strings.TrimSpace(os.Getenv("REPORT_PATH")); v != "" {
		cfg.ReportPath = v
	}

	return cfg, errors.Join(errs...)
}
