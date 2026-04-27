package progress

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type groupStats struct {
	total       int
	done        int
	success     int
	errors      int
	latencySum  int64
	tokensIn    int64
	tokensOut   int64
	costUSD     float64
	priceIn     float64
	priceOut    float64
	concurrency int
}

type Stats struct {
	mu        sync.Mutex
	label     string
	startTime time.Time
	groups    map[string]*groupStats
}

func New(label string) *Stats {
	return &Stats{
		label:     label,
		startTime: time.Now(),
		groups:    map[string]*groupStats{},
	}
}

func (s *Stats) SetGroup(group string, total, concurrency int, priceInPerMtok, priceOutPerMtok float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.groups[group]
	if !ok {
		g = &groupStats{}
		s.groups[group] = g
	}
	g.total = total
	g.concurrency = concurrency
	g.priceIn = priceInPerMtok
	g.priceOut = priceOutPerMtok
}

func (s *Stats) Record(group string, latencyMs int64, tokensIn, tokensOut int, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, exists := s.groups[group]
	if !exists {
		g = &groupStats{}
		s.groups[group] = g
	}
	g.done++
	if ok {
		g.success++
	} else {
		g.errors++
	}
	g.latencySum += latencyMs
	g.tokensIn += int64(tokensIn)
	g.tokensOut += int64(tokensOut)
	g.costUSD += (float64(tokensIn)*g.priceIn + float64(tokensOut)*g.priceOut) / 1_000_000
}

func (s *Stats) Tick(interval time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			s.Print()
			return
		case <-t.C:
			s.Print()
		}
	}
}

func (s *Stats) Print() {
	s.mu.Lock()
	defer s.mu.Unlock()

	elapsed := time.Since(s.startTime)

	names := make([]string, 0, len(s.groups))
	for n := range s.groups {
		names = append(names, n)
	}
	sort.Strings(names)

	type row struct {
		name      string
		done      int
		total     int
		avgMs     int64
		eta       time.Duration
		errors    int
		tokensIn  int64
		tokensOut int64
		costUSD   float64
		priced    bool
	}
	rows := make([]row, 0, len(names))
	var totalDone, totalExpected int
	var totalCost float64
	var totalIn, totalOut int64
	var maxETA time.Duration

	for _, n := range names {
		g := s.groups[n]
		totalDone += g.done
		totalExpected += g.total
		totalCost += g.costUSD
		totalIn += g.tokensIn
		totalOut += g.tokensOut

		var avg int64
		var eta time.Duration
		if g.done > 0 {
			avg = g.latencySum / int64(g.done)
		}
		remaining := g.total - g.done
		if remaining > 0 && avg > 0 {
			c := g.concurrency
			if c < 1 {
				c = 1
			}
			batches := (remaining + c - 1) / c
			eta = time.Duration(int64(batches)*avg) * time.Millisecond
		}
		if eta > maxETA {
			maxETA = eta
		}
		rows = append(rows, row{
			name: n, done: g.done, total: g.total, avgMs: avg, eta: eta,
			errors: g.errors, tokensIn: g.tokensIn, tokensOut: g.tokensOut,
			costUSD: g.costUSD, priced: g.priceIn > 0 || g.priceOut > 0,
		})
	}

	fmt.Println()
	fmt.Println("══════════════════════════════════════════════════════════════════════════════")
	fmt.Printf("  %s  •  elapsed %s  •  ETA %s  •  %d/%d (%d%%)  •  %s\n",
		s.label, fmtDur(elapsed), fmtDur(maxETA),
		totalDone, totalExpected, pct(totalDone, totalExpected),
		fmtCost(totalCost),
	)
	fmt.Println("──────────────────────────────────────────────────────────────────────────────")
	for _, r := range rows {
		bar := makeBar(r.done, r.total, 22)
		avgS := float64(r.avgMs) / 1000
		errs := ""
		if r.errors > 0 {
			errs = fmt.Sprintf(" err %d", r.errors)
		}
		costStr := "free"
		if r.priced {
			costStr = fmt.Sprintf("$%.3f", r.costUSD)
		}
		fmt.Printf("  %-22s %s %3d/%-3d  %5.1fs  %5.1fk in / %5.1fk out  %s%s\n",
			r.name, bar, r.done, r.total, avgS,
			float64(r.tokensIn)/1000, float64(r.tokensOut)/1000,
			costStr, errs,
		)
	}
	fmt.Println("──────────────────────────────────────────────────────────────────────────────")
	fmt.Printf("  total tokens: %.1fk in / %.1fk out  •  cost: %s\n",
		float64(totalIn)/1000, float64(totalOut)/1000, fmtCost(totalCost))
	fmt.Println("══════════════════════════════════════════════════════════════════════════════")
	fmt.Println()
}

func makeBar(done, total, width int) string {
	if total == 0 {
		return "[" + strings.Repeat("░", width) + "]"
	}
	filled := done * width / total
	if filled > width {
		filled = width
	}
	return "[" + strings.Repeat("█", filled) + strings.Repeat("░", width-filled) + "]"
}

func pct(done, total int) int {
	if total == 0 {
		return 0
	}
	return 100 * done / total
}

func fmtCost(c float64) string {
	if c == 0 {
		return "free"
	}
	if c < 0.01 {
		return fmt.Sprintf("$%.4f", c)
	}
	return fmt.Sprintf("$%.3f", c)
}

func fmtDur(d time.Duration) string {
	if d <= 0 {
		return "—"
	}
	s := int(d.Seconds())
	h := s / 3600
	m := (s % 3600) / 60
	sec := s % 60
	if h > 0 {
		return fmt.Sprintf("%dh%02dm%02ds", h, m, sec)
	}
	if m > 0 {
		return fmt.Sprintf("%dm%02ds", m, sec)
	}
	return fmt.Sprintf("%ds", sec)
}
