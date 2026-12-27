package main

import (
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
)

func paletteDigit(c byte) bool { return c >= '0' && c <= '9' }

// Deliberately scan decimal CSS numbers rather than accepting every spelling
// recognized by strconv (NaN, infinities, hexadecimal floats, separators).
func (r *paletteReader) number() (float64, string, error) {
	start := r.pos
	if !r.take('-') {
		r.take('+')
	}
	digits := r.pos
	for paletteDigit(r.peek()) {
		r.pos++
	}
	if r.take('.') {
		if !paletteDigit(r.peek()) {
			return 0, "", r.fail("小数点后需要数字")
		}
		for paletteDigit(r.peek()) {
			r.pos++
		}
	} else if r.pos == digits {
		return 0, "", r.fail("需要颜色分量的数值")
	}
	if r.take('e') || r.take('E') {
		if !r.take('-') {
			r.take('+')
		}
		if !paletteDigit(r.peek()) {
			return 0, "", r.fail("指数部分需要数字")
		}
		for paletteDigit(r.peek()) {
			r.pos++
		}
	}
	value, err := strconv.ParseFloat(r.text[start:r.pos], 64)
	if err != nil || math.IsInf(value, 0) || math.IsNaN(value) {
		return 0, "", r.fail("数值超出可表示的范围")
	}
	if r.take('%') {
		return value, "%", nil
	}
	return value, strings.ToLower(r.word()), nil
}

func (r *paletteReader) component(fn string, index int) (float64, error) {
	value, unit, err := r.number()
	if err != nil {
		return 0, err
	}
	if fn == "rgb" && unit == "" {
		if value < 0 || value > 255 {
			return 0, r.fail("rgb() 分量须在 0 到 255 之间")
		}
		return value / 255, nil
	}
	if fn == "hsl" && index == 0 {
		turn := 360.0
		switch unit {
		case "", "deg":
		case "turn":
			turn = 1
		case "rad":
			turn = math.Pi * 2
		case "grad":
			turn = 400
		default:
			return 0, r.fail("色相请使用角度、deg、rad、grad 或 turn")
		}
		// Reduce before scaling to avoid overflow on a very large finite angle.
		hue := math.Mod(value, turn) / turn
		if hue < 0 {
			hue++
		}
		return hue, nil
	}
	if unit != "%" {
		if fn == "rgb" {
			return 0, r.fail("rgb() 分量只接受数值或百分比")
		}
		return 0, r.fail("hsl() 的饱和度与亮度需要百分号 %%")
	}
	if value < 0 || value > 100 {
		return 0, r.fail("颜色百分比须在 0%% 到 100%% 之间")
	}
	return value / 100, nil
}

func (r *paletteReader) colorFunction(fn string) (col, error) {
	var channels [3]float64
	commas := false
	for i := range channels {
		value, err := r.component(fn, i)
		if err != nil {
			return col{}, err
		}
		channels[i] = value
		pos := r.pos
		if err = r.space(); err != nil {
			return col{}, err
		}
		if r.peek() == '/' {
			return col{}, r.fail("不支持透明通道，请只填写三个颜色分量")
		}
		if i == 2 {
			if !r.take(')') {
				return col{}, r.fail("%s() 只接受三个分量，末尾须有右括号 )", fn)
			}
			break
		}
		comma := r.take(',')
		if i == 0 {
			commas = comma
		}
		if commas != comma || !comma && r.pos == pos {
			return col{}, r.fail("请用逗号或空格分隔三个颜色分量，不能混用两种写法")
		}
		if comma {
			if err = r.space(); err != nil {
				return col{}, err
			}
		}
	}
	a, b, c := channels[0], channels[1], channels[2]
	if fn == "hsl" {
		a, b, c = paletteFromHSL(a, b, c)
	}
	encode := func(value float64) uint8 { return uint8(math.Round(min(1, max(0, value)) * 255)) }
	return s.RGB(encode(a), encode(b), encode(c)), nil
}

func paletteFromHSL(hue, sat, light float64) (float64, float64, float64) {
	chroma := (1 - math.Abs(2*light-1)) * sat
	middle := chroma * (1 - math.Abs(math.Mod(hue*6, 2)-1))
	low := light - chroma/2
	high := low + chroma
	mid := low + middle
	switch int(hue*6) % 6 {
	case 0:
		return high, mid, low
	case 1:
		return mid, high, low
	case 2:
		return low, high, mid
	case 3:
		return low, mid, high
	case 4:
		return mid, low, high
	default:
		return high, low, mid
	}
}
