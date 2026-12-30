// Copyright 2016 The Cockroach Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
// implied. See the License for the specific language governing
// permissions and limitations under the License.

package apd

import (
	"encoding/json"
	"fmt"
	"math"
	"math/bits"
	"strings"
	"testing"
	"unsafe"
)

var (
	testCtx = &BaseContext
)

func (d *Decimal) GoString() string {
	return fmt.Sprintf(`{Coeff: %s, Exponent: %d, Negative: %v, Form: %s}`, d.Coeff.String(), d.Exponent, d.Negative, d.Form)
}

// testExponentError skips t if err was caused by an exponent being outside
// of the package's supported exponent range. Since the exponent is so large,
// we don't support those tests yet (i.e., it's an expected failure, so we
// skip it).
func testExponentError(t *testing.T, err error) {
	if err == nil {
		return
	}
	if err.Error() == errExponentOutOfRangeStr {
		t.Skip(err)
	}
}

func newDecimal(t *testing.T, c *Context, s string) *Decimal {
	d, _, err := c.NewFromString(s)
	testExponentError(t, err)
	if err != nil {
		t.Fatalf("%s: %+v", s, err)
	}
	return d
}

func TestNewWithBigInt(t *testing.T) {
	tests := []string{
		"0",
		"1",
		"-1",
	}
	for _, tc := range tests {
		t.Run(tc, func(t *testing.T) {
			expect, _, err := new(Decimal).SetString(tc)
			if err != nil {
				t.Fatal(err)
			}
			b, ok := new(BigInt).SetString(tc, 10)
			if !ok {
				t.Fatal("bad bigint")
			}
			d := NewWithBigInt(b, 0)
			if d.Coeff.Sign() < 0 {
				t.Fatal("unexpected negative coeff")
			}
			// Verify that changing b doesn't change d.
			b.Set(NewBigInt(1234))
			if d.CmpTotal(expect) != 0 {
				t.Fatalf("expected %s, got %s", expect, d)
			}
		})
	}
}

func TestUpscale(t *testing.T) {
	tests := []struct {
		x, y *Decimal
		a, b *BigInt
		s    int32
	}{
		{x: New(1, 0), y: New(100, -1), a: NewBigInt(10), b: NewBigInt(100), s: -1},
		{x: New(1, 0), y: New(10, -1), a: NewBigInt(10), b: NewBigInt(10), s: -1},
		{x: New(1, 0), y: New(10, 0), a: NewBigInt(1), b: NewBigInt(10), s: 0},
		{x: New(1, 1), y: New(1, 0), a: NewBigInt(10), b: NewBigInt(1), s: 0},
		{x: New(10, -2), y: New(1, -1), a: NewBigInt(10), b: NewBigInt(10), s: -2},
		{x: New(1, -2), y: New(100, 1), a: NewBigInt(1), b: NewBigInt(100000), s: -2},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("%s, %s", tc.x, tc.y), func(t *testing.T) {
			a, b, s, err := upscale(tc.x, tc.y, new(BigInt))
			if err != nil {
				t.Fatal(err)
			}
			if a.Cmp(tc.a) != 0 {
				t.Errorf("a: expected %s, got %s", tc.a, a)
			}
			if b.Cmp(tc.b) != 0 {
				t.Errorf("b: expected %s, got %s", tc.b, b)
			}
			if s != tc.s {
				t.Errorf("s: expected %d, got %d", tc.s, s)
			}
		})
	}
}

func TestAdd(t *testing.T) {
	tests := []struct {
		x, y string
		r    string
	}{
		{x: "1", y: "10", r: "11"},
		{x: "1", y: "1e1", r: "11"},
		{x: "1e1", y: "1", r: "11"},
		{x: ".1e1", y: "100e-1", r: "11.0"},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("%s, %s", tc.x, tc.y), func(t *testing.T) {
			x := newDecimal(t, testCtx, tc.x)
			y := newDecimal(t, testCtx, tc.y)
			d := new(Decimal)
			_, err := testCtx.Add(d, x, y)
			if err != nil {
				t.Fatal(err)
			}
			s := d.String()
			if s != tc.r {
				t.Fatalf("expected: %s, got: %s", tc.r, s)
			}
		})
	}
}

func TestCmp(t *testing.T) {
	tests := []struct {
		x, y string
		c    int
	}{
		{x: "1", y: "10", c: -1},
		{x: "1", y: "1e1", c: -1},
		{x: "1e1", y: "1", c: 1},
		{x: ".1e1", y: "100e-1", c: -1},

		{x: ".1e1", y: "100e-2", c: 0},
		{x: "1", y: ".1e1", c: 0},
		{x: "1", y: "1", c: 0},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("%s, %s", tc.x, tc.y), func(t *testing.T) {
			x := newDecimal(t, testCtx, tc.x)
			y := newDecimal(t, testCtx, tc.y)
			c := x.Cmp(y)
			if c != tc.c {
				t.Fatalf("expected: %d, got: %d", tc.c, c)
			}
		})
	}
}

func TestModf(t *testing.T) {
	tests := []struct {
		x string
		i string
		f string
	}{
		{x: "1", i: "1", f: "0"},
		{x: "1.0", i: "1", f: "0.0"},
		{x: "1.0e1", i: "10", f: "0"},
		{x: "1.0e2", i: "1.0E+2", f: "0"},
		{x: "1.0e-1", i: "0", f: "0.10"},
		{x: "1.0e-2", i: "0", f: "0.010"},
		{x: "1.1", i: "1", f: "0.1"},
		{x: "1234.56", i: "1234", f: "0.56"},
		{x: "1234.56e2", i: "123456", f: "0"},
		{x: "1234.56e4", i: "1.23456E+7", f: "0"},
		{x: "1234.56e-2", i: "12", f: "0.3456"},
		{x: "1234.56e-4", i: "0", f: "0.123456"},
		{x: "1234.56e-6", i: "0", f: "0.00123456"},
		{x: "123456e-8", i: "0", f: "0.00123456"},
		{x: ".123456e8", i: "1.23456E+7", f: "0"},

		{x: "-1", i: "-1", f: "-0"},
		{x: "-1.0", i: "-1", f: "-0.0"},
		{x: "-1.0e1", i: "-10", f: "-0"},
		{x: "-1.0e2", i: "-1.0E+2", f: "-0"},
		{x: "-1.0e-1", i: "-0", f: "-0.10"},
		{x: "-1.0e-2", i: "-0", f: "-0.010"},
		{x: "-1.1", i: "-1", f: "-0.1"},
		{x: "-1234.56", i: "-1234", f: "-0.56"},
		{x: "-1234.56e2", i: "-123456", f: "-0"},
		{x: "-1234.56e4", i: "-1.23456E+7", f: "-0"},
		{x: "-1234.56e-2", i: "-12", f: "-0.3456"},
		{x: "-1234.56e-4", i: "-0", f: "-0.123456"},
		{x: "-1234.56e-6", i: "-0", f: "-0.00123456"},
		{x: "-123456e-8", i: "-0", f: "-0.00123456"},
		{x: "-.123456e8", i: "-1.23456E+7", f: "-0"},
	}
	for _, tc := range tests {
		t.Run(tc.x, func(t *testing.T) {
			x := newDecimal(t, testCtx, tc.x)
			integ, frac := new(Decimal), new(Decimal)
			x.Modf(integ, frac)
			if tc.i != integ.String() {
				t.Fatalf("integ: expected: %s, got: %s", tc.i, integ)
			}
			if tc.f != frac.String() {
				t.Fatalf("frac: expected: %s, got: %s", tc.f, frac)
			}
			a := new(Decimal)
			if _, err := testCtx.Add(a, integ, frac); err != nil {
				t.Fatal(err)
			}
			if a.Cmp(x) != 0 {
				t.Fatalf("%s != %s", a, x)
			}
			if integ.Exponent < 0 {
				t.Fatal(integ.Exponent)
			}
			if frac.Exponent > 0 {
				t.Fatal(frac.Exponent)
			}

			integ2, frac2 := new(Decimal), new(Decimal)
			x.Modf(integ2, nil)
			x.Modf(nil, frac2)
			if integ.CmpTotal(integ2) != 0 {
				t.Fatalf("got %s, expected %s", integ2, integ)
			}
			if frac.CmpTotal(frac2) != 0 {
				t.Fatalf("got %s, expected %s", frac2, frac)
			}

			integ3, frac3 := new(Decimal).Set(x), new(Decimal)
			integ3.Modf(integ3, frac3)
			if integ.CmpTotal(integ3) != 0 || frac.CmpTotal(frac3) != 0 {
				t.Fatalf("integ aliased: got %s, %s, expected %s, %s", integ3, frac3, integ, frac)
			}
			integ4, frac4 := new(Decimal), new(Decimal).Set(x)
			frac4.Modf(integ4, frac4)
			if integ.CmpTotal(integ4) != 0 || frac.CmpTotal(frac4) != 0 {
				t.Fatalf("frac aliased: got %s, %s, expected %s, %s", integ4, frac4, integ, frac)
			}
			x5 := new(Decimal).Set(x)
			x5.Modf(x5, nil)
			if integ.CmpTotal(x5) != 0 {
				t.Fatalf("integ aliased, frac nil: got %s, expected %s", x5, integ)
			}
			x6 := new(Decimal).Set(x)
			x6.Modf(nil, x6)
			if frac.CmpTotal(x6) != 0 {
				t.Fatalf("frac aliased, integ nil: got %s, expected %s", x6, frac)
			}
		})
	}

	// Ensure we don't panic on both nil.
	a := new(Decimal)
	a.Modf(nil, nil)
}

