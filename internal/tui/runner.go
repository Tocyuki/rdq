package tui

import (
	"context"
	"fmt"
	"time"

	"github.com/Tocyuki/rdq/internal/runner"
	"github.com/aws/aws-sdk-go-v2/service/rdsdata"
	tea "github.com/charmbracelet/bubbletea"
)

// target captures the RDS Data API connection coordinates resolved by the
// command layer. The TUI does not care how the user got here, only what to
// pass to runner.ExecuteSQL.
type target struct {
	profile  string
	region   string
	cluster  string
	secret   string
	database string
}

// toRunnerTarget converts the TUI's internal target to runner.Target. Doing
// the conversion at a single call site keeps the TUI's connection state names
// stable across the many files that reference them.
func (t target) toRunnerTarget() runner.Target {
	return runner.Target{
		Profile:  t.profile,
		Region:   t.region,
		Cluster:  t.cluster,
		Secret:   t.secret,
		Database: t.database,
	}
}

const pageSize = 100

type resultPage struct {
	offset int
	last   bool
	fresh  bool
	reader runner.PageReader
}

// executeMsg is sent when an SQL execution finishes (success or failure).
// SQL is captured at run time so the history layer can record the exact
// statement even if the editor has changed by the time the result arrives.
type executeMsg struct {
	SQL      string
	Result   *runner.Result
	Err      error
	Duration time.Duration
	Page     *resultPage
	request  *sqlRequest
}

type sqlRequest struct {
	cancel context.CancelFunc
	offset int
}

func (m Model) newSQLRequest(sql string, page *resultPage) (*sqlRequest, tea.Cmd) {
	ctx, cancel := context.WithCancel(context.Background())
	req := &sqlRequest{cancel: cancel}
	if page != nil {
		req.offset = page.offset
	}
	client, tgt, readOnly := m.client, m.target, m.isReadOnly
	return req, m.scoped(func() tea.Msg {
		defer cancel()
		msg := runStatement(ctx, client, tgt, sql, readOnly, page)
		msg.request = req
		return msg
	})
}

func runStatement(parent context.Context, client *rdsdata.Client, tgt target, sql string, readOnly bool, page *resultPage) executeMsg {
	if page == nil && readOnly && !runner.IsReadOnlySQL(sql) {
		return executeMsg{SQL: sql, Err: runner.ErrWriteBlocked}
	}
	ctx, cancel := context.WithTimeout(parent, runner.ExecuteTimeout)
	defer cancel()

	execute := func(ctx context.Context, query string) (*runner.Result, time.Duration, error) {
		return runner.ExecuteSQL(ctx, client, tgt.toRunnerTarget(), query)
	}
	if page != nil {
		start := time.Now()
		next := *page
		res, err := next.reader.ReadPage(ctx, execute, sql, page.offset, pageSize)
		return executeMsg{SQL: sql, Result: res, Duration: time.Since(start), Err: err, Page: &next}
	}
	res, elapsed, err := execute(ctx, sql)
	if runner.IsResponseTooLarge(err) {
		err = fmt.Errorf("Data API result too large. For a SELECT, use a unique ORDER BY and press F10 to page through results.\n%w", err)
	}
	if err != nil {
		return executeMsg{SQL: sql, Err: err, Duration: elapsed}
	}
	return executeMsg{SQL: sql, Result: res, Duration: elapsed}
}

func (m *Model) discardPrefetch() {
	if m.prefetch != nil {
		m.prefetch.cancel()
		m.prefetch = nil
	}
	m.prefetched = nil
}

func (m *Model) togglePrefetch() tea.Cmd {
	if m.page == nil || m.executing {
		return nil
	}
	m.prefetchEnabled = !m.prefetchEnabled
	if !m.prefetchEnabled {
		m.discardPrefetch()
		return nil
	}
	return m.prefetchNext()
}

func (m *Model) prefetchNext() tea.Cmd {
	if !m.prefetchEnabled || m.page == nil || m.page.last {
		return nil
	}
	page := &resultPage{offset: m.page.offset + pageSize, reader: m.page.reader}
	var cmd tea.Cmd
	m.prefetch, cmd = m.newSQLRequest(m.lastSQL, page)
	return cmd
}

func (m *Model) cancelSQL() {
	if m.activeSQL != nil {
		m.activeSQL.cancel()
		m.activeSQL = nil
	}
	m.executing = false
}

func (m *Model) requestResult(sql string, page *resultPage) tea.Cmd {
	if page != nil && !page.fresh && m.page != nil {
		page.reader = m.page.reader
		if msg := m.prefetched; msg != nil && msg.Page.offset == page.offset {
			m.activeSQL = msg.request
			m.prefetched = nil
			return m.scoped(func() tea.Msg { return *msg })
		}
		if m.prefetch != nil && m.prefetch.offset == page.offset {
			m.activeSQL, m.prefetch = m.prefetch, nil
			return nil
		}
	}
	m.discardPrefetch()
	var cmd tea.Cmd
	m.activeSQL, cmd = m.newSQLRequest(sql, page)
	return cmd
}
