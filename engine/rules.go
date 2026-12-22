package engine

import (
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Kind says what a finding is.
type Kind string

const (
	Person   Kind = "name"
	Email    Kind = "email"
	Phone    Kind = "phone"
	Card     Kind = "card"
	IBAN     Kind = "iban"
	Aadhaar  Kind = "aadhaar"
	PAN      Kind = "pan"
	GSTIN    Kind = "gstin"
	UPI      Kind = "upi"
	SSN      Kind = "ssn"
	NINO     Kind = "nino"
	Passport Kind = "passport"
	Account  Kind = "account"
	Birth    Kind = "birthdate"
	Address  Kind = "address"
	IP       Kind = "ip"
	MAC      Kind = "mac"
	Key      Kind = "key"
	Password Kind = "password"
	PEM      Kind = "private key"
	Wallet   Kind = "wallet"
	Custom   Kind = "custom"
)

// Kinds lists every category a user can switch off.
var Kinds = []Kind{Person, Email, Phone, Address, Birth, Card, Account, IBAN, Aadhaar, PAN, GSTIN, UPI, SSN, NINO,
	Passport, IP, MAC, Key, Password, PEM, Wallet, Custom}

// rule finds one kind of value. Rules are tried in order; when two overlap
// the earlier one wins.
type rule struct {
	kind  Kind
	hint  []string // skip the regexp unless one of these occurs (lower case)
	digit bool     // skip the regexp unless the text has a digit
	re    *regexp.Regexp
	group int
	ok    func(v string) bool
}

func rx(s string) *regexp.Regexp { return regexp.MustCompile(s) }

var rules = []rule{
	{kind: PEM, hint: []string{"private key"}, re: rx(`-----BEGIN [A-Z ]*PRIVATE KEY(?: BLOCK)?-----[\s\S]*?(?:-----END [A-Z ]*PRIVATE KEY(?: BLOCK)?-----|\z)`)},

	// Keys with a published prefix.
	{kind: Key, hint: []string{"sk-"}, re: rx(`sk-[A-Za-z0-9_-]{16,}`), ok: hasDigit},
	{kind: Key, hint: []string{"akia", "asia"}, re: rx(`(?:AKIA|ASIA)[A-Z0-9]{16}`)},
	{kind: Key, hint: []string{"gh"}, re: rx(`gh[pousr]_[A-Za-z0-9]{30,}`)},
	{kind: Key, hint: []string{"github_pat_"}, re: rx(`github_pat_[A-Za-z0-9_]{40,}`)},
	{kind: Key, hint: []string{"glpat-"}, re: rx(`glpat-[A-Za-z0-9_-]{16,}`)},
	{kind: Key, hint: []string{"aiza"}, re: rx(`AIza[A-Za-z0-9_-]{30,}`)},
	{kind: Key, hint: []string{"xox"}, re: rx(`xox[abeoprs]-[A-Za-z0-9-]{10,}`)},
	{kind: Key, hint: []string{"k_live_", "k_test_", "whsec_"}, re: rx(`(?:[srp]k_(?:live|test)|whsec)_[A-Za-z0-9]{12,}`)},
	{kind: Key, hint: []string{"rzp_"}, re: rx(`rzp_(?:live|test)_[A-Za-z0-9]{10,}`)},
	{kind: Key, hint: []string{"hf_"}, re: rx(`hf_[A-Za-z0-9]{30,}`)},
	{kind: Key, hint: []string{"npm_"}, re: rx(`npm_[A-Za-z0-9]{30,}`)},
	{kind: Key, hint: []string{"sg."}, re: rx(`SG\.[A-Za-z0-9_-]{16,}\.[A-Za-z0-9_-]{16,}`)},
	{kind: Key, hint: []string{"eyj"}, re: rx(`eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]*`)},
	{kind: Key, hint: []string{"bearer "}, re: rx(`(?i)bearer\s+([A-Za-z0-9._~+/=-]{16,})`), group: 1, ok: hasDigit},

	// scheme://user:password@host
	{kind: Password, hint: []string{"://"}, re: rx(`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s:/@]*:([^\s/@]{3,})@`), group: 1, ok: notPlaceholder},
	// password: hunter2, DB_PASS=..., "client_secret": "..."
	{kind: Password, hint: secretHints, re: rx(`(?i)(?:password|passwd|passcode|passwort|pwd|db_pass)["']?\s*(?:=>|:=|[:=]|\bis\b)\s*(?:"([^"\n]{4,})"|'([^'\n]{4,})'|([^\s"',;]{4,}))`), group: -1, ok: passwordish},
	{kind: Key, hint: secretHints, re: rx(`(?i)(?:secret|token|api[_-]?key|access[_-]?key|private[_-]?key|auth[_-]?key|encryption[_-]?key|client[_-]?secret)["']?\s*(?:=>|:=|[:=]|\bis\b)\s*(?:"([^"\n]{8,})"|'([^'\n]{8,})'|([^\s"',;]{8,}))`), group: -1, ok: secretish},

	{kind: Email, hint: []string{"@"}, re: rx(`[A-Za-z0-9][A-Za-z0-9._%+-]*@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`), ok: realEmail},
	{kind: UPI, hint: []string{"@"}, re: rx(`[A-Za-z0-9][A-Za-z0-9._-]{1,}@(?:upi|ybl|ibl|axl|apl|paytm|ptaxis|ptyes|ptsbi|pthdfc|ok(?:axis|hdfcbank|icici|sbi)|icici|sbi|hdfcbank|axisbank|kotak|yesbank|idfcbank|jupiteraxis|fbl|waicici|wahdfcbank|wasbi|waaxis|naviaxis|slc)`)},

	{kind: GSTIN, digit: true, re: rx(`[0-3][0-9][A-Z]{5}[0-9]{4}[A-Z][0-9A-Z]Z[0-9A-Z]`)},
	{kind: PAN, digit: true, re: rx(`[A-Z]{3}[PCHFATBLJG][A-Z][0-9]{4}[A-Z]`)},
	{kind: IBAN, digit: true, re: rx(`[A-Z]{2}[0-9]{2}(?: ?[A-Z0-9]{4}){2,7}(?: ?[A-Z0-9]{1,4})?`), ok: iban},
	{kind: Card, digit: true, re: rx(`[2-6][0-9]{3}[ -]?[0-9]{4}[ -]?[0-9]{4}[ -]?[0-9]{1,7}|3[47][0-9]{2}[ -]?[0-9]{6}[ -]?[0-9]{5}`), ok: luhn},
	{kind: Aadhaar, digit: true, re: rx(`[2-9][0-9]{3}[ -]?[0-9]{4}[ -]?[0-9]{4}`), ok: verhoeff},
	{kind: Aadhaar, hint: []string{"aadhaar", "aadhar", "uidai"}, re: rx(`(?i)(?:aadhaa?r|uidai)[^\d\n]{0,24}([0-9]{4}[ -]?[0-9]{4}[ -]?[0-9]{4})`), group: 1},
	{kind: SSN, digit: true, re: rx(`[0-8][0-9]{2}-[0-9]{2}-[0-9]{4}`), ok: ssn},
	{kind: SSN, hint: []string{"ssn", "social security"}, re: rx(`(?i)(?:ssn|social security)[^\d\n]{0,24}([0-8][0-9]{2}[ -]?[0-9]{2}[ -]?[0-9]{4})`), group: 1, ok: ssn},
	{kind: NINO, digit: true, re: rx(`[A-CEGHJ-PR-TW-Z][A-CEGHJ-NPR-TW-Z] ?[0-9]{2} ?[0-9]{2} ?[0-9]{2} ?[A-D]`)},
	{kind: Passport, hint: []string{"passport"}, re: rx(`(?i)passport[^\n]{0,20}?[\s:#]([A-Z]{0,2}[0-9]{6,9})`), group: 1},
	{kind: Account, hint: []string{"account", "acct", "a/c", "acc no"}, re: rx(`(?i)(?:account|acct|a/c|acc)\b[^\d\n]{0,20}([0-9][0-9 -]{6,20}[0-9])`), group: 1, ok: digitsBetween(7, 20)},
	{kind: Birth, hint: []string{"birth", "dob", "d.o.b", "born"}, re: rx(`(?i)(?:\bdate of birth|\bdob|\bd\.o\.b\.?|\bborn(?: on)?|\bbirth ?(?:date|day))[^\w\n]{0,4}(?:is |was |on )?\s*([0-3]?[0-9][/.-][0-3]?[0-9][/.-](?:19|20)?[0-9]{2}|(?:19|20)[0-9]{2}-[01][0-9]-[0-3][0-9]|[0-3]?[0-9](?:st|nd|rd|th)? ` + monthRx + `,? (?:19|20)[0-9]{2}|` + monthRx + ` [0-3]?[0-9](?:st|nd|rd|th)?,? (?:19|20)[0-9]{2})`), group: 1},

	{kind: MAC, hint: []string{":", "-"}, digit: true, re: rx(`(?i)[0-9a-f]{2}(?::[0-9a-f]{2}){5}|[0-9a-f]{2}(?:-[0-9a-f]{2}){5}`)},
	{kind: IP, hint: []string{"."}, digit: true, re: rx(`(?:25[0-5]|2[0-4][0-9]|1[0-9]{2}|[1-9]?[0-9])(?:\.(?:25[0-5]|2[0-4][0-9]|1[0-9]{2}|[1-9]?[0-9])){3}`), ok: realIPv4},
	{kind: IP, hint: []string{":"}, digit: true, re: rx(`(?i)(?:[0-9a-f]{1,4}:){7}[0-9a-f]{1,4}|(?:[0-9a-f]{1,4}:){2,6}(?::[0-9a-f]{1,4}){1,5}`)},
	{kind: Wallet, hint: []string{"0x"}, re: rx(`0x[a-fA-F0-9]{40}`)},
	{kind: Wallet, hint: []string{"bc1"}, re: rx(`bc1[a-z0-9]{25,59}`)},

	{kind: Phone, digit: true, re: rx(`\+[0-9]{1,3}[ .-]?(?:\([0-9]{1,4}\)[ .-]?)?[0-9]{2,12}(?:[ .-]?[0-9]{2,12}){0,4}`), ok: digitsBetween(9, 15)},
	{kind: Phone, digit: true, re: rx(`\([2-9][0-9]{2}\) ?[2-9][0-9]{2}[ .-]?[0-9]{4}|[2-9][0-9]{2}[.-][2-9][0-9]{2}[.-][0-9]{4}`)},
	{kind: Phone, digit: true, re: rx(`0?[6-9][0-9]{4}[ -]?[0-9]{5}`), ok: digitsBetween(10, 11)},
	{kind: Phone, digit: true, re: rx(`07[0-9]{3} ?[0-9]{3} ?[0-9]{3}`)},
	{kind: Phone, hint: []string{"phone", "mobile", "call", "tel", "whatsapp", "cell", "contact"}, re: rx(`(?i)\b(?:phone|mobile|call(?: me)?(?: at| on)?|tel|whatsapp|cell|contact)\b[^\d\n+(]{0,16}(\(?[0-9][0-9 ().-]{6,16}[0-9])`), group: 1, ok: digitsBetween(7, 13)},

	{kind: Address, digit: true, re: rx(`(?:(?i:flat|house|h\.?no\.?|plot|apt|apartment|unit|suite)[ .:#-]*[A-Z0-9/-]{1,8},? )?[0-9]{1,5}[A-Za-z]?(?:[/-][0-9]{1,4}[A-Za-z]?)?,? (?:[A-Z][A-Za-z.'’-]*|[0-9]{1,3}(?:st|nd|rd|th))(?: (?:[A-Z][A-Za-z.'’-]*|[0-9]{1,3}(?:st|nd|rd|th))){0,3} (?:Street|St|Road|Rd|Avenue|Ave|Lane|Ln|Drive|Dr|Boulevard|Blvd|Court|Ct|Place|Pl|Way|Terrace|Close|Crescent|Square|Marg|Nagar|Colony|Enclave|Vihar|Sarani|Layout|Main Road|Cross)\b(?:\.?,? (?:Apt|Apartment|Suite|Unit|Flat|#) ?[A-Za-z0-9-]{1,6})?`)},

	// A long random string with no known prefix.
	{kind: Key, digit: true, re: rx(`[A-Za-z0-9+/_-]{32,180}={0,2}`), ok: looksRandom},
}

const monthRx = `(?:Jan(?:uary)?|Feb(?:ruary)?|Mar(?:ch)?|Apr(?:il)?|May|June?|July?|Aug(?:ust)?|Sep(?:t(?:ember)?)?|Oct(?:ober)?|Nov(?:ember)?|Dec(?:ember)?)`

var secretHints = []string{"passw", "passcode", "pwd", "db_pass", "secret", "token", "key"}

func hasDigit(v string) bool { return strings.ContainsAny(v, "0123456789") }

func digitsBetween(lo, hi int) func(string) bool {
	return func(v string) bool { n := len(digitsOf(v)); return n >= lo && n <= hi }
}

func ssn(v string) bool {
	d := digitsOf(v)
	return len(d) == 9 && !(d[0] == 0 && d[1] == 0 && d[2] == 0) && !(d[0] == 6 && d[1] == 6 && d[2] == 6) &&
		d[3]+d[4] > 0 && d[5]+d[6]+d[7]+d[8] > 0
}

// realEmail skips addresses reserved for documentation and package-style
// tokens such as git@github.com.
func realEmail(v string) bool {
	l := strings.ToLower(v)
	for _, s := range []string{"@example.com", "@example.org", "@example.net", "git@github.com", "git@gitlab.com", "noreply@"} {
		if strings.HasSuffix(l, s) || strings.HasPrefix(l, s) {
			return false
		}
	}
	return !strings.HasSuffix(l, ".png") && !strings.HasSuffix(l, ".jpg")
}

// realIPv4 keeps loopback, unspecified, documentation and mask addresses.
func realIPv4(v string) bool {
	for _, p := range []string{"127.", "0.", "255.", "192.0.2.", "198.51.100.", "203.0.113."} {
		if strings.HasPrefix(v, p) {
			return false
		}
	}
	return true
}

func notPlaceholder(v string) bool {
	l := strings.ToLower(v)
	if strings.ContainsAny(v, "<>{}$") || strings.Trim(l, "*x.•") == "" {
		return false
	}
	if len(v) > 32 {
		return true // long enough to be a key whatever words it happens to contain
	}
	for _, s := range []string{"your", "changeme", "example", "placeholder", "process.env", "getenv", "environ", "redacted"} {
		if strings.Contains(l, s) {
			return false
		}
	}
	return true
}

var typeWords = map[string]bool{"string": true, "str": true, "text": true, "varchar": true, "char": true, "required": true,
	"optional": true, "true": true, "false": true, "null": true, "none": true, "undefined": true, "password": true,
	"token": true, "secret": true, "incorrect": true, "invalid": true, "wrong": true, "missing": true, "expired": true}

var codeRx = rx(`^[A-Za-z_][\w.]*(?:\[.*|\(.*)?$`)

func passwordish(v string) bool {
	if !notPlaceholder(v) || typeWords[strings.ToLower(v)] || strings.Contains(v, "(") && strings.Contains(v, ")") {
		return false
	}
	return hasDigit(v) || strings.ContainsAny(v, "!@#%^&*+=~?")
}

func secretish(v string) bool {
	if !passwordish(v) || strings.Contains(v, " ") {
		return false
	}
	return hasDigit(v) && !(codeRx.MatchString(v) && entropy(v) < 3)
}

func entropy(s string) float64 {
	var n [256]float64
	for i := 0; i < len(s); i++ {
		n[s[i]]++
	}
	e := 0.0
	for _, c := range n {
		if c > 0 {
			p := c / float64(len(s))
			e -= p * math.Log2(p)
		}
	}
	return e
}

// looksRandom accepts dense mixed-case strings and rejects words, paths,
// hashes and UUIDs, which are common in code and rarely secret.
func looksRandom(v string) bool {
	var up, low, dig, sep int
	for i := 0; i < len(v); i++ {
		switch c := v[i]; {
		case c >= 'A' && c <= 'Z':
			up++
		case c >= 'a' && c <= 'z':
			low++
		case c >= '0' && c <= '9':
			dig++
		default:
			sep++
		}
	}
	return up > 4 && low > 4 && dig > 3 && sep*8 < len(v) && entropy(v) > 4.3
}

// bounded reports whether text[s:e] stands alone rather than inside a longer
// word or number.
func bounded(text string, s, e int) bool {
	if s >= e {
		return false
	}
	first, _ := utf8.DecodeRuneInString(text[s:])
	last, _ := utf8.DecodeLastRuneInString(text[:e])
	if s > 0 {
		p, _ := utf8.DecodeLastRuneInString(text[:s])
		if alnum(first) && alnum(p) {
			return false
		}
	}
	if e < len(text) {
		n, _ := utf8.DecodeRuneInString(text[e:])
		if alnum(last) && alnum(n) {
			return false
		}
	}
	return true
}

func alnum(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) }

// partOfNumber rejects digits cut out of a longer number such as 1.2345678901
// or 12-9876543210-55.
func partOfNumber(text string, s, e int) bool {
	dig := func(i int) bool { return i >= 0 && i < len(text) && text[i] >= '0' && text[i] <= '9' }
	if s >= 2 && dig(s) && (text[s-1] == '.' || text[s-1] == '-' || text[s-1] == '/') && dig(s-2) {
		return true
	}
	return e+1 < len(text) && dig(e-1) && (text[e] == '.' || text[e] == '-' || text[e] == '/') && dig(e+1)
}
