package main

import (
	"strings"
)

func bar(s string) []string { return strings.Split(strings.ReplaceAll(s, "\n", ""), "|") }

var (
	personFields = bar("Name|Full Name|Applicant|Applicant name|Client|Client name|Customer|Customer name|Employee|Employee Name|Guest|Owner|Contact|Contact person|Nominee|Spouse|Father's name|Mother's name|Guardian|Doctor|Consultant|Teacher|Reviewer|Author|Approver|Approved by|Buyer|Seller|Manager|Reporting manager|POC|Assigned to|Assignee|Submitted by|Prepared by|Attn|CC|From|To|Host|Speaker|Referee|Witness|Plaintiff|Defendant|Insured|Policy holder|Traveller|Lead|Interviewer|Interviewee|Recipient|Sender|Payee|Signed by|Ship to|Bill to|Driver|Member|user_name|customer_name|fullName|first_name|contact")
	placeFields  = bar("City|Location|Address|Place|Destination|Origin|State|Country|Branch|Venue|Place of birth|Region|city|location")
	orgFields    = bar("Company|Employer|Organisation|Vendor|Bank|Client|Customer|Supplier|Insurer|Hospital|company|vendor")
	wordFields   = bar("Status|Role|Department|Priority|Subject|Skill|Tool|Type|Category|Stage|Severity|Language|Topic|Project|Position|Designation|Course|status|type")
	plainValues  = bar("Open|Closed|Pending|In Progress|High|Low|Medium|Critical|Finance|Engineering|Human Resources|Marketing|Legal|Operations|Senior Analyst|Product Manager|Data Scientist|Vice President|Full Time|Part Time|Remote|Active|Inactive|Approved|Rejected|Not Applicable|English|Hindi|French|Computer Science|Mathematics|Urgent|Draft|Final|Blocked|Male|Female|Married|Single|Yes|No|N/A")

	relations = bar("boss|colleague|neighbour|neighbor|brother|sister|cousin|friend|best friend|roommate|flatmate|mentor|teacher|tutor|manager|supervisor|teammate|husband|wife|partner|girlfriend|boyfriend|son|daughter|nephew|niece|uncle|aunt|mother|father|grandmother|client|lawyer|accountant|doctor|dentist|therapist|intern|assistant|contractor|plumber|nanny|coach|ex|fiancé|fiancée|team lead|co-founder|professor|student|HR manager|driver")
	owners    = bar("my|our|my|his|her|their|the|My|Our|His|Her|The")
	acts      = bar("said the deadline moved|has been ignoring me|is leaving next month|got promoted last week|asked for a refund|keeps missing standup|wants to renegotiate|was diagnosed with diabetes|lost the keys|thinks we should wait|will present on Tuesday|is allergic to peanuts|called me twice today|owes us money|did a great job|can't make it tonight|wrote the original code|refuses to sign|needs the figures by noon|just had a baby|is getting married|failed the exam|hasn't replied yet|was very rude to me|approved the budget|broke the build|and I disagree about rent|is on call this week|told me to try {W}|moved to {P}|used to work at {O}|lives near {P}|joined from {O}|reported a bug in {W}")
	asks      = bar("ask|tell|remind|email|call|text|meet|thank|invite|pay|ping|message|contact|update|congratulate|apologise to|speak to|talk to|check with|follow up with|write to|reply to|respond to|convince|interview|onboard|introduce me to|say no to|Ask|Tell|Remind|Email|Call|Text|Meet|Thank|Invite|Ping|Message|Contact")
	askTails  = bar("about the invoice|about the {W} outage|to review my draft|that I will be late|by {M} {D}|before the meeting|at {O}|from {O}|in {P}|tomorrow morning|again|for the help|to dinner|when you get a chance|on WhatsApp|regarding the contract|without sounding angry|and cc me|.|?")
	things    = bar("the report|the contract|this|these files|the {W} access|the invoice|my notes|the password|the keys|a copy|an apology|a thank you note|the slides|the deposit|{D} dollars|the figures|the parcel|feedback|the summary|an offer|a reminder|flowers|the draft")
	gives     = bar("send|give|hand|return|mail|submit|show|assign|ship|transfer|pass|escalate|Send|Give|Hand|Return|Mail|Submit|Assign|Transfer|Can you send|Please give|I need to send|We should give|Don't show")
	nobody    = bar("the team|finance|the client|legal|everyone|the landlord|support|HR|my manager|the bank|the board|Finance|Legal|Accounts Payable|the Marketing Team|Support|the Dean|the CEO")
	nouns     = bar("salary|resume|CV|report|account|medical history|address|phone number|feedback|leave request|performance|behaviour|presentation|application|lease|visa|laptop|calendar|car|kids|proposal|thesis|code|birthday|wedding|funeral|farewell")
	opens     = bar("a letter to|an email to|a note for|a card for|a speech about|a bio for|a poem for|a complaint against|a recommendation for|a contract with|a toast to|a reply to|an apology to|a message for|an NDA with|the profile of|an introduction for|a poem about|a blog post about|a summary of")
	makes     = bar("Write|Draft|Compose|Prepare|Create|Generate|Improve|Shorten|Proofread|write|draft|make|I need|Give me|help me write|Help me with")
	hellos    = bar("Hi|Hey|Hello|Dear|Good morning|Good evening|Morning|hi|hey|Namaste|Hola|Thanks|Thank you|Sorry|Congrats|Happy birthday|Welcome|Bye|Cheers")
	bodies    = bar("I wanted to follow up on our chat.|the {W} deploy is done.|are you free on Friday?|please see attached.|quick question about {W}.|hope the move to {P} went well.|we spoke last week at {O}.|I'm writing about the position.|can we reschedule?|your order has shipped.|great meeting you.|let me know what you think.|the meeting is at {D}.")
	signoffs  = bar("Regards|Best|Thanks|Sincerely|Cheers|Warm regards|Love|Yours truly|Best wishes|Thanks and regards|Respectfully|Yours faithfully|Many thanks")
	whoVerbs  = bar("Who is|Where does|How old is|What did|Why did|When will|Did|Does|Has|Is|Can")
)