func TestModfResetsNonFiniteDestination(t *testing.T) {
	// Regression test: Modf into a destination that previously held Infinity
	// or NaN must reset Form.
	x := New(15, -1) // 1.5
	integ, frac := New(0, 0), New(0, 0)
	if _, _, err := integ.SetString("Inf"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := frac.SetString("NaN"); err != nil {
		t.Fatal(err)
	}
	x.Modf(integ, frac)
	if integ.Form != Finite || integ.Cmp(New(1, 0)) != 0 {
		t.Fatalf("integ = %s (form %v), want 1", integ, integ.Form)
	}
	if frac.Form != Finite || frac.Cmp(New(5, -1)) != 0 {
		t.Fatalf("frac = %s (form %v), want 0.5", frac, frac.Form)
	}

	tiny := New(1, -5) // 0.00001
	out := New(0, 0)
	if _, _, err := out.SetString("Inf"); err != nil {
		t.Fatal(err)
	}
	tiny.Modf(out, nil)
	if out.Form != Finite || out.Cmp(New(0, 0)) != 0 {
		t.Fatalf("integ = %s (form %v), want 0", out, out.Form)
	}

	whole := New(2, 1) // 20
	part := New(0, 0)
	if _, _, err := part.SetString("NaN"); err != nil {
		t.Fatal(err)
	}
	whole.Modf(nil, part)
	if part.Form != Finite || part.Cmp(New(0, 0)) != 0 {
		t.Fatalf("frac = %s (form %v), want 0", part, part.Form)
	}
}

func TestInt64(t *testing.T) {
	tests := []struct {
		x   string
		i   int64
		err bool
	}{
		{x: "0.12e1", err: true},
		{x: "0.1e1", i: 1},
		{x: "10", i: 10},
		{x: "12.3e3", i: 12300},
		{x: "1e-1", err: true},
		{x: "1e2", i: 100},
		{x: "1", i: 1},
		{x: "NaN", err: true},
		{x: "Inf", err: true},
		{x: "9223372036854775807", i: 9223372036854775807},
		{x: "-9223372036854775808", i: -9223372036854775808},
		{x: "9223372036854775808", err: true},
	}
	for _, tc := range tests {
		t.Run(tc.x, func(t *testing.T) {
			x := newDecimal(t, testCtx, tc.x)
			i, err := x.Int64()
			hasErr := err != nil
			if tc.err != hasErr {
				t.Fatalf("expected error: %v, got error: %v", tc.err, err)
			}
			if hasErr {
				return
			}
			if i != tc.i {
				t.Fatalf("expected: %v, got %v", tc.i, i)
			}
		})
	}
}

func TestQuoErr(t *testing.T) {
	tests := []struct {
		x, y string
		p    uint32
		err  string
	}{
		{x: "1", y: "1", p: 0, err: errZeroPrecisionStr},
		{x: "1", y: "0", p: 1, err: "division by zero"},
	}
	for _, tc := range tests {
		c := testCtx.WithPrecision(tc.p)
		x := newDecimal(t, testCtx, tc.x)
		y := newDecimal(t, testCtx, tc.y)
		d := new(Decimal)
		_, err := c.Quo(d, x, y)
		if err == nil {
			t.Fatal("expected error")
		}
		if err.Error() != tc.err {
			t.Fatalf("expected %s, got %s", tc.err, err)
		}
	}
}

// TestQuoExponent checks that an inexact quotient keeps Precision digits, and
// that an exact one does too unless IdealExponent is set, when it takes the
// ideal exponent or the closest one within the precision.
func TestQuoExponent(t *testing.T) {
	tests := []struct {
		ideal      bool
		p          uint32
		x, y, want string
		res        Condition
	}{
		{false, 9, "999999999.5", "1", "1.00000000E+9", Inexact | Rounded},
		{false, 6, "999999999", "1", "1.00000E+9", Inexact | Rounded},
		{false, 9, "6.00", "3", "2.00000000", 0},
		{false, 9, "1", "4", "0.250000000", 0},
		{false, 9, "1000000", "1E+4", "100.000000", 0},
		{false, 9, "1000000000000", "1", "1.00000000E+12", 0},
		{false, 9, "-6.00", "3", "-2.00000000", 0},
		{false, 9, "0.00", "3", "0.00", 0},
		{false, 1, "10", "1", "1E+1", 0},
		{false, 3, "1E-1000", "1", "1.0E-1000", Subnormal | Rounded},
		{true, 9, "999999999.5", "1", "1.00000000E+9", Inexact | Rounded},
		{true, 6, "999999999", "1", "1.00000E+9", Inexact | Rounded},
		{true, 34, "6.00", "3", "2.00", 0},
		{true, 34, "1", "4", "0.25", 0},
		{true, 34, "1000000", "1E+4", "100.0000", 0},
		{true, 9, "1000000000000", "1", "1.00000000E+12", Rounded},
		{true, 34, "25E+2", "1E+3", "2.5", 0},
		{true, 2, "1", "8", "0.13", Inexact | Rounded},
		{true, 34, "-6.00", "3", "-2.00", 0},
		{true, 34, "1", "-4", "-0.25", 0},
		{true, 34, "-6.00", "-3", "2.00", 0},
		{true, 34, "0.00", "3", "0.00", 0},
		{true, 34, "0", "-3", "-0", 0},
		{true, 1, "10", "1", "1E+1", Rounded},
		{true, 3, "1E-1000", "1", "1E-1000", Subnormal},
	}
	for _, tc := range tests {
		x := newDecimal(t, testCtx, tc.x)
		y := newDecimal(t, testCtx, tc.y)
		d := new(Decimal)
		c := &Context{Precision: tc.p, MaxExponent: 999, MinExponent: -999, IdealExponent: tc.ideal}
		res, err := c.Quo(d, x, y)
		if got := d.String(); got != tc.want || res != tc.res || err != nil {
			t.Errorf("%s/%s at precision %d, ideal exponent %t: got %s (%s), %v; expected %s (%s)",
				tc.x, tc.y, tc.p, tc.ideal, got, res, err, tc.want, tc.res)
		}
	}
}

// TestTrimZeros checks that trimZeros removes no more than limit zeros, for
// coefficients that fit in a uint64 and larger ones, including those with more
// trailing binary zeros than decimal ones.
func TestTrimZeros(t *testing.T) {
	for _, digits := range []string{"7", "1024", "1180591620717411303424", "10000000000000000000000001"} {
		for _, zeros := range []int64{0, 1, 3, 4, 19, 40, 1000} {
			for _, limit := range []int64{0, 1, 3, 13, 39, 40, 999, math.MaxInt64} {
				b, _ := new(BigInt).SetString(digits+strings.Repeat("0", int(zeros)), 10)
				want := zeros
				if limit < want {
					want = limit
				}
				wantCoeff := digits + strings.Repeat("0", int(zeros-want))
				if got := trimZeros(b, limit); got != want || b.String() != wantCoeff {
					t.Errorf("%se%d with limit %d: removed %d, left %s; expected %d, %s",
						digits, zeros, limit, got, b, want, wantCoeff)
				}
			}
		}
	}
}

// TestPowIdealExponent checks that Pow follows IdealExponent when a negative
// integer exponent makes it divide.
func TestPowIdealExponent(t *testing.T) {
	for ideal, want := range map[bool]string{false: "0.125000000", true: "0.125"} {
		c := BaseContext.WithPrecision(9)
		c.IdealExponent = ideal
		d := new(Decimal)
		_, err := c.Pow(d, New(2, 0), New(-3, 0))
		if got := d.String(); got != want || err != nil {
			t.Errorf("ideal exponent %t: got %s, %v; expected %s", ideal, got, err, want)
		}
	}
}

// TestExpDigits checks that Exp keeps Precision digits with IdealExponent, even
// when its series is short and exact.
func TestExpDigits(t *testing.T) {
	tests := []struct {
		p       uint32
		x, want string
	}{
		{34, "6.4E-25", "1.000000000000000000000000640000000"},
		{34, "1.25E-30", "1.000000000000000000000000000001250"},
		{29, "5E-21", "1.0000000000000000000050000000"},
	}
	for _, tc := range tests {
		x := newDecimal(t, testCtx, tc.x)
		d := new(Decimal)
		c := BaseContext.WithPrecision(tc.p)
		c.IdealExponent = true
		_, err := c.Exp(d, x)
		if got := d.String(); got != tc.want || err != nil {
			t.Errorf("exp(%s) at precision %d: got %s, %v; expected %s",
				tc.x, tc.p, got, err, tc.want)
		}
	}
}

// TestExpOverflow checks that Exp reports only the conditions of an overflow.
func TestExpOverflow(t *testing.T) {
	c := &Context{Precision: 34, MaxExponent: 6, MinExponent: -6, IdealExponent: true}
	d := new(Decimal)
	res, err := c.Exp(d, New(50, 0))
	if want := Overflow | Inexact | Rounded; d.Form != Infinite || res != want || err != nil {
		t.Errorf("got %s (%s), %v; expected Infinity (%s)", d, res, err, want)
	}
}

// TestExpSeriesErr verifies that an error raised while Exp sums its series is
// returned to the caller instead of being dropped.
func TestExpSeriesErr(t *testing.T) {
	// With MinExponent -20, the term 1E-20/2 in the series is subnormal and
	// trips the Subnormal trap.
	c := Context{
		Precision:   30,
		MaxExponent: 20,
		MinExponent: -20,
		Traps:       DefaultTraps,
	}
	x := New(1, -20)
	d := New(42, 0)
	_, err := c.Exp(d, x)
	if err == nil {
		if expected := "1.00000000000000000001000000000"; d.String() != expected {
			t.Fatalf("expected %s or an error, got %s with no error", expected, d)
		}
	} else if !strings.Contains(err.Error(), "subnormal") {
		t.Fatalf("expected a subnormal error, got %v", err)
	}

	// The series of any x other than 0 is inexact.
	c = *BaseContext.WithPrecision(30)
	c.Traps |= Inexact
	if _, err := c.Exp(d, New(1, 0)); err == nil || !strings.Contains(err.Error(), "inexact") {
		t.Fatalf("expected an inexact error, got %v", err)
	}
}

func TestConditionString(t *testing.T) {
	tests := map[Condition]string{
		Overflow:             "overflow",
		Overflow | Underflow: "overflow, underflow",
		Subnormal | Inexact:  "inexact, subnormal",
	}
	for c, s := range tests {
		t.Run(s, func(t *testing.T) {
			cs := c.String()
			if cs != s {
				t.Errorf("expected %s; got %s", s, cs)
			}
		})
	}
}

func TestFloat64(t *testing.T) {
	tests := []float64{
		0,
		1,
		-1,
		math.MaxFloat32,
		math.SmallestNonzeroFloat32,
		math.MaxFloat64,
		math.SmallestNonzeroFloat64,
	}

	for _, tc := range tests {
		t.Run(fmt.Sprint(tc), func(t *testing.T) {
			d := new(Decimal)
			d.SetFloat64(tc)
			f, err := d.Float64()
			if err != nil {
				t.Fatal(err)
			}
			if tc != f {
				t.Fatalf("expected %v, got %v", tc, f)
			}
		})
	}
}

func TestCeil(t *testing.T) {
	tests := map[float64]int64{
		0:     0,
		-0.1:  0,
		0.1:   1,
		-0.01: 0,
		0.01:  1,
		-0.9:  0,
		0.9:   1,
		-1:    -1,
		1:     1,
		-1.1:  -1,
		1.1:   2,
	}

	for f, r := range tests {
		t.Run(fmt.Sprint(f), func(t *testing.T) {
			d, err := new(Decimal).SetFloat64(f)
			if err != nil {
				t.Fatal(err)
			}
			sep := new(Decimal)
			_, err = testCtx.Ceil(sep, d)
			if err != nil {
				t.Fatal(err)
			}
			_, err = testCtx.Ceil(d, d)
			if err != nil {
				t.Fatal(err)
			}
			i, err := d.Int64()
			if err != nil {
				t.Fatal(err)
			}
			if i != r {
				t.Fatalf("got %v, expected %v", i, r)
			}
			if sep.CmpTotal(d) != 0 {
				t.Fatalf("aliased: got %s, expected %s", d, sep)
			}
		})
	}
}

func TestFloor(t *testing.T) {
	tests := map[float64]int64{
		0:     0,
		-0.1:  -1,
		0.1:   0,
		-0.01: -1,
		0.01:  0,
		-0.9:  -1,
		0.9:   0,
		-1:    -1,
		1:     1,
		-1.1:  -2,
		1.1:   1,
	}

	for f, r := range tests {
		t.Run(fmt.Sprint(f), func(t *testing.T) {
			d, err := new(Decimal).SetFloat64(f)
			if err != nil {
				t.Fatal(err)
			}
			sep := new(Decimal)
			_, err = testCtx.Floor(sep, d)
			if err != nil {
				t.Fatal(err)
			}
			_, err = testCtx.Floor(d, d)
			if err != nil {
				t.Fatal(err)
			}
			i, err := d.Int64()
			if err != nil {
				t.Fatal(err)
			}
			if i != r {
				t.Fatalf("got %v, expected %v", i, r)
			}
			if sep.CmpTotal(d) != 0 {
				t.Fatalf("aliased: got %s, expected %s", d, sep)
			}
		})
	}
}

func TestCeilFloorNonFinite(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
		cond Condition
	}{
		{name: "Infinity", in: "Infinity", want: "Infinity"},
		{name: "-Infinity", in: "-Infinity", want: "-Infinity"},
		{name: "NaN", in: "NaN", want: "NaN"},
		{name: "sNaN", in: "sNaN", want: "NaN", cond: InvalidOperation},
	}
	for _, tc := range cases {
		for _, op := range []string{"ceil", "floor"} {
			for _, aliased := range []bool{true, false} {
				t.Run(op+"-"+tc.name+"-aliased-"+fmt.Sprint(aliased), func(t *testing.T) {
					src := new(Decimal)
					if _, _, err := src.SetString(tc.in); err != nil {
						t.Fatal(err)
					}
					dst := src
					if !aliased {
						dst = new(Decimal)
					}
					var cond Condition
					var err error
					if op == "ceil" {
						cond, err = testCtx.Ceil(dst, src)
					} else {
						cond, err = testCtx.Floor(dst, src)
					}
					if tc.cond == 0 && err != nil {
						t.Fatal(err)
					}
					if tc.cond != 0 && err == nil {
						t.Fatal("expected InvalidOperation")
					}
					if cond != tc.cond {
						t.Fatalf("cond %v, want %v", cond, tc.cond)
					}
					if dst.String() != tc.want {
						t.Fatalf("got %s, want %s", dst, tc.want)
					}
				})
			}
		}
	}
}

