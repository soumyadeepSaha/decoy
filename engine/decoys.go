package engine

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// stream is a deterministic source of choices, keyed by the session key and
// the real value, so one value always gets one decoy.
type stream struct {
	key  []byte
	seed string
	n    uint32
	buf  []byte
}

func newStream(key []byte, seed string) *stream { return &stream{key: key, seed: seed} }

func (s *stream) next() uint32 {
	if len(s.buf) < 4 {
		h := hmac.New(sha256.New, s.key)
		h.Write(binary.LittleEndian.AppendUint32(nil, s.n))
		h.Write([]byte(s.seed))
		s.buf = h.Sum(nil)
		s.n++
	}
	v := binary.LittleEndian.Uint32(s.buf)
	s.buf = s.buf[4:]
	return v
}

func (s *stream) intn(n int) int         { return int(s.next() % uint32(n)) }
func (s *stream) of(xs []string) string  { return xs[s.intn(len(xs))] }
func (s *stream) letter(set string) byte { return set[s.intn(len(set))] }
func (s *stream) digit(from int) byte    { return byte('0' + from + s.intn(10-from)) }
func (s *stream) digits(n int) string    { return s.from("0123456789", n) }
func (s *stream) from(set string, n int) string {
	b := make([]byte, max(n, 0))
	for i := range b {
		b[i] = s.letter(set)
	}
	return string(b)
}

const (
	upperSet = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	lowerSet = "abcdefghijkmnopqrstuvwxyz"
	mixedSet = upperSet + lowerSet + "23456789"
)

// Decoy names. First names are ones used for any gender, so swapping a name
// never tells the assistant something false about pronouns. None is an
// everyday English word, so restoring them cannot hit ordinary text.
var firstPool = strings.Fields(`Rowan Emery Arden  Sasha Jules Quinn Remy Ellis Noel Tatum Kerry Rory Shae
Blair Devin Kendall Lennon  Reese  Teagan Whitney Alexis Ainsley    Hollis Jocelyn
Kieran Lindsay   Peyton Rafferty    Wynn Yael   Bellamy Corin Dorian 
Florian Greer   Jory Kiran Lior  Nico  Perrin   Tierney  Valen`)

var lastPool = strings.Fields(`Hartwell Lindqvist Okonjo Varga Castellan Thorne Abernathy Bexley Calloway Drummond
Eastwick Fairbairn Galbraith Hargrove Ingleby Jessop Kirkwood Lockhart Merriweather Northcott Ormsby Pemberton
Quillen Ravenel Stanhope Trevelyan Underhill Vandermeer Whitlock Yarborough Zeller Ashdown Birchall 
Dunmore Ellery Farnham Gresham Holloway Iverson Jernigan Kingsley Lathrop Montrose  Oakhurst Prescott
Radcliffe Sinclair Templeton Vossler  Aldridge Blackwood Corbett Delacroix Everhart Fenwick Garrick Hathaway
Isherwood  Langford Maddox Norwood Osgood Penhallow Rockwell Strickland Thackeray Ulrich Vickers Winslow`)

var streetPool = strings.Fields(`Juniper Alder Hawthorn Cypress Magnolia Sycamore Larkspur Bramble Heron Kingfisher
Foxglove Wisteria Mulberry Tamarind Banyan Gulmohar Ashoka Peepal Cedarwood Rosewood Willowbrook Millbrook Fernhill
Larchmont Briarwood Stonebridge Thornbury Elmhurst`)

// overlay writes digits into the digit positions of pattern, right-aligned,
// keeping spaces, dashes and brackets.
func overlay(pattern, digits string) string {
	b := []byte(pattern)
	j := len(digits) - 1
	for i := len(b) - 1; i >= 0 && j >= 0; i-- {
		if b[i] >= '0' && b[i] <= '9' {
			b[i] = digits[j]
			j--
		}
	}
	return string(b)
}

func onlyDigits(s string) string {
	d := digitsOf(s)
	for i := range d {
		d[i] += '0'
	}
	return string(d)
}

// seedOf is what two spellings of one value share, so "+91 98765 43210" and
// "9876543210" get the same decoy digits.
func seedOf(k Kind, v string) string {
	switch k {
	case Phone:
		d := onlyDigits(v)
		if len(d) > 10 {
			d = d[len(d)-10:]
		}
		return d
	case Card, Aadhaar, SSN, Account:
		return onlyDigits(v)
	}
	return v
}

