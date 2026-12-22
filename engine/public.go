package engine

import "strings"

// Public figures and characters are left alone when written in full, or by a
// name that is unambiguous. Asking about Einstein must not become a question
// about someone called Hartwell.
var publicFull = set(`albert einstein|isaac newton|charles darwin|marie curie|nikola tesla|stephen hawking|alan turing|ada lovelace|grace hopper|
richard feynman|galileo galilei|leonardo da vinci|michelangelo buonarroti|vincent van gogh|pablo picasso|claude monet|william shakespeare|jane austen|
charles dickens|mark twain|leo tolstoy|fyodor dostoevsky|franz kafka|george orwell|ernest hemingway|agatha christie|j k rowling|j. k. rowling|jk rowling|stephen king|
rabindranath tagore|mahatma gandhi|jawaharlal nehru|subhas chandra bose|bhagat singh|b r ambedkar|b. r. ambedkar|sardar patel|indira gandhi|rajiv gandhi|sonia gandhi|rahul gandhi|narendra modi|amit shah|
apj abdul kalam|a. p. j. abdul kalam|c v raman|srinivasa ramanujan|satyajit ray|swami vivekananda|sachin tendulkar|virat kohli|ms dhoni|rohit sharma|jasprit bumrah|amitabh bachchan|shah rukh khan|salman khan|aamir khan|
a r rahman|a. r. rahman|ratan tata|mukesh ambani|gautam adani|sundar pichai|satya nadella|narayana murthy|elon musk|bill gates|steve jobs|jeff bezos|mark zuckerberg|tim cook|sam altman|dario amodei|demis hassabis|jensen huang|
larry page|sergey brin|warren buffett|linus torvalds|guido van rossum|dennis ritchie|ken thompson|bjarne stroustrup|james gosling|brendan eich|rob pike|donald knuth|tim berners-lee|geoffrey hinton|yann lecun|yoshua bengio|andrej karpathy|
george washington|abraham lincoln|thomas jefferson|john f. kennedy|john f kennedy|martin luther king|martin luther king jr|ronald reagan|bill clinton|hillary clinton|george bush|barack obama|michelle obama|donald trump|joe biden|kamala harris|j d vance|jd vance|
winston churchill|margaret thatcher|boris johnson|keir starmer|rishi sunak|queen elizabeth|king charles|princess diana|adolf hitler|joseph stalin|vladimir lenin|vladimir putin|volodymyr zelenskyy|volodymyr zelensky|angela merkel|emmanuel macron|xi jinping|mao zedong|
karl marx|friedrich nietzsche|immanuel kant|sigmund freud|carl jung|adam smith|john maynard keynes|milton friedman|marcus aurelius|julius caesar|napoleon bonaparte|alexander the great|genghis khan|nelson mandela|mother teresa|dalai lama|
ludwig van beethoven|johann sebastian bach|wolfgang amadeus mozart|michael jackson|taylor swift|ed sheeran|kanye west|bob dylan|john lennon|paul mccartney|freddie mercury|elvis presley|
cristiano ronaldo|lionel messi|diego maradona|roger federer|rafael nadal|novak djokovic|serena williams|usain bolt|michael jordan|lebron james|kobe bryant|muhammad ali|mike tyson|max verstappen|lewis hamilton|
leonardo dicaprio|tom cruise|tom hanks|brad pitt|christopher nolan|steven spielberg|quentin tarantino|alfred hitchcock|walt disney|oprah winfrey|
harry potter|hermione granger|sherlock holmes|james bond|peter parker|bruce wayne|tony stark|luke skywalker|darth vader|frodo baggins|jon snow|mickey mouse|santa claus|romeo montague|jane doe|john doe`)

var publicSolo = set(`einstein|newton|darwin|turing|hawking|feynman|galileo|aristotle|plato|socrates|confucius|euclid|archimedes|pythagoras|euler|gauss|fermat|fibonacci|bayes|laplace|fourier|copernicus|heisenberg|schrodinger|schrödinger|planck|bohr|
shakespeare|dickens|tolstoy|dostoevsky|kafka|orwell|hemingway|goethe|voltaire|nietzsche|kant|descartes|freud|marx|keynes|machiavelli|beethoven|mozart|bach|chopin|picasso|michelangelo|rembrandt|
gandhi|nehru|ambedkar|tagore|modi|obama|trump|biden|churchill|hitler|stalin|lenin|putin|napoleon|cleopatra|musk|zuckerberg|bezos|ronaldo|messi|kohli|dhoni|tendulkar|federer|nadal|djokovic|
jesus|christ|buddha|hanuman|allah|zeus|apollo|athena|thor|odin|loki|hercules|
batman|superman|spiderman|gandalf|dumbledore|voldemort|sherlock|santa|claude|siri|alexa|gemini|copilot|chatgpt|gpt|llama|mistral|grok|
dijkstra|knuth|huffman|bellman|kruskal|kadane|markov|gaussian|bernoulli|poisson|docker|jenkins|django|flask|laravel|rails|kafka|ansible|pandas|jira|figma|lambda|swift|haskell|pascal|jupyter`)

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Split(strings.ReplaceAll(s, "\n", ""), "|") {
		m[strings.TrimSpace(w)] = true
	}
	return m
}

func publicFigure(name string) bool {
	l := strings.ToLower(strings.Join(strings.Fields(name), " "))
	return publicFull[l] || publicSolo[l]
}
