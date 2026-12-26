package match

import (
	"regexp"
	"slices"
	"strings"
)

var singleFirstCharacterRE = regexp.MustCompile(singleFirstCharacterRegex)

// namePattern is a name with its regular expressions, compiled on first use.
type namePattern struct {
	name    string
	ascii   *regexp.Regexp
	unicode *regexp.Regexp
}

// matchIndex is nameMatchesPath without recompiling the expression per path.
func (p *namePattern) matchIndex(path string, useUnicode bool) int {
	re := &p.ascii
	if useUnicode {
		re = &p.unicode
	}
	if *re == nil {
		*re = nameToRegexp(p.name, useUnicode)
	}
	return regexpMatchesPath(*re, path)
}

type indexEntry[T any] struct {
	value    T
	patterns []*namePattern
}

// nameIndex finds the values whose names match a path. Values are bucketed by
// the first two characters of each name, mirroring the QueryForAutoTag
// queries, so only plausible candidates are tested against the path.
type nameIndex[T any] struct {
	entries  []indexEntry[T]
	byPrefix map[string][]int
	// names starting with a single letter word, which getPathWords drops
	singleLetter []int
}

func newNameIndex[T any]() *nameIndex[T] {
	return &nameIndex[T]{byPrefix: make(map[string][]int)}
}

func (x *nameIndex[T]) add(value T, names ...string) {
	i := len(x.entries)
	e := indexEntry[T]{value: value}

	for _, name := range names {
		e.patterns = append(e.patterns, &namePattern{name: name})

		if singleFirstCharacterRE.MatchString(name) {
			x.singleLetter = append(x.singleLetter, i)
		} else if r := []rune(strings.ToLower(name)); len(r) > 1 {
			prefix := string(r[:2])
			x.byPrefix[prefix] = append(x.byPrefix[prefix], i)
		}
	}

	x.entries = append(x.entries, e)
}

// candidates returns the entries that may match the words from getPathWords,
// in the order they were added.
func (x *nameIndex[T]) candidates(words []string) []int {
	ret := slices.Clone(x.singleLetter)
	for _, w := range words {
		ret = append(ret, x.byPrefix[strings.ToLower(w)]...)
	}
	slices.Sort(ret)
	return slices.Compact(ret)
}

// match returns every value with a name matching the path.
func (x *nameIndex[T]) match(path string, words []string) []T {
	useUnicode := !allASCII(path)

	var ret []T
	for _, i := range x.candidates(words) {
		e := x.entries[i]
		if slices.ContainsFunc(e.patterns, func(p *namePattern) bool {
			return p.matchIndex(path, useUnicode) != -1
		}) {
			ret = append(ret, e.value)
		}
	}

	return ret
}

// matchLast returns the value whose name matches at the latest position in the
// path, or the zero value if there is none.
func (x *nameIndex[T]) matchLast(path string, words []string) T {
	useUnicode := !allASCII(path)

	var ret T
	last := -1
	for _, i := range x.candidates(words) {
		e := x.entries[i]
		for _, p := range e.patterns {
			if m := p.matchIndex(path, useUnicode); m > last {
				ret = e.value
				last = m
			}
		}
	}

	return ret
}