func TestFormat(t *testing.T) {
	tests := map[string]struct {
		e, E, f, g, G string
	}{
		"NaN":       {},
		"Infinity":  {},
		"-Infinity": {},
		"sNaN":      {},
		"0": {
			e: "0e+0",
			E: "0E+0",
		},
		"-0": {
			e: "-0e+0",
			E: "-0E+0",
		},
		"0.0": {
			e: "0e-1",
			E: "0E-1",
		},
		"-0.0": {
			e: "-0e-1",
			E: "-0E-1",
		},
		"0E+2": {
			e: "0e+2",
			f: "0",
			g: "0e+2",
		},
		"-0E+2": {
			e: "-0e+2",
			f: "-0",
			g: "-0e+2",
		},
		"3E+2": {
			e: "3e+2",
			f: "300",
			g: "3e+2",
		},
		"0E-9": {
			e: "0e-9",
			f: "0.000000000",
			g: "0.000000000",
			G: "0.000000000",
		},
		"0E-2000": {
			e: "0e-2000",
			f: "0." + strings.Repeat("0", 2000),
			g: "0." + strings.Repeat("0", 2000),
			G: "0." + strings.Repeat("0", 2000),
		},
		"0E-2001": {
			e: "0e-2001",
			f: "0." + strings.Repeat("0", 2001),
			g: "0e-2001",
			G: "0E-2001",
		},
	}
	verbs := []string{"%e", "%E", "%f", "%g", "%G"}

	for input, tc := range tests {
		t.Run(input, func(t *testing.T) {
			d, _, err := NewFromString(input)
			if err != nil {
				t.Fatal(err)
			}
			for i, s := range []string{tc.e, tc.E, tc.f, tc.g, tc.G} {
				if s == "" {
					s = input
				}
				v := verbs[i]
				t.Run(v, func(t *testing.T) {
					out := fmt.Sprintf(v, d)
					if out != s {
						t.Fatalf("expected %s, got %s", s, out)
					}
				})
			}
		})
	}
}

