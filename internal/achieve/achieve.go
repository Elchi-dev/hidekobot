// Package achieve lists HidekoBot's achievements: what they are called, how rare they are
// meant to be, and the number that unlocks them. The bot counts, the store keeps unlocks,
// the site shows them.
package achieve

// Rarity is fixed per achievement. Only Mythic ones are announced in chat.
type Rarity int

const (
	Common Rarity = iota
	Uncommon
	Rare
	Epic
	Legendary
	Mythic
)

// Names and colours of the rarities, in the order above.
var (
	RarityNames = []string{"Gewöhnlich", "Ungewöhnlich", "Selten", "Episch", "Legendär", "Mythisch"}
	RarityTones = []string{"stone", "mint", "sky", "violet", "orange", "mythic"}
)

func (r Rarity) Name() string { return RarityNames[r] }
func (r Rarity) Tone() string { return RarityTones[r] }

// Def is one achievement. Metric names a number the store knows about a viewer; the
// achievement unlocks when it reaches Need. Without a Metric the bot unlocks it when the
// moment happens (writing at night, staying until the end).
type Def struct {
	ID     string
	Name   string
	About  string
	Cat    string
	Icon   string
	Rarity Rarity
	Metric string
	Need   int64
	Secret bool
}

// Cats are the groups on the profile, in order.
var Cats = []struct{ ID, Name string }{
	{"chat", "Chatten"}, {"watch", "Zuschauen"}, {"attend", "Dabei sein"}, {"tokens", "Tokens"},
	{"support", "Unterstützen"}, {"events", "Hype Train und Raids"}, {"commands", "Befehle"},
	{"moments", "Momente"}, {"collect", "Sammeln"}, {"secret", "Geheim"},
}

const (
	C = Common
	U = Uncommon
	R = Rare
	E = Epic
	L = Legendary
	M = Mythic
)

