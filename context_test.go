// Copyright 2026 The Cockroach Authors.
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
	"strings"
	"testing"
	"time"
)

// TestLnSeriesWithSubnormalTerms verifies that the power series of Ln
// converges when the terms of the series are below the exponent range of the
// context. The terms are much smaller than the result, so a term that is
// subnormal in the context's range must not stop the series: the values are
// the ones Python's decimal gives for the same context.
func TestLnSeriesWithSubnormalTerms(t *testing.T) {
	tests := []struct {
		x    string
		want string
	}{
		{x: "0.95", want: "-0.05129329439"},
		{x: "0.9", want: "-0.1053605157"},
		{x: "1.1", want: "0.09531017980"},
		{x: "1.001", want: "0.0009995003331"},
		{x: "0.99999", want: "-0.00001000005000"},
		{x: "9E8", want: "20.61790532"},
	}
	for _, tc := range tests {
		t.Run(tc.x, func(t *testing.T) {
			c := Context{
				Precision:   10,
				MaxExponent: 999,
				MinExponent: -5,
				Traps:       DefaultTraps,
				Rounding:    RoundHalfEven,
			}
			x, _, err := NewFromString(tc.x)
			if err != nil {
				t.Fatal(err)
			}
			var d Decimal
			var cond Condition
			// The series has to converge. The deadline turns a hang into a
			// failure instead of a test that never ends.
			done := make(chan error, 1)
			go func() {
				var err error
				cond, err = c.Ln(&d, x)
				done <- err
			}()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("Ln did not return")
			}
			if s := d.Text('g'); s != tc.want {
				t.Fatalf("expected %s, got %s", tc.want, s)
			}
			if cond != Inexact|Rounded {
				t.Fatalf("expected %s, got %s", Inexact|Rounded, cond)
			}
		})
	}
}

// TestLnInexactTrap verifies that the Inexact trap of the context is
// honoured: the series converges, and the trap fires on the result.
func TestLnInexactTrap(t *testing.T) {
	c := Context{
		Precision:   10,
		MaxExponent: 999,
		MinExponent: -5,
		Traps:       DefaultTraps | Inexact,
		Rounding:    RoundHalfEven,
	}
	x, _, err := NewFromString("0.95")
	if err != nil {
		t.Fatal(err)
	}
	var d Decimal
	done := make(chan error, 1)
	go func() {
		_, err := c.Ln(&d, x)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected the Inexact trap to fire")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Ln did not return")
	}
}

// TestLog10Rounding verifies that Log10 rounds the logarithm itself, and not
// an approximation that is on the other side of a rounding boundary.
func TestLog10Rounding(t *testing.T) {
	tests := []struct {
		x         string
		precision uint32
		want      string
	}{
		// -5.15490...
		{x: "0.000007", precision: 3, want: "-5.15"},
		// 4.95424250...
		{x: "90000", precision: 7, want: "4.954243"},
		// -0.522878745280337562704...
		{x: "0.3", precision: 20, want: "-0.52287874528033756270"},
		// Halfway between two results, and just above and below that.
		{x: "1E+15", precision: 1, want: "2E+1"},
		{x: "1E+25", precision: 1, want: "2E+1"},
		{x: "1E-25", precision: 1, want: "-2E+1"},
		{x: "1000000000000000000000000000001E-5", precision: 1, want: "3E+1"},
		{x: "999999999999999999999999999999E-15", precision: 1, want: "1E+1"},
		// The logarithm of a power of 10 is padded to the precision.
		{x: "1000", precision: 5, want: "3.0000"},
		{x: "0.01", precision: 5, want: "-2.0000"},
	}
	for _, tc := range tests {
		t.Run(tc.x, func(t *testing.T) {
			x, _, err := NewFromString(tc.x)
			if err != nil {
				t.Fatal(err)
			}
			var d Decimal
			if _, err := BaseContext.WithPrecision(tc.precision).Log10(&d, x); err != nil {
				t.Fatal(err)
			}
			if s := d.String(); s != tc.want {
				t.Fatalf("expected %s, got %s", tc.want, s)
			}
		})
	}
}

// TestLog10LongOperand verifies that Log10 handles an operand with thousands
// of digits that is just above a power of 10.
func TestLog10LongOperand(t *testing.T) {
	x, _, err := NewFromString("1000000000000000." + strings.Repeat("0", 1983) + "1")
	if err != nil {
		t.Fatal(err)
	}
	var d Decimal
	if _, err := BaseContext.WithPrecision(1).Log10(&d, x); err != nil {
		t.Fatal(err)
	}
	if s := d.String(); s != "2E+1" {
		t.Fatalf("expected 2E+1, got %s", s)
	}
}

// TestLog10ConstantPrecision checks that extending the precision of the
// addition cannot hide missing digits in the reciprocal of ln(10).
func TestLog10ConstantPrecision(t *testing.T) {
	var d Decimal
	c := BaseContext.WithPrecision(3000)
	if _, err := c.Log10(&d, New(101, -1)); err == nil {
		t.Fatal("expected a precision error for log10(10.1)")
	}
	// An exact power of ten doesn't need the reciprocal.
	if _, err := c.Log10(&d, New(1, 15)); err != nil {
		t.Fatal(err)
	}
	if d.Cmp(New(15, 0)) != 0 || d.NumDigits() != 3000 {
		t.Fatalf("expected 15 padded to 3000 digits, got %s", &d)
	}
}