// fmtAllowsPaddingAndMinusFlags is set to true if the %-0 flag combination is
// allowed. This combination was not allowed before Go 1.23, but it is allowed
// in Go 1.23 and later. See https://github.com/golang/go/issues/61784 for
// details.
var fmtAllowsPaddingAndMinusFlags bool

// The following type definition, customer formatter implementation, and init
// function are used to test for fmtAllowsPaddingAndMinusFlags.
type fmtAllowsPaddingAndMinusFlagsHelper struct{}

func (fmtAllowsPaddingAndMinusFlagsHelper) Format(s fmt.State, format rune) {
	fmtAllowsPaddingAndMinusFlags = s.Flag('-') && s.Flag('0')
}

func init() { fmt.Printf("%-0s", fmtAllowsPaddingAndMinusFlagsHelper{}) }

func TestFormatFlags(t *testing.T) {
	const stdD = "1.23E+56"
	tests := []struct {
		d   string
		fmt string
		out string
	}{
		{
			d:   stdD,
			fmt: "%3G",
			out: "1.23E+56",
		},
		{
			d:   stdD,
			fmt: "%010G",
			out: "001.23E+56",
		},
		{
			d:   stdD,
			fmt: "%10G",
			out: "  1.23E+56",
		},
		{
			d:   stdD,
			fmt: "%+G",
			out: "+1.23E+56",
		},
		{
			d:   stdD,
			fmt: "% G",
			out: " 1.23E+56",
		},
		{
			d:   stdD,
			fmt: "%-10G",
			out: "1.23E+56  ",
		},
		{
			d:   stdD,
			fmt: "%-010G",
			out: func() string {
				if !fmtAllowsPaddingAndMinusFlags {
					return "1.23E+56  "
				}
				return "001.23E+56"
			}(),
		},
		{
			d:   stdD,
			fmt: "%0-10G",
			out: func() string {
				if !fmtAllowsPaddingAndMinusFlags {
					return "1.23E+56  "
				}
				return "001.23E+56"
			}(),
		},
		{
			d:   "nan",
			fmt: "%-10G",
			out: "NaN       ",
		},
		{
			d:   "nan",
			fmt: "%10G",
			out: "       NaN",
		},
		{
			d:   "nan",
			fmt: "%010G",
			out: "       NaN",
		},
		{
			d:   "inf",
			fmt: "%-10G",
			out: "Infinity  ",
		},
		{
			d:   "inf",
			fmt: "%10G",
			out: "  Infinity",
		},
		{
			d:   "inf",
			fmt: "%010G",
			out: "  Infinity",
		},
		{
			d:   "-inf",
			fmt: "%-10G",
			out: "-Infinity ",
		},
		{
			d:   "-inf",
			fmt: "%10G",
			out: " -Infinity",
		},
		{
			d:   "-inf",
			fmt: "%010G",
			out: " -Infinity",
		},
		{
			d:   "0",
			fmt: "%d",
			out: "%!d(*apd.Decimal=0)",
		},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("%s: %s", tc.d, tc.fmt), func(t *testing.T) {
			d := newDecimal(t, &BaseContext, tc.d)
			s := fmt.Sprintf(tc.fmt, d)
			if s != tc.out {
				t.Fatalf("expected %q, got %q", tc.out, s)
			}
		})
	}
}

