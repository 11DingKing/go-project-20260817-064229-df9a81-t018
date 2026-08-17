package report

import (
	"fmt"
	"strings"
)

// barChart renders a horizontal ASCII bar chart. values are clamped to [0, max]
// (or to the max value when max<=0) and each bar is scaled to `width` columns.
// Output is deterministic for identical inputs.
func barChart(title string, labels []string, values []float64, max float64, width int) string {
	var b strings.Builder
	b.WriteString(title + "\n")
	if len(labels) == 0 {
		b.WriteString("  (no data)\n")
		return b.String()
	}
	if max <= 0 {
		for _, v := range values {
			if v > max {
				max = v
			}
		}
	}
	if max <= 0 {
		for _, l := range labels {
			fmt.Fprintf(&b, "  %-10s |%s|\n", truncate(l, 10), strings.Repeat(" ", width))
		}
		b.WriteString("  (all values zero)\n")
		return b.String()
	}
	for i, l := range labels {
		v := values[i]
		if v < 0 {
			v = 0
		}
		if v > max {
			v = max
		}
		n := int((v / max) * float64(width))
		if n < 0 {
			n = 0
		}
		if n > width {
			n = width
		}
		bar := strings.Repeat("█", n) + strings.Repeat("·", width-n)
		fmt.Fprintf(&b, "  %-10s |%s| %s\n", truncate(l, 10), bar, formatNum(v))
	}
	return b.String()
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func formatNum(v float64) string {
	if v == float64(int64(v)) {
		return fmt.Sprintf("%d", int64(v))
	}
	return fmt.Sprintf("%.2f", v)
}
