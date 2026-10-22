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
	"math"
	"math/big"
)

//go:generate go test -run=TestConstTables -update

var (
	bigOne  = NewBigInt(1)
	bigTwo  = NewBigInt(2)
	bigFive = NewBigInt(5)
	bigTen  = NewBigInt(10)

	decimalZero      = New(0, 0)
	decimalOneEighth = New(125, -3)
	decimalHalf      = New(5, -1)
	decimalOne       = New(1, 0)
	decimalTwo       = New(2, 0)
	decimalThree     = New(3, 0)
	decimalEight     = New(8, 0)

	decimalMaxInt64 = New(math.MaxInt64, 0)
	decimalMinInt64 = New(math.MinInt64, 0)

	decimalCbrtC1 = makeConst(strCbrtC1)
	decimalCbrtC2 = makeConst(strCbrtC2)
	decimalCbrtC3 = makeConst(strCbrtC3)

	// ln(10)
	decimalLn10 = buildConst(ln10Table)
	// 1/ln(10)
	decimalInvLn10 = buildConst(invLn10Table)
)

func makeConst(strVal string) *Decimal {
	d := &Decimal{}
	_, _, err := d.SetString(strVal)
	if err != nil {
		panic(err)
	}
	return d
}

// constWithPrecision implements a look-up table for a constant, rounded to
// precisions 1, 2, 4, and so on, and ending with the unrounded constant.
// The point is to avoid doing calculations with all the digits of the constant
// when a smaller precision is required.
type constWithPrecision []Decimal

// constValue is a generated entry of a constWithPrecision,
// which needs no decimal parsing or rounding at init time.
type constValue struct {
	exp   int32
	coeff string // big-endian bytes, as used by [big.Int.SetBytes]
}

func buildConst(table []constValue) constWithPrecision {
	c := make(constWithPrecision, len(table))
	coeffs := make([]big.Int, len(table))
	for i, v := range table {
		// Keep each coefficient in a heap-allocated big.Int even when it would
		// fit inline; BenchmarkLn is a few percent slower with the
		// low-precision constants stored inline.
		c[i].Coeff._inner = coeffs[i].SetBytes([]byte(v.coeff))
		c[i].Exponent = v.exp
	}
	return c
}

// get returns the given constant, rounded down to a precision at least as high
// as the given precision.
func (c constWithPrecision) get(precision uint32) *Decimal {
	i := 0
	// Find the smallest precision available that's at least as high as precision,
	// i.e. Ceil[ log2(p) ] = 1 + Floor[ log2(p-1) ]
	if precision > 1 {
		precision--
		i++
	}
	for precision >= 16 {
		precision /= 16
		i += 4
	}
	for precision >= 2 {
		precision /= 2
		i++
	}
	if i >= len(c) {
		i = len(c) - 1
	}
	return &c[i]
}

const (
	// Cbrt uses a quadratic polynomial that approximates the cube root
	// of x when 0.125 <= x <= 1. This approximation is the starting point
	// of the convergence loop. Coefficients are from:
	// https://people.freebsd.org/~lstewart/references/apple_tr_kt32_cuberoot.pdf
	strCbrtC1 = "-0.46946116"
	strCbrtC2 = "1.072302"
	strCbrtC3 = "0.3812513"
)