func TestContextSetStringt(t *testing.T) {
	tests := []struct {
		s      string
		c      *Context
		expect string
	}{
		{
			s:      "1.234",
			c:      &BaseContext,
			expect: "1.234",
		},
		{
			s:      "1.234",
			c:      BaseContext.WithPrecision(2),
			expect: "1.2",
		},
	}
	for i, tc := range tests {
		t.Run(fmt.Sprintf("%d: %s", i, tc.s), func(t *testing.T) {
			d := new(Decimal)
			if _, _, err := tc.c.SetString(d, tc.s); err != nil {
				t.Fatal(err)
			}
			got := d.String()
			if got != tc.expect {
				t.Fatalf("expected: %s, got: %s", tc.expect, got)
			}
		})
	}
}

func TestQuantize(t *testing.T) {
	tests := []struct {
		s      string
		e      int32
		expect string
	}{
		{
			s:      "1.00",
			e:      -1,
			expect: "1.0",
		},
		{
			s:      "2.0",
			e:      -1,
			expect: "2.0",
		},
		{
			s:      "3",
			e:      -1,
			expect: "3.0",
		},
		{
			s:      "9.9999",
			e:      -2,
			expect: "10.00",
		},
	}
	c := BaseContext.WithPrecision(10)
	for _, tc := range tests {
		t.Run(fmt.Sprintf("%s: %d", tc.s, tc.e), func(t *testing.T) {
			d, _, err := NewFromString(tc.s)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.Quantize(d, d, tc.e); err != nil {
				t.Fatal(err)
			}
			s := d.String()
			if s != tc.expect {
				t.Fatalf("expected: %s, got: %s", tc.expect, s)
			}
		})
	}

	contextTests := []struct {
		name    string
		ctx     Context
		s       string
		e       int32
		expect  string
		cond    Condition
		wantErr bool
	}{
		{
			name: "issue94_max_exponent_lt_p",
			ctx: Context{
				Precision:   17,
				MaxExponent: 9,
				MinExponent: -8,
				Traps:       DefaultTraps,
				Rounding:    RoundHalfUp,
			},
			s:      "6410.000000000000000000",
			e:      -8,
			expect: "6410.00000000",
			cond:   Rounded,
		},
		{
			name: "issue94_respects_context_rounding",
			ctx: Context{
				Precision:   17,
				MaxExponent: 9,
				MinExponent: -8,
				Traps:       DefaultTraps,
				Rounding:    RoundHalfEven,
			},
			s:      "6410.000000005000000000",
			e:      -8,
			expect: "6410.00000000",
			cond:   Inexact | Rounded,
		},
		{
			name: "issue94_genuine_overflow_invalid",
			ctx: Context{
				Precision:   17,
				MaxExponent: 9,
				MinExponent: -8,
				Traps:       DefaultTraps,
				Rounding:    RoundHalfUp,
			},
			s:       "9999999999.9",
			e:       0,
			expect:  "NaN",
			cond:    InvalidOperation,
			wantErr: true,
		},
		{
			name: "min_exponent_zero_round_up",
			ctx: Context{
				Precision:   5,
				MaxExponent: 10,
				MinExponent: 0,
				Traps:       DefaultTraps,
				Rounding:    RoundHalfUp,
			},
			s:      "0.6",
			e:      0,
			expect: "1",
			cond:   Inexact | Rounded,
		},
		{
			name: "min_exponent_zero_round_down",
			ctx: Context{
				Precision:   5,
				MaxExponent: 10,
				MinExponent: 0,
				Traps:       DefaultTraps,
				Rounding:    RoundHalfUp,
			},
			s:      "0.4",
			e:      0,
			expect: "0",
			cond:   Inexact | Rounded,
		},
		{
			name: "min_exponent_positive",
			ctx: Context{
				Precision:   5,
				MaxExponent: 10,
				MinExponent: 2,
				Traps:       DefaultTraps,
				Rounding:    RoundHalfUp,
			},
			s:      "123.45",
			e:      2,
			expect: "1E+2",
			cond:   Inexact | Rounded,
		},
	}
	for _, tc := range contextTests {
		t.Run(tc.name, func(t *testing.T) {
			d, _, err := NewFromString(tc.s)
			if err != nil {
				t.Fatal(err)
			}
			res, err := tc.ctx.Quantize(d, d, tc.e)
			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected error state: wantErr=%v, err=%v", tc.wantErr, err)
			}
			if res != tc.cond {
				t.Fatalf("expected condition: %s, got: %s", tc.cond, res)
			}
			if s := d.String(); s != tc.expect {
				t.Fatalf("expected: %s, got: %s", tc.expect, s)
			}
		})
	}
}

func TestQuantizeRounding(t *testing.T) {
	tests := []struct {
		s      string
		e      int32
		rnd    Rounder
		expect string
		cond   Condition
	}{
		{s: "0.002", e: -1, rnd: RoundCeiling, expect: "0.1", cond: Inexact | Rounded},
		{s: "1.002", e: -1, rnd: RoundCeiling, expect: "1.1", cond: Inexact | Rounded},
		{s: "-0.002", e: -1, rnd: RoundCeiling, expect: "-0.0", cond: Inexact | Rounded},
		{s: "0.002", e: -1, rnd: RoundFloor, expect: "0.0", cond: Inexact | Rounded},
		{s: "-0.002", e: -1, rnd: RoundFloor, expect: "-0.1", cond: Inexact | Rounded},
		{s: "0.002", e: -1, rnd: RoundUp, expect: "0.1", cond: Inexact | Rounded},
		{s: "0.002", e: -1, rnd: RoundDown, expect: "0.0", cond: Inexact | Rounded},
		{s: "0.002", e: -1, rnd: Round05Up, expect: "0.1", cond: Inexact | Rounded},
		{s: "-0.002", e: -1, rnd: Round05Up, expect: "-0.1", cond: Inexact | Rounded},
		{s: "0.002", e: -1, rnd: RoundHalfDown, expect: "0.0", cond: Inexact | Rounded},
		{s: "0.04", e: -1, rnd: RoundHalfUp, expect: "0.0", cond: Inexact | Rounded},
		{s: "0.05", e: -1, rnd: RoundHalfUp, expect: "0.1", cond: Inexact | Rounded},
		{s: "0.05", e: -1, rnd: RoundHalfEven, expect: "0.0", cond: Inexact | Rounded},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("%s: %d %s", tc.s, tc.e, tc.rnd), func(t *testing.T) {
			c := Context{Precision: 100, Rounding: tc.rnd, MaxExponent: 1000, MinExponent: -1000, Traps: DefaultTraps}
			d, _, err := NewFromString(tc.s)
			if err != nil {
				t.Fatal(err)
			}
			res, err := c.Quantize(d, d, tc.e)
			if err != nil {
				t.Fatal(err)
			}
			if s := d.String(); s != tc.expect {
				t.Fatalf("expected: %s, got: %s", tc.expect, s)
			}
			if res != tc.cond {
				t.Fatalf("expected condition: %s, got: %s", tc.cond, res)
			}
			// Repeat with a separate destination; the input must be unchanged.
			x, _, err := NewFromString(tc.s)
			if err != nil {
				t.Fatal(err)
			}
			var sep Decimal
			if _, err := c.Quantize(&sep, x, tc.e); err != nil {
				t.Fatal(err)
			}
			if sep.CmpTotal(d) != 0 {
				t.Fatalf("expected: %s, got: %s", d, &sep)
			}
			if s := x.String(); s != tc.s {
				t.Fatalf("input changed: expected: %s, got: %s", tc.s, s)
			}
		})
	}
}

