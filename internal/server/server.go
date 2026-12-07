// Package server — HTTP-роуты для импорта: ответы из Swagger исходной системы
// вставляются в роуты, проверяются и записываются в БД auth-service.
//
// Порядок (из-за внешних ключей):
//
//  1. POST /import/departments
//  2. POST /import/sub-departments
//  3. POST /import/positions
//  4. POST /import/users       — в БД не пишет, запоминает роли
//  5. POST /import/employees
//
// ?dry_run=true — только проверить и показать отчёт, в БД не писать.
package server

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"migrate/internal/model"
	"migrate/internal/report"
	"migrate/internal/source"
	"migrate/internal/target"
	"migrate/internal/transform"
)

const maxBody = 64 << 20 // 64 МБ

//go:embed index.html
var indexHTML []byte

type Server struct {
	dsn        string
	reportPath string
	log        *slog.Logger

	mu    sync.Mutex    // импорты выполняются по одному
	users []source.User // из /import/users, нужны для ролей сотрудников
}

func New(dsn, reportPath string, log *slog.Logger) *Server {
	return &Server{dsn: dsn, reportPath: reportPath, log: log}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})
	mux.HandleFunc("POST /import/departments", s.handle("отделы", s.importDepartments))
	mux.HandleFunc("POST /import/sub-departments", s.handle("подотделы", s.importSubDepartments))
	mux.HandleFunc("POST /import/positions", s.handle("должности", s.importPositions))
	mux.HandleFunc("POST /import/users", s.handle("учётные записи", s.importUsers))
	mux.HandleFunc("POST /import/employees", s.handle("сотрудники", s.importEmployees))
	return mux
}

// Run запускает сервер и останавливает его по ctx.
func (s *Server) Run(ctx context.Context, addr string) error {
	srv := &http.Server{Addr: addr, Handler: s.Routes(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx)
	}()
	s.log.Info("сервер импорта запущен", "адрес", "http://localhost"+displayPort(addr))
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func displayPort(addr string) string {
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		return addr[i:]
	}
	return addr
}

// errBadInput — ошибка во входных данных (HTTP 400), остальные — 500.
type errBadInput struct{ error }

type importFunc func(ctx context.Context, raw []byte, rep *report.Report, dryRun bool) error

func (s *Server) handle(title string, fn importFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()

		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			http.Error(w, "чтение тела запроса: "+err.Error(), http.StatusBadRequest)
			return
		}

		dryRun := r.URL.Query().Get("dry_run") == "true"
		rep := report.New(dryRun)
		rep.Title = title
		rep.Partial = true

		status := http.StatusOK
		if err := fn(r.Context(), raw, rep, dryRun); err != nil {
			rep.Error = err.Error()
			status = http.StatusInternalServerError
			var bad errBadInput
			if errors.As(err, &bad) {
				status = http.StatusBadRequest
			}
			s.log.Error("импорт не удался", "таблица", title, "err", err)
		} else if !dryRun {
			rep.Committed = true
		}

		if err := rep.Append(s.reportPath); err != nil {
			s.log.Error("не удалось сохранить отчёт", "err", err)
		}
		s.log.Info("импорт", "таблица", title, "dry_run", dryRun, "http", status)

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(status)
		rep.WriteTo(w)
	}
}

func decode[T any](raw []byte) ([]T, error) {
	rows, err := source.Decode[T](raw)
	if err != nil {
		return nil, errBadInput{err}
	}
	return rows, nil
}

func (s *Server) write(ctx context.Context, b *model.Batch, dryRun bool) error {
	if dryRun {
		return nil
	}
	return target.Write(ctx, s.dsn, b)
}

func (s *Server) importDepartments(ctx context.Context, raw []byte, rep *report.Report, dryRun bool) error {
	rows, err := decode[source.Department](raw)
	if err != nil {
		return err
	}
	b := &model.Batch{Departments: transform.Departments(rows, rep)}
	return s.write(ctx, b, dryRun)
}

func (s *Server) importSubDepartments(ctx context.Context, raw []byte, rep *report.Report, dryRun bool) error {
	rows, err := decode[source.SubDepartment](raw)
	if err != nil {
		return err
	}
	refs, err := target.LoadRefs(ctx, s.dsn)
	if err != nil {
		return err
	}
	b := &model.Batch{SubDepartments: transform.SubDepartments(rows, refs.Departments, rep)}
	return s.write(ctx, b, dryRun)
}

func (s *Server) importPositions(ctx context.Context, raw []byte, rep *report.Report, dryRun bool) error {
	rows, err := decode[source.Position](raw)
	if err != nil {
		return err
	}
	b := &model.Batch{Positions: transform.Positions(rows, rep)}
	return s.write(ctx, b, dryRun)
}

func (s *Server) importUsers(ctx context.Context, raw []byte, rep *report.Report, dryRun bool) error {
	rows, err := decode[source.User](raw)
	if err != nil {
		return err
	}
	s.users = rows
	rep.UsersRead = len(rows)

	var super, superNoEmp, noEmp int
	for _, u := range rows {
		isSuper := transform.MapRole(u.Roles) == transform.RoleSuperAdmin
		if isSuper {
			super++
		}
		if u.EmployeeID == nil {
			noEmp++
			if isSuper {
				superNoEmp++
			}
		}
	}
	rep.Warn("учётные записи запомнены для ролей (в БД не пишутся): всего %d, из них super_admin %d", len(rows), super)
	rep.Warn("без employeeId: %d (из них super_admin %d) — свяжутся с сотрудником по Employee.userId = User.id", noEmp, superNoEmp)
	return nil
}

func (s *Server) importEmployees(ctx context.Context, raw []byte, rep *report.Report, dryRun bool) error {
	if s.users == nil {
		return errBadInput{fmt.Errorf("сначала отправьте учётные записи в /import/users — без них не определить роли")}
	}
	rows, err := decode[source.Employee](raw)
	if err != nil {
		return err
	}
	refs, err := target.LoadRefs(ctx, s.dsn)
	if err != nil {
		return err
	}
	b := &model.Batch{Employees: transform.Employees(rows, s.users, refs, rep)}
	return s.write(ctx, b, dryRun)
}
