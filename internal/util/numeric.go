package util

// ClampInt returns value limited to [min, max].
func ClampInt(value, min, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

// ClampFloat returns value limited to [min, max].
func ClampFloat(value, min, max float32) float32 {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

// Clamp01 returns value limited to [0, 1].
func Clamp01(value float32) float32 {
	return ClampFloat(value, 0, 1)
}

// Abs returns the absolute value of value.
func Abs(value float32) float32 {
	if value < 0 {
		return -value
	}
	return value
}