func TestSubnormalDirectedRounding(t *testing.T) {
	tests := []struct {
		s      string
		rnd    Rounder
		expect string
	}{
		{s: "-3.06E-8", rnd: RoundCeiling, expect: "-0.000000"},
		{s: "-3.06E-8", rnd: RoundFloor, expect: "-0.000001"},
		{s: "3.06E-8", rnd: RoundCeiling, expect: "0.000001"},
		{s: "3.06E-8", rnd: RoundFloor, expect: "0.000000"},
	}
	one := New(1, 0)
	for _, tc := range tests {
		t.Run(fmt.Sprintf("%s %s", tc.s, tc.rnd), func(t *testing.T) {
			c := Context{Precision: 2, MaxExponent: 999, MinExponent: -5, Rounding: tc.rnd, Traps: DefaultTraps &^ Subnormal &^ Underflow}
			x, _, err := NewFromString(tc.s)
			if err != nil {
				t.Fatal(err)
			}
			var got Decimal
			if _, err := c.Mul(&got, x, one); err != nil {
				t.Fatal(err)
			}
			if s := got.String(); s != tc.expect {
				t.Fatalf("expected: %s, got: %s", tc.expect, s)
			}
		})
	}
}

func TestRoundToIntegralRounding(t *testing.T) {
	tests := []struct {
		s      string
		rnd    Rounder
		expect string
		cond   Condition
	}{
		{s: "0.05", rnd: RoundCeiling, expect: "1", cond: Inexact | Rounded},
		{s: "-0.05", rnd: RoundFloor, expect: "-1", cond: Inexact | Rounded},
		{s: "0.002", rnd: Round05Up, expect: "1", cond: Inexact | Rounded},
		{s: "0.05", rnd: RoundHalfUp, expect: "0", cond: Inexact | Rounded},
		{s: "0.05", rnd: RoundDown, expect: "0", cond: Inexact | Rounded},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("%s: %s", tc.s, tc.rnd), func(t *testing.T) {
			c := Context{Precision: 100, Rounding: tc.rnd, MaxExponent: 1000, MinExponent: -1000, Traps: DefaultTraps}
			x, _, err := NewFromString(tc.s)
			if err != nil {
				t.Fatal(err)
			}
			var d Decimal
			res, err := c.RoundToIntegralValue(&d, x)
			if err != nil {
				t.Fatal(err)
			}
			if s := d.String(); s != tc.expect {
				t.Fatalf("RoundToIntegralValue: expected: %s, got: %s", tc.expect, s)
			}
			if res != 0 {
				t.Fatalf("RoundToIntegralValue: expected no condition, got: %s", res)
			}
			x, _, err = NewFromString(tc.s)
			if err != nil {
				t.Fatal(err)
			}
			res, err = c.RoundToIntegralExact(&d, x)
			if err != nil {
				t.Fatal(err)
			}
			if s := d.String(); s != tc.expect {
				t.Fatalf("RoundToIntegralExact: expected: %s, got: %s", tc.expect, s)
			}
			if res != tc.cond {
				t.Fatalf("RoundToIntegralExact: expected condition: %s, got: %s", tc.cond, res)
			}
		})
	}
}

func TestRoundToIntegralConstrainedContext(t *testing.T) {
	// Constrained exponent limits must be checked against the final exponent 0,
	// not the shifted intermediate exponent inside quantize.
	tests := []struct {
		name   string
		ctx    Context
		s      string
		expect string
		exact  Condition
	}{
		{
			name:   "min_exponent_zero_round_up",
			ctx:    Context{Precision: 5, MaxExponent: 10, MinExponent: 0, Rounding: RoundHalfUp, Traps: DefaultTraps},
			s:      "0.6",
			expect: "1",
			exact:  Inexact | Rounded,
		},
		{
			name:   "min_exponent_zero_round_down",
			ctx:    Context{Precision: 5, MaxExponent: 10, MinExponent: 0, Rounding: RoundHalfUp, Traps: DefaultTraps},
			s:      "0.4",
			expect: "0",
			exact:  Inexact | Rounded,
		},
		{
			name:   "max_exponent_lt_precision",
			ctx:    Context{Precision: 10, MaxExponent: 3, MinExponent: -3, Rounding: RoundHalfEven, Traps: DefaultTraps},
			s:      "12.6",
			expect: "13",
			exact:  Inexact | Rounded,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			x, _, err := NewFromString(tc.s)
			if err != nil {
				t.Fatal(err)
			}
			var d Decimal
			res, err := tc.ctx.RoundToIntegralValue(&d, x)
			if err != nil {
				t.Fatalf("RoundToIntegralValue error: %v", err)
			}
			if s := d.String(); s != tc.expect {
				t.Fatalf("RoundToIntegralValue: expected %s, got %s", tc.expect, s)
			}
			if res != 0 {
				t.Fatalf("RoundToIntegralValue: expected no condition, got %s", res)
			}
			res, err = tc.ctx.RoundToIntegralExact(&d, x)
			if err != nil {
				t.Fatalf("RoundToIntegralExact error: %v", err)
			}
			if s := d.String(); s != tc.expect {
				t.Fatalf("RoundToIntegralExact: expected %s, got %s", tc.expect, s)
			}
			if res != tc.exact {
				t.Fatalf("RoundToIntegralExact: expected condition %s, got %s", tc.exact, res)
			}
		})
	}

	t.Run("ceil_floor_min_exponent_zero", func(t *testing.T) {
		c := Context{Precision: 5, MaxExponent: 10, MinExponent: 0, Traps: DefaultTraps}
		x, _, err := NewFromString("0.4")
		if err != nil {
			t.Fatal(err)
		}
		var d Decimal
		if _, err := c.Ceil(&d, x); err != nil {
			t.Fatalf("Ceil error: %v", err)
		}
		if d.String() != "1" {
			t.Fatalf("Ceil: expected 1, got %s", d.String())
		}
		if _, err := c.Floor(&d, x); err != nil {
			t.Fatalf("Floor error: %v", err)
		}
		if d.String() != "0" {
			t.Fatalf("Floor: expected 0, got %s", d.String())
		}
	})

	t.Run("pow_constrained_min_exponent_zero", func(t *testing.T) {
		c := Context{Precision: 5, MaxExponent: 10, MinExponent: 0, Rounding: RoundHalfUp, Traps: DefaultTraps}
		x, _, err := NewFromString("2")
		if err != nil {
			t.Fatal(err)
		}
		y, _, err := NewFromString("3")
		if err != nil {
			t.Fatal(err)
		}
		var d Decimal
		if _, err := c.Pow(&d, x, y); err != nil {
			t.Fatalf("Pow error: %v", err)
		}
		if d.String() != "8" {
			t.Fatalf("Pow: expected 8, got %s", d.String())
		}
	})
}

