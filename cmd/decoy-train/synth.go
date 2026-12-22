package main

import (
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"

	"github.com/soumyadeepSaha/decoy/nn"
)

// Synthetic text covers what public NER corpora lack: prompts people write to
// AI assistants, and names from many countries. Slots:
//
//	{N} full name  {F} first name  {L} last name  {O} company  {P} place
//	{W} technology or product word  {D} number  {M} month  {E} email
//
// A tenth of all names never appears in training; the held-out templates
// below use only those names, so the synthetic score measures generalisation.
var templates = strings.Split(strings.TrimSpace(`
Write an email to {N} about the delay in the {W} project.
write a mail to {F} asking for leave tomorrow
Hi {F}, hope you are doing well. Can we move the call to Friday?
Hi {F},

Thanks for getting back to me. I'll share the {W} report by Monday.

Best regards,
{N}
Dear {L}, please find attached the invoice for {M}.
Dear Mr. {L},
Dear Ms. {L}, thank you for your interest in {O}.
Dear Dr. {N}, I am writing regarding my test results.
Regards,
{N}
Senior Manager, {O}
Thanks,
{F}
My name is {N} and I live in {P}.
my name is {N}, i work at {O} in {P}
I'm {N}, a software engineer at {O}.
i am {F} and my wife is {F}
My manager {N} said the {W} migration has to finish by {M}.
Our CEO {N} will speak in {P} on {M} {D}.
{N} and {N} are both on the {W} team.
{F}, {F} and {F} are coming to dinner. What should I cook?
Can you rewrite this message to {F} so it sounds polite?
Patient name: {N}
Patient {N}, {D} years old, was admitted on {M} {D} with chest pain.
Name: {N}
Email: {E}
Phone: {D}
Candidate: {N}
Employer: {O}
Location: {P}
Full name - {N}
Emergency contact: {N} ({P})
Tenant: {N}, Landlord: {N}
This agreement is between {N} ("Client") and {O} ("Company").
Agreement between {N} and {N}, dated {M} {D}.
{N} owes me {D} dollars and refuses to pay. What are my options in {P}?
Is it normal that {F} ignores my texts?
My son {F} has a fever of {D}, what should I do?
My daughter {F} starts school in {M}.
My friend {F} thinks {P} is better than {P}.
I had a fight with my husband {F} yesterday.
Meeting notes: {F} will own the {W} rollout, {F} handles billing, {F} is on leave until {M}.
Attendees: {N}, {N}, {N}
From: {N} <{E}>
To: {N} <{E}>
Subject: {W} update for {O}
cc {F} and {F} on the reply
Summarise the review for {N}: strong on {W}, needs work on communication.
Performance review for {N}, {O}, {M} {D}
{L}, {F}
{L} v. {L} was decided in {D}.
{F} {L} joined {O} from {O} in {M}.
Tell {F} that the {P} office is closed on {M} {D}.
customer {N} from {P} complained about {W}
Ticket #{D}: {N} cannot log in to {W}
assignee: {F}
reporter: {N}
author = "{N}"
"name": "{N}", "city": "{P}"
name,city
{N},{P}
{N},{P}
git blame says {F} changed this line in {M}
@{F} can you review this?
I spoke with {F} from {O} support about ticket {D}.
Prof. {L} at the {P} campus supervises my thesis on {W}.
Professor {N} teaches {W} on Mondays.
Doctor {L} prescribed me {D} mg.
Aunty {F} and Uncle {F} are visiting {P}.
{F}'s laptop is broken, {F} has the spare one.
{N}'s contract with {O} ends in {M}.
Is {F} a good name for a dog?
Hey {F}! Long time no see.
hey {F} can u send me the file
Good morning {F}, the {W} build failed again.
Yours sincerely,

{N}
{P}
Sir {N} was born in {P}.
Accused: {N}, s/o {N}, resident of {P}
Beneficiary: {N}
Account holder: {N}
Passenger: {N}, flight from {P} to {P}
Please book a table for {N} at 8 pm.
Interview feedback: {F} was great at {W} but weak at system design.
Reference letter for {N}, who worked with me at {O} for {D} years.
Help me write a eulogy for my grandfather {N}.
Birthday poem for {F} who loves {P}
Give me feedback on {F}'s essay about {P}.
Draft a legal notice from {N} to {O}.
Shri {N}, {P}
Smt. {N}
Signed: {N}, {M} {D}
`+negatives), "\n")

