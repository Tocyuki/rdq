package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

type PageExecutor func(context.Context, string) (*Result, time.Duration, error)

type pager struct {
	execute       PageExecutor
	sql           string
	offset, limit int
	columns       []string
}

var ErrInvalidPage = errors.New("paging requires one read-only SELECT with a unique ORDER BY and no outer LIMIT, OFFSET, FETCH or locking clause")

func newPager(execute PageExecutor, sql string, offset, size int) (*pager, error) {
	if offset < 0 || size <= 0 {
		return nil, errors.New("paging requires a positive page size and a nonnegative offset")
	}
	if !IsReadOnlySQL(sql) {
		return nil, ErrInvalidPage
	}
	var base string
	for _, d := range allDialects {
		parts := splitSQLStatements(d, sql)
		if len(parts) > 2 || (len(parts) == 2 && skipSQLSpaceAndComments(d, parts[1], 0) != len(parts[1])) {
			return nil, ErrInvalidPage
		}
		if base != "" && base != parts[0] {
			return nil, ErrInvalidPage
		}
		base = parts[0]
		tail := base
		if firstKeyword(d, tail) == "WITH" {
			_, tail, _ = splitLeadingWith(d, tail)
		}
		if firstKeyword(d, tail) != "SELECT" || !orderedSelect(d, tail) {
			return nil, ErrInvalidPage
		}
	}
	return &pager{execute: execute, sql: strings.TrimSpace(base), offset: offset, limit: size}, nil
}

func orderedSelect(d dialect, sql string) bool {
	ordered := false
	for i := 0; i < len(sql); {
		if end, skip, _ := skipSQLNoiseAt(d, sql, i); skip {
			i = end
			continue
		}
		if sql[i] == '(' {
			end, ok := scanSQLBalanced(d, sql, i)
			if !ok {
				return false
			}
			i = end + 1
			continue
		}
		if !isSQLWordByte(sql[i]) {
			i++
			continue
		}
		start := i
		for i < len(sql) && isSQLWordByte(sql[i]) {
			i++
		}
		switch strings.ToUpper(sql[start:i]) {
		case "LIMIT", "OFFSET", "FETCH", "FOR", "LOCK":
			return false
		case "ORDER":
			_, ordered = consumeSQLKeyword(d, sql, i, "BY")
		}
	}
	return ordered
}

func IsResponseTooLarge(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "database response exceeded size limit")
}

func (p *pager) next(ctx context.Context, remaining int) (*Result, bool, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		n := min(p.limit, remaining)
		sql := fmt.Sprintf("%s\nLIMIT %d OFFSET %d", p.sql, n, p.offset)
		r, _, err := p.execute(ctx, sql)
		if err != nil {
			if !IsResponseTooLarge(err) {
				return nil, false, err
			}
			if n == 1 {
				return nil, false, fmt.Errorf("one row at offset %d exceeds the Data API limit; select fewer columns or split large values: %w", p.offset, err)
			}
			p.limit = n / 2
			continue
		}
		if r == nil || len(r.Columns) == 0 || len(r.Rows) > n {
			return nil, false, errors.New("unexpected paged SELECT result")
		}
		if p.columns == nil {
			p.columns = slices.Clone(r.Columns)
		} else if !slices.Equal(p.columns, r.Columns) {
			return nil, false, errors.New("result columns changed between pages")
		}
		p.offset += len(r.Rows)
		return r, len(r.Rows) < n, nil
	}
}

// ReadPage fills one display page even if the API needs several smaller calls.
func ReadPage(ctx context.Context, execute PageExecutor, sql string, offset, size int) (*Result, error) {
	var reader PageReader
	return reader.ReadPage(ctx, execute, sql, offset, size)
}

// PageReader remembers how many rows fit in a request for the same query.
type PageReader struct {
	batchSize int
}

func (reader *PageReader) ReadPage(ctx context.Context, execute PageExecutor, sql string, offset, size int) (*Result, error) {
	p, err := newPager(execute, sql, offset, size)
	if err != nil {
		return nil, err
	}
	if reader.batchSize > 0 {
		p.limit = min(p.limit, reader.batchSize)
	}
	result := &Result{Updated: -1}
	for len(result.Rows) < size {
		part, last, err := p.next(ctx, size-len(result.Rows))
		if err != nil {
			return nil, err
		}
		result.Columns = part.Columns
		result.Rows = append(result.Rows, part.Rows...)
		if last {
			break
		}
	}
	reader.batchSize = p.limit
	return result, nil
}

// StreamCSV writes each successful batch before requesting the next.
func StreamCSV(ctx context.Context, execute PageExecutor, sql string, size int, w io.Writer) error {
	return streamPages(ctx, execute, sql, size, func(part *Result, header bool) error {
		return part.writeDelimited(w, header, ',')
	})
}

func StreamJSONL(ctx context.Context, execute PageExecutor, sql string, size int, w io.Writer) error {
	return streamPages(ctx, execute, sql, size, func(part *Result, _ bool) error {
		return part.WriteJSONL(w)
	})
}

func streamPages(ctx context.Context, execute PageExecutor, sql string, size int, write func(*Result, bool) error) error {
	p, err := newPager(execute, sql, 0, size)
	if err != nil {
		return err
	}
	for {
		header := p.offset == 0
		part, last, err := p.next(ctx, size)
		if err != nil {
			return err
		}
		if err := write(part, header); err != nil {
			return err
		}
		if last {
			return nil
		}
	}
}