func TestRoundToIntegralMaxExponent(t *testing.T) {
	// A result whose adjusted exponent exceeds MaxExponent is an invalid
	// operation, as it is for Quantize.
	tests := []struct {
		s      string
		expect string
	}{
		{s: "9999999999.4", expect: "9999999999"},
		{s: "-9999999999.4", expect: "-9999999999"},
		{s: "999999999.5", expect: "1000000000"},
		{s: "1E+9", expect: "1000000000"},
		{s: "0.4", expect: "0"},
		// Only exceeds the limit once it's rounded up.
		{s: "9999999999.5", expect: "NaN"},
		{s: "-9999999999.5", expect: "NaN"},
		{s: "12345678901.2", expect: "NaN"},
		// Nothing to round, but still out of range.
		{s: "12345678901", expect: "NaN"},
		{s: "1E+10", expect: "NaN"},
	}
	for _, traps := range []Condition{0, DefaultTraps} {
		c := Context{Precision: 17, MaxExponent: 9, MinExponent: -8, Rounding: RoundHalfUp, Traps: traps}
		for _, tc := range tests {
			t.Run(fmt.Sprintf("%s/traps=%d", tc.s, traps), func(t *testing.T) {
				x, _, err := NewFromString(tc.s)
				if err != nil {
					t.Fatal(err)
				}
				invalid := tc.expect == "NaN"
				for name, fn := range map[string]func(d, x *Decimal) (Condition, error){
					"RoundToIntegralValue": c.RoundToIntegralValue,
					"RoundToIntegralExact": c.RoundToIntegralExact,
					"Quantize": func(d, x *Decimal) (Condition, error) {
						return c.Quantize(d, x, 0)
					},
				} {
					var d Decimal
					res, err := fn(&d, x)
					if s := d.String(); s != tc.expect {
						t.Errorf("%s: expected %s, got %s", name, tc.expect, s)
					}
					if res.InvalidOperation() != invalid {
						t.Errorf("%s: unexpected condition %s", name, res)
					}
					if (err != nil) != (invalid && traps != 0) {
						t.Errorf("%s: unexpected error %v", name, err)
					}
				}
			})
		}
	}
}

func TestCmpOrder(t *testing.T) {
	tests := []struct {
		s     string
		order int
	}{
		{s: "-NaN", order: -4},
		{s: "-sNaN", order: -3},
		{s: "-Infinity", order: -2},
		{s: "-127", order: -1},
		{s: "-1.00", order: -1},
		{s: "-1", order: -1},
		{s: "-0.000", order: -1},
		{s: "-0", order: -1},
		{s: "0", order: 1},
		{s: "1.2300", order: 1},
		{s: "1.23", order: 1},
		{s: "1E+9", order: 1},
		{s: "Infinity", order: 2},
		{s: "sNaN", order: 3},
		{s: "NaN", order: 4},
	}

	for _, tc := range tests {
		t.Run(tc.s, func(t *testing.T) {
			d, _, err := NewFromString(tc.s)
			if err != nil {
				t.Fatal(err)
			}
			o := d.cmpOrder()
			if o != tc.order {
				t.Fatalf("got %d, expected %d", o, tc.order)
			}
		})
	}
}

func TestIsZero(t *testing.T) {
	tests := []struct {
		s    string
		zero bool
	}{
		{s: "-NaN", zero: false},
		{s: "-sNaN", zero: false},
		{s: "-Infinity", zero: false},
		{s: "-127", zero: false},
		{s: "-1.00", zero: false},
		{s: "-1", zero: false},
		{s: "-0.000", zero: true},
		{s: "-0", zero: true},
		{s: "0", zero: true},
		{s: "1.2300", zero: false},
		{s: "1.23", zero: false},
		{s: "1E+9", zero: false},
		{s: "Infinity", zero: false},
		{s: "sNaN", zero: false},
		{s: "NaN", zero: false},
	}

	for _, tc := range tests {
		t.Run(tc.s, func(t *testing.T) {
			d, _, err := NewFromString(tc.s)
			if err != nil {
				t.Fatal(err)
			}
			z := d.IsZero()
			if z != tc.zero {
				t.Fatalf("got %v, expected %v", z, tc.zero)
			}
		})
	}
}

func TestNeg(t *testing.T) {
	tests := map[string]string{
		"0":          "0",
		"-0":         "0",
		"-0.000":     "0.000",
		"-00.000100": "0.000100",
	}

	for tc, expect := range tests {
		t.Run(tc, func(t *testing.T) {
			d, _, err := NewFromString(tc)
			if err != nil {
				t.Fatal(err)
			}
			var z Decimal
			z.Neg(d)
			s := z.String()
			if s != expect {
				t.Fatalf("expected %s, got %s", expect, s)
			}
		})
	}
}

func TestReduce(t *testing.T) {
	tests := map[string]int{
		"-0":        0,
		"0":         0,
		"0.0":       0,
		"00":        0,
		"0.00":      0,
		"-01000":    3,
		"01000":     3,
		"-1":        0,
		"1":         0,
		"-10.000E4": 4,
		"10.000E4":  4,
		"-10.00":    3,
		"10.00":     3,
		"-10":       1,
		"10":        1,
		"-143200000000000000000000000000000000000000000000000000000000": 56,
		"143200000000000000000000000000000000000000000000000000000000":  56,
		"Inf": 0,
		"NaN": 0,
	}

	for s, n := range tests {
		t.Run(s, func(t *testing.T) {
			d, _, err := NewFromString(s)
			if err != nil {
				t.Fatal(err)
			}
			_, got := d.Reduce(d)
			if n != got {
				t.Fatalf("got %v, expected %v", got, n)
			}
		})
	}
}

// TestContextReduceRounding checks that Context.Reduce removes the trailing
// zeros that rounding to the precision can produce.
func TestContextReduceRounding(t *testing.T) {
	c := &Context{Precision: 3, MaxExponent: 999, MinExponent: -999, Rounding: RoundHalfUp}
	tests := []struct {
		x, want string
		n       int
	}{
		{x: "9999", want: "1E+4", n: 2},
		{x: "-99.99", want: "-1E+2", n: 2},
		{x: "1.2300", want: "1.23", n: 2},
		{x: "-0.0001E-999", want: "-0", n: 0},
		{x: "0.999E-999", want: "1E-999", n: 2},
		{x: "0.099E-999", want: "1E-1000", n: 1},
	}
	for _, tc := range tests {
		t.Run(tc.x, func(t *testing.T) {
			x, _, err := NewFromString(tc.x)
			if err != nil {
				t.Fatal(err)
			}
			var d Decimal
			n, _, err := c.Reduce(&d, x)
			if err != nil {
				t.Fatal(err)
			}
			if got := d.String(); got != tc.want || n != tc.n {
				t.Fatalf("got %s (n=%d), expected %s (n=%d)", got, n, tc.want, tc.n)
			}
		})
	}
}

// TestRootZeroTraps checks that a root of zero whose exponent is clamped
// into the context's range returns an error when Clamped is trapped. The
// GDA vectors cover the exponent and condition but cannot set Traps.
func TestRootZeroTraps(t *testing.T) {
	c := &Context{Precision: 4, MaxExponent: 9, MinExponent: -9, Rounding: RoundHalfUp, Traps: Clamped}
	tests := []struct {
		op   string
		root func(d, x *Decimal) (Condition, error)
		x    string
	}{
		{op: "sqrt", root: c.Sqrt, x: "0E-25"},
		{op: "sqrt", root: c.Sqrt, x: "0E+20"},
		{op: "cbrt", root: c.Cbrt, x: "0E-37"},
		{op: "cbrt", root: c.Cbrt, x: "0E+30"},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("%s %s", tc.op, tc.x), func(t *testing.T) {
			x := newDecimal(t, testCtx, tc.x)
			d := new(Decimal)
			_, err := tc.root(d, x)
			if err == nil {
				t.Fatal("expected error")
			}
			if err.Error() != Clamped.String() {
				t.Fatalf("expected %s, got %s", Clamped, err)
			}
		})
	}
}

