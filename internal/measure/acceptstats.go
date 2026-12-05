package measure

import (
	"math"
)

// 统计原语：卡方与非中心卡方分布。静音段的周期图能量服从卡方分布，
// 激发段在已知噪声水平下服从非中心卡方分布，非中心参数携带正弦真幅度。

// regularizedGammaP 返回正则化下不完全伽马函数 P(a,x)。
func lgamma(x float64) float64 {
	v, _ := math.Lgamma(x)
	return v
}

func regularizedGammaP(a, x float64) float64 {
	if x <= 0 {
		return 0
	}
	if x < a+1 {
		// 级数表示
		term, sum := 1/a, 1/a
		for n := 1; n < 1000; n++ {
			term *= x / (a + float64(n))
			sum += term
			if math.Abs(term) < math.Abs(sum)*1e-14 {
				break
			}
		}
		return sum * math.Exp(-x+a*math.Log(x)-lgamma(a))
	}
	// 连分式表示 Q(a,x)，P = 1-Q
	b := x + 1 - a
	c := 1e300
	d := 1 / b
	h := d
	for i := 1; i < 1000; i++ {
		an := -float64(i) * (float64(i) - a)
		b += 2
		d = an*d + b
		if math.Abs(d) < 1e-300 {
			d = 1e-300
		}
		c = b + an/c
		if math.Abs(c) < 1e-300 {
			c = 1e-300
		}
		d = 1 / d
		delta := d * c
		h *= delta
		if math.Abs(delta-1) < 1e-14 {
			break
		}
	}
	q := math.Exp(-x+a*math.Log(x)-lgamma(a)) * h
	return 1 - q
}

func chi2CDF(x, df float64) float64 {
	if x <= 0 {
		return 0
	}
	return regularizedGammaP(df/2, x/2)
}

// chi2Quantile 返回卡方分布的 p 分位数。
func chi2Quantile(p, df float64) float64 {
	if p <= 0 {
		return 0
	}
	if p >= 1 {
		return math.Inf(1)
	}
	lo, hi := 1e-9, 1.0
	for chi2CDF(hi, df) < p {
		hi *= 2
	}
	for i := 0; i < 80; i++ {
		mid := (lo + hi) / 2
		if chi2CDF(mid, df) < p {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}

// noncentralChi2CDF 返回非中心卡方分布 χ²(df, λ) 在 x 处的累积概率。
// 小非中心参数用泊松混合精确式（对数权重稳定求和）；大非中心参数改用
// Patnaik 矩匹配近似 X ~ c·χ²(ν)，其中 ν=(df+λ)²/(df+2λ)、c=(df+2λ)/(df+λ)，
// 避免泊松混合随 λ 线性增长的开销。
func noncentralChi2CDF(x, df, lambda float64) float64 {
	if x <= 0 {
		return 0
	}
	if lambda <= 0 {
		return chi2CDF(x, df)
	}
	if lambda/2 <= 50 {
		return noncentralPoissonCDF(x, df, lambda)
	}
	nu := (df + lambda) * (df + lambda) / (df + 2*lambda)
	scale := (df + 2*lambda) / (df + lambda)
	return chi2CDF(x/scale, nu)
}

func noncentralPoissonCDF(x, df, lambda float64) float64 {
	mean := lambda / 2
	center := int(math.Max(0, math.Round(mean)))
	logW := func(j int) float64 {
		return -mean + float64(j)*math.Log(mean) - lgamma(float64(j)+1)
	}
	sum := math.Exp(logW(center)) * chi2CDF(x, df+2*float64(center))
	for j := center + 1; j < 1_000_000; j++ {
		w := math.Exp(logW(j))
		sum += w * chi2CDF(x, df+2*float64(j))
		if w < 1e-15*math.Max(sum, 1) {
			break
		}
	}
	for j := center - 1; j >= 0; j-- {
		w := math.Exp(logW(j))
		sum += w * chi2CDF(x, df+2*float64(j))
		if w < 1e-15*math.Max(sum, 1) {
			break
		}
	}
	return math.Min(1, sum)
}

// noncentralityQuantile 给定统计量 t、自由度 df 与目标累积概率 p，
// 反解非中心参数 λ，使 P(χ²(df,λ) ≤ t) = p。
// 该概率关于 λ 单调递减（λ 越大分布越右移），二分方向与普通分位数相反。
func noncentralityQuantile(t, df, p float64) float64 {
	if t <= 0 {
		return 0
	}
	if noncentralChi2CDF(t, df, 0) <= p {
		return 0
	}
	lo, hi := 0.0, 1.0
	for noncentralChi2CDF(t, df, hi) > p {
		hi *= 2
		if hi > 1e12 {
			break
		}
	}
	for i := 0; i < 80; i++ {
		mid := (lo + hi) / 2
		if noncentralChi2CDF(t, df, mid) > p {
			// 当前 λ 偏小，需增大 λ 以压低累积概率。
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}