// phrase builds one line from the grammar. About a third of lines hold no
// person in the place a person could stand, so context alone is not enough.
func (s *synth) phrase() string {
	r := s.r
	p := func(xs []string) string { return pick(r, xs) }
	who := func() string {
		switch x := r.Float32(); {
		case x < 0.40:
			return "{F}"
		case x < 0.78:
			return "{N}"
		case x < 0.84:
			return p([]string{"Mr. {L}", "Mrs. {L}", "Ms. {L}", "Dr. {L}", "Dr {L}", "Prof. {L}", "Mr {L}", "Mr. {N}", "Dr. {N}"})
		case x < 0.90:
			return p(nobody)
		case x < 0.95:
			return "{O}"
		case x < 0.98:
			return "{F} and {F}"
		default:
			return "{F}, {F} and {N}"
		}
	}
	end := func() string { return p([]string{".", ".", "", "?", "!"}) }
	switch r.IntN(15) {
	case 0:
		return p(personFields) + p([]string{": ", ": ", ": ", " - ", " = ", ":"}) + p([]string{"{N}", "{N}", "{N}", "{F}", "{L}", "Mr. {N}", "{L}, {F}"})
	case 1:
		switch r.IntN(4) {
		case 0:
			return p(placeFields) + ": {P}"
		case 1:
			return p(orgFields) + ": {O}"
		case 2:
			return p(wordFields) + ": " + p(plainValues)
		}
		return p(wordFields) + ": {W}"
	case 2:
		return p(owners) + " " + p(relations) + p([]string{" {F} ", " {F} ", " {N} ", ", {F}, ", " "}) + p(acts) + end()
	case 3:
		return who() + " " + p(acts) + end()
	case 4:
		return p(asks) + " " + who() + " " + p(askTails)
	case 5:
		return p(gives) + " " + p(things) + " to " + who() + p([]string{"", ".", " " + p(askTails)})
	case 6:
		return p([]string{"What is ", "Check ", "I have ", "Summarise ", "Look at ", "I read ", "About "}) + who() + "'s " + p(nouns) + end()
	case 7:
		return "the " + p(nouns) + " of " + p([]string{"{N}", "{N}", "{F}", "{O}", "{P}", "Mr. {L}"}) + end()
	case 8:
		return p(makes) + " " + p(opens) + " " + p([]string{who(), who(), "{P}", "{W}"}) + p([]string{"", ".", " " + p(askTails), " who works at {O}"})
	case 9:
		return p(hellos) + " " + p([]string{"{F}", "{F}", "{F}", "{N}", "Mr. {L}", "Dr. {L}", "team", "all", "Sir", "everyone", "there"}) + p([]string{", ", ",\n", "! ", " "}) + p(bodies)
	case 10:
		return p(signoffs) + p([]string{",\n", "\n", ", "}) + p([]string{"{N}", "{F}", "{N}\n{O}", "{N}\nHead of Sales", "The {O} Team", "Customer Support"})
	case 11:
		return p(whoVerbs) + " " + who() + " " + p([]string{"going to {P}", "work at {O}", "like {W}", "know about this", "say about the {W} plan", "the right person for {W}", "leave {O}", "signed the lease"}) + "?"
	case 12:
		return p([]string{"I met", "I saw", "I trust", "We hired", "They fired", "I love", "I miss", "I know", "She married", "He sued", "I work with", "I live with", "I am", "I'm", "This is", "we need", "ask for", "It was"}) + " " + who() + " " + p([]string{"yesterday", "in {P}", "at {O}", "last {M}", "from {O}", "and it went badly", "", "for {W}"}) + end()
	case 13:
		return p([]string{"with", "from", "for", "by", "between {F} and", "Call with", "Lunch with", "Meeting with", "Interview with", "1:1 with", "Quote from", "Payment from", "Refund for", "Note from", "Gift for"}) + " " + who() + p([]string{"", " on {M} {D}", " at {D} pm", " in {P}", ", {O}"})
	}
	return p([]string{"{P} to {P} by train", "Hotels in {P}", "Working at {O} in {P}", "{O} vs {O}", "{W} tutorial for beginners", "{P} is lovely in {M}", "I moved from {P} to {P}", "Flights to {P}", "The {O} office", "Learn {W} fast", "{O} is down again", "Deploy {W} to {W}", "People in {P} speak {W}", "{P} weather", "Best food in {P}", "near {P}", "{O} interview questions"})
}
