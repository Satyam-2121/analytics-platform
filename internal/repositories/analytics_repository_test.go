package repositories

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"analytics-platform/internal/database"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

type fakePageRows struct {
	pages   []PageStat
	index   int
	scanErr error
	rowsErr error
}

func (r *fakePageRows) Next() bool {
	if r.index >= len(r.pages) {
		return false
	}
	r.index++
	return true
}

func (r *fakePageRows) Scan(dest ...any) error {
	if r.scanErr != nil {
		return r.scanErr
	}
	page := r.pages[r.index-1]
	*dest[0].(*string) = page.Page
	*dest[1].(*uint64) = page.Count
	return nil
}

func (r *fakePageRows) Err() error { return r.rowsErr }

func TestCollectPageStats(t *testing.T) {
	want := []PageStat{{Page: "/home", Count: 5}, {Page: "/pricing", Count: 2}}
	got, err := collectPageStats(&fakePageRows{pages: want})
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, %v; want %v, nil", got, err, want)
	}
}

func TestCollectPageStatsRejectsIncompleteResults(t *testing.T) {
	iterationErr := errors.New("connection lost during iteration")
	scanErr := errors.New("invalid row")
	tests := []struct {
		name string
		rows fakePageRows
		want error
	}{
		{"iteration error after a row", fakePageRows{pages: []PageStat{{Page: "/home", Count: 5}}, rowsErr: iterationErr}, iterationErr},
		{"scan error", fakePageRows{pages: []PageStat{{Page: "/home", Count: 5}}, scanErr: scanErr}, scanErr},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := collectPageStats(&tc.rows)
			if got != nil || !errors.Is(err, tc.want) {
				t.Fatalf("got %v, %v; want nil, %v", got, err, tc.want)
			}
		})
	}
}

type queryRecordingConn struct {
	driver.Conn
	ctx      context.Context
	queryErr error
	query    string
	args     []any
	rows     *recordingPageRows
}

func (c *queryRecordingConn) Query(ctx context.Context, query string, args ...any) (driver.Rows, error) {
	c.ctx, c.query, c.args = ctx, query, args
	if c.queryErr != nil {
		return nil, c.queryErr
	}
	return c.rows, nil
}

type recordingPageRows struct {
	driver.Rows
	fakePageRows
	closed bool
}

func (r *recordingPageRows) Next() bool             { return r.fakePageRows.Next() }
func (r *recordingPageRows) Scan(dest ...any) error { return r.fakePageRows.Scan(dest...) }
func (r *recordingPageRows) Err() error             { return r.fakePageRows.Err() }
func (r *recordingPageRows) Close() error           { r.closed = true; return nil }

func TestTopPagesBreaksCountTiesByPage(t *testing.T) {
	rows := &recordingPageRows{fakePageRows: fakePageRows{pages: []PageStat{{Page: "/a", Count: 2}, {Page: "/b", Count: 2}}}}
	conn := &queryRecordingConn{rows: rows}
	repo := NewAnalyticsRepository(&database.Database{CH: conn})

	pages, err := repo.GetTopPages(context.Background(), 7)
	if err != nil || !reflect.DeepEqual(pages, rows.pages) || !rows.closed {
		t.Fatalf("got pages %v, error %v, closed %v", pages, err, rows.closed)
	}
	query := strings.Join(strings.Fields(conn.query), " ")
	if !strings.Contains(query, "ORDER BY count(*) DESC, page ASC") || !reflect.DeepEqual(conn.args, []any{7}) {
		t.Fatalf("expected project-scoped query with a page tie-breaker; got %q and %v", query, conn.args)
	}
}

func TestTopPagesClosesRowsOnPartialResults(t *testing.T) {
	failure := errors.New("incomplete ClickHouse response")
	for _, tc := range []struct {
		name             string
		scanErr, rowsErr error
	}{
		{"scan failure", failure, nil},
		{"iteration failure after a row", nil, failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := &recordingPageRows{fakePageRows: fakePageRows{
				pages:   []PageStat{{Page: "/home", Count: 5}},
				scanErr: tc.scanErr, rowsErr: tc.rowsErr,
			}}
			repo := NewAnalyticsRepository(&database.Database{CH: &queryRecordingConn{rows: rows}})
			pages, err := repo.GetTopPages(context.Background(), 7)
			if pages != nil || !errors.Is(err, failure) || !rows.closed {
				t.Fatalf("got pages %v, error %v, closed %v", pages, err, rows.closed)
			}
		})
	}
}

type recordingCountRow struct {
	driver.Row
	count uint64
	err   error
}

func (r recordingCountRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*dest[0].(*uint64) = r.count
	return nil
}

type countRecordingConn struct {
	driver.Conn
	ctx   context.Context
	query string
	args  []any
	row   recordingCountRow
}

func (c *countRecordingConn) QueryRow(ctx context.Context, query string, args ...any) driver.Row {
	c.ctx, c.query, c.args = ctx, query, args
	return c.row
}

func TestAnalyticsRepositoryPreservesCancellationAndProjectScope(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	countConn := &countRecordingConn{row: recordingCountRow{err: context.Canceled}}
	repo := NewAnalyticsRepository(&database.Database{CH: countConn})
	count, err := repo.GetTotalEvents(ctx, 19)
	if count != 0 || !errors.Is(err, context.Canceled) || countConn.ctx != ctx {
		t.Fatalf("got %d, %v, context %v", count, err, countConn.ctx)
	}
	if !strings.Contains(countConn.query, "WHERE project_id = ?") || !reflect.DeepEqual(countConn.args, []any{19}) {
		t.Fatalf("count query must be project-scoped: %q %v", countConn.query, countConn.args)
	}

	pageConn := &queryRecordingConn{queryErr: context.Canceled}
	repo = NewAnalyticsRepository(&database.Database{CH: pageConn})
	pages, err := repo.GetTopPages(ctx, 19)
	if pages != nil || !errors.Is(err, context.Canceled) || pageConn.ctx != ctx {
		t.Fatalf("got %v, %v, context %v", pages, err, pageConn.ctx)
	}
	if !strings.Contains(pageConn.query, "WHERE project_id = ?") || !reflect.DeepEqual(pageConn.args, []any{19}) {
		t.Fatalf("page query must be project-scoped: %q %v", pageConn.query, pageConn.args)
	}
}
