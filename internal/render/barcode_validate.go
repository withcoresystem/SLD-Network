package render

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/withcoresystem/sld-network/internal/label"
)

// validateBarcode rejects data that the selected symbology cannot represent
// faithfully. Encoders in third-party libraries are intentionally permissive
// in a few places (trimming, uppercasing or silently dropping characters), so
// validation happens before encoding to keep the printed data identical to the
// data the user sees in the designer.
func validateBarcode(b *label.Barcode) error {
	if b == nil {
		return fmt.Errorf("barcode data is missing")
	}
	data := strings.TrimSpace(b.Data)
	if data == "" {
		return fmt.Errorf("barcode data is empty")
	}
	sym := strings.ToLower(strings.TrimSpace(b.Symbology))
	switch sym {
	case "code128":
		for _, r := range data {
			if r < 0x20 || r > 0x7e {
				return fmt.Errorf("Code 128 supports printable ASCII only")
			}
		}
	case "gs1-128", "gs1128", "gs1_128":
		if _, err := parseGS1ElementString(data); err != nil {
			return err
		}
	case "code39":
		if err := validateCode39(data); err != nil {
			return err
		}
	case "code93":
		if err := validateCode93(data); err != nil {
			return err
		}
	case "ean13", "ean":
		return validateGTIN(data, 12, "EAN-13")
	case "ean8":
		return validateGTIN(data, 7, "EAN-8")
	case "upca":
		return validateGTIN(data, 11, "UPC-A")
	case "upce", "upc-e":
		_, err := encodeUPCE(data)
		return err
	case "gs1databar", "databar", "rss14", "gs1databartruncated", "databartruncated",
		"gs1databarstacked", "databarstacked", "gs1databarstackedomni", "databarstackedomni":
		return validateDataBar(data, false)
	case "gs1databarlimited", "databarlimited":
		return validateDataBar(data, true)
	case "gs1databarexpanded", "databarexpanded", "gs1databarexpandedstacked", "databarexpandedstacked":
		return requireGS1ElementString(data)
	case "itf", "interleaved2of5":
		if !digitsOnly(data) {
			return fmt.Errorf("ITF needs digits only")
		}
		if len(data)%2 != 0 {
			return fmt.Errorf("ITF needs an even number of digits")
		}
	case "itf14", "ean14":
		return validateGTIN(data, 13, "ITF-14")
	case "codabar":
		return validateCodabar(data)
	case "industrial2of5", "industrial25", "matrix2of5", "matrix25", "msi":
		if !digitsOnly(data) {
			return fmt.Errorf("digits only")
		}
	case "postnet":
		if !digitsOnly(data) || (len(data) != 5 && len(data) != 6 && len(data) != 9 && len(data) != 11) {
			return fmt.Errorf("POSTNET needs 5, 6, 9 or 11 digits")
		}
	case "upcaddon", "eanaddon", "addon":
		if !digitsOnly(data) || (len(data) != 2 && len(data) != 5) {
			return fmt.Errorf("UPC/EAN add-on needs 2 or 5 digits")
		}
	case "bookland", "isbn":
		if _, err := normalizeBookland(data); err != nil {
			return err
		}
	case "uspsimb", "imb", "usps":
		if !digitsOnly(data) || (len(data) != 20 && len(data) != 25 && len(data) != 29 && len(data) != 31) {
			return fmt.Errorf("USPS Intelligent Mail needs a 20-digit tracking code plus an optional 5, 9 or 11 digit routing code")
		}
		if data[1] > '4' {
			return fmt.Errorf("USPS Intelligent Mail second barcode ID digit must be 0-4")
		}
	case "qr":
		if len([]byte(data)) > 2953 {
			return fmt.Errorf("QR payload is too long (maximum about 2,900 bytes)")
		}
	case "microqr":
		if len([]byte(data)) > 35 {
			return fmt.Errorf("Micro QR payload is too long (maximum about 35 bytes)")
		}
	case "rmqr":
		if len([]byte(data)) > 150 {
			return fmt.Errorf("rMQR payload is too long (maximum about 150 bytes)")
		}
	case "datamatrix":
		if len([]byte(data)) > 1555 {
			return fmt.Errorf("Data Matrix payload is too long (maximum about 1,500 bytes)")
		}
	case "gs1datamatrix":
		if err := requireGS1ElementString(data); err != nil {
			return err
		}
		if len([]byte(data)) > 1555 {
			return fmt.Errorf("GS1 Data Matrix payload is too long (maximum about 1,500 bytes)")
		}
	case "pdf417":
		if len([]byte(data)) > 1850 {
			return fmt.Errorf("PDF417 payload is too long (maximum about 1,800 bytes)")
		}
	case "micropdf417":
		if len([]byte(data)) > 250 {
			return fmt.Errorf("MicroPDF417 payload is too long (maximum about 250 bytes)")
		}
	case "maxicode":
		if len([]byte(data)) > 93 {
			return fmt.Errorf("MaxiCode payload is too long (maximum about 93 characters)")
		}
	case "aztec":
		if len([]byte(data)) > 1914 {
			return fmt.Errorf("Aztec payload is too long (maximum about 1,900 bytes)")
		}
	case "gs1qr":
		if err := requireGS1ElementString(data); err != nil {
			return err
		}
		if len([]byte(data)) > 2953 {
			return fmt.Errorf("GS1 QR payload is too long (maximum about 2,900 bytes)")
		}
	}
	return nil
}

