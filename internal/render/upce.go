package render

import (
	"fmt"
	"strings"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/utils"
)

// UPC-E uses six data digits plus a number system and check digit. The check
// digit selects the odd/even parity pattern of the six left-hand characters.
var upceParity = [10][6]bool{
	{true, true, true, false, false, false},
	{true, true, false, true, false, false},
	{true, true, false, false, true, false},
	{true, true, false, false, false, true},
	{true, false, true, true, false, false},
	{true, false, false, true, true, false},
	{true, false, false, false, true, true},
	{true, false, true, false, true, false},
	{true, false, true, false, false, true},
	{true, false, false, true, false, true},
}

var eanLeftOdd = [10]string{
	"0001101", "0011001", "0010011", "0111101", "0100011",
	"0110001", "0101111", "0111011", "0110111", "0001011",
}

var eanLeftEven = [10]string{
	"0100111", "0110011", "0011011", "0100001", "0011101",
	"0111001", "0000101", "0010001", "0001001", "0010111",
}

func upcCheckDigit(body string) (byte, error) {
	sum := 0
	for i := len(body) - 1; i >= 0; i-- {
		if body[i] < '0' || body[i] > '9' {
			return 0, fmt.Errorf("UPC-E needs digits only")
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

// expandUPCE expands a six-digit UPC-E body to the eleven-digit UPC-A body
// (without the check digit). The final UPC-E digit determines the expansion.
func expandUPCE(numberSystem byte, body string) (string, error) {
	if len(body) != 6 {
		return "", fmt.Errorf("UPC-E needs six data digits")
	}
	if numberSystem != '0' && numberSystem != '1' {
		return "", fmt.Errorf("UPC-E number system must be 0 or 1")
	}
	for i := 0; i < len(body); i++ {
		if body[i] < '0' || body[i] > '9' {
			return "", fmt.Errorf("UPC-E needs digits only")
		}
	}
	d := body
	ns := string(numberSystem)
	switch d[5] {
	case '0', '1', '2':
		return ns + d[0:2] + d[5:6] + "0000" + d[2:5], nil
	case '3':
		return ns + d[0:3] + "00000" + d[3:5], nil
	case '4':
		return ns + d[0:4] + "00000" + d[4:5], nil
	default:
		return ns + d[0:5] + "0000" + d[5:6], nil
	}
}

// encodeUPCE builds a UPC-E symbol. Accepted input:
//
//	6 digits            number system 0, check digit added
//	7 digits            number system + 6 digits, check digit added
//	8 digits            number system + 6 digits + check digit
func encodeUPCE(data string) (barcode.Barcode, error) {
	data = strings.TrimSpace(data)
	if len(data) != 6 && len(data) != 7 && len(data) != 8 {
		return nil, fmt.Errorf("UPC-E needs 6, 7 or 8 digits")
	}
	numberSystem := byte('0')
	body := data
	providedCheck := byte(0)
	switch len(data) {
	case 7:
		numberSystem = data[0]
		body = data[1:]
	case 8:
		numberSystem = data[0]
		body = data[1:7]
		providedCheck = data[7]
	}
	upcaBody, err := expandUPCE(numberSystem, body)
	if err != nil {
		return nil, err
	}
	check, err := upcCheckDigit(upcaBody)
	if err != nil {
		return nil, err
	}
	if providedCheck != 0 && providedCheck != check {
		return nil, fmt.Errorf("UPC-E check digit is invalid; expected %c", check)
	}

	var bits strings.Builder
	bits.WriteString("101")
	for i := 0; i < 6; i++ {
		digit := int(body[i] - '0')
		if upceParity[int(check-'0')][i] {
			bits.WriteString(eanLeftEven[digit])
		} else {
			bits.WriteString(eanLeftOdd[digit])
		}
	}
	bits.WriteString("010101")

	list := utils.NewBitList(0)
	for _, ch := range bits.String() {
		list.AddBit(ch == '1')
	}
	content := string(numberSystem) + body + string(check)
	return utils.New1DCode("UPC-E", content, list), nil
}