// mint makes a decoy: same shape as v, plausible to a reader, and invalid in
// the real world by construction (see TestDecoysAreNeverReal).
func mint(s *stream, k Kind, v string) string {
	switch k {
	case Email:
		// example.* is reserved by RFC 2606 and can never receive mail.
		return strings.ToLower(s.of(firstPool)+"."+s.of(lastPool)) + strconv.Itoa(10+s.intn(90)) + "@example." + s.of([]string{"com", "org", "net"})

	case UPI:
		return strings.ToLower(s.of(firstPool)) + s.digits(4) + "@decoyupi"

	case Phone:
		d := onlyDigits(v)
		nat := 10
		if len(d) < 10 {
			nat = len(d)
		}
		cc := d[:len(d)-nat]
		if (cc == "" || cc == "1") && len(d) >= 10 && strings.ContainsAny(v, "(.-") && d[len(d)-10] >= '2' && !indian(v) || cc == "1" {
			// 555-01xx is set aside for fiction in North America.
			return overlay(v, cc+strconv.Itoa(2+s.intn(7))+s.digits(2)+"55501"+s.digits(2))
		}
		// Elsewhere no national number starts with 00.
		return overlay(v, cc+"00"+s.digits(nat-2))

	case Card:
		d := onlyDigits(v)
		for {
			c := d[:1] + s.digits(len(d)-1)
			if !luhn(c) {
				return overlay(v, c)
			}
		}

	case Aadhaar: // never issued starting with 0 or 1
		return overlay(v, "1"+s.digits(11))

	case SSN: // area 000 is never issued
		return overlay(v, "000"+strconv.Itoa(10+s.intn(90))+strconv.Itoa(1000+s.intn(9000)))

	case Account:
		d := onlyDigits(v)
		return overlay(v, "000"+s.digits(len(d)-3))

	case PAN: // X is not a holder type
		return s.from(upperSet, 3) + "X" + s.from(upperSet, 1) + s.digits(4) + s.from(upperSet, 1)

	case GSTIN: // there is no state 00
		return "00" + s.from(upperSet, 3) + "X" + s.from(upperSet, 1) + s.digits(4) + s.from(upperSet, 1) + "1Z" + s.from(upperSet, 1)

	case IBAN: // check digits 00 are never valid
		b := []byte(v)
		seen := 0
		for i := range b {
			if b[i] == ' ' {
				continue
			}
			seen++
			switch {
			case seen <= 2:
			case seen <= 4:
				b[i] = '0'
			case b[i] >= '0' && b[i] <= '9':
				b[i] = s.digit(0)
			default:
				b[i] = s.letter(upperSet)
			}
		}
		if iban(string(b)) { // 00 is congruent to 97, so one in 97 slips through
			return mint(s, k, v)
		}
		return string(b)

	case NINO: // ZZ is an administrative placeholder prefix
		out := "ZZ" + s.digits(6) + "A"
		if strings.Contains(v, " ") {
			return "ZZ " + out[2:4] + " " + out[4:6] + " " + out[6:8] + " A"
		}
		return out

	case Passport:
		n := len(v)
		return ("X000" + s.digits(max(n-4, 3)))[:max(n, 7)]

	case Birth:
		return shiftDate(s, v)

	case IP:
		if strings.Contains(v, ":") { // RFC 3849
			return "2001:db8::" + strconv.FormatUint(uint64(0x1000+s.intn(0xe000)), 16) + ":" + strconv.FormatUint(uint64(0x1000+s.intn(0xe000)), 16)
		}
		// RFC 5737
		return s.of([]string{"203.0.113.", "198.51.100.", "192.0.2."}) + strconv.Itoa(1+s.intn(254))

	case MAC: // RFC 7042 documentation block
		sep := string(v[2])
		h := strconv.FormatUint(uint64(256+s.intn(256)), 16)[1:]
		return strings.Join([]string{"00", "00", "5E", "00", "53", strings.ToUpper(h)}, sep)

	case Wallet:
		if strings.HasPrefix(v, "0x") {
			return "0xDEC0DEC0" + s.from("0123456789abcdef", 32)
		}
		return "bc1qdecoy" + s.from("023456789acdefghjklmnpqrstuvwxyz", max(len(v)-9, 16))

	case Address:
		return mintAddress(s, v)

	case PEM:
		head, _, _ := strings.Cut(v, "\n")
		label := strings.TrimSuffix(strings.TrimPrefix(strings.TrimRight(head, "\r "), "-----BEGIN "), "-----")
		if i := strings.Index(label, "-----"); i >= 0 {
			label = label[:i]
		}
		return "-----BEGIN " + label + "-----\nDECOY" + s.from(mixedSet, 43) + "\n-----END " + label + "-----"

	case Password:
		return edges(v, "Decoy"+s.from(mixedSet, max(6, min(len(v)-5, 20))))

	case Key:
		return edges(v, keyPrefix(v)+"DECOY"+s.from(mixedSet, max(12, min(len(v)-len(keyPrefix(v))-5, 40))))

	case Custom:
		return edges(v, "Project"+s.of(streetPool)+s.digits(2))
	}
	return "Decoy" + s.from(mixedSet, 10)
}