func validateCode39(data string) error {
	for _, r := range data {
		if r == '*' {
			return fmt.Errorf("Code 39 reserves * for start/stop characters")
		}
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || r == ' ' || strings.ContainsRune("-.$/+%", r) {
			continue
		}
		return fmt.Errorf("Code 39 accepts 0-9, A-Z, space and - . $ / + %% only; use uppercase letters")
	}
	return nil
}

func validateCode93(data string) error {
	for _, r := range data {
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || r == ' ' || strings.ContainsRune("-.$/+%", r) {
			continue
		}
		return fmt.Errorf("Code 93 accepts 0-9, A-Z, space and - . $ / + %% only; use uppercase letters")
	}
	return nil
}

func validateCodabar(data string) error {
	upper := strings.ToUpper(strings.TrimSpace(data))
	if len(upper) == 0 {
		return fmt.Errorf("Codabar data is empty")
	}
	start := 0
	end := len(upper)
	if upper[0] >= 'A' && upper[0] <= 'D' {
		start = 1
	}
	if end > start && upper[end-1] >= 'A' && upper[end-1] <= 'D' {
		end--
	}
	body := upper[start:end]
	if body == "" {
		return fmt.Errorf("Codabar needs data between optional A-D start/stop characters")
	}
	for _, r := range body {
		if (r >= '0' && r <= '9') || strings.ContainsRune("-$:/.+", r) {
			continue
		}
		return fmt.Errorf("Codabar accepts digits and - $ : / . + between optional A-D start/stop")
	}
	return nil
}

func digitsOnly(value string) bool {
	if value == "" {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

func eanCheckDigit(body string) int {
	sum := 0
	for i := 0; i < len(body); i++ {
		d, _ := strconv.Atoi(string(body[len(body)-1-i]))
		if i%2 == 0 {
			sum += d * 3
		} else {
			sum += d
		}
	}
	return (10 - sum%10) % 10
}

func validateGTIN(value string, bodyLength int, name string) error {
	if !digitsOnly(value) {
		return fmt.Errorf("%s must contain digits only", name)
	}
	if len(value) == bodyLength {
		return nil
	}
	if len(value) == bodyLength+1 {
		expected := eanCheckDigit(value[:bodyLength])
		if int(value[bodyLength]-'0') == expected {
			return nil
		}
		return fmt.Errorf("%s check digit is invalid; expected %d", name, expected)
	}
	return fmt.Errorf("%s needs %d digits, or %d digits including the check digit", name, bodyLength, bodyLength+1)
}

func validateDataBar(value string, limited bool) error {
	raw := strings.TrimSpace(value)
	if strings.HasPrefix(raw, "(") {
		end := strings.IndexByte(raw, ')')
		if end < 0 {
			return fmt.Errorf("GS1 DataBar has an unterminated application identifier")
		}
		if raw[1:end] != "01" {
			return fmt.Errorf("GS1 DataBar supports application identifier (01) only")
		}
		raw = raw[end+1:]
	}
	if !digitsOnly(raw) {
		return fmt.Errorf("GS1 DataBar must contain digits only")
	}
	if len(raw) != 13 && len(raw) != 14 {
		return fmt.Errorf("GS1 DataBar needs 13 digits or 14 digits with a check digit")
	}
	body := raw[:13]
	expected := eanCheckDigit(body)
	if len(raw) == 14 && int(raw[13]-'0') != expected {
		return fmt.Errorf("GS1 DataBar check digit is invalid; expected %d", expected)
	}
	if limited && body[0] != '0' && body[0] != '1' {
		return fmt.Errorf("GS1 DataBar Limited needs a value starting with 0 or 1")
	}
	return nil
}
