// GS1 DataBar encoders.
//
// The run-length construction is adapted from FastReport's MIT-licensed
// BarcodeGS1 implementation, via github.com/andrewloable/go-fastreport/barcode
// (gs1_databar.go). See THIRD_PARTY_NOTICES.md for attribution.
package render

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/utils"
)

func gs1Combins(n, r int) int {
	var minDenom, maxDenom int
	if n-r > r {
		minDenom = r
		maxDenom = n - r
	} else {
		minDenom = n - r
		maxDenom = r
	}
	val := 1
	j := 1
	for i := n; i > maxDenom; i-- {
		val *= i
		if j <= minDenom {
			val /= j
			j++
		}
	}
	for ; j <= minDenom; j++ {
		val /= j
	}
	return val
}

// gs1GetWidths generates element widths for GS1 DataBar encoding.
// Exact port of C# BarcodeGS1Base.GetGS1Widths (BarcodeGS1.cs:26-72).
//
//   - val:      required value
//   - n:        number of modules
//   - elements: elements in a set (4 for omni/stacked, 7 for limited)
//   - maxWidth: maximum module width of an element
//   - noNarrow: 0 will skip patterns without a 1-module-wide element
func gs1GetWidths(val, n, elements, maxWidth, noNarrow int) []int {
	narrowMask := 0
	widths := make([]int, 0, elements)

	for bar := 0; bar < elements-1; bar++ {
		var elmWidth, subVal int
		// C# for-loop init: narrowMask |= (1 << bar) runs ONCE before the inner loop.
		// C# for-loop post: narrowMask &= ~(1 << bar) runs AFTER each non-breaking iteration.
		narrowMask |= (1 << bar)
		for elmWidth = 1; ; elmWidth++ {
			subVal = gs1Combins(n-elmWidth-1, elements-bar-2)

			// Less combinations with no single-module element.
			if noNarrow == 0 && narrowMask == 0 &&
				n-elmWidth-(elements-bar-1) >= elements-bar-1 {
				subVal -= gs1Combins(n-elmWidth-(elements-bar), elements-bar-2)
			}

			// Less combinations with elements > maxVal.
			if elements-bar-1 > 1 {
				lessVal := 0
				for mxwElement := n - elmWidth - (elements - bar - 2); mxwElement > maxWidth; mxwElement-- {
					lessVal += gs1Combins(n-elmWidth-mxwElement-1, elements-bar-3)
				}
				subVal -= lessVal * (elements - 1 - bar)
			} else if n-elmWidth > maxWidth {
				subVal--
			}

			val -= subVal
			if val < 0 {
				break
			}
			narrowMask &^= (1 << bar)
		}
		val += subVal // restore overshoot
		n -= elmWidth
		widths = append(widths, elmWidth)
	}
	widths = append(widths, n)
	return widths
}

var omniChecksumWeight = [32]int{
	1, 3, 9, 27, 2, 6, 18, 54,
	4, 12, 36, 29, 8, 24, 72, 58,
	16, 48, 65, 37, 32, 17, 51, 74,
	64, 34, 23, 69, 49, 68, 46, 59,
}

var omniFinderPattern = [45]int{
	3, 8, 2, 1, 1,
	3, 5, 5, 1, 1,
	3, 3, 7, 1, 1,
	3, 1, 9, 1, 1,
	2, 7, 4, 1, 1,
	2, 5, 6, 1, 1,
	2, 3, 8, 1, 1,
	1, 5, 7, 1, 1,
	1, 3, 9, 1, 1,
}

var omniModulesOdd = [9]int{12, 10, 8, 6, 4, 5, 7, 9, 11}
var omniModulesEven = [9]int{4, 6, 8, 10, 12, 10, 8, 6, 4}
var omniWidthsOdd = [9]int{8, 6, 4, 3, 1, 2, 4, 6, 8}
var omniWidthsEven = [9]int{1, 3, 5, 6, 8, 7, 5, 3, 1}
var omniGSums = [9]int{0, 161, 961, 2015, 2715, 0, 336, 1036, 1516}
var omniTList = [9]int{1, 10, 34, 70, 126, 4, 20, 48, 81}

