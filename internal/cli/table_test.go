package cli

import (
	"bytes"
	"testing"
	"time"
)

// TestRenderTable_ByteIdenticalLayout verifies that renderTable reproduces
// the current two-space-gutter layout byte for byte (FR-010).
func TestRenderTable_ByteIdenticalLayout(t *testing.T) {
	tests := []struct {
		name    string
		headers []string
		rows    [][]string
		want    string
	}{
		{
			name:    "status layout",
			headers: []string{"NAME", "PID", "STATUS"},
			rows:    [][]string{{"api", "1234", "running"}},
			want: "NAME  PID   STATUS \n" +
				"----  ----  -------\n" +
				"api   1234  running\n",
		},
		{
			name:    "header only",
			headers: []string{"NAME", "PID"},
			want:    "NAME  PID\n----  ---\n",
		},
		{
			name:    "empty",
			headers: nil,
			want:    "",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var out bytes.Buffer

			renderTable(&out, testCase.headers, testCase.rows)

			if out.String() != testCase.want {
				t.Errorf("renderTable: got %q, want %q", out.String(), testCase.want)
			}
		})
	}
}

// TestRenderTable_RaggedRows verifies the ragged-row guard: rows shorter
// than the header are padded with empty cells, rows longer are truncated,
// and rendering never panics (FR-010, edge case 2).
func TestRenderTable_RaggedRows(t *testing.T) {
	tests := []struct {
		name    string
		headers []string
		rows    [][]string
		want    string
	}{
		{
			name:    "short row is padded",
			headers: []string{"NAME", "PID"},
			rows:    [][]string{{"api"}},
			want: "NAME  PID\n" +
				"----  ---\n" +
				"api      \n",
		},
		{
			name:    "long row is truncated",
			headers: []string{"NAME", "PID"},
			rows:    [][]string{{"api", "1234", "extra"}},
			want: "NAME  PID \n" +
				"----  ----\n" +
				"api   1234\n",
		},
		{
			name:    "empty row",
			headers: []string{"NAME", "PID"},
			rows:    [][]string{{}},
			want: "NAME  PID\n" +
				"----  ---\n" +
				"         \n",
		},
		{
			name:    "ragged rows do not widen the columns",
			headers: []string{"A", "B"},
			rows:    [][]string{{"x"}, {"y", "z"}, {"w"}},
			want: "A  B\n" +
				"-  -\n" +
				"x   \n" +
				"y  z\n" +
				"w   \n",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var out bytes.Buffer

			renderTable(&out, testCase.headers, testCase.rows)

			if out.String() != testCase.want {
				t.Errorf("renderTable: got %q, want %q", out.String(), testCase.want)
			}
		})
	}
}

// TestPrintTable_MatchesRenderTable verifies the compatibility shape keeps
// the header inside the rows, with byte-identical output.
func TestPrintTable_MatchesRenderTable(t *testing.T) {
	rows := [][]string{{"NAME", "PID"}, {"api", "1234"}}

	var printOut, renderOut bytes.Buffer
	PrintTable(&printOut, rows)
	renderTable(&renderOut, rows[0], rows[1:])

	if printOut.String() != renderOut.String() {
		t.Errorf("PrintTable: got %q, want %q", printOut.String(), renderOut.String())
	}
}

// TestPrintTable_NonASCIINames verifies that column widths count runes, so
// non-ASCII names align correctly (same behavior as the current table).
func TestPrintTable_NonASCIINames(t *testing.T) {
	var out bytes.Buffer
	PrintTable(&out, [][]string{{"NAME", "PID"}, {"слово", "1234"}})

	want := "NAME   PID \n" +
		"-----  ----\n" +
		"слово  1234\n"

	if out.String() != want {
		t.Errorf("PrintTable: got %q, want %q", out.String(), want)
	}
}

// TestPrintTable_Empty verifies that an empty table renders nothing.
func TestPrintTable_Empty(t *testing.T) {
	var out bytes.Buffer
	PrintTable(&out, nil)

	if out.Len() != 0 {
		t.Errorf("PrintTable: expected no output, got %q", out.String())
	}
}

// TestColumnWidths verifies the column width computation.
func TestColumnWidths(t *testing.T) {
	widths := ColumnWidths([][]string{{"NAME", "PID"}, {"sleeper", "1234"}})

	want := []int{7, 4}
	if len(widths) != len(want) {
		t.Fatalf("ColumnWidths: got %v, want %v", widths, want)
	}
	for i := range want {
		if widths[i] != want[i] {
			t.Errorf("ColumnWidths[%d]: got %d, want %d", i, widths[i], want[i])
		}
	}
}

// TestColumnWidths_RaggedRows verifies the guard: cells beyond the first
// row's length are ignored instead of panicking.
func TestColumnWidths_RaggedRows(t *testing.T) {
	widths := ColumnWidths([][]string{{"A"}, {"bb", "c"}})

	want := []int{2}
	if len(widths) != len(want) || widths[0] != want[0] {
		t.Errorf("ColumnWidths: got %v, want %v", widths, want)
	}
}

// TestFormatSecondsAndBool verifies the formatting of the table cells.
func TestFormatSecondsAndBool(t *testing.T) {
	if got := FormatSeconds(0); got != "-" {
		t.Errorf("FormatSeconds(0): got %q, want %q", got, "-")
	}
	if got := FormatSeconds(1500 * time.Millisecond); got != "1.5" {
		t.Errorf("FormatSeconds(1.5s): got %q, want %q", got, "1.5")
	}
	if got := FormatBool(true); got != "true" {
		t.Errorf("FormatBool(true): got %q, want %q", got, "true")
	}
	if got := FormatBool(false); got != "false" {
		t.Errorf("FormatBool(false): got %q, want %q", got, "false")
	}
}

// TestCommandTableLayout verifies the list command table layout end to
// end: the header, the separator and the padded row.
func TestCommandTableLayout(t *testing.T) {
	var out bytes.Buffer
	printCommandTable(&out, []commandRow{
		{name: "api", cmd: "serve", args: "-p 80", delay: "0.5", timeout: "-", dependsOn: "db", detach: "true", shell: "false", health: "-"},
	})

	got := out.String()
	want := "NAME  CMD    ARGS   DELAY  TIMEOUT  DEPENDS_ON  DETACH  SHELL  HEALTH_CHECK\n" +
		"----  -----  -----  -----  -------  ----------  ------  -----  ------------\n" +
		"api   serve  -p 80  0.5    -        db          true    false  -           \n"

	if got != want {
		t.Errorf("printCommandTable: got %q, want %q", got, want)
	}
}
