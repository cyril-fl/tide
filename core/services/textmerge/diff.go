package textmerge

import "slices"

// span is a block of a line diff from a to b: a[a0:a1] and b[b0:b1], the same lines when same, else changed.
type span struct {
	a0, a1, b0, b1 int
	same           bool
}

// spans gives the line diff of a and b in order, same and changed blocks alternating, like diffComm of node-diff3.
func spans(a, b []string) []span {
	var out []span
	i, j := 0, 0
	for _, m := range append(lcs(a, b), [2]int{len(a), len(b)}) {
		if m[0] > i || m[1] > j {
			out = append(out, span{a0: i, a1: m[0], b0: j, b1: m[1]})
		}
		if m[0] < len(a) {
			if n := len(out); n > 0 && out[n-1].same {
				out[n-1].a1, out[n-1].b1 = m[0]+1, m[1]+1
			} else {
				out = append(out, span{a0: m[0], a1: m[0] + 1, b0: m[1], b1: m[1] + 1, same: true})
			}
		}
		i, j = m[0]+1, m[1]+1
	}
	return out
}

// differ finds a longest common subsequence by Myers' O(ND) diff, no table of N×M cells: notes can have thousands of
// lines. Its forward walk matches lines as early as node-diff3 does among equal choices; past greedyLimit edits the middle
// snake, in linear space, splits the texts first.
type differ struct {
	a, b  []int
	pairs [][2]int
}

// lcs gives the index pairs of the lines a and b have in common, in order.
func lcs(a, b []string) [][2]int {
	ids := map[string]int{}
	id := func(lines []string) []int {
		out := make([]int, len(lines))
		for i, line := range lines {
			if _, ok := ids[line]; !ok {
				ids[line] = len(ids)
			}
			out[i] = ids[line]
		}
		return out
	}
	d := &differ{a: id(a), b: id(b)}
	d.diff(0, len(a), 0, len(b))
	return d.pairs
}

// diff adds the pairs of a[a0:a1] and b[b0:b1].
func (d *differ) diff(a0, a1, b0, b1 int) {
	if d.greedy(a0, a1, b0, b1) {
		return
	}
	for a0 < a1 && b0 < b1 && d.a[a0] == d.b[b0] {
		d.pairs = append(d.pairs, [2]int{a0, b0})
		a0, b0 = a0+1, b0+1
	}
	suffix := 0
	for a1-suffix > a0 && b1-suffix > b0 && d.a[a1-suffix-1] == d.b[b1-suffix-1] {
		suffix++
	}
	a1, b1 = a1-suffix, b1-suffix
	if a0 < a1 && b0 < b1 {
		x, y := d.middle(a0, a1, b0, b1)
		d.diff(a0, x, b0, y)
		d.diff(x, a1, y, b1)
	}
	for i := range suffix {
		d.pairs = append(d.pairs, [2]int{a1 + i, b1 + i})
	}
}

// middle gives where the middle snake of a[a0:a1] and b[b0:b1] starts, to split the diff there. Both ends differ.
func (d *differ) middle(a0, a1, b0, b1 int) (int, int) {
	n, m := a1-a0, b1-b0
	limit := (n + m + 1) / 2
	off := limit
	forward, backward := make([]int, 2*limit+2), make([]int, 2*limit+2)
	for i := range forward {
		forward[i], backward[i] = -1, -1
	}
	forward[off+1], backward[off+1] = 0, 0
	delta := n - m
	odd := delta%2 != 0
	// Diagonals whose path left the box are skipped from then on (start and end trimmed), as diff-match-patch does.
	var fStart, fEnd, bStart, bEnd int
	for k := 0; k < limit; k++ {
		for diag := -k + fStart; diag <= k-fEnd; diag += 2 {
			x, y := d.reach(forward, off+diag, diag, k, a0, a1, b0, b1, false)
			switch other := off + delta - diag; {
			case x > n:
				fEnd += 2
			case y > m:
				fStart += 2
			case odd && reached(backward, other) && x >= n-backward[other]:
				return a0 + x, b0 + y
			}
		}
		for diag := -k + bStart; diag <= k-bEnd; diag += 2 {
			x, y := d.reach(backward, off+diag, diag, k, a0, a1, b0, b1, true)
			switch other := off + delta - diag; {
			case x > n:
				bEnd += 2
			case y > m:
				bStart += 2
			case !odd && reached(forward, other) && forward[other] >= n-x:
				return a0 + forward[other], b0 + forward[other] - (other - off)
			}
		}
	}
	return a1, b0 // no line in common: any split will do
}

// reach walks diagonal diag at step k and its snake, from the end of both texts when back: where it gets.
func (d *differ) reach(v []int, at, diag, k, a0, a1, b0, b1 int, back bool) (int, int) {
	n, m := a1-a0, b1-b0
	x := step(v, at, diag, k)
	y := x - diag
	for x < n && y < m && (!back && d.a[a0+x] == d.b[b0+y] || back && d.a[a1-x-1] == d.b[b1-y-1]) {
		x, y = x+1, y+1
	}
	v[at] = x
	return x, y
}

// reached tells whether the other direction's path got to that diagonal.
func reached(v []int, at int) bool { return at >= 0 && at < len(v) && v[at] != -1 }

// step gives how far along a diagonal the path reaches before its snake: from the diagonal above or below.
func step(v []int, at, diag, k int) int {
	if diag == -k || diag != k && v[at-1] < v[at+1] {
		return v[at+1]
	}
	return v[at-1] + 1
}

// greedyLimit bounds the edits greedy walks: its trace takes about greedyLimit² ints.
const greedyLimit = 1000

// greedy adds the pairs of a[a0:a1] and b[b0:b1] by Myers' forward walk, which matches lines as early as it can like
// node-diff3 does; false, adding nothing, past greedyLimit edits, the trace growing with their square.
func (d *differ) greedy(a0, a1, b0, b1 int) bool {
	n, m := a1-a0, b1-b0
	off := n + m + 1
	v := make([]int, 2*off+1)
	var trace [][]int
	for k := 0; k <= n+m && k <= greedyLimit; k++ {
		// trace[k] is v before step k, diagonals -k-1..k+1 at index diag+k+1.
		trace = append(trace, slices.Clone(v[off-k-1:off+k+2]))
		for diag := -k; diag <= k; diag += 2 {
			x := step(v, off+diag, diag, k)
			y := x - diag
			for x < n && y < m && d.a[a0+x] == d.b[b0+y] {
				x, y = x+1, y+1
			}
			v[off+diag] = x
			if x >= n && y >= m {
				d.backtrack(trace, a0, b0, x, y)
				return true
			}
		}
	}
	return false
}

// backtrack adds the pairs of the path greedy found, walking its trace back from (x, y).
func (d *differ) backtrack(trace [][]int, a0, b0, x, y int) {
	var pairs [][2]int
	for k := len(trace) - 1; k >= 0; k-- {
		px, py := 0, 0 // the start, for k = 0
		ex, ey := 0, 0
		if k > 0 {
			diag := x - y
			prev := diag - 1
			if diag == -k || diag != k && trace[k][diag+k] < trace[k][diag+k+2] {
				prev = diag + 1
			}
			px = trace[k][prev+k+1]
			py = px - prev
			ex, ey = px+1, py
			if prev == diag+1 {
				ex, ey = px, py+1
			}
		}
		for x > ex && y > ey {
			x, y = x-1, y-1
			pairs = append(pairs, [2]int{a0 + x, b0 + y})
		}
		x, y = px, py
	}
	slices.Reverse(pairs)
	d.pairs = append(d.pairs, pairs...)
}
