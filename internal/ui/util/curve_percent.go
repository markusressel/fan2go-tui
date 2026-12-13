package util

// CurvePercent returns a curve value (0..255) in percent. fan2go maps 255 to the maxPwm of each fan that uses the curve
// (and values from 1 to its minPwm), so a curve value isn't a PWM value. A percentage of the range of the fans is right
// for every fan, whatever its minPwm, maxPwm and pwmMap.
func CurvePercent(value float64) float64 {
	return value / 255 * 100
}