func gs1CheckDigit(body string) (byte, error) {
	if body == "" {
		return 0, fmt.Errorf("value is empty")
	}
	sum := 0
	for i := len(body) - 1; i >= 0; i-- {
		if body[i] < '0' || body[i] > '9' {
			return 0, fmt.Errorf("value must contain digits only")
		}
		d := int(body[i] - '0')
		if (len(body)-1-i)%2 == 0 {
			sum += d * 3
		} else {
			sum += d
		}
	}
	return byte('0' + (10-sum%10)%10), nil
}

// databarValue normalises "(01)..." or a bare GTIN, validates the check digit
// and returns the numeric value used by the DataBar encoder.
func databarValue(data string, limited bool) (int64, string, error) {
	raw := strings.TrimSpace(data)
	if strings.HasPrefix(raw, "(") {
		end := strings.IndexByte(raw, ')')
		if end < 0 {
			return 0, "", fmt.Errorf("GS1 DataBar has an unterminated application identifier")
		}
		if raw[1:end] != "01" {
			return 0, "", fmt.Errorf("GS1 DataBar supports application identifier (01) only")
		}
		raw = raw[end+1:]
	}
	raw = strings.ReplaceAll(raw, " ", "")
	if !gs1Digits(raw) {
		return 0, "", fmt.Errorf("GS1 DataBar needs digits only")
	}
	if len(raw) != 13 && len(raw) != 14 {
		return 0, "", fmt.Errorf("GS1 DataBar needs 13 digits or 14 digits with a check digit")
	}
	body := raw
	if len(raw) == 14 {
		check, err := gs1CheckDigit(raw[:13])
		if err != nil {
			return 0, "", err
		}
		if raw[13] != check {
			return 0, "", fmt.Errorf("GS1 DataBar check digit is invalid; expected %c", check)
		}
		body = raw[:13]
	}
	check, err := gs1CheckDigit(body)
	if err != nil {
		return 0, "", err
	}
	display := "(01)" + body + string(check)
	value, err := strconv.ParseInt(body, 10, 64)
	if err != nil {
		return 0, "", fmt.Errorf("GS1 DataBar value: %w", err)
	}
	if limited {
		if value > 1999999999999 {
			return 0, "", fmt.Errorf("GS1 DataBar Limited needs a value from 0 to 1999999999999")
		}
		return value, display, nil
	}
	return value, display, nil
}

// encodeGS1DataBarOmni encodes GS1 DataBar Omnidirectional (RSS-14).
func encodeGS1DataBarOmni(data string) (barcode.Barcode, error) {
	value, display, err := databarValue(data, false)
	if err != nil {
		return nil, err
	}
	runs, err := omniRuns(value)
	if err != nil {
		return nil, err
	}
	return runsToBarcode("GS1 DataBar", display, runs)
}

