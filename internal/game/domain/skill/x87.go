package skill

import (
	"math"
	"math/big"
)

// As contas de ponto flutuante do original rodam no x87, em precisão
// estendida (64 bits de mantissa, arredondamento ao par mais próximo),
// e só vão para double onde o código guarda um double. xf é um valor do
// x87: nil é NaN; o resto é um big.Float de 64 bits, com o expoente
// limitado ao do formato estendido.
type xf = big.Float

const (
	xPrec   = 64
	xMaxExp = 16384  // |x| < 2^16384
	xMinExp = -16444 // abaixo disso vira 0 (sem os subnormais)
)

func xNew() *xf { return new(big.Float).SetPrec(xPrec) }

// xRange aplica o expoente do formato estendido.
func xRange(z *xf) *xf {
	if z == nil || z.IsInf() || z.Sign() == 0 {
		return z
	}
	if e := z.MantExp(nil); e > xMaxExp {
		return xNew().SetInf(z.Sign() < 0)
	} else if e < xMinExp {
		return xNew()
	}
	return z
}

func xInt(i int64) *xf { return xNew().SetInt64(i) }

// xFloat carrega um double (fld).
func xFloat(f float64) *xf {
	if math.IsNaN(f) {
		return nil
	}
	return xNew().SetFloat64(f)
}

func xSub(a, b *xf) *xf {
	if a == nil || b == nil || (a.IsInf() && b.IsInf() && a.Signbit() == b.Signbit()) {
		return nil
	}
	return xRange(xNew().Sub(a, b))
}

func xMul(a, b *xf) *xf {
	if a == nil || b == nil || (a.IsInf() && b.Sign() == 0) || (b.IsInf() && a.Sign() == 0) {
		return nil
	}
	return xRange(xNew().Mul(a, b))
}

func xQuo(a, b *xf) *xf {
	if a == nil || b == nil || (a.Sign() == 0 && b.Sign() == 0) || (a.IsInf() && b.IsInf()) {
		return nil
	}
	return xRange(xNew().Quo(a, b))
}

// xFloor é o frndint com arredondamento para baixo.
func xFloor(x *xf) *xf {
	if x == nil || x.IsInf() || x.IsInt() {
		return x
	}
	i, _ := x.Int(nil) // trunca
	if x.Sign() < 0 {
		i.Sub(i, big.NewInt(1))
	}
	return xNew().SetInt(i)
}

// xDouble guarda em double (fstp m64), ao par mais próximo.
func xDouble(x *xf) float64 {
	if x == nil {
		return math.NaN()
	}
	f, _ := x.Float64()
	return f
}

// xFist é o fistp m32 de um double inteiro: fora de int32 (ou NaN) dá o
// valor indefinido, 0x80000000.
func xFist(f float64) int32 {
	if math.IsNaN(f) || f >= 1<<31 || f < -(1<<31) {
		return math.MinInt32
	}
	return int32(math.Trunc(f))
}

// xPower é std::__cmath_power<double>(x, n): quadrados sucessivos, em
// precisão estendida.
// origin: std::__cmath_power<double> @0x080cab70 (crskill.c)
func xPower(x float64, n uint32) *xf {
	b := xFloat(x)
	r := xInt(1)
	if n&1 != 0 {
		r = b
	}
	for n >>= 1; n != 0; n >>= 1 {
		b = xMul(b, b)
		if n&1 != 0 {
			r = xMul(r, b)
		}
	}
	return r
}