// All is every achievement, in the order the profile shows them.
var All = []Def{
	// Chatten
	{"msg1", "Hallo Chat", "Schreib deine erste Nachricht", "chat", "bubble", C, "messages", 1, false},
	{"msg10", "Angekommen", "10 Nachrichten im Chat", "chat", "bubble", C, "messages", 10, false},
	{"msg50", "Gesprächig", "50 Nachrichten im Chat", "chat", "bubble", C, "messages", 50, false},
	{"msg100", "Stammgast im Chat", "100 Nachrichten im Chat", "chat", "bubble", U, "messages", 100, false},
	{"msg250", "Plaudertasche", "250 Nachrichten im Chat", "chat", "bubble", U, "messages", 250, false},
	{"msg500", "Dauerredner", "500 Nachrichten im Chat", "chat", "bubble", R, "messages", 500, false},
	{"msg1000", "Tausend Worte", "1.000 Nachrichten im Chat", "chat", "bubble", R, "messages", 1000, false},
	{"msg2500", "Chat-Urgestein", "2.500 Nachrichten im Chat", "chat", "bubble", E, "messages", 2500, false},
	{"msg5000", "Unermüdlich", "5.000 Nachrichten im Chat", "chat", "bubble", E, "messages", 5000, false},
	{"msg10000", "Zehntausend", "10.000 Nachrichten im Chat", "chat", "bubble", L, "messages", 10000, false},
	{"msg25000", "Legende des Chats", "25.000 Nachrichten im Chat", "chat", "bubble", L, "messages", 25000, false},
	{"msg50000", "Der Chat bist du", "50.000 Nachrichten im Chat", "chat", "bubble", M, "messages", 50000, false},

	// Zuschauen
	{"watch1", "Erste Stunde", "Eine Stunde zugeschaut", "watch", "clock", C, "watch_hours", 1, false},
	{"watch5", "Reingeschaut", "5 Stunden zugeschaut", "watch", "clock", C, "watch_hours", 5, false},
	{"watch10", "Zehn Stunden", "10 Stunden zugeschaut", "watch", "clock", U, "watch_hours", 10, false},
	{"watch25", "Gemütlich eingerichtet", "25 Stunden zugeschaut", "watch", "clock", U, "watch_hours", 25, false},
	{"watch50", "Fünfzig Stunden", "50 Stunden zugeschaut", "watch", "clock", R, "watch_hours", 50, false},
	{"watch100", "Hundert Stunden", "100 Stunden zugeschaut", "watch", "clock", E, "watch_hours", 100, false},
	{"watch250", "Zweihundertfünfzig", "250 Stunden zugeschaut", "watch", "clock", L, "watch_hours", 250, false},
	{"watch500", "Fünfhundert Stunden", "500 Stunden zugeschaut", "watch", "clock", L, "watch_hours", 500, false},
	{"watch1000", "Tausend Stunden", "1.000 Stunden zugeschaut", "watch", "clock", M, "watch_hours", 1000, false},

	// Dabei sein
	{"streams1", "Premiere", "Bei deinem ersten Stream dabei", "attend", "calendar", C, "streams", 1, false},
	{"streams5", "Wiederholungstäter", "Bei 5 Streams dabei", "attend", "calendar", C, "streams", 5, false},
	{"streams10", "Zehn Streams", "Bei 10 Streams dabei", "attend", "calendar", U, "streams", 10, false},
	{"streams25", "Fünfundzwanzig Streams", "Bei 25 Streams dabei", "attend", "calendar", R, "streams", 25, false},
	{"streams50", "Halbes Hundert", "Bei 50 Streams dabei", "attend", "calendar", E, "streams", 50, false},
	{"streams100", "Hundert Streams", "Bei 100 Streams dabei", "attend", "calendar", L, "streams", 100, false},
	{"streams250", "Immer da", "Bei 250 Streams dabei", "attend", "calendar", M, "streams", 250, false},
	{"streak2", "Schon wieder da", "2 Streams hintereinander dabei", "attend", "flame", C, "best_streak", 2, false},
	{"streak3", "Dreierpack", "3 Streams hintereinander dabei", "attend", "flame", U, "best_streak", 3, false},
	{"streak5", "Fünf am Stück", "5 Streams hintereinander dabei", "attend", "flame", R, "best_streak", 5, false},
	{"streak10", "Zehn am Stück", "10 Streams hintereinander dabei", "attend", "flame", E, "best_streak", 10, false},
	{"streak25", "Unaufhaltsam", "25 Streams hintereinander dabei", "attend", "flame", L, "best_streak", 25, false},
	{"streak50", "Ewige Flamme", "50 Streams hintereinander dabei", "attend", "flame", M, "best_streak", 50, false},
	{"first1", "Erster!", "Einmal als Erstes im Chat", "attend", "flag", U, "firsts", 1, false},
	{"first5", "Schneller als alle", "5-mal als Erstes im Chat", "attend", "flag", R, "firsts", 5, false},
	{"first10", "Zehnmal Erster", "10-mal als Erstes im Chat", "attend", "flag", E, "firsts", 10, false},
	{"first25", "Lauert auf den Start", "25-mal als Erstes im Chat", "attend", "flag", L, "firsts", 25, false},
	{"first50", "Immer zuerst", "50-mal als Erstes im Chat", "attend", "flag", M, "firsts", 50, false},

	// Tokens
	{"earn100", "Erste Ersparnisse", "100 Tokens verdient", "tokens", "coin", C, "earned", 100, false},
	{"earn1k", "Tausender", "1.000 Tokens verdient", "tokens", "coin", U, "earned", 1000, false},
	{"earn10k", "Gut verdient", "10.000 Tokens verdient", "tokens", "coin", R, "earned", 10000, false},
	{"earn50k", "Wohlhabend", "50.000 Tokens verdient", "tokens", "coin", E, "earned", 50000, false},
	{"earn100k", "Sechsstellig", "100.000 Tokens verdient", "tokens", "coin", L, "earned", 100000, false},
	{"earn1m", "Millionär", "1.000.000 Tokens verdient", "tokens", "coin", M, "earned", 1000000, false},
	{"bal500", "Polster", "500 Tokens auf einmal besitzen", "tokens", "coin", U, "balance", 500, false},
	{"bal5k", "Rücklagen", "5.000 Tokens auf einmal besitzen", "tokens", "coin", R, "balance", 5000, false},
	{"bal25k", "Schatzkammer", "25.000 Tokens auf einmal besitzen", "tokens", "coin", E, "balance", 25000, false},
	{"bal100k", "Hortet alles", "100.000 Tokens auf einmal besitzen", "tokens", "coin", L, "balance", 100000, false},
	{"give1", "Geteilte Freude", "Zum ersten Mal mit !give verschenkt", "tokens", "gift", C, "gives", 1, false},
	{"give10", "Spendabel", "10-mal mit !give verschenkt", "tokens", "gift", U, "gives", 10, false},
	{"give50", "Wohltäter", "50-mal mit !give verschenkt", "tokens", "gift", E, "gives", 50, false},
	{"given1k", "Großes Herz", "Insgesamt 1.000 Tokens verschenkt", "tokens", "gift", R, "given", 1000, false},
	{"given10k", "Mäzen", "Insgesamt 10.000 Tokens verschenkt", "tokens", "gift", L, "given", 10000, false},
	{"got1", "Beschenkt", "Von jemandem Tokens geschenkt bekommen", "tokens", "gift", C, "received", 1, false},
	{"got10", "Beliebt", "10-mal Tokens geschenkt bekommen", "tokens", "gift", R, "received", 10, false},

	// Unterstützen
	{"follow", "Gefolgt", "Kazu auf Twitch folgen", "support", "heart", C, "followed", 1, false},
	{"follow30", "Einen Monat dabei", "Seit einem Monat Follower", "support", "heart", C, "follow_days", 30, false},
	{"follow182", "Ein halbes Jahr", "Seit einem halben Jahr Follower", "support", "heart", U, "follow_days", 182, false},
	{"follow365", "Ein Jahr Follower", "Seit einem Jahr Follower", "support", "heart", R, "follow_days", 365, false},
	{"follow730", "Zwei Jahre Follower", "Seit zwei Jahren Follower", "support", "heart", E, "follow_days", 730, false},
	{"follow1095", "Drei Jahre Follower", "Seit drei Jahren Follower", "support", "heart", L, "follow_days", 1095, false},
	{"sub1", "Abonniert", "Kazu abonniert", "support", "star", U, "sub_months", 1, false},
	{"sub3", "Drei Monate Abo", "3 Monate Abo", "support", "star", U, "sub_months", 3, false},
	{"sub6", "Halbes Jahr Abo", "6 Monate Abo", "support", "star", R, "sub_months", 6, false},
	{"sub12", "Ein Jahr Abo", "12 Monate Abo", "support", "star", E, "sub_months", 12, false},
	{"sub24", "Zwei Jahre Abo", "24 Monate Abo", "support", "star", L, "sub_months", 24, false},
	{"sub36", "Drei Jahre Abo", "36 Monate Abo", "support", "star", M, "sub_months", 36, false},
	{"bits1", "Erste Bits", "Zum ersten Mal Bits gegeben", "support", "gem", U, "bits", 1, false},
	{"bits100", "Hundert Bits", "Insgesamt 100 Bits gegeben", "support", "gem", U, "bits", 100, false},
	{"bits1000", "Tausend Bits", "Insgesamt 1.000 Bits gegeben", "support", "gem", E, "bits", 1000, false},
	{"bits10000", "Bit-Regen", "Insgesamt 10.000 Bits gegeben", "support", "gem", M, "bits", 10000, false},
	{"gift1", "Abo verschenkt", "Ein Abo an jemanden verschenkt", "support", "gift", U, "gifted", 1, false},
	{"gift5", "Fünf Abos verschenkt", "Insgesamt 5 Abos verschenkt", "support", "gift", R, "gifted", 5, false},
	{"gift10", "Zehn Abos verschenkt", "Insgesamt 10 Abos verschenkt", "support", "gift", E, "gifted", 10, false},
	{"gift50", "Abo-Regen", "Insgesamt 50 Abos verschenkt", "support", "gift", L, "gifted", 50, false},
	{"gift100", "Hundert Abos", "Insgesamt 100 Abos verschenkt", "support", "gift", M, "gifted", 100, false},

	// Hype Train und Raids
	{"hype1", "Eingestiegen", "Bei einem Hype Train dabei", "events", "bolt", U, "hype", 1, false},
	{"hype5", "Hype-Stammgast", "Bei 5 Hype Trains dabei", "events", "bolt", E, "hype", 5, false},
	{"hype10", "Lokführer", "Bei 10 Hype Trains dabei", "events", "bolt", L, "hype", 10, false},
	{"hypelvl5", "Volle Fahrt", "Bei einem Hype Train bis Level 5 dabei", "events", "bolt", E, "", 0, false},
	{"raider", "Raid-Anführer", "Mit deinem eigenen Kanal Kazu geraidet", "events", "raid", R, "", 0, false},

	// Befehle
	{"cmd1", "Ausprobiert", "Deinen ersten Befehl benutzt", "commands", "braces", C, "commands", 1, false},
	{"cmd100", "Befehlsgewohnt", "100 Befehle benutzt", "commands", "braces", U, "commands", 100, false},
	{"cmd1000", "Tastenkünstler", "1.000 Befehle benutzt", "commands", "braces", E, "commands", 1000, false},
	{"cmdall", "Alles probiert", "Jeden öffentlichen Befehl einmal benutzt", "commands", "braces", R, "", 0, false},
	{"clip1", "Festgehalten", "Mit !clip einen Clip gemacht", "commands", "film", U, "clips", 1, false},
	{"clip10", "Clipper", "10 Clips mit !clip gemacht", "commands", "film", R, "clips", 10, false},
	{"clip50", "Archivar", "50 Clips mit !clip gemacht", "commands", "film", L, "clips", 50, false},
	{"lurk1", "Leise dabei", "Mit !lurk Bescheid gesagt", "commands", "eye", C, "lurks", 1, false},

	// Momente
	{"night", "Nachtschicht", "Zwischen 2 und 5 Uhr nachts geschrieben", "moments", "moon", U, "", 0, false},
	{"morning", "Früh wach", "Zwischen 5 und 8 Uhr morgens geschrieben", "moments", "sun", U, "", 0, false},
	{"punctual", "Pünktlich", "In den ersten 5 Minuten eines Streams geschrieben", "moments", "clock", U, "", 0, false},
	{"tillend", "Bis zum Schluss", "Am Ende eines Streams noch da gewesen", "moments", "flag", U, "", 0, false},
	{"three", "Drei Stunden am Stück", "Einen Stream 3 Stunden lang geschaut", "moments", "clock", R, "", 0, false},
	{"marathon", "Marathon", "Einen Stream 6 Stunden lang geschaut", "moments", "clock", E, "", 0, false},
	{"xmas", "Frohe Weihnachten", "Am 24. Dezember im Chat", "moments", "star", R, "", 0, false},
	{"halloween", "Gruselig", "Am 31. Oktober im Chat", "moments", "moon", R, "", 0, false},
	{"newyear", "Prost Neujahr", "Zum Jahreswechsel um Mitternacht im Chat", "moments", "party", L, "", 0, false},

	// Sammeln
	{"collect10", "Sammler", "10 Achievements freigeschaltet", "collect", "trophy", U, "unlocked", 10, false},
	{"collect25", "Jäger", "25 Achievements freigeschaltet", "collect", "trophy", R, "unlocked", 25, false},
	{"collect50", "Vitrine voll", "50 Achievements freigeschaltet", "collect", "trophy", E, "unlocked", 50, false},
	{"collect75", "Fast alles", "75 Achievements freigeschaltet", "collect", "trophy", L, "unlocked", 75, false},
	{"collect100", "Komplettist", "100 Achievements freigeschaltet", "collect", "trophy", M, "unlocked", 100, false},

	// Geheim
	{"botfriend", "Freundlich zum Bot", "Dich bei HidekoBot bedankt", "secret", "heart", C, "", 0, true},
	{"echo", "Echo", "Genau das Gleiche geschrieben wie die Nachricht davor", "secret", "bubble", U, "", 0, true},
	{"leet", "Punktlandung", "Um genau 13:37 Uhr geschrieben", "secret", "clock", U, "", 0, true},
	{"monologue", "Selbstgespräch", "10 Nachrichten hintereinander, ohne dass jemand anderes schreibt", "secret", "bubble", R, "", 0, true},
	{"comeback", "Comeback", "Nach über 90 Tagen wieder im Chat", "secret", "seed", R, "", 0, true},
	{"broke", "Alles verschenkt", "Mit !give die letzten Tokens verschenkt", "secret", "gift", R, "", 0, true},
	{"repdigit", "Schnapszahl", "Einen Kontostand wie 1.111 oder 2.222 gehabt", "secret", "coin", E, "", 0, true},
	{"palindrome", "Rückwärts gleich", "Eine Nachricht, die rückwärts genauso lautet", "secret", "sparkle", E, "", 0, true},
	{"earlybird", "Vor allen anderen", "In der ersten Minute eines Streams geschrieben", "secret", "flag", E, "", 0, true},
	{"triplefirst", "Hattrick", "Drei Streams hintereinander als Erstes im Chat", "secret", "flag", L, "", 0, true},
}

var byID = func() map[string]Def {
	m := make(map[string]Def, len(All))
	for _, d := range All {
		m[d.ID] = d
	}
	return m
}()

// Get returns an achievement by id.
func Get(id string) (Def, bool) {
	d, ok := byID[id]
	return d, ok
}

// Reached lists the achievements a viewer's numbers unlock, given what they have already.
func Reached(facts map[string]int64, have map[string]bool) []Def {
	var out []Def
	for _, d := range All {
		if d.Metric != "" && !have[d.ID] && facts[d.Metric] >= d.Need {
			out = append(out, d)
		}
	}
	return out
}