const negatives = `
Explain how {W} works.
What is the difference between {W} and {W}?
What are the best places to visit in {P}?
Plan a {D} day trip to {P} and {P} in {M}.
Will you check the {W} logs?
Will this work on {W}?
May I use {W} for this?
Mark this as done and grant access to the {W} folder.
Hope this helps.
Bill me later for the {W} plan.
Write a {W} function that parses a CSV file.
Fix this {W} error: Cannot read property of undefined
Error: Connection Refused at Server Listen
TypeError: Object of type Decimal is not JSON serializable
import React, { useState } from "react";
public class UserService implements Service {
SELECT * FROM Users WHERE City = '{P}';
const Button = styled.button
func NewServer(addr string) *Server {
from flask import Flask, Request
Compare {O} and {O} for a small business.
{O} announced a new {W} product in {P}.
The {P} office of {O} opens in {M}.
Is {O} hiring in {P}?
How do I cancel my {O} subscription?
Translate this into French and German.
Summarise the Terms of Service and Privacy Policy.
Top Ten Tips For Better Sleep
Project Status Report
Executive Summary
Table of Contents
Dear Sir or Madam,
Dear Hiring Manager,
Dear Team,
Hi Everyone,
Hi Team, the Sprint Review is on Friday.
Best Regards
Thank You
Kind regards,
To Whom It May Concern
Happy Birthday!
Merry Christmas and Happy New Year from {O}
Name: 
Subject: Request for Annual Leave
Senior Software Engineer, {O}
Bachelor of Technology in Computer Science
Machine Learning and Deep Learning Basics
Data Structures and Algorithms in {W}
Rose water and Olive oil are in the Kitchen.
Summer in {P} is hot, Winter is mild.
Monday, {M} {D}
The {W} API returns HTTP 404 Not Found
Step One: Install {W}. Step Two: Run Setup.
North {P} and South {P}
University of {P}
{P} High School
{P} Airport to {P} Central Station
Bank of {P}
Ministry of Health, Government of {P}
Game of Thrones and Harry Potter books
Please act as a Senior Product Manager.
Act as an Expert Copywriter.
You are a helpful assistant.
IMPORTANT: Do NOT Change The Output Format
TODO Refactor Payment Module
User Story: As a Customer I want to Reset Password
Sales Revenue Q{D} Growth Rate
| Metric | Value | Change |
Total Amount Due: {D}
Order Number {D}, Tracking Number {D}
Vitamin D and Omega Three supplements
Make it sound more Professional and Friendly.
How to lose weight in {D} days
Chicken Curry with Basmati Rice
Python vs Java vs Go
`

var heldTemplates = strings.Split(strings.TrimSpace(`
Can you help me reply to {N}? They want a refund from {O}.
{N} has been my neighbour in {P} for {D} years.
Draft a resignation letter addressed to {N}.
Our landlord {L} won't fix the heating.
Hello {F}, just checking in on the {W} ticket.
Kindly forward this to {N} at {O}.
Witness statement of {N}, taken in {P}.
I think {F} and {F} are dating, how do I ask?
Student: {N}
Grade: {D}
Send the {W} credentials to {F} by {M} {D}.
How do I deploy {W} on {W}?
Suggest a quiet beach near {P}.
{O} shares fell after the {W} launch.
Review of {N}'s pull request on {W}
What is the weather like in {P} in {M}?
Regional Sales Director, {O}
Create a Marketing Plan for {O}
`), "\n")

var orgs = strings.Fields("Google Microsoft Amazon Apple Meta Netflix Infosys Wipro TCS Accenture Deloitte Flipkart Zomato Swiggy Paytm Reliance Tesla Nvidia Intel IBM Oracle Salesforce Adobe Spotify Uber Airbnb Stripe Shopify Samsung Sony Toyota Honda BMW Siemens Bosch SAP HSBC Barclays Citibank ICICI HDFC SBI Pfizer Novartis Walmart Target Costco IKEA Nike Adidas Puma OpenAI Anthropic Slack Zoom Atlassian GitHub GitLab Cloudflare Razorpay Ola Blinkit Zepto")
var orgTail = strings.Split("Systems|Technologies|Solutions|Consulting|Capital|Labs|Industries|Logistics|Foods|Pharma|Bank|Insurance|Partners|Group|Holdings|Software|Media|Motors|Energy|Textiles|Hospital|Pvt Ltd|Ltd|Inc|LLC|GmbH|and Sons|& Associates|& Co", "|")
var orgHead = strings.Fields("Blue Apex Nova Prime Global Zenith Summit Vertex Orbit Pioneer Silver Golden North Delta Omega Quantum Bright Metro Royal United Allied Eastern Western Green Red Urban Pacific Atlantic Royal Stellar Crystal Phoenix Falcon Titan")
var techs = strings.Split("Python|Java|JavaScript|TypeScript|React|Angular|Vue|Next.js|Node|Django|Flask|Spring Boot|Kubernetes|Docker|Terraform|Ansible|Jenkins|Kafka|Redis|Postgres|PostgreSQL|MySQL|MongoDB|Snowflake|Excel|Power BI|Tableau|Figma|Notion|Jira|Salesforce|WordPress|Linux|Windows|Android|Swift|Kotlin|Rust|Go|Ruby|Rails|Laravel|Git|Bash|PowerShell|AWS|Azure|Lambda|TensorFlow|PyTorch|Pandas|NumPy|ChatGPT|Claude|Gemini|Copilot|Photoshop|Canva|Alexa|Siri|Gmail|Outlook|Teams|Calculus|Physics|Thermodynamics|billing|payroll|onboarding|auth|search|mobile|dashboard|analytics", "|")
var months = strings.Fields("January February March April May June July August September October November December Jan Feb Mar Apr Aug Sept Oct Nov Dec")

type lexicon struct{ first, last, places []string }