// edges gives d a symbol wherever v begins or ends with one. Otherwise the
// decoy could fuse with a neighbouring word and never be recognised again.
func edges(v, d string) string {
	first, _ := utf8.DecodeRuneInString(v)
	last, _ := utf8.DecodeLastRuneInString(v)
	if !alnum(first) {
		d = "!" + d
	}
	if !alnum(last) {
		d += "!"
	}
	return d
}

func indian(v string) bool {
	d := onlyDigits(v)
	return len(d) == 10 && d[0] >= '6' && !strings.ContainsAny(v, "(.")
}

func keyPrefix(v string) string {
	for _, p := range []string{"sk-ant-api03-", "sk-ant-", "sk-proj-", "sk-", "AKIA", "ASIA", "github_pat_", "ghp_", "gho_", "ghu_", "ghs_", "ghr_",
		"glpat-", "AIza", "xoxb-", "xoxp-", "xapp-", "sk_live_", "sk_test_", "pk_live_", "pk_test_", "rk_live_", "whsec_", "rzp_live_", "rzp_test_", "hf_", "npm_", "SG.", "eyJ"} {
		if strings.HasPrefix(v, p) {
			return p
		}
	}
	return ""
}

func mintAddress(s *stream, v string) string {
	// Keep the street type so "Road" stays a road; replace everything else.
	kind := "Street"
	for _, w := range strings.FieldsFunc(v, func(r rune) bool { return !unicode.IsLetter(r) }) {
		switch w {
		case "Street", "St", "Road", "Rd", "Avenue", "Ave", "Lane", "Ln", "Drive", "Boulevard", "Blvd", "Court", "Ct", "Place", "Way",
			"Terrace", "Close", "Crescent", "Square", "Marg", "Nagar", "Colony", "Enclave", "Vihar", "Sarani", "Layout":
			kind = w
		}
	}
	return strconv.Itoa(100+s.intn(900)) + " " + s.of(streetPool) + " " + kind
}

var monthNames = strings.Fields("January February March April May June July August September October November December")

// shiftDate changes day and month and keeps the year and layout, so "how old
// is she" still gets a sensible answer.
func shiftDate(s *stream, v string) string {
	b := []byte(v)
	i := 0
	var parts [][2]int
	for i < len(b) {
		if b[i] < '0' || b[i] > '9' {
			i++
			continue
		}
		j := i
		for j < len(b) && b[j] >= '0' && b[j] <= '9' {
			j++
		}
		parts = append(parts, [2]int{i, j})
		i = j
	}
	out := v
	named := strings.IndexFunc(v, unicode.IsLetter) >= 0 && monthRe.MatchString(v)
	limit := len(parts) - 1 // last part is the year
	from := 0
	if len(parts) == 3 && parts[0][1]-parts[0][0] == 4 { // ISO: year first
		from, limit = 1, 3
	}
	for k := limit - 1; k >= from; k-- {
		p := parts[k]
		n := strconv.Itoa(1 + s.intn(9))
		if p[1]-p[0] == 2 {
			n = "0" + n
		}
		out = out[:p[0]] + n + out[p[1]:]
	}
	if named {
		loc := monthRe.FindStringIndex(out)
		m := s.of(monthNames)
		if loc[1]-loc[0] <= 4 {
			m = m[:3]
		}
		out = out[:loc[0]] + m + out[loc[1]:]
		out = ordinalRe.ReplaceAllString(out, "${1}")
	}
	return out
}

var monthRe = rx(monthRx)
var ordinalRe = rx(`([0-9])(?:st|nd|rd|th)`)