func omniRuns(value int64) ([]int, error) {
	left := value / 4537077
	right := value % 4537077
	data1 := int(left / 1597)
	data2 := int(left % 1597)
	data3 := int(right / 1597)
	data4 := int(right % 1597)

	dataGroup := [4]int{}
	vOdd := [4]int{}
	vEven := [4]int{}

	// Assign data groups based on range thresholds (C# lines 259-276).
	switch {
	case data1 <= 160:
		dataGroup[0] = 0
	case data1 <= 960:
		dataGroup[0] = 1
	case data1 <= 2014:
		dataGroup[0] = 2
	case data1 <= 2714:
		dataGroup[0] = 3
	default:
		dataGroup[0] = 4
	}
	switch {
	case data2 <= 335:
		dataGroup[1] = 5
	case data2 <= 1035:
		dataGroup[1] = 6
	case data2 <= 1515:
		dataGroup[1] = 7
	default:
		dataGroup[1] = 8
	}
	switch {
	case data3 <= 160:
		dataGroup[2] = 0
	case data3 <= 960:
		dataGroup[2] = 1
	case data3 <= 2014:
		dataGroup[2] = 2
	case data3 <= 2714:
		dataGroup[2] = 3
	default:
		dataGroup[2] = 4
	}
	switch {
	case data4 <= 335:
		dataGroup[3] = 5
	case data4 <= 1035:
		dataGroup[3] = 6
	case data4 <= 1515:
		dataGroup[3] = 7
	default:
		dataGroup[3] = 8
	}

	// v_odd / v_even for each of the 4 data segments.
	// C# lines 278-285.
	vOdd[0] = (data1 - omniGSums[dataGroup[0]]) / omniTList[dataGroup[0]]
	vEven[0] = (data1 - omniGSums[dataGroup[0]]) % omniTList[dataGroup[0]]
	vOdd[1] = (data2 - omniGSums[dataGroup[1]]) % omniTList[dataGroup[1]]
	vEven[1] = (data2 - omniGSums[dataGroup[1]]) / omniTList[dataGroup[1]]
	vOdd[3] = (data4 - omniGSums[dataGroup[3]]) % omniTList[dataGroup[3]]
	vEven[3] = (data4 - omniGSums[dataGroup[3]]) / omniTList[dataGroup[3]]
	vOdd[2] = (data3 - omniGSums[dataGroup[2]]) / omniTList[dataGroup[2]]
	vEven[2] = (data3 - omniGSums[dataGroup[2]]) % omniTList[dataGroup[2]]

	// data_widths[8][4] — C# lines 287-319.
	var dataWidths [8][4]int
	for i := 0; i < 4; i++ {
		if i == 0 || i == 2 {
			w := gs1GetWidths(vOdd[i], omniModulesOdd[dataGroup[i]], 4, omniWidthsOdd[dataGroup[i]], 1)
			dataWidths[0][i] = w[0]
			dataWidths[2][i] = w[1]
			dataWidths[4][i] = w[2]
			dataWidths[6][i] = w[3]
			w = gs1GetWidths(vEven[i], omniModulesEven[dataGroup[i]], 4, omniWidthsEven[dataGroup[i]], 0)
			dataWidths[1][i] = w[0]
			dataWidths[3][i] = w[1]
			dataWidths[5][i] = w[2]
			dataWidths[7][i] = w[3]
		} else {
			w := gs1GetWidths(vOdd[i], omniModulesOdd[dataGroup[i]], 4, omniWidthsOdd[dataGroup[i]], 0)
			dataWidths[0][i] = w[0]
			dataWidths[2][i] = w[1]
			dataWidths[4][i] = w[2]
			dataWidths[6][i] = w[3]
			w = gs1GetWidths(vEven[i], omniModulesEven[dataGroup[i]], 4, omniWidthsEven[dataGroup[i]], 1)
			dataWidths[1][i] = w[0]
			dataWidths[3][i] = w[1]
			dataWidths[5][i] = w[2]
			dataWidths[7][i] = w[3]
		}
	}

	// Calculate checksum (C# lines 323-337).
	checksum := 0
	for i := 0; i < 8; i++ {
		checksum += omniChecksumWeight[i] * dataWidths[i][0]
		checksum += omniChecksumWeight[i+8] * dataWidths[i][1]
		checksum += omniChecksumWeight[i+16] * dataWidths[i][2]
		checksum += omniChecksumWeight[i+24] * dataWidths[i][3]
	}
	checksum %= 79
	if checksum >= 8 {
		checksum++
	}
	if checksum >= 72 {
		checksum++
	}
	cLeft := checksum / 9
	cRight := checksum % 9

	// Assemble barWeights[46] (C# lines 338-356).
	barWeights := [46]int{}
	barWeights[0] = 1
	barWeights[1] = 1
	barWeights[44] = 1
	barWeights[45] = 1
	for i := 0; i < 8; i++ {
		barWeights[i+2] = dataWidths[i][0]
		barWeights[i+15] = dataWidths[7-i][1]
		barWeights[i+23] = dataWidths[i][3]
		barWeights[i+36] = dataWidths[7-i][2]
	}
	for i := 0; i < 5; i++ {
		barWeights[i+10] = omniFinderPattern[i+(5*cLeft)]
		barWeights[i+31] = omniFinderPattern[(4-i)+(5*cRight)]
	}

	runs := make([]int, len(barWeights))
	copy(runs, barWeights[:])
	return runs, nil
}

var limitedChecksumWeight = [28]int{
	1, 3, 9, 27, 81, 65, 17, 51, 64, 14, 42, 37, 22, 66,
	20, 60, 2, 6, 18, 54, 73, 41, 34, 13, 39, 28, 84, 74,
}