func heldOut(name string) bool {
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(name)))
	return h.Sum32()%10 == 0
}

func loadLexicon(dir string) (train, held lexicon, err error) {
	read := func(f string) []string {
		b, e := os.ReadFile(filepath.Join(dir, f))
		if e != nil {
			err = e
		}
		return strings.Split(strings.TrimSpace(string(b)), "\n")
	}
	split := func(xs []string) (a, b []string) {
		for _, x := range xs {
			if heldOut(x) {
				b = append(b, x)
			} else {
				a = append(a, x)
			}
		}
		return
	}
	train.first, held.first = split(read("first.txt"))
	train.last, held.last = split(read("last.txt"))
	train.places, held.places = split(read("places.txt"))
	return
}

type synth struct {
	r   *rand.Rand
	lex lexicon
}

func pick[T any](r *rand.Rand, xs []T) T { return xs[r.IntN(len(xs))] }

type piece struct {
	text string
	tag  uint8 // B-tag, or O
}

func (s *synth) name() string {
	r := s.r
	f, l := pick(r, s.lex.first), pick(r, s.lex.last)
	switch x := r.Float32(); {
	case x < 0.70:
		return f + " " + l
	case x < 0.78:
		return f + " " + string(rune('A'+r.IntN(26))) + ". " + l
	case x < 0.84:
		return string(rune('A'+r.IntN(26))) + ". " + l
	case x < 0.90:
		return f + " " + pick(r, s.lex.first) + " " + l
	case x < 0.95:
		return f + " " + l + " " + pick(r, s.lex.last)
	default:
		return f + " " + l + "-" + pick(r, s.lex.last)
	}
}

func (s *synth) org() string {
	r := s.r
	switch x := r.Float32(); {
	case x < 0.45:
		return pick(r, orgs)
	case x < 0.7:
		return pick(r, orgHead) + " " + pick(r, orgTail)
	default:
		return pick(r, s.lex.last) + " " + pick(r, orgTail)
	}
}

func (s *synth) slot(c byte) piece {
	r := s.r
	switch c {
	case 'N':
		return piece{s.name(), nn.BPer}
	case 'F':
		return piece{pick(r, s.lex.first), nn.BPer}
	case 'L':
		return piece{pick(r, s.lex.last), nn.BPer}
	case 'O':
		return piece{s.org(), nn.BOrg}
	case 'P':
		return piece{pick(r, s.lex.places), nn.BLoc}
	case 'W':
		return piece{pick(r, techs), nn.O}
	case 'M':
		return piece{pick(r, months), nn.O}
	case 'D':
		return piece{fmt.Sprint(1 + r.IntN([]int{9, 31, 99, 2026, 99999}[r.IntN(5)])), nn.O}
	case 'E':
		return piece{strings.ToLower(pick(r, s.lex.first)) + fmt.Sprint(r.IntN(99)) + "@example.com", nn.O}
	}
	panic("unknown slot " + string(c))
}

// make fills one to four template lines and labels the result.
func (s *synth) make(ts []string, grammar bool) nn.Example {
	var ps []piece
	lines := 1 + s.r.IntN(4)
	at := s.r.IntN(len(ts))
	for i := 0; i < lines; i++ {
		if s.r.Float32() < 0.5 { // stay with neighbours half the time, so letters keep their shape
			at = s.r.IntN(len(ts))
		} else {
			at = (at + 1) % len(ts)
		}
		t := ts[at]
		if grammar && s.r.Float32() < 0.6 {
			t = s.phrase()
		}
		for {
			a := strings.IndexByte(t, '{')
			if a < 0 || a+2 >= len(t) || t[a+2] != '}' {
				ps = append(ps, piece{t, nn.O})
				break
			}
			ps = append(ps, piece{t[:a], nn.O}, s.slot(t[a+1]))
			t = t[a+3:]
		}
		ps = append(ps, piece{pick(s.r, []string{"\n", "\n", " "}), nn.O})
	}
	var b strings.Builder
	var spans []span
	for _, p := range ps {
		if p.tag != nn.O {
			spans = append(spans, span{b.Len(), b.Len() + len(p.text), p.tag})
		}
		b.WriteString(p.text)
	}
	text := b.String()
	if x := s.r.Float32(); x < 0.12 {
		if l := strings.ToLower(text); len(l) == len(text) {
			text = l
		}
	} else if x < 0.15 {
		if u := strings.ToUpper(text); len(u) == len(text) {
			text = u
		}
	}
	return label(text, spans)
}

type span struct {
	start, end int
	tag        uint8
}

// label aligns character spans to tokens.
func label(text string, spans []span) nn.Example {
	ex := nn.Example{Text: text, Toks: nn.Tokenize(text)}
	ex.Tags = make([]uint8, len(ex.Toks))
	k := 0
	for i, t := range ex.Toks {
		for k < len(spans) && spans[k].end <= t.Start {
			k++
		}
		if k < len(spans) && t.Start >= spans[k].start && t.Start < spans[k].end {
			ex.Tags[i] = spans[k].tag
			if t.Start > spans[k].start {
				ex.Tags[i]++
			}
		}
	}
	return ex
}
