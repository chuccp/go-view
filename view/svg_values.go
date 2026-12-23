package view

import (
	"math"
	"strconv"
	"strings"
)

func attrOr(node *svgNode, name, fallback string) string {
	if value, ok := node.attr(name); ok {
		return value
	}
	return fallback
}

func parseViewBox(value string) (Rect, bool) {
	parts := splitNumbers(value)
	if len(parts) != 4 {
		return Rect{}, false
	}
	return Rect{Left: parts[0], Top: parts[1], Right: parts[0] + parts[2], Bottom: parts[1] + parts[3]}, true
}

func splitNumbers(value string) []float32 {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t' || r == '\n' || r == '\r'
	})
	out := make([]float32, 0, len(fields))
	for _, field := range fields {
		out = append(out, parseSVGNumber(field))
	}
	return out
}

func parseSVGNumber(value string) float32 {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	value = strings.TrimSuffix(strings.TrimSuffix(value, "px"), "px")
	number, err := strconv.ParseFloat(value, 32)
	if err != nil {
		return 0
	}
	return float32(number)
}

func parseSVGCoord(value string) (float32, bool) {
	value = strings.TrimSpace(value)
	if strings.HasSuffix(value, "%") {
		return parseSVGNumber(strings.TrimSuffix(value, "%")), true
	}
	return parseSVGNumber(value), false
}

func parseSVGOpacity(value string) float32 {
	value = strings.TrimSpace(value)
	if strings.HasSuffix(value, "%") {
		return clampFloat(parseSVGNumber(strings.TrimSuffix(value, "%"))/100, 0, 1)
	}
	return clampFloat(parseSVGNumber(value), 0, 1)
}

func parseSVGColorValue(value string, fallback Color) Color {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return fallback
	}
	if strings.HasPrefix(value, "#") {
		hex := value[1:]
		switch len(hex) {
		case 3:
			return RGB(hexValue(hex[0])*17, hexValue(hex[1])*17, hexValue(hex[2])*17)
		case 4:
			return RGBA(hexValue(hex[0])*17, hexValue(hex[1])*17, hexValue(hex[2])*17, float32(hexValue(hex[3])*17)/255)
		case 6, 8:
			r, ok1 := parseHexByte(hex[0:2])
			g, ok2 := parseHexByte(hex[2:4])
			b, ok3 := parseHexByte(hex[4:6])
			if !ok1 || !ok2 || !ok3 {
				return fallback
			}
			if len(hex) == 8 {
				a, ok := parseHexByte(hex[6:8])
				if !ok {
					return fallback
				}
				return RGBA(r, g, b, float32(a)/255)
			}
			return RGB(r, g, b)
		}
		return fallback
	}
	switch value {
	case "black":
		return RGB(0, 0, 0)
	case "white":
		return RGB(255, 255, 255)
	case "red":
		return RGB(255, 0, 0)
	case "green":
		return RGB(0, 128, 0)
	case "blue":
		return RGB(0, 0, 255)
	case "gray", "grey":
		return RGB(128, 128, 128)
	case "transparent":
		return Transparent
	}
	return fallback
}

func hexValue(value byte) uint8 {
	digit, _ := hexDigit(value)
	return digit
}

func parseHexByte(value string) (uint8, bool) {
	if len(value) != 2 {
		return 0, false
	}
	high, ok1 := hexDigit(value[0])
	low, ok2 := hexDigit(value[1])
	if !ok1 || !ok2 {
		return 0, false
	}
	return high<<4 | low, true
}

func parseSVGLineCap(value string) LineCap {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "round":
		return LineCapRound
	case "square":
		return LineCapSquare
	default:
		return LineCapButt
	}
}

func parseSVGLineJoin(value string) LineJoin {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "round":
		return LineJoinRound
	case "bevel":
		return LineJoinBevel
	default:
		return LineJoinMiter
	}
}

func identitySVGMatrix() Matrix {
	return Matrix{A: 1, D: 1}
}

// composeSVGMatrices returns parent(child(point)).
func composeSVGMatrices(parent, child Matrix) Matrix {
	return Matrix{
		A: parent.A*child.A + parent.C*child.B,
		B: parent.B*child.A + parent.D*child.B,
		C: parent.A*child.C + parent.C*child.D,
		D: parent.B*child.C + parent.D*child.D,
		E: parent.A*child.E + parent.C*child.F + parent.E,
		F: parent.B*child.E + parent.D*child.F + parent.F,
	}
}

func parseSVGTransform(value string) Matrix {
	result := identitySVGMatrix()
	rest := value
	for {
		open := strings.IndexByte(rest, '(')
		if open < 0 {
			break
		}
		close := strings.IndexByte(rest[open:], ')')
		if close < 0 {
			break
		}
		name := strings.ToLower(strings.TrimSpace(rest[:open]))
		args := splitNumbers(rest[open+1 : open+close])
		result = composeSVGMatrices(result, svgTransformMatrix(name, args))
		rest = rest[open+close+1:]
	}
	return result
}

func svgTransformMatrix(name string, args []float32) Matrix {
	identity := identitySVGMatrix()
	switch name {
	case "matrix":
		if len(args) >= 6 {
			return Matrix{A: args[0], B: args[1], C: args[2], D: args[3], E: args[4], F: args[5]}
		}
	case "translate":
		if len(args) >= 1 {
			matrix := identity
			matrix.E = args[0]
			if len(args) >= 2 {
				matrix.F = args[1]
			}
			return matrix
		}
	case "scale":
		if len(args) >= 1 {
			matrix := identity
			matrix.A = args[0]
			matrix.D = args[0]
			if len(args) >= 2 {
				matrix.D = args[1]
			}
			return matrix
		}
	case "rotate":
		if len(args) >= 1 {
			radians := float64(args[0]) * math.Pi / 180
			cos, sin := float32(math.Cos(radians)), float32(math.Sin(radians))
			rotation := Matrix{A: cos, B: sin, C: -sin, D: cos}
			if len(args) >= 3 {
				center := identity
				center.E, center.F = args[1], args[2]
				negative := identity
				negative.E, negative.F = -args[1], -args[2]
				return composeSVGMatrices(center, composeSVGMatrices(rotation, negative))
			}
			return rotation
		}
	case "skewx":
		if len(args) >= 1 {
			matrix := identity
			matrix.C = float32(math.Tan(float64(args[0]) * math.Pi / 180))
			return matrix
		}
	case "skewy":
		if len(args) >= 1 {
			matrix := identity
			matrix.B = float32(math.Tan(float64(args[0]) * math.Pi / 180))
			return matrix
		}
	}
	return identity
}

func parseSVGPoints(value string) []Point {
	numbers := splitNumbers(value)
	points := make([]Point, 0, len(numbers)/2)
	for i := 0; i+1 < len(numbers); i += 2 {
		points = append(points, Point{X: numbers[i], Y: numbers[i+1]})
	}
	return points
}
