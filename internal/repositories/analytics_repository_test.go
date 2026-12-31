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
	query string
	args  []any
	rows  *recordingPageRows
}

func (c *queryRecordingConn) Query(_ context.Context, query string, args ...any) (driver.Rows, error) {
	c.query, c.args = query, args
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