// limitedFinderPattern is the full 14×89 table flattened row-major.
// Ported from C# BarcodeGS1Limited.FinderPattern (BarcodeGS1.cs:587-677).
var limitedFinderPattern = [...]int{
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 3, 3, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 2, 3, 2, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 3, 3, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 2, 1, 1, 3, 2, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 2, 1, 2, 3, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 3, 1, 1, 3, 1, 1, 1,
	1, 1, 1, 1, 1, 2, 1, 1, 1, 1, 3, 2, 1, 1,
	1, 1, 1, 1, 1, 2, 1, 1, 1, 2, 3, 1, 1, 1,
	1, 1, 1, 1, 1, 2, 1, 2, 1, 1, 3, 1, 1, 1,
	1, 1, 1, 1, 1, 3, 1, 1, 1, 1, 3, 1, 1, 1,
	1, 1, 1, 2, 1, 1, 1, 1, 1, 1, 3, 2, 1, 1,
	1, 1, 1, 2, 1, 1, 1, 1, 1, 2, 3, 1, 1, 1,
	1, 1, 1, 2, 1, 1, 1, 2, 1, 1, 3, 1, 1, 1,
	1, 1, 1, 2, 1, 2, 1, 1, 1, 1, 3, 1, 1, 1,
	1, 1, 1, 3, 1, 1, 1, 1, 1, 1, 3, 1, 1, 1,
	1, 2, 1, 1, 1, 1, 1, 1, 1, 1, 3, 2, 1, 1,
	1, 2, 1, 1, 1, 1, 1, 1, 1, 2, 3, 1, 1, 1,
	1, 2, 1, 1, 1, 1, 1, 2, 1, 1, 3, 1, 1, 1,
	1, 2, 1, 1, 1, 2, 1, 1, 1, 1, 3, 1, 1, 1,
	1, 2, 1, 2, 1, 1, 1, 1, 1, 1, 3, 1, 1, 1,
	1, 3, 1, 1, 1, 1, 1, 1, 1, 1, 3, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 2, 1, 2, 3, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 2, 3, 2, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 2, 2, 1, 2, 2, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 3, 2, 1, 2, 1, 1, 1,
	1, 1, 1, 1, 1, 2, 1, 1, 2, 1, 2, 2, 1, 1,
	1, 1, 1, 1, 1, 2, 1, 1, 2, 2, 2, 1, 1, 1,
	1, 1, 1, 1, 1, 2, 1, 2, 2, 1, 2, 1, 1, 1,
	1, 1, 1, 1, 1, 3, 1, 1, 2, 1, 2, 1, 1, 1,
	1, 1, 1, 2, 1, 1, 1, 1, 2, 1, 2, 2, 1, 1,
	1, 1, 1, 2, 1, 1, 1, 1, 2, 2, 2, 1, 1, 1,
	1, 1, 1, 2, 1, 1, 1, 2, 2, 1, 2, 1, 1, 1,
	1, 1, 1, 2, 1, 2, 1, 1, 2, 1, 2, 1, 1, 1,
	1, 1, 1, 3, 1, 1, 1, 1, 2, 1, 2, 1, 1, 1,
	1, 2, 1, 1, 1, 1, 1, 1, 2, 1, 2, 2, 1, 1,
	1, 2, 1, 1, 1, 1, 1, 1, 2, 2, 2, 1, 1, 1,
	1, 2, 1, 1, 1, 1, 1, 2, 2, 1, 2, 1, 1, 1,
	1, 2, 1, 1, 1, 2, 1, 1, 2, 1, 2, 1, 1, 1,
	1, 2, 1, 2, 1, 1, 1, 1, 2, 1, 2, 1, 1, 1,
	1, 3, 1, 1, 1, 1, 1, 1, 2, 1, 2, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 3, 1, 1, 3, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 3, 2, 1, 2, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 2, 3, 1, 1, 2, 1, 1,
	1, 1, 1, 2, 1, 1, 1, 1, 3, 1, 1, 2, 1, 1,
	1, 2, 1, 1, 1, 1, 1, 1, 3, 1, 1, 2, 1, 1,
	1, 1, 1, 1, 1, 1, 2, 1, 1, 1, 2, 3, 1, 1,
	1, 1, 1, 1, 1, 1, 2, 1, 1, 2, 2, 2, 1, 1,
	1, 1, 1, 1, 1, 1, 2, 1, 1, 3, 2, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 2, 2, 1, 1, 2, 2, 1, 1,
	1, 1, 1, 2, 1, 1, 2, 1, 1, 1, 2, 2, 1, 1,
	1, 1, 1, 2, 1, 1, 2, 1, 1, 2, 2, 1, 1, 1,
	1, 1, 1, 2, 1, 1, 2, 2, 1, 1, 2, 1, 1, 1,
	1, 1, 1, 2, 1, 2, 2, 1, 1, 1, 2, 1, 1, 1,
	1, 1, 1, 3, 1, 1, 2, 1, 1, 1, 2, 1, 1, 1,
	1, 2, 1, 1, 1, 1, 2, 1, 1, 1, 2, 2, 1, 1,
	1, 2, 1, 1, 1, 1, 2, 1, 1, 2, 2, 1, 1, 1,
	1, 2, 1, 2, 1, 1, 2, 1, 1, 1, 2, 1, 1, 1,
	1, 1, 1, 1, 2, 1, 1, 1, 1, 1, 2, 3, 1, 1,
	1, 1, 1, 1, 2, 1, 1, 1, 1, 2, 2, 2, 1, 1,
	1, 1, 1, 1, 2, 1, 1, 1, 1, 3, 2, 1, 1, 1,
	1, 1, 1, 1, 2, 1, 1, 2, 1, 1, 2, 2, 1, 1,
	1, 1, 1, 1, 2, 1, 1, 2, 1, 2, 2, 1, 1, 1,
	1, 1, 1, 1, 2, 2, 1, 1, 1, 1, 2, 2, 1, 1,
	1, 2, 1, 1, 2, 1, 1, 1, 1, 1, 2, 2, 1, 1,
	1, 2, 1, 1, 2, 1, 1, 1, 1, 2, 2, 1, 1, 1,
	1, 2, 1, 1, 2, 1, 1, 2, 1, 1, 2, 1, 1, 1,
	1, 2, 1, 1, 2, 2, 1, 1, 1, 1, 2, 1, 1, 1,
	1, 2, 1, 2, 2, 1, 1, 1, 1, 1, 2, 1, 1, 1,
	1, 3, 1, 1, 2, 1, 1, 1, 1, 1, 2, 1, 1, 1,
	1, 1, 2, 1, 1, 1, 1, 1, 1, 1, 2, 3, 1, 1,
	1, 1, 2, 1, 1, 1, 1, 1, 1, 2, 2, 2, 1, 1,
	1, 1, 2, 1, 1, 1, 1, 1, 1, 3, 2, 1, 1, 1,
	1, 1, 2, 1, 1, 1, 1, 2, 1, 1, 2, 2, 1, 1,
	1, 1, 2, 1, 1, 1, 1, 2, 1, 2, 2, 1, 1, 1,
	1, 1, 2, 1, 1, 1, 1, 3, 1, 1, 2, 1, 1, 1,
	1, 1, 2, 1, 1, 2, 1, 1, 1, 1, 2, 2, 1, 1,
	1, 1, 2, 1, 1, 2, 1, 1, 1, 2, 2, 1, 1, 1,
	1, 1, 2, 2, 1, 1, 1, 1, 1, 1, 2, 2, 1, 1,
	2, 1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 1, 1,
	2, 1, 1, 1, 1, 1, 1, 1, 1, 3, 2, 1, 1, 1,
	2, 1, 1, 1, 1, 1, 1, 2, 1, 1, 2, 2, 1, 1,
	2, 1, 1, 1, 1, 1, 1, 2, 1, 2, 2, 1, 1, 1,
	2, 1, 1, 1, 1, 1, 1, 3, 1, 1, 2, 1, 1, 1,
	2, 1, 1, 1, 1, 2, 1, 1, 1, 2, 2, 1, 1, 1,
	2, 1, 1, 1, 1, 2, 1, 2, 1, 1, 2, 1, 1, 1,
	2, 1, 1, 2, 1, 1, 1, 1, 1, 2, 2, 1, 1, 1,
}

