package api

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"aicc-replica/backend/internal/httputil"

	"github.com/gin-gonic/gin"
)

type numberRow struct {
	ID           string     `json:"id"`
	TaskID       string     `json:"task_id"`
	Phone        string     `json:"phone"`
	Name         string     `json:"name"`
	Company      string     `json:"company"`
	Status       string     `json:"status"`
	CallID       *string    `json:"call_id"`
	CallTime     *time.Time `json:"call_time"`
	Duration     int        `json:"duration"`
	HangupReason string     `json:"hangup_reason"`
	IntentionTag string     `json:"intention_tag"`
	CreatedAt    time.Time  `json:"created_at"`
}

const numberCols = `id, task_id, phone, name, company, status, call_id, call_time,
	duration, hangup_reason, intention_tag, created_at`

func scanNumber(row interface{ Scan(...interface{}) error }) (numberRow, error) {
	var n numberRow
	err := row.Scan(&n.ID, &n.TaskID, &n.Phone, &n.Name, &n.Company, &n.Status,
		&n.CallID, &n.CallTime, &n.Duration, &n.HangupReason, &n.IntentionTag, &n.CreatedAt)
	return n, err
}

func (s *Server) ListNumbers(c *gin.Context) {
	ok, _ := s.taskTenant(c, c.Param("id"))
	if !ok {
		return
	}
	page, pageSize := httputil.Pagination(c)
	q := c.Query("q")
	status := c.Query("status")
	where := `WHERE task_id=$1`
	args := []interface{}{c.Param("id")}
	n := 1
	if q != "" {
		n++
		where += ` AND (phone ILIKE $` + itoa(n) + ` OR name ILIKE $` + itoa(n) + ` OR company ILIKE $` + itoa(n) + `)`
		args = append(args, "%"+q+"%")
	}
	if status != "" {
		n++
		where += ` AND status=$` + itoa(n)
		args = append(args, status)
	}
	ctx := c.Request.Context()
	var total int64
	if err := s.store.Pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM task_numbers `+where, args...).Scan(&total); err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	rows, err := s.store.Pool.Query(ctx,
		`SELECT `+numberCols+` FROM task_numbers `+where+
			` ORDER BY created_at LIMIT $`+itoa(n+1)+` OFFSET $`+itoa(n+2),
		append(append([]interface{}{}, args...), pageSize, httputil.Offset(page, pageSize))...)
	if err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	defer rows.Close()
	items := []numberRow{}
	for rows.Next() {
		num, err := scanNumber(rows)
		if err == nil {
			items = append(items, num)
		}
	}
	httputil.OK(c, httputil.Page{Items: items, Total: total, Page: page, PageSize: pageSize})
}

type addNumberRequest struct {
	Phone   string `json:"phone" binding:"required"`
	Name    string `json:"name"`
	Company string `json:"company"`
}

func (s *Server) AddNumber(c *gin.Context) {
	ok, _ := s.taskTenant(c, c.Param("id"))
	if !ok {
		return
	}
	var req addNumberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "phone is required")
		return
	}
	phone := normalizePhone(req.Phone)
	if !validPhone(phone) {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "invalid phone number")
		return
	}
	n, err := s.insertNumber(c, c.Param("id"), phone, req.Name, req.Company)
	if err != nil {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	httputil.Created(c, n)
}

func (s *Server) insertNumber(c *gin.Context, taskID, phone, name, company string) (numberRow, error) {
	var n numberRow
	err := s.store.Pool.QueryRow(c.Request.Context(),
		`INSERT INTO task_numbers(task_id, phone, name, company) VALUES($1,$2,$3,$4)
		 ON CONFLICT (task_id, phone) DO NOTHING RETURNING `+numberCols,
		taskID, phone, name, company).Scan(
		&n.ID, &n.TaskID, &n.Phone, &n.Name, &n.Company, &n.Status,
		&n.CallID, &n.CallTime, &n.Duration, &n.HangupReason, &n.IntentionTag, &n.CreatedAt)
	if err != nil {
		return n, err
	}
	return n, nil
}

// BatchAddNumbers adds a JSON array of numbers.
func (s *Server) BatchAddNumbers(c *gin.Context) {
	ok, _ := s.taskTenant(c, c.Param("id"))
	if !ok {
		return
	}
	// Accept both a bare JSON array and the {"numbers": [...]} object form
	// used by the frontend (the body can only be read once, so parse raw bytes).
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "cannot read request body")
		return
	}
	var req []addNumberRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		var wrapped struct {
			Numbers []addNumberRequest `json:"numbers"`
		}
		if err2 := json.Unmarshal(raw, &wrapped); err2 != nil || wrapped.Numbers == nil {
			httputil.Fail(c, http.StatusBadRequest, "bad_request", "expected a JSON array of {phone,name,company} or {\"numbers\": [...]}")
			return
		}
		req = wrapped.Numbers
	}
	added := 0
	failures := []gin.H{}
	for i, item := range req {
		phone := normalizePhone(item.Phone)
		if !validPhone(phone) {
			failures = append(failures, gin.H{"index": i, "phone": item.Phone, "reason": "invalid phone"})
			continue
		}
		if _, err := s.insertNumber(c, c.Param("id"), phone, item.Name, item.Company); err != nil {
			failures = append(failures, gin.H{"index": i, "phone": phone, "reason": "duplicate or insert failed"})
			continue
		}
		added++
	}
	httputil.OK(c, gin.H{
		"added": added, "failed": len(failures), "total": len(req), "failures": failures,
	})
}

// ImportNumbers imports a CSV file (multipart field "file").
// Columns phone/name/company are detected from the header row, accepting
// Chinese headers (手机号/手机/电话/联系电话, 姓名/联系人, 公司/企业).
// Returns success/failure counts. XLSX is out of scope for MVP.
func (s *Server) ImportNumbers(c *gin.Context) {
	ok, _ := s.taskTenant(c, c.Param("id"))
	if !ok {
		return
	}
	fh, err := c.FormFile("file")
	if err != nil {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "multipart file field 'file' is required")
		return
	}
	f, err := fh.Open()
	if err != nil {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "cannot open uploaded file")
		return
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true

	phoneHeaders := map[string]bool{"phone": true, "mobile": true, "tel": true, "手机号": true, "手机": true, "电话": true, "联系电话": true, "号码": true}
	nameHeaders := map[string]bool{"name": true, "姓名": true, "联系人": true, "客户姓名": true}
	companyHeaders := map[string]bool{"company": true, "公司": true, "企业": true, "单位": true}

	added, failed := 0, 0
	failures := []gin.H{}
	rowNo := 0
	phoneCol, nameCol, companyCol := 0, 1, 2
	headerSeen := false
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			failed++
			failures = append(failures, gin.H{"row": rowNo + 1, "reason": "csv parse error: " + err.Error()})
			continue
		}
		rowNo++
		if len(rec) == 0 {
			continue
		}
		// Header detection on the first non-empty row.
		if !headerSeen {
			headerSeen = true
			lower := make([]string, len(rec))
			for i, h := range rec {
				lower[i] = strings.ToLower(strings.TrimSpace(h))
			}
			isHeader := false
			for i, h := range lower {
				if phoneHeaders[h] {
					phoneCol, isHeader = i, true
				}
				if nameHeaders[h] {
					nameCol, isHeader = i, true
				}
				if companyHeaders[h] {
					companyCol, isHeader = i, true
				}
			}
			if isHeader {
				continue
			}
			// No header: assume phone,name,company order.
		}
		get := func(i int) string {
			if i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		phone := normalizePhone(get(phoneCol))
		if !validPhone(phone) {
			failed++
			failures = append(failures, gin.H{"row": rowNo, "phone": get(phoneCol), "reason": "invalid phone"})
			continue
		}
		if _, err := s.insertNumber(c, c.Param("id"), phone, get(nameCol), get(companyCol)); err != nil {
			failed++
			failures = append(failures, gin.H{"row": rowNo, "phone": phone, "reason": "duplicate or insert failed"})
			continue
		}
		added++
	}
	httputil.OK(c, gin.H{
		"added": added, "failed": failed, "total": added + failed, "failures": failures,
	})
}
