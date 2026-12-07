package source

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	requestTimeout = 30 * time.Second
	maxRetries     = 3
	retryDelay     = 2 * time.Second
)

type Client struct {
	baseURL  string
	token    string
	pageSize int
	http     *http.Client
	log      *slog.Logger
}

func NewClient(baseURL, token string, pageSize int, log *slog.Logger) *Client {
	return &Client{
		baseURL:  baseURL,
		token:    token,
		pageSize: pageSize,
		http:     &http.Client{Timeout: requestTimeout},
		log:      log,
	}
}

// FetchData читает все пять эндпоинтов. Любая ошибка останавливает перенос.
func (c *Client) FetchData(ctx context.Context) (*Data, error) {
	var (
		d   Data
		err error
	)
	if d.Departments, err = fetchAll[Department](ctx, c, "Department"); err != nil {
		return nil, err
	}
	if d.SubDepartments, err = fetchAll[SubDepartment](ctx, c, "SubDepartment"); err != nil {
		return nil, err
	}
	if d.Positions, err = fetchAll[Position](ctx, c, "Position"); err != nil {
		return nil, err
	}
	if d.Employees, err = fetchAll[Employee](ctx, c, "Employee"); err != nil {
		return nil, err
	}
	if d.Users, err = fetchAll[User](ctx, c, "User"); err != nil {
		return nil, err
	}
	return &d, nil
}

func fetchAll[T any](ctx context.Context, c *Client, endpoint string) ([]T, error) {
	var (
		all          []T
		totalPages   = 1
		totalRecords = -1
	)

	for page := 1; page <= totalPages; page++ {
		p, err := getPage[T](ctx, c, endpoint, page)
		if err != nil {
			return nil, err
		}

		if totalRecords == -1 {
			totalPages = p.TotalPages
			totalRecords = p.TotalRecords
		} else if p.TotalRecords != totalRecords || p.TotalPages != totalPages {
			return nil, fmt.Errorf("/api/%s: данные изменились во время чтения "+
				"(страница %d: totalRecords %d, totalPages %d; было %d, %d)",
				endpoint, page, p.TotalRecords, p.TotalPages, totalRecords, totalPages)
		}

		all = append(all, p.Data...)
	}

	if totalRecords < 0 {
		totalRecords = 0
	}
	if len(all) != totalRecords {
		return nil, fmt.Errorf("/api/%s: получено %d записей, а totalRecords = %d; "+
			"данные могли измениться во время чтения", endpoint, len(all), totalRecords)
	}

	c.log.Info("прочитано", "endpoint", "/api/"+endpoint, "записей", len(all), "страниц", totalPages)
	return all, nil
}

// getPage делает запрос с повторами: до 3 повторов с паузой 2 секунды.
func getPage[T any](ctx context.Context, c *Client, endpoint string, page int) (*Page[T], error) {
	q := url.Values{}
	q.Set("PageNumber", strconv.Itoa(page))
	q.Set("PageSize", strconv.Itoa(c.pageSize))
	u := c.baseURL + "/api/" + endpoint + "?" + q.Encode()

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			c.log.Warn("повтор запроса", "url", u, "попытка", attempt, "ошибка", lastErr)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(retryDelay):
			}
		}

		p, err := doGet[T](ctx, c, u)
		if err == nil {
			return p, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		lastErr = err
	}
	return nil, fmt.Errorf("GET %s: не удалось после %d повторов: %w", u, maxRetries, lastErr)
}

func doGet[T any](ctx context.Context, c *Client, u string) (*Page[T], error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", c.token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("чтение ответа: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	var p Page[T]
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, fmt.Errorf("разбор JSON: %w", err)
	}
	if p.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("statusCode в теле ответа = %d", p.StatusCode)
	}
	return &p, nil
}