var limitedModulesOdd = [7]int{17, 13, 9, 15, 11, 19, 7}
var limitedModulesEven = [7]int{9, 13, 17, 11, 15, 7, 19}
var limitedWidthsOdd = [7]int{6, 5, 3, 5, 4, 8, 1}
var limitedWidthsEven = [7]int{3, 4, 6, 4, 5, 1, 8}
var limitedTEven = [7]int{28, 728, 6454, 203, 2408, 1, 16632}

// encodeGS1DataBarLimited encodes GS1 DataBar Limited.
func encodeGS1DataBarLimited(data string) (barcode.Barcode, error) {
	value, display, err := databarValue(data, true)
	if err != nil {
		return nil, err
	}
	runs, err := limitedRuns(value)
	if err != nil {
		return nil, err
	}
	return runsToBarcode("GS1 DataBar Limited", display, runs)
}

func limitedRuns(value int64) ([]int, error) {
	left := value / 2013571
	right := value % 2013571

	// Assign left group (C# lines 693-698).
	leftGroup := 0
	if left > 183063 {
		leftGroup = 1
	}
	if left > 820063 {
		leftGroup = 2
	}
	if left > 1000775 {
		leftGroup = 3
	}
	if left > 1491020 {
		leftGroup = 4
	}
	if left > 1979844 {
		leftGroup = 5
	}
	if left > 1996938 {
		leftGroup = 6
	}

	// Assign right group (C# lines 700-706).
	rightGroup := 0
	if right > 183063 {
		rightGroup = 1
	}
	if right > 820063 {
		rightGroup = 2
	}
	if right > 1000775 {
		rightGroup = 3
	}
	if right > 1491020 {
		rightGroup = 4
	}
	if right > 1979844 {
		rightGroup = 5
	}
	if right > 1996938 {
		rightGroup = 6
	}

	// Subtract base offset for each group (C# lines 707-749).
	leftOffsets := [7]int64{0, 183064, 820064, 1000776, 1491021, 1979845, 1996939}
	rightOffsets := [7]int64{0, 183064, 820064, 1000776, 1491021, 1979845, 1996939}
	left -= leftOffsets[leftGroup]
	right -= rightOffsets[rightGroup]

	leftOdd := int(left / int64(limitedTEven[leftGroup]))
	leftEven := int(left % int64(limitedTEven[leftGroup]))
	rightOdd := int(right / int64(limitedTEven[rightGroup]))
	rightEven := int(right % int64(limitedTEven[rightGroup]))

	// Build left and right 14-element width arrays (C# lines 756-790).
	leftWidths := [14]int{}
	rightWidths := [14]int{}

	w := gs1GetWidths(leftOdd, limitedModulesOdd[leftGroup], 7, limitedWidthsOdd[leftGroup], 1)
	for j := 0; j < 7; j++ {
		leftWidths[j*2] = w[j]
	}
	w = gs1GetWidths(leftEven, limitedModulesEven[leftGroup], 7, limitedWidthsEven[leftGroup], 0)
	for j := 0; j < 7; j++ {
		leftWidths[j*2+1] = w[j]
	}
	w = gs1GetWidths(rightOdd, limitedModulesOdd[rightGroup], 7, limitedWidthsOdd[rightGroup], 1)
	for j := 0; j < 7; j++ {
		rightWidths[j*2] = w[j]
	}
	w = gs1GetWidths(rightEven, limitedModulesEven[rightGroup], 7, limitedWidthsEven[rightGroup], 0)
	for j := 0; j < 7; j++ {
		rightWidths[j*2+1] = w[j]
	}

	// Calculate checksum (C# lines 792-799).
	checksum := 0
	for i := 0; i < 14; i++ {
		checksum += limitedChecksumWeight[i] * leftWidths[i]
		checksum += limitedChecksumWeight[i+14] * rightWidths[i]
	}
	checksum %= 89

	// Look up check elements from finder pattern table (C# lines 801-805).
	checkElements := [14]int{}
	for i := 0; i < 14; i++ {
		checkElements[i] = limitedFinderPattern[i+(checksum*14)]
	}

	// Assemble totalWidths[46] (C# lines 807-817).
	totalWidths := [46]int{}
	totalWidths[0] = 1
	totalWidths[1] = 1
	totalWidths[44] = 1
	totalWidths[45] = 1
	for i := 0; i < 14; i++ {
		totalWidths[i+2] = leftWidths[i]
		totalWidths[i+16] = checkElements[i]
		totalWidths[i+30] = rightWidths[i]
	}

	runs := make([]int, len(totalWidths))
	copy(runs, totalWidths[:])
	return runs, nil
}

// runsToBarcode converts alternating white/black run lengths, starting with
// white, into a 1D barcode. GS1 DataBar symbols have varying bar widths.
func runsToBarcode(kind, content string, runs []int) (barcode.Barcode, error) {
	total := 0
	for _, run := range runs {
		if run <= 0 {
			return nil, fmt.Errorf("%s: invalid module width", kind)
		}
		total += run
	}
	if total == 0 {
		return nil, fmt.Errorf("%s: empty symbol", kind)
	}
	list := utils.NewBitList(0)
	black := false
	for _, run := range runs {
		for i := 0; i < run; i++ {
			list.AddBit(black)
		}
		black = !black
	}
	return utils.New1DCode(kind, content, list), nil
}