// TestSizeof is meant to catch changes that unexpectedly increase
// the size of the BigInt, Decimal, and Context structs.
func TestSizeof(t *testing.T) {
	// map[uint_size][type]sizeof
	exp := map[int]map[string]uintptr{
		32: {
			"BigInt":  20,
			"Decimal": 28,
			"Context": 28,
		},
		64: {
			"BigInt":  24,
			"Decimal": 32,
			"Context": 40,
		},
	}[bits.UintSize]

	var b BigInt
	if s := unsafe.Sizeof(b); s != exp["BigInt"] {
		t.Errorf("sizeof(BigInt) changed: %d", s)
	}
	var d Decimal
	if s := unsafe.Sizeof(d); s != exp["Decimal"] {
		t.Errorf("sizeof(Decimal) changed: %d", s)
	}
	var c Context
	if s := unsafe.Sizeof(c); s != exp["Context"] {
		t.Errorf("sizeof(Context) changed: %d", s)
	}
}

// TestSize tests the Size method on BigInt and Decimal. Unlike Sizeof, which
// returns the shallow size of the structs, the Size method reports the total
// memory footprint of each struct and all referenced objects.
func TestSize(t *testing.T) {
	// map[uint_size][is_inline][type]size
	exp := map[int]map[bool]map[string]uintptr{
		32: {
			true: {
				"BigInt":  20,
				"Decimal": 28,
			},
			false: {
				"BigInt":  72,
				"Decimal": 80,
			},
		},
		64: {
			true: {
				"BigInt":  24,
				"Decimal": 32,
			},
			false: {
				"BigInt":  112,
				"Decimal": 120,
			},
		},
	}[bits.UintSize]

	var d Decimal
	if e, s := exp[true]["Decimal"], d.Size(); e != s {
		t.Errorf("(*Decimal).Size() != %d: %d", e, s)
	}
	if e, s := exp[true]["BigInt"], d.Coeff.Size(); e != s {
		t.Errorf("(*BigInt).Size() != %d: %d", e, s)
	}
	// Set to an inlinable value.
	d.SetInt64(1234)
	if e, s := exp[true]["Decimal"], d.Size(); e != s {
		t.Errorf("(*Decimal).Size() != %d: %d", e, s)
	}
	if e, s := exp[true]["BigInt"], d.Coeff.Size(); e != s {
		t.Errorf("(*BigInt).Size() != %d: %d", e, s)
	}
	// Set to a non-inlinable value.
	if _, _, err := d.SetString("123456789123456789123456789.123456789123456789"); err != nil {
		t.Fatal(err)
	}
	if d.Coeff.isInline() {
		// Sanity-check, in case inlineWords changes.
		t.Fatal("BigInt inlined large value. Did inlineWords change?")
	}
	if e, s := exp[false]["Decimal"], d.Size(); e != s {
		t.Errorf("(*Decimal).Size() != %d: %d", e, s)
	}
	if e, s := exp[false]["BigInt"], d.Coeff.Size(); e != s {
		t.Errorf("(*BigInt).Size() != %d: %d", e, s)
	}
}

func TestJSONEncoding(t *testing.T) {
	var encodingTests = []string{
		"0",
		"1",
		"2",
		"10",
		"1000",
		"1234567890",
		"298472983472983471903246121093472394872319615612417471234712061",
		"0.0",
		"NaN",
		"Inf",
		"123.456",
		"1E1",
		"1E-1",
		"1.2E3",
	}

	for _, test := range encodingTests {
		for _, sign := range []string{"", "+", "-"} {
			x := sign + test
			var tx Decimal
			tx.SetString(x)
			b, err := json.Marshal(&tx)
			if err != nil {
				t.Errorf("marshaling of %s failed: %s", &tx, err)
				continue
			}
			var rx Decimal
			if err := json.Unmarshal(b, &rx); err != nil {
				t.Errorf("unmarshaling of %s failed: %s", &tx, err)
				continue
			}
			if rx.CmpTotal(&tx) != 0 {
				t.Errorf("JSON encoding of %s failed: got %s want %s", &tx, &rx, &tx)
			}
		}
	}
}

// TestNewFromStringInvalid tests that NewFromString produces
// an error when parsing an invalid decimal.
func TestNewFromStringInvalid(t *testing.T) {
	tests := []struct {
		input string
	}{
		{input: ".-5"},
		{input: ".+5"},
		{input: ".-0"},
		{input: ".+0"},
		{input: ".-123"},
		{input: ".+123"},
		{input: "1.-2"},
		{input: "1.+2"},
		{input: ".1-2"},
		{input: ".1+2"},
		{input: ".-5e1"},
		{input: ".+5e1"},
	}
	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			d, _, err := NewFromString(tc.input)
			if err == nil {
				t.Fatalf("expected error for %q, but parsed as: %s (Negative=%v, Coeff=%s)",
					tc.input, d.String(), d.Negative, d.Coeff.String())
			}
		})
	}
}

func TestPowUnlimitedPrecisionInteger(t *testing.T) {
	for _, tc := range []struct{ x, y, want string }{
		{"2", "200", "1606938044258990275541962092341162602522202993782792835301376"},
		{"-1.20", "13.0", "-10.69932053790720000000000000"},
	} {
		t.Run(tc.x+"^"+tc.y, func(t *testing.T) {
			x := newDecimal(t, &BaseContext, tc.x)
			y := newDecimal(t, &BaseContext, tc.y)
			want := newDecimal(t, &BaseContext, tc.want)
			var d Decimal
			flags, err := BaseContext.Pow(&d, x, y)
			if err != nil || flags != 0 || d.CmpTotal(want) != 0 {
				t.Fatalf("got %s, flags %s, error %v; want %s with no flags", &d, flags, err, want)
			}
		})
	}
}

func TestRemUnlimitedPrecision(t *testing.T) {
	for _, tc := range []struct{ x, y, want string }{
		{"100E100", "10E1", "0E1"},
		{"123456789012345678901234567890", "7", "0"},
		{"123.45", "10", "3.45"},
		{"-123.45", "10", "-3.45"},
		{"123.45", "-10", "3.45"},
		{"0.01", "1", "0.01"},
		{"-10", "5", "-0"},
		{"-0", "3", "-0"},
	} {
		t.Run(tc.x+"/"+tc.y, func(t *testing.T) {
			for _, alias := range []string{"neither", "x", "y"} {
				t.Run(alias, func(t *testing.T) {
					x := newDecimal(t, &BaseContext, tc.x)
					y := newDecimal(t, &BaseContext, tc.y)
					want := newDecimal(t, &BaseContext, tc.want)
					d := new(Decimal)
					if alias == "x" {
						d = x
					}
					if alias == "y" {
						d = y
					}
					flags, err := BaseContext.Rem(d, x, y)
					if err != nil || flags != 0 {
						t.Fatalf("flags %s, error %v", flags, err)
					}
					if d.CmpTotal(want) != 0 {
						t.Fatalf("got %s, want %s", d, want)
					}
				})
			}
		})
	}
}

func TestRemLimitedPrecision(t *testing.T) {
	x, y := New(12345, 0), New(10, 0)
	var d Decimal
	flags, err := BaseContext.WithPrecision(3).Rem(&d, x, y)
	if flags != DivisionImpossible || err == nil || d.Form != NaN {
		t.Fatalf("got %s, flags %s, error %v", &d, flags, err)
	}
	flags, err = BaseContext.WithPrecision(4).Rem(&d, x, y)
	if flags != 0 || err != nil || d.Cmp(New(5, 0)) != 0 {
		t.Fatalf("got %s, flags %s, error %v", &d, flags, err)
	}
	x, y = New(100, 100), New(10, 1)
	flags, err = BaseContext.WithPrecision(1).Rem(&d, x, y)
	if flags != DivisionImpossible || err == nil || d.Form != NaN {
		t.Fatalf("got %s, flags %s, error %v", &d, flags, err)
	}
}
