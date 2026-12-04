package measure

import "math"

// lpRow is one linear constraint of the form coeff·x op rhs, with x >= 0.
type lpRow struct {
	coeff []float64
	op    int // 0: <=, 1: >=, 2: =
	rhs   float64
}

const (
	lpLE = iota
	lpGE
	lpEQ
)

// solveLP minimizes c·x over x >= 0 subject to rows. It returns the optimal
// objective value and solution. ok is false when the problem is infeasible or
// unbounded. The tableau convention keeps the objective row as the equation
// z - c·x = 0 after canonical elimination: for minimization the entering
// column is the most positive objective-row coefficient (entries are the
// negatives of the reduced costs).
func solveLP(n int, rows []lpRow, c []float64) (value float64, x []float64, ok bool) {
	m := len(rows)
	if m == 0 {
		x = make([]float64, n)
		return 0, x, true
	}
	// Columns: n original variables, one slack/surplus per row, one
	// artificial per row, then the right-hand-side column.
	ncols := n + 2*m + 1
	rhsCol := n + 2*m
	t := make([][]float64, m+1)
	for i := range t {
		t[i] = make([]float64, ncols)
	}
	artCols := make([]int, m)
	for i, row := range rows {
		for j, v := range row.coeff {
			t[i][j] = v
		}
		slack := n + i
		switch row.op {
		case lpLE:
			t[i][slack] = 1
		case lpGE:
			t[i][slack] = -1
		}
		art := n + m + i
		t[i][art] = 1
		artCols[i] = art
		t[i][rhsCol] = row.rhs
	}
	obj := m
	basis := make([]int, m)
	copy(basis, artCols)

	eliminateBasic := func(row int) {
		for i := 0; i < m; i++ {
			a := t[row][basis[i]]
			if math.Abs(a) <= 1e-14 {
				continue
			}
			for j := 0; j < ncols; j++ {
				t[row][j] -= a * t[i][j]
			}
		}
	}
	pivotLoop := func() bool {
		for {
			ent := -1
			best := 1e-8
			for j := 0; j < n+m; j++ { // artificial columns never enter
				if t[obj][j] > best {
					best = t[obj][j]
					ent = j
				}
			}
			if ent == -1 {
				return true
			}
			leave := -1
			bestRatio := math.Inf(1)
			for i := 0; i < m; i++ {
				a := t[i][ent]
				if a <= 1e-11 {
					continue
				}
				r := t[i][rhsCol] / a
				if r < -1e-8 {
					continue
				}
				if r < bestRatio-1e-11 {
					bestRatio = r
					leave = i
				}
			}
			if leave == -1 {
				return false // unbounded
			}
			pv := t[leave][ent]
			for j := 0; j < ncols; j++ {
				t[leave][j] /= pv
			}
			for i := 0; i <= m; i++ {
				if i == leave {
					continue
				}
				f := t[i][ent]
				if math.Abs(f) <= 1e-15 {
					continue
				}
				for j := 0; j < ncols; j++ {
					t[i][j] -= f * t[leave][j]
				}
			}
			basis[leave] = ent
		}
	}

	// Phase I: minimize the sum of artificial variables.
	for _, ac := range artCols {
		t[obj][ac] = -1
	}
	eliminateBasic(obj)
	if !pivotLoop() {
		return 0, nil, false
	}
	if math.Abs(t[obj][rhsCol]) > 1e-6 {
		return 0, nil, false // no feasible curve
	}
	// Drive an artificial still basic at zero out of the basis.
	for i := 0; i < m; i++ {
		if basis[i] < n+m {
			continue
		}
		picked := -1
		for j := 0; j < n+m; j++ {
			if math.Abs(t[i][j]) > 1e-10 {
				picked = j
				break
			}
		}
		if picked == -1 {
			continue
		}
		pv := t[i][picked]
		for j := 0; j < ncols; j++ {
			t[i][j] /= pv
		}
		for r := 0; r <= m; r++ {
			if r == i {
				continue
			}
			f := t[r][picked]
			if math.Abs(f) <= 1e-15 {
				continue
			}
			for j := 0; j < ncols; j++ {
				t[r][j] -= f * t[i][j]
			}
		}
		basis[i] = picked
	}

	// Phase II: minimize c·x.
	for j := 0; j < ncols; j++ {
		t[obj][j] = 0
	}
	for j := 0; j < n; j++ {
		t[obj][j] = -c[j]
	}
	eliminateBasic(obj)
	if !pivotLoop() {
		return 0, nil, false
	}
	x = make([]float64, n)
	for i, bcol := range basis {
		if bcol < n {
			x[bcol] = math.Max(0, t[i][rhsCol])
		}
	}
	value = 0
	for j := 0; j < n; j++ {
		value += c[j] * x[j]
	}
	return value, x, true
}
