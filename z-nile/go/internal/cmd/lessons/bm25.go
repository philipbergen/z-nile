package lessons

import (
	"math"
	"sort"
	"strings"
)

// BM25K1, BM25B, and DefaultBM25Limit define Okapi BM25 ranking parameters and the default non-core cap.
const (
	BM25K1           = 1.5
	BM25B            = 0.75
	DefaultBM25Limit = 15
)

// BM25Doc holds one lesson identifier and searchable text for BM25 scoring.
type BM25Doc struct {
	ID   string
	Text string
}

// BM25Scored pairs a document ID with its Okapi BM25 relevance score.
type BM25Scored struct {
	ID    string
	Score float64
}

var bm25Stopwords = map[string]bool{
	"the": true, "and": true, "for": true, "that": true, "this": true,
	"with": true, "from": true, "into": true, "are": true, "was": true,
	"were": true, "not": true, "but": true, "has": true, "have": true,
	"had": true, "can": true, "will": true, "its": true, "all": true,
	"any": true, "one": true, "per": true, "use": true, "uses": true,
	"used": true,
}

// TokenizeBM25 lowercases ASCII text, splits alphanumeric runs, and drops short or stopword tokens.
func TokenizeBM25(text string) []string {
	tokens := make([]string, 0)
	var cur strings.Builder
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		tok := cur.String()
		cur.Reset()
		if len(tok) < 2 || bm25Stopwords[tok] {
			return
		}
		tokens = append(tokens, tok)
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			cur.WriteByte(c)
		} else {
			flush()
		}
	}
	flush()
	return tokens
}

// ExtractTicketQuery extracts only the Problem and Design sections (including subheadings) from ticket markdown.
func ExtractTicketQuery(docText string) string {
	normalized := strings.ReplaceAll(docText, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	collected := make([]string, 0)
	inSection := false
	var fence byte
	fenceLen := 0
	for _, line := range lines {
		c, n := fenceOf(line)
		if fence == 0 && c != 0 {
			fence, fenceLen = c, n
			if inSection {
				collected = append(collected, line)
			}
			continue
		}
		if fence != 0 {
			if c == fence && n >= fenceLen && fenceCloseRe.MatchString(line) {
				fence = 0
				fenceLen = 0
			}
			if inSection {
				collected = append(collected, line)
			}
			continue
		}
		if strings.HasPrefix(line, "## ") {
			heading := strings.TrimSpace(line)
			inSection = heading == "## Problem" || heading == "## Design"
			continue
		}
		if inSection {
			collected = append(collected, line)
		}
	}
	return strings.Join(collected, "\n")
}

// ScoreBM25 scores docs against queryText using Okapi BM25 and sorts descending with deterministic ID tie-breaking.
func ScoreBM25(docs []BM25Doc, queryText string, k1, b float64) []BM25Scored {
	n := len(docs)
	if n == 0 {
		return []BM25Scored{}
	}
	tfs := make([]map[string]int, n)
	dls := make([]int, n)
	df := make(map[string]int)
	totalLen := 0
	for i, d := range docs {
		toks := TokenizeBM25(d.Text)
		dls[i] = len(toks)
		totalLen += len(toks)
		tf := make(map[string]int)
		for _, tok := range toks {
			tf[tok]++
		}
		tfs[i] = tf
		for tok := range tf {
			df[tok]++
		}
	}
	avgdl := float64(totalLen) / float64(n)
	if avgdl == 0 {
		avgdl = 1
	}

	rawQuery := TokenizeBM25(queryText)
	querySeen := make(map[string]bool, len(rawQuery))
	queryTerms := make([]string, 0, len(rawQuery))
	for _, tok := range rawQuery {
		if !querySeen[tok] && df[tok] > 0 {
			querySeen[tok] = true
			queryTerms = append(queryTerms, tok)
		}
	}

	idf := make(map[string]float64, len(queryTerms))
	nFloat := float64(n)
	for _, tok := range queryTerms {
		dfFloat := float64(df[tok])
		idf[tok] = math.Log((nFloat-dfFloat+0.5)/(dfFloat+0.5) + 1.0)
	}

	scored := make([]BM25Scored, n)
	for i, d := range docs {
		score := 0.0
		dl := float64(dls[i])
		norm := k1 * (1.0 - b + b*dl/avgdl)
		for _, tok := range queryTerms {
			tf := float64(tfs[i][tok])
			if tf == 0 {
				continue
			}
			score += idf[tok] * (tf * (k1 + 1.0)) / (tf + norm)
		}
		scored[i] = BM25Scored{ID: d.ID, Score: score}
	}

	sort.Slice(scored, func(i, j int) bool {
		qa, qb := math.Round(scored[i].Score*1e12), math.Round(scored[j].Score*1e12)
		if qa == qb {
			return scored[i].ID < scored[j].ID
		}
		return qa > qb
	})
	return scored
}

// RankAndCap keeps all core lessons sorted by ID followed by up to limit non-core lessons ranked by BM25.
func RankAndCap(matched []Lesson, isCore func(Lesson) bool, queryText string, limit int) []Lesson {
	core := make([]Lesson, 0)
	nonCore := make([]Lesson, 0)
	for _, l := range matched {
		if isCore != nil && isCore(l) {
			core = append(core, l)
		} else {
			nonCore = append(nonCore, l)
		}
	}
	sort.Slice(core, func(i, j int) bool {
		return core[i].ID < core[j].ID
	})
	if limit < 0 {
		limit = 0
	}
	if limit == 0 || len(nonCore) == 0 {
		return core
	}

	docs := make([]BM25Doc, len(nonCore))
	byID := make(map[string]Lesson, len(nonCore))
	for i, l := range nonCore {
		docs[i] = BM25Doc{
			ID:   l.ID,
			Text: l.Title + "\n" + strings.Join(l.Tags, " ") + "\n" + l.Check + "\n" + l.Body,
		}
		byID[l.ID] = l
	}
	ranked := ScoreBM25(docs, queryText, BM25K1, BM25B)
	keep := limit
	if keep > len(ranked) {
		keep = len(ranked)
	}
	out := make([]Lesson, 0, len(core)+keep)
	out = append(out, core...)
	for i := 0; i < keep; i++ {
		out = append(out, byID[ranked[i].ID])
	}
	return out
}
