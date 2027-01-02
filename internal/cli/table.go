package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// renderTable renders a text table to out: the header row, a dash
// separator and then the data rows, with columns padded to the widest cell
// and separated by two spaces. Rows with fewer columns than the header are
// padded with empty cells, and rows with more columns are truncated to the
// header length, so a ragged row never panics (FR-010).
func renderTable(out io.Writer, headers []string, rows [][]string) {
	if len(headers) == 0 {
		return
	}

	table := make([][]string, 0, len(rows)+1)
	table = append(table, headers)
	table = append(table, rows...)

	widths := ColumnWidths(table)
	renderRow(out, widths, headers)
	printTableSeparator(out, widths)
	for _, row := range rows {
		renderRow(out, widths, row)
	}
}

// renderRow renders one padded row. Cells beyond the computed column
// widths are dropped and missing cells render empty.
func renderRow(out io.Writer, widths []int, row []string) {
	for column := range widths {
		cell := ""
		if column < len(row) {
			cell = row[column]
		}
		if column > 0 {
			_, _ = fmt.Fprint(out, "  ")
		}
		_, _ = fmt.Fprint(out, cell)
		if pad := widths[column] - utf8.RuneCountInString(cell); pad > 0 {
			_, _ = fmt.Fprint(out, strings.Repeat(" ", pad))
		}
	}
	_, _ = fmt.Fprint(out, "\n")
}

// PrintTable prints a text table with the given rows, where the first row
// is the header. It is the compatibility shape of renderTable for callers
// that carry the header inside the rows.
func PrintTable(out io.Writer, rows [][]string) {
	if len(rows) == 0 {
		return
	}

	renderTable(out, rows[0], rows[1:])
}

// FormatSeconds formats a duration as seconds, or "-" when it is zero.
func FormatSeconds(d time.Duration) string {
	if d == 0 {
		return "-"
	}

	return strconv.FormatFloat(d.Seconds(), 'f', -1, 64)
}

// FormatBool formats a boolean as the string true or false.
func FormatBool(b bool) string {
	if b {
		return "true"
	}

	return "false"
}

// ColumnWidths returns the widest cell width for each column, sized to the
// first row. Cells beyond the first row's length are ignored, so a ragged
// row never panics.
func ColumnWidths(rows [][]string) []int {
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, cell := range row {
			if i >= len(widths) {
				break
			}
			if utf8.RuneCountInString(cell) > widths[i] {
				widths[i] = utf8.RuneCountInString(cell)
			}
		}
	}

	return widths
}

// printTableSeparator prints a row of dashes matching the column widths.
func printTableSeparator(out io.Writer, widths []int) {
	for j, width := range widths {
		if j > 0 {
			_, _ = fmt.Fprint(out, "  ")
		}
		_, _ = fmt.Fprint(out, strings.Repeat("-", width))
	}
	_, _ = fmt.Fprint(out, "\n")
}
